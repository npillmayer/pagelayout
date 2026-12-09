package pagelayout

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

func fc06Fixture(t *testing.T, id string) fc05Scenario {
	t.Helper()
	for _, s := range fc05Scenarios(t) {
		if s.ID == id {
			return s
		}
	}
	t.Fatal("unknown fixture", id)
	return fc05Scenario{}
}

func fc06CheckAttempt(t *testing.T, r *Pagination, page *template.Template, input State, s fc05Scenario, start fc05Start) *Candidate {
	t.Helper()
	before, defaults := input.Info(), page.Frames()
	out, err := r.PageAttempt(t.Context(), input, page.ID())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, input.Info()) || !reflect.DeepEqual(defaults, page.Frames()) {
		t.Fatal("attempt changed reusable input")
	}
	reference := fc05Reference(s, start)
	key := fc05ReferenceBest(reference)
	if key == "" {
		if out.Outcome() != NoFit || out.Candidate() != nil {
			t.Fatal("expected completed non-fit", out)
		}
		return nil
	}
	c := out.Candidate()
	if out.Outcome() != Constructed || fc05CandidateKey(c) != key {
		t.Fatal("public attempt disagrees with reference", out, key)
	}
	e := reference[key]
	if c.Score().Total.Info().Units != e.cost || c.Page().Frames()[0].Frame.ContentBox.H != e.mainHeight || c.Page().Frames()[1].Frame.ContentBox.H != e.notesHeight || c.Page().Frames()[1].Extent().H != e.occupied {
		t.Fatal("public result lost resolved geometry or score", c.Score(), e)
	}
	// Inspection copies cannot alter the retained arrangement.
	frames := c.Page().Frames()
	frames[0].Frame.ContentBox.H = 0
	if c.Page().Frames()[0].Frame.ContentBox.H != e.mainHeight {
		t.Fatal("aliased selected geometry")
	}
	return c
}

func TestFC06PublicFixtures(t *testing.T) {
	for _, s := range fc05Scenarios(t) {
		t.Run(s.ID, func(t *testing.T) {
			r, page, _ := fc05Run(t, s)
			c := fc06CheckAttempt(t, r, page, r.InitialState(), s, fc05Start{})
			if c == nil {
				input := r.InitialState()
				out, err := r.Paginate(t.Context(), input)
				if err != nil || out.Complete() || out.LastSearch().Outcome() != SearchInfeasible || out.State().data != input.data {
					t.Fatal("completed non-fit became interruption or advanced state", out, err)
				}
			}
		})
	}
}

func TestFC06PublicSplitDrainAndRetry(t *testing.T) {
	s := fc06Fixture(t, "split-margin-edges")
	r, page, b := fc05Run(t, s)
	first := fc06CheckAttempt(t, r, page, r.InitialState(), s, fc05Start{})
	input := first.Successor()
	before := input.Info()
	if _, err := r.AdvanceSpan(input); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal("advanced before notes drained", err)
	}
	cause := errors.New("temporary fitting failure")
	b.before = func(content.GroupFitRequest) error { return cause }
	failed, err := r.Paginate(t.Context(), input)
	if !errors.Is(err, cause) || failed.Complete() || len(failed.Spans()) != 0 || failed.State().data != input.data || !reflect.DeepEqual(before, input.Info()) {
		t.Fatal("failure lost exact retry state", failed, err)
	}
	b.before = nil
	second := fc06CheckAttempt(t, r, page, failed.State(), s, fc05Start{main: 2, notes: []int{3}})
	if !second.Successor().DocumentComplete() || second.Page().Number() != 2 || second.Page().Frames()[1].Extent().H != 27 || first.Page().Frames()[1].Extent().H != 41 {
		t.Fatal("split geometry or draining changed")
	}
	end := second.Successor()
	calls := b.calls
	out, err := r.PageAttempt(t.Context(), end, page.ID())
	if err != nil || out.Outcome() != SpanComplete || out.Candidate() != nil || b.calls != calls {
		t.Fatal("terminal span did work", out, err)
	}
	if _, err := r.AdvanceSpan(end); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal("advanced terminal span", err)
	}
	selected, err := r.Paginate(t.Context(), failed.State())
	if err != nil || !selected.Complete() || len(selected.Spans()) != 1 {
		t.Fatal(selected, err)
	}
	sequence := selected.Spans()[0].Selected()
	if len(sequence.Pages()) != 1 || sequence.Pages()[0].Page().Number() != 2 {
		t.Fatal("retry replayed a prior page")
	}
	if err := r.session.Close(); err != nil {
		t.Fatal(err)
	}
	var delivered []uint64
	delivery, err := sequence.Shipout(t.Context(), func(p *Page) error {
		delivered = append(delivered, p.Number())
		if p.Frames()[1].Frame.ContentBox.H != 27 {
			t.Fatal("delivery used defaults")
		}
		return nil
	})
	if err != nil || !delivery.Complete() || !slices.Equal(delivered, []uint64{2}) {
		t.Fatal(delivery, err)
	}
}

