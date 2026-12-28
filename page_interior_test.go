package pagelayout

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

// Bind every direct section before pagination. Optional keep lists follow
// section order. Each ASCII character takes a 10px line in the page backend.
// Equal scores prefer the longer main prefix.
func interiorPageConfig(t *testing.T, body string, catalog *template.Catalog, b *pageBackend, keeps ...[]layout.ParagraphKeep) PaginationConfig {
	t.Helper()
	plan := interiorPagePlan(t, body, content.LoadOptions{})
	p, session, err := content.Prepare(plan.Document(), b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: session, Fitter: b,
		Policy: &LossPolicy{Page: 1}, Interiors: bindPageSections(t, p, keeps...)}
}

func interiorPagePlan(t *testing.T, body string, opts content.LoadOptions) *SpanPlan {
	t.Helper()
	doc, err := content.Load(strings.NewReader(`<style>body,p{margin:0;hyphens:none}</style><body>`+body+`</body>`), opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func preparedPageChildren(t *testing.T, p *content.PreparedSnapshot, root content.Box) []content.PreparedInput {
	t.Helper()
	items, err := p.Children(root, content.FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]content.PreparedInput, len(items))
	for i, child := range items {
		inputs[i], err = content.NewPreparedInput(p, child.Box, content.FitContinuation{})
		if err != nil {
			t.Fatal(err)
		}
	}
	return inputs
}

// Follow normalized slots from the whole document, including ordinary wrappers.
func pageInputAt(t *testing.T, p *content.PreparedSnapshot, path ...int) content.PreparedInput {
	t.Helper()
	root := p.Document().Residual().Root
	var input content.PreparedInput
	for _, i := range path {
		children := preparedPageChildren(t, p, root)
		if i >= len(children) {
			t.Fatalf("path %v: missing slot %d among %d children", path, i, len(children))
		}
		input = children[i]
		root = input.Root()
	}
	return input
}

func bindPageSection(t *testing.T, p *content.PreparedSnapshot, host content.PreparedInput, ranges []layout.ParagraphKeep) content.PreparedInterior {
	t.Helper()
	items := preparedPageChildren(t, p, host.Root())
	if h, ok := p.Prefix(host.Root()); ok {
		items = append([]content.PreparedInput{h}, items...)
	}
	in, err := content.BindSequenceWithKeeps(host, ranges, items...)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func bindPageSections(t *testing.T, p *content.PreparedSnapshot, keeps ...[]layout.ParagraphKeep) []content.PreparedInterior {
	t.Helper()
	doc := p.Document()
	var interiors []content.PreparedInterior
	for _, host := range preparedPageChildren(t, p, doc.Residual().Root) {
		info, _ := host.Root().Info()
		src, _ := doc.NodeSource(info.Source.NodeID)
		if src.Name == "section" {
			var ranges []layout.ParagraphKeep
			if i := len(interiors); i < len(keeps) {
				ranges = keeps[i]
			}
			interiors = append(interiors, bindPageSection(t, p, host, ranges))
		}
	}
	if len(keeps) > 0 && len(keeps) != len(interiors) {
		t.Fatalf("got %d keep lists for %d sections", len(keeps), len(interiors))
	}
	return interiors
}

func TestPageInteriorTrials(t *testing.T) {
	// The first page stops inside P2 just before the note's owning link.
	const body = `<p>A</p><section><p>1</p><p>2<a href="#n" data-flow-anchor>3</a></p><p>4</p></section>
		<p>B</p><aside id="n" style="flow-into:notes">N</aside>`
	b := new(pageBackend)
	cfg := interiorPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 30}, {"notes", 100, 10}}), b)
	root := cfg.Plan.Document().Residual().Root
	note := cfg.Plan.Document().Branches("notes")[0].Root
	p2 := cfg.Prepared.Groups()[2].Group
	r := structuredRun(t, cfg)
	f := r.fitters[root]
	if f == nil || f.Root() != root || len(r.fitters) != 1 || b.calls != 0 {
		t.Fatal("expected only the bound main program before the first trial")
	}
	clear(cfg.Interiors)
	cfg.Interiors = nil
	ordinary := structuredRun(t, cfg)
	if len(ordinary.fitters) != 0 {
		t.Fatal("ordinary construction created a fitter eagerly")
	}
	control := attempt(t, ordinary, ordinary.InitialState(), "t0").Successor()
	initial := r.InitialState()
	before := initial.Info()
	for range 2 {
		first := attempt(t, r, initial, "t0")
		state := first.Successor()
		if flowText(first.Page(), "main") != "A12" || flowText(first.Page(), "notes") != "" || len(state.Info().Activated) != 0 {
			t.Fatal("the note must wait for the linked character")
		}
		mainHead, _ := state.Bank().First("main")
		noteHead, _ := state.Bank().First("notes")
		pos := state.Info().Heads[0].Position
		if mainHead != root || noteHead != note || !pos.IsText() || pos.Info().Group != p2 || pos.Info().Offset != 1 {
			t.Fatal("wrong bank heads or P2 position", state.Info())
		}
		cursor := state.data.fits["main"].continuation
		if !f.Owns(cursor) || ordinary.fitters[root].Owns(cursor) || control.Info().Heads[0].Position != pos {
			t.Fatal("expected independent programs at the same source position")
		}
		// Substituting only the ordinary checkpoint must fail before fitting.
		foreign := *state.data
		foreign.fits = control.data.fits
		if err := r.Validate(State{&foreign}); !errors.Is(err, ErrInvalidRequest) {
			t.Fatal("accepted a foreign main checkpoint", err)
		}
		last := attempt(t, r, state, "t0")
		if flowText(last.Page(), "main") != "34B" || flowText(last.Page(), "notes") != "N" ||
			!slices.Equal(last.Successor().Info().Activated, []BranchID{cfg.Plan.Anchors()[0].Target}) ||
			!last.Successor().DocumentComplete() || r.fitters[note].Root() != note {
			t.Fatal("resumption lost P2's suffix or its named flow", last.Successor().Info())
		}
	}
	report, err := r.PaginationSearch(t.Context(), initial)
	if err != nil || report.Outcome() != SearchComplete {
		t.Fatal("search failed", err)
	}
	pages := report.Selected().Pages()
	if len(pages) != 2 || !f.Owns(pages[0].Successor().data.fits["main"].continuation) ||
		r.fitters[root] != f || b.prepared != 6 || !reflect.DeepEqual(before, initial.Info()) {
		t.Fatal("search replaced the main program, prepared twice or changed the input")
	}
}