func TestFC06PublicInterruptions(t *testing.T) {
	s := fc06Fixture(t, "newly-reachable")
	for _, kind := range []string{"limit", "cancel", "backend", "reentrant"} {
		t.Run(kind, func(t *testing.T) {
			r, page, b := fc05Run(t, s)
			if kind == "limit" {
				limits := DefaultWorkLimits()
				limits.LocalSteps = s.Work.total() - 1
				var err error
				r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: &r.catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend, Policy: &r.context.policy, Limits: &limits})
				if err != nil {
					t.Fatal(err)
				}
			}
			input := r.InitialState()
			before := input.Info()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cause := errors.New("backend interrupted")
			want := ErrLimit
			if kind != "limit" {
				b.before = func(content.GroupFitRequest) error {
					// Call 3 already produced a viable candidate; interruption must
					// discard it, not turn it into a completed public attempt.
					if b.calls != 4 {
						return nil
					}
					switch kind {
					case "cancel":
						cancel()
					case "backend":
						return cause
					case "reentrant":
						out, err := r.PageAttempt(ctx, input, page.ID())
						if out.Candidate() != nil || !errors.Is(err, content.ErrSessionBusy) {
							t.Fatal("reentrant page attempt", out, err)
						}
						return err
					}
					return nil
				}
				switch kind {
				case "cancel":
					want = context.Canceled
				case "backend":
					want = cause
				case "reentrant":
					want = content.ErrSessionBusy
				}
			}
			out, err := r.PageAttempt(ctx, input, page.ID())
			var detail *PaginationError
			if !errors.Is(err, want) || !errors.As(err, &detail) || detail.Location.Template != page.ID() || out.Outcome() != 0 || out.Candidate() != nil || !reflect.DeepEqual(before, input.Info()) {
				t.Fatal("interrupted attempt published state/result or lost cause", out, err)
			}
			if kind != "limit" {
				b.before = nil
				fc06CheckAttempt(t, r, page, input, s, fc05Start{})
			}
		})
	}
}

type fc06MixedLoader struct{ fc05Loader }

func (l fc06MixedLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	if in.TemplateID() == "fixed" {
		return nil, nil
	}
	return l.fc05Loader.BeginTemplate(in)
}