func TestPageInteriorForcedBoundary(t *testing.T) {
	// The same cut inside the section is reached either by a physical page
	// or by draining a certified empty first span without calling the backend.
	// A forced stop between adjacent keeps remains available in either case.
	adjacent := []layout.ParagraphKeep{{Start: 0, End: 1}, {Start: 1, End: 2}}
	for _, tc := range []struct {
		name, prefix string
		keeps        []layout.ParagraphKeep
	}{
		{"flat", "A", nil}, {"empty", "", nil},
		{"adjacent", "A", adjacent}, {"empty adjacent", "", adjacent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := new(pageBackend)
			body := `<section><p>` + tc.prefix + `</p><p style="break-before:page">B</p></section>`
			cfg := interiorPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 100}}), b, tc.keeps)
			r := structuredRun(t, cfg)
			root := cfg.Plan.Document().Residual().Root
			f := r.fitters[root]
			spans := cfg.Plan.Spans()
			if len(spans) != 2 || spans[0].End.Info().Box != cfg.Prepared.Groups()[1].Owner {
				t.Fatal("expected a planned stop before P2", spans)
			}
			report, err := r.PaginationSearch(t.Context(), r.InitialState())
			if err != nil || report.Outcome() != SearchComplete {
				t.Fatal("first span", err)
			}
			pages := report.Selected().Pages()
			if tc.prefix == "" {
				if len(pages) != 0 || b.calls != 0 {
					t.Fatal("empty span created a page or called the backend")
				}
			} else if len(pages) != 1 || pageText(pages[0].Page()) != tc.prefix {
				t.Fatal("crossed the forced break")
			}
			cut := report.Selected().FinalState()
			if cmp, ok := cut.Info().Heads[0].Position.Compare(spans[0].End); !ok || cmp != 0 || !f.Owns(cut.data.fits["main"].continuation) {
				t.Fatal("lost the planned boundary or the installed main program")
			}
			next, err := r.AdvanceSpan(cut)
			if err != nil {
				t.Fatal(err)
			}
			last := attempt(t, r, next, "t0")
			if pageText(last.Page()) != "B" || !last.Successor().DocumentComplete() || r.fitters[root] != f {
				t.Fatal("failed to resume the same section at P2")
			}
		})
	}
}

func TestPageInteriorSiblings(t *testing.T) {
	const warning = `<section><p>12</p></section>`
	cfg := interiorPageConfig(t, warning+warning, channelCatalog(t, []channelFrame{{"main", 100, 10}}), new(pageBackend))
	root := cfg.Plan.Document().Residual().Root
	groups := cfg.Prepared.Groups()
	if len(cfg.Interiors) != 2 || groups[0].Owner == groups[1].Owner {
		t.Fatal("expected two distinct warnings with equal text")
	}
	for _, order := range []string{"source", "reversed"} {
		t.Run(order, func(t *testing.T) {
			in := cfg
			in.Interiors = slices.Clone(cfg.Interiors)
			if order == "reversed" {
				slices.Reverse(in.Interiors)
			}
			r := structuredRun(t, in)
			f := r.fitters[root]
			result, err := r.Paginate(t.Context(), r.InitialState())
			if err != nil || !result.Complete() || len(result.Spans()) != 1 {
				t.Fatal("sibling pagination failed", err)
			}
			pages := result.Spans()[0].Selected().Pages()
			if len(pages) != 4 {
				t.Fatalf("got %d pages, want two per warning", len(pages))
			}
			for i, page := range pages {
				want := groups[i/2]
				parts := page.Page().Frames()[0].Fragments()[0].Paragraphs()
				if len(parts) != 1 || parts[0].Group != want.Group || parts[0].Owner != want.Owner ||
					pageText(page.Page()) != []string{"1", "2"}[i%2] {
					t.Fatalf("wrong paragraph on page %d", i+1)
				}
				if i%2 == 0 && !f.Owns(page.Successor().data.fits["main"].continuation) {
					t.Fatalf("warning %d did not split in the installed program", i/2+1)
				}
			}
		})
	}
}

func TestPageInteriorInvalidBindings(t *testing.T) {
	const body = `<section><p>A</p></section><section><p>B</p></section>`
	b := new(pageBackend)
	cfg := interiorPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 20}}), b)
	first, second := cfg.Interiors[0], cfg.Interiors[1]
	reject := func(in PaginationConfig, bindings ...content.PreparedInterior) {
		t.Helper()
		in.Interiors = bindings
		r, err := NewPagination(in)
		var detail *content.PreparationError
		if r != nil || !errors.Is(err, ErrInvalidRequest) || !errors.Is(err, content.ErrInvalidPreparation) || !errors.As(err, &detail) {
			t.Fatalf("expected a binding failure before publication, got %v, %v", r, err)
		}
	}
	// Either entry must reach the fitter, even when the other is valid.
	reject(cfg, content.PreparedInterior{}, second)
	reject(cfg, first, content.PreparedInterior{})
	reject(cfg, first, first)

	// Both pairs match the same plan. Only the original preparation owns
	// the submitted binding.
	other := cfg
	p, session, err := content.Prepare(cfg.Plan.Document(), b)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	other.Prepared, other.Session, other.Interiors = p, session, nil
	structuredRun(t, other)
	reject(other, first)
	if b.calls != 0 {
		t.Fatal("configuration checks called the fitting backend")
	}
	r := structuredRun(t, cfg)
	if pageText(attempt(t, r, r.InitialState(), "t0").Page()) != "AB" {
		t.Fatal("failed configuration changed the valid bindings")
	}
}

func TestPageInteriorDynamicHeightProfile(t *testing.T) {
	const body = `<section><p><a href="#n" data-flow-anchor>A</a></p></section>
		<aside id="n" style="flow-into:notes">N</aside>`
	catalog := fc05Catalog(t, fc06Fixture(t, "newly-reachable"))
	for _, keeps := range [][]layout.ParagraphKeep{nil, {{Start: 0, End: 1}}} {
		b := new(pageBackend)
		cfg := interiorPageConfig(t, body, catalog, b, keeps)
		checkInteriorDynamicHeight(t, cfg, b)
	}
}

func checkInteriorDynamicHeight(t *testing.T, cfg PaginationConfig, b *pageBackend) {
	t.Helper()
	r := structuredRun(t, cfg)
	root := cfg.Plan.Document().Residual().Root
	f := r.fitters[root]
	// Content-height sizing admits direct main paragraphs only. Binding a
	// section preserves the enclosing block and its original source ancestry.
	out, err := r.PageAttempt(t.Context(), r.InitialState(), "dynamic")
	if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || b.calls != 0 || f == nil || r.fitters[root] != f {
		t.Fatal("dynamic trial bypassed the nested block restriction or changed the main program", err)
	}
}