func fc06MixedCatalog(t *testing.T, fixedFirst bool, fixedMain int) *template.Catalog {
	t.Helper()
	fixed := `<template id="fixed" data-type="page"><div style="width:100px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:FIXEDpx;flow-from:main"></div><div style="position:fixed;left:0;bottom:0;width:100px;height:10px;flow-from:notes"></div></div></template>`
	fixed = strings.ReplaceAll(fixed, "FIXED", fmt.Sprint(fixedMain))
	dynamic := `<template id="dynamic" data-type="page"><div style="width:100px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:40px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:100px;height:60px;min-height:10px;flow-from:notes"></div></div></template>`
	source := dynamic + fixed
	if fixedFirst {
		source = fixed + dynamic
	}
	catalog, err := template.Load(strings.NewReader("<body>"+source), template.LoadOptions{Constraints: fc06MixedLoader{fc05Loader{bottom: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestFC06MixedSearchAndSelectedDelivery(t *testing.T) {
	for _, tc := range []struct {
		fixedFirst bool
		fixedMain  int
		want       string
	}{{true, 40, "dynamic"}, {true, 90, "fixed"}, {false, 90, "dynamic"}} {
		t.Run(tc.want+fmt.Sprint(tc.fixedMain)+fmt.Sprint(tc.fixedFirst), func(t *testing.T) {
			r, _, _ := fc05Run(t, fc06Fixture(t, "newly-reachable"))
			catalog := fc06MixedCatalog(t, tc.fixedFirst, tc.fixedMain)
			var err error
			r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend, Policy: &r.context.policy})
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Paginate(t.Context(), r.InitialState())
			if err != nil || !out.Complete() || len(out.Spans()) != 1 {
				t.Fatal(out, err)
			}
			sequence := out.Spans()[0].Selected()
			if len(sequence.Pages()) != 1 || sequence.Pages()[0].Template() != tc.want {
				t.Fatal("mixed template choice", sequence.Pages())
			}
			if out.LastSearch().Stats().Attempts < 2 {
				t.Fatal("did not explore both templates")
			}
			calls := 0
			delivery, err := sequence.Shipout(t.Context(), func(p *Page) error {
				calls++
				if p.Template() != tc.want || p.Frames()[0].Frame.ContentBox.H != 90 {
					t.Fatal("delivered speculative/default page", p)
				}
				return nil
			})
			if err != nil || !delivery.Complete() || calls != 1 {
				t.Fatal(delivery, err)
			}
		})
	}
}

func TestFC06SearchIncumbentIsUnselectedOnFailure(t *testing.T) {
	r, _, b := fc05Run(t, fc06Fixture(t, "newly-reachable"))
	catalog := fc06MixedCatalog(t, false, 90)
	cause := errors.New("failed after dynamic completion")
	eligible := func(_ State, page *template.Template) (bool, error) {
		if page.ID() == "fixed" {
			return false, cause
		}
		return true, nil
	}
	var err error
	r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend, Policy: &r.context.policy, Eligible: eligible})
	if err != nil {
		t.Fatal(err)
	}
	input := r.InitialState()
	doc, err := r.Paginate(t.Context(), input)
	if !errors.Is(err, cause) || doc.Complete() || doc.State().data != input.data || doc.LastSearch().Selected() != nil || doc.LastSearch().Incumbent() == nil {
		t.Fatal(doc, err)
	}
	calls := b.calls
	_, err = doc.LastSearch().Incumbent().Shipout(t.Context(), func(*Page) error { t.Fatal("delivered unselected incumbent"); return nil })
	if !errors.Is(err, ErrInvalidRequest) || b.calls != calls {
		t.Fatal(err)
	}
}

func TestFC06UnsupportedBeforeBackend(t *testing.T) {
	base := `<body style="hyphens:none">A<a href="#a" data-flow-anchor>B</a><aside id="a" style="flow-into:notes">ab</aside></body>`
	for _, tc := range []struct{ name, source string }{
		{"multiple-groups", strings.Replace(base, "A<a", "<p>A</p><a", 1)},
		{"multiple-spans", strings.Replace(base, "A<a", `A<div style="break-before:page"></div><a`, 1)},
		{"pre-main", strings.Replace(base, "hyphens:none", "hyphens:none;white-space:pre", 1)},
		{"pre-secondary", strings.Replace(base, "flow-into:notes", "flow-into:notes;white-space:pre", 1)},
		{"inline-pre", strings.Replace(base, ">ab<", `><span style="white-space:pre">ab</span><`, 1)},
		{"non-ascii", strings.Replace(base, ">ab<", ">äb<", 1)},
		{"empty-paragraph", strings.Replace(base, ">ab<", "><", 1)},
		{"negative-margin", strings.Replace(base, "flow-into:notes", "flow-into:notes;margin-top:-1px", 1)},
		{"relative-margin", strings.Replace(base, "flow-into:notes", "flow-into:notes;margin-top:10%", 1)},
		{"horizontal-edge", strings.Replace(base, "flow-into:notes", "flow-into:notes;padding-left:1px", 1)},
		{"main-edge", strings.Replace(base, "hyphens:none", "hyphens:none;padding-top:1px", 1)},
		{"fixed-root-width", strings.Replace(base, "flow-into:notes", "flow-into:notes;width:10px", 1)},
		{"atomic", strings.Replace(base, ">ab<", `><span style="display:inline-block">ab</span><`, 1)},
		{"nested-secondary", `<body style="hyphens:none"><a href="#a" data-flow-anchor>A</a><aside id="a" style="flow-into:notes"><p><a href="#b" data-flow-anchor>B</a></p></aside><aside id="b" style="flow-into:notes">C</aside></body>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &pageBackend{}
			r, _ := pageRun(t, tc.source, [][][2]int{{{100, 100}}}, b, nil, nil)
			catalog := fc05Catalog(t, fc06Fixture(t, "newly-reachable"))
			var err error
			r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: b})
			if err != nil {
				t.Fatal(err)
			}
			input := r.InitialState()
			before := input.Info()
			out, err := r.PageAttempt(t.Context(), input, "dynamic")
			var detail *PaginationError
			if !errors.Is(err, ErrUnsupported) || !errors.As(err, &detail) || detail.Location.Template != "dynamic" || out.Outcome() != 0 || out.Candidate() != nil || b.calls != 0 || !reflect.DeepEqual(input.Info(), before) {
				t.Fatal("unsupported content reached fitting", out, err, b.calls)
			}
		})
	}
	// More than two dynamic main receivers remain outside the supported family;
	// ordinary fixed receiver chains continue to use the existing enumeration.
	r, _, b := fc05Run(t, fc06Fixture(t, "newly-reachable"))
	catalog, err := template.Load(strings.NewReader(`<body><template id="chain" data-type="page"><div style="width:100px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:40px;flow-from:main"></div><div style="position:fixed;left:0;top:40px;width:100px;height:20px;flow-from:main"></div><div style="position:fixed;left:0;top:60px;width:100px;height:20px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;top:80px;width:100px;height:20px;flow-from:notes"></div></div></template>`), template.LoadOptions{Constraints: fc03PinnedLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: b})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.PageAttempt(t.Context(), r.InitialState(), "chain")
	if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || b.calls != 0 {
		t.Fatal("dynamic chain was explored", out, err)
	}
}

func TestFC06PublicStableBackendTie(t *testing.T) {
	s := fc05Scenario{Height: 30, Preferred: 10, Minimum: 10, Main: "A", Notes: []fc05Note{{Text: "a", Anchor: 1}}}
	r, p, _ := fc05Run(t, s)
	r.backend = fc05DuplicateBackend{r.backend.(fc05TextBackend)}
	for range 2 {
		out, err := r.PageAttempt(t.Context(), r.InitialState(), p.ID())
		if err != nil || out.Outcome() != Constructed || flowText(out.Candidate().Page(), "notes") != "x" {
			t.Fatal("unstable equal-progress alternative", out, err)
		}
	}
}

// An actual solver publication failure must not become an ordinary non-fit.
type fc06TinyBackend struct {
	content.GroupFitter
	note content.TreeID
}

func (b fc06TinyBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.GroupFitter.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		info, _ := r.Group.Info()
		if info.Tree == b.note {
			a.Extent.H = 0.00000001
		}
		return yield(a)
	})
}
func TestFC06NumericFailureKeepsDiagnostic(t *testing.T) {
	s := fc05Scenario{Height: 100, Preferred: 40, Main: "A", Notes: []fc05Note{{Text: "a", Anchor: 1}}}
	r, p, _ := fc05Run(t, s)
	r.backend = fc06TinyBackend{r.backend, r.context.plan.document.Branches("notes")[0].Tree}
	input := r.InitialState()
	before := input.Info()
	out, err := r.PageAttempt(t.Context(), input, p.ID())
	var detail *PaginationError
	var geometry *template.GeometryDiagnostic
	if !errors.As(err, &detail) || detail.Kind != ExecutionFailure || !errors.As(err, &geometry) || geometry.Code != "geometry.numeric" || detail.Location.Frame != 2 || detail.Location.Channel != "notes" || out.Outcome() != 0 || out.Candidate() != nil || !reflect.DeepEqual(before, input.Info()) {
		t.Fatal("numeric failure was hidden as infeasibility", out, err)
	}
}

func TestFC06ReceiverSourceOrder(t *testing.T) {
	r, _, _ := fc05Run(t, fc06Fixture(t, "newly-reachable"))
	catalog, err := template.Load(strings.NewReader(`<body><template id="reversed" data-type="page"><div style="width:100px;height:100px"><div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:100px;height:60px;min-height:10px;flow-from:notes"></div><div style="position:fixed;left:0;top:0;width:100px;height:40px;flow-from:main"></div></div></template>`), template.LoadOptions{Constraints: fc05Loader{bottom: 100}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend, Policy: &r.context.policy})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.PageAttempt(t.Context(), r.InitialState(), "reversed")
	if err != nil || out.Outcome() != Constructed {
		t.Fatal(out, err)
	}
	c := out.Candidate()
	frames := c.Page().Frames()
	if fc05CandidateKey(c) != "9/1" || c.Score().Total.Info().Units != 1 || frames[0].Frame.Flow != "notes" || frames[0].Frame.ContentBox.H != 10 || frames[0].Frame.ContentBox.Y != 90 || frames[1].Frame.Flow != "main" || frames[1].Frame.ContentBox.H != 90 || !c.Successor().DocumentComplete() {
		t.Fatal("receiver order changed geometry, activation or loss", frames, c.Score())
	}
}
