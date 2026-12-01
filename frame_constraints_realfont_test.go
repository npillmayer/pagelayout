package pagelayout_test

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	page "github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

type fc09ObservedLoader struct{ collected map[string]func() bool }
type fc09ObservedSession struct {
	inner     template.ConstraintSession
	input     template.ConstraintInput
	collected map[string]func() bool
}

func (l *fc09ObservedLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	inner, err := (constraintExampleLoader{}).BeginTemplate(in)
	if err != nil {
		return nil, err
	}
	s := &fc09ObservedSession{inner, in, l.collected}
	watch(l.collected, "loader session "+in.TemplateID(), s)
	return s, nil
}
func (s *fc09ObservedSession) LoadFrame(id template.FrameID) error { return s.inner.LoadFrame(id) }
func (s *fc09ObservedSession) Finish() (*template.ConstraintSystem, error) {
	system, err := s.inner.Finish()
	if err != nil {
		return nil, err
	}
	watch(s.collected, "construction system "+s.input.TemplateID(), system)
	watch(s.collected, "construction solver "+s.input.TemplateID(), system.Solver)
	for id, b := range system.Boxes {
		watch(s.collected, fmt.Sprintf("construction box %s/%d", s.input.TemplateID(), id), b)
	}
	return system, nil
}
func fc09Collection(columns int, transitive bool) string {
	var source strings.Builder
	source.WriteString(`<body><template id="dynamic" data-type="page"><div style="width:270px;height:110px">`)
	if transitive {
		source.WriteString(`<div data-frame-sizing="content-height" style="position:fixed;left:0;top:80px;width:270px;height:20px;min-height:8px;max-height:40px;flow-from:figures"></div>`)
	}
	widths := []int{270}
	if columns == 2 {
		widths = []int{100, 160}
	}
	x := 0
	for _, w := range widths {
		fmt.Fprintf(&source, `<div style="position:fixed;left:%dpx;top:0;width:%dpx;height:60px;flow-from:main"></div>`, x, w)
		x += w + 10
	}
	source.WriteString(`<div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:270px;height:36px;min-height:8px;max-height:65px;border-top:1px solid #9a3412;flow-from:notes"></div></div></template></body>`)
	return source.String()
}
func fc09Source(transitive bool) string {
	main := `An o<a href="#n" data-flow-anchor>f</a>fice prepares text for several receiving frames. ` + strings.Repeat("The source order stays intact. ", 3)
	note := `A decorated note continues through receivers. ` + strings.Repeat("More note text. ", 4)
	figure := ""
	if transitive {
		note = `A <a href="#f" data-flow-anchor>caption</a> belongs to this note. ` + note
		figure = `<aside id="f" style="flow-into:figures;color:#166534">A transitive caption.</aside>`
	}
	return `<body style="font-size:20px;hyphens:none;color:#234567">` + main + figure + `<aside id="n" style="flow-into:notes;color:#9a3412;padding-top:2px;padding-bottom:3px;border-top:1px solid;border-bottom:1px solid;margin-top:2px;margin-bottom:2px">` + note + `</aside></body>`
}

type fc09ContainerRecord struct {
	First, Last bool
	Edges       layout.BoxEdges
	Geometry    layout.LayoutGeometry
}
type fc09PageRecord struct {
	Frames     []template.FrameInfo
	Extents    []layout.InlineExtent
	Groups     []proofGroupRecord
	Containers []fc09ContainerRecord
}
type fc09Retained struct {
	retainedShipProof
	geometry []fc09PageRecord
}

// Keep only frozen pages and numeric records. Exact pagination states are a
// separate ownership case: they intentionally retain source and continuations.
func makeFC09RealProof(t *testing.T, columns int, transitive, compete bool) fc09Retained {
	t.Helper()
	checks := map[string]func() bool{}
	loader := &fc09ObservedLoader{checks}
	watch(checks, "loader", loader)
	out := constrainedRealProof(t, fc09Source(transitive), fc09Collection(columns, transitive), loader, checks, compete)
	if len(out.pages) != 4 {
		t.Fatal("real-font page count changed", len(out.pages))
	}
	return out
}

func constrainedRealProof(t *testing.T, source, collection string, loader template.ConstraintLoader, checks map[string]func() bool, compete bool) fc09Retained {
	t.Helper()
	recipe := &proofRecipe{}
	backend := pinnedProofBackend(t, recipe)
	preparer := &proofPreparer{inner: backend}
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{SourceName: "constrained-proof.html"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := page.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, preparer)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	out := fc09Retained{retainedShipProof: retainedShipProof{collected: checks}}
	catalog, err := template.Load(strings.NewReader(collection), template.LoadOptions{SourceName: "constrained.html", Constraints: loader})
	if err != nil {
		t.Fatal(err)
	}
	tpl, _ := catalog.Lookup("dynamic")
	defaults := tpl.Frames()
	adapter := &proofFitter{inner: prep.FittingAdapter()}
	run, err := page.NewPagination(page.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: adapter, Policy: &page.LossPolicy{Page: 1}})
	if err != nil {
		t.Fatal(err)
	}
	watch(out.collected, "paginator", run)
	watch(out.collected, "session", session)
	watch(out.collected, "catalog handle", catalog)
	watch(out.collected, "template handle", tpl)
	watch(out.collected, "preparer", preparer)
	watch(out.collected, "backend", backend)
	watch(out.collected, "factory", recipe)
	watch(out.collected, "adapter", adapter)
	before := run.InitialState().Info()
	baseShapes, baseFactories := recipe.shapes, recipe.factories
	if compete {
		trial, err := run.PageAttempt(t.Context(), run.InitialState(), "dynamic")
		if err != nil || trial.Outcome() != page.Constructed {
			t.Fatal(trial, err)
		}
		rejected := trial.Candidate().Page()
		watch(out.collected, "unselected trial page", rejected)
		for fi, f := range rejected.Frames() {
			for pi, part := range f.Fragments() {
				bundle, err := prep.InspectFragment(part)
				if err != nil {
					t.Fatal(err)
				}
				for gi, id := range bundle.Groups() {
					g, _ := bundle.Group(id)
					watch(out.collected, fmt.Sprintf("unselected paragraph %d/%d/%d", fi, pi, gi), g.Paragraph)
				}
			}
		}
		adapter.fail = true
		failed, err := run.PageAttempt(t.Context(), run.InitialState(), "dynamic")
		if !errors.Is(err, errProofService) || failed.Candidate() != nil {
			t.Fatal("failed trial published", err)
		}
		adapter.fail = false
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() {
		t.Fatal(result, err)
	}
	if recipe.shapes != baseShapes || recipe.factories != baseFactories || recipe.finishes != recipe.factories || preparer.calls != len(prepared.Groups()) {
		t.Fatal("base shaping repeated")
	}
	if !reflect.DeepEqual(before, run.InitialState().Info()) || !reflect.DeepEqual(defaults, tpl.Frames()) {
		t.Fatal("mutated inputs")
	}
	ends := map[content.Box]paragraph.LogicalPosition{}
	events := map[content.SourceRef]int{}
	targets := map[content.SourceRef]page.BranchID{}
	activated := map[page.BranchID]bool{}
	for _, anchor := range plan.Anchors() {
		targets[anchor.Source] = anchor.Target
	}
	ligature := false
	splitNote := false
	changedGeometry := false
	for _, span := range result.Spans() {
		out.record.SpanLoss = append(out.record.SpanLoss, span.Selected().Loss().Info().Units)
		for _, candidate := range span.Selected().Pages() {
			p := candidate.Page()
			facts := proofPageRecord{Number: p.Number(), Template: p.Template(), Span: candidate.Origin().Info().Span, Score: candidate.Score(), Activated: candidate.Successor().Info().Activated, Pending: candidate.Successor().Info().Pending}
			out.record.Pages = append(out.record.Pages, facts)
			record := fc09PageRecord{}
			for i, f := range p.Frames() {
				record.Frames = append(record.Frames, f.Frame)
				record.Extents = append(record.Extents, f.Extent())
				if f.Frame.ContentBox != defaults[i].ContentBox {
					changedGeometry = true
				}
				if f.Extent().H > f.Frame.ContentBox.H || f.Extent().W > f.Frame.ContentBox.W {
					t.Fatal("final overflow")
				}
				for _, part := range f.Fragments() {
					for _, c := range part.Containers() {
						record.Containers = append(record.Containers, fc09ContainerRecord{c.First, c.Last, c.Edges, c.Geometry})
						if f.Frame.Flow == "notes" && c.Box == part.Root() {
							if !c.First || !c.Last {
								splitNote = true
							}
							if !c.First && (c.Edges.Border.Top != 0 || c.Edges.Padding.Top != 0 || c.Edges.Margin.Top != 0) {
								t.Fatal("repeated top edge")
							}
							if !c.Last && (c.Edges.Border.Bottom != 0 || c.Edges.Padding.Bottom != 0 || c.Edges.Margin.Bottom != 0) {
								t.Fatal("early bottom edge")
							}
						}
					}
					bundle, err := prep.InspectFragment(part)
					if err != nil {
						t.Fatal(err)
					}
					for _, id := range bundle.Groups() {
						g, _ := bundle.Group(id)
						info, _ := g.Input.Group.Info()
						if old, ok := ends[g.Input.Group]; ok {
							if cmp, ok := old.Compare(g.Info.From); !ok || cmp != 0 {
								t.Fatal("source gap/replay")
							}
						} else if g.Info.From.Offset != 0 {
							t.Fatal("lost prefix")
						}
						ends[g.Input.Group] = g.Info.To
						for _, e := range g.Events {
							events[e.Event.Source]++
							if target := targets[e.Event.Source]; target != 0 {
								activated[target] = true
							}
							if f.Frame.Flow == "main" && e.HasCoverage && e.Coverage.Source.End-e.Coverage.Source.Start > 1 {
								ligature = true
							}
						}
						record.Groups = append(record.Groups, proofGroupRecord{info.Tree, info.ID, g.Input.Source, g.Info.From.Offset, g.Info.To.Offset, g.Info.Lines, false, g.X, g.Y, float32(g.Info.Width * 4 / 3), float32(g.Info.Height * 4 / 3)})
					}
				}
			}
			// Check after visiting all receivers: a target may precede its owner
			// in template source order, but activation requires placed coverage.
			for _, branch := range plan.Branches() {
				if slices.Contains(facts.Activated, branch.ID) != activated[branch.ID] {
					t.Fatal("activation without factual anchor coverage", facts, branch.ID)
				}
				for _, frame := range p.Frames() {
					for _, part := range frame.Fragments() {
						if frame.Frame.Flow != "main" && part.Root() == branch.Material.Root && !activated[branch.ID] {
							t.Fatal("unowned secondary placed", branch.ID)
						}
					}
				}
			}
			out.geometry = append(out.geometry, record)
		}
	}
	for _, g := range prepared.Groups() {
		in, _ := prepared.Input(g.Group)
		if ends[g.Group].Offset != uint64(len(in.Text)) {
			t.Fatal("source not exhausted", in.Text)
		}
	}
	for _, a := range plan.Anchors() {
		if events[a.Source] != 1 {
			t.Fatal("owning event lost/repeated", events)
		}
	}
	if !ligature || !splitNote || !changedGeometry {
		t.Fatal("proof missed ligature, split or resized geometry", ligature, splitNote, changedGeometry)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	for _, span := range result.Spans() {
		report, err := span.Selected().Shipout(t.Context(), func(p *page.Page) error {
			out.pages = append(out.pages, p)
			out.proofs = append(out.proofs, pageProofs(t, p))
			fc09Paint(t, p)
			return nil
		})
		if err != nil || !report.Complete() {
			t.Fatal(report, err)
		}
	}
	for i, w := range preparer.handles {
		out.collected[fmt.Sprint("handle", i)] = func() bool { return w.Value() == nil }
	}
	for i, w := range recipe.streams {
		out.collected[fmt.Sprint("stream", i)] = func() bool { return w.Value() == nil }
	}
	t.Logf("pages=%d groups=%d fits=%d alternatives=%d shapes=%d", len(out.pages), preparer.calls, adapter.calls, adapter.choices, recipe.shapes)
	return out
}

// Inspect the actual paint callbacks, including page attachment in big points.
func fc09Paint(t *testing.T, p *page.Page) {
	t.Helper()
	frames := p.Frames()
	index, glyphCount := 0, 0
	var origins [][2]float64
	err := paint.WalkPage(t.Context(), p, paint.Decorations{Page: func(template.PageInfo) error { return nil }, Frame: func(f template.FrameInfo) error {
		if f != frames[index].Frame {
			t.Fatal("paint used default geometry")
		}
		index++
		return nil
	}, Box: func(content.FitContainer, layout.Rect) error { return nil }}, func(g paint.Paragraph, _ func(content.Box) error) error {
		origins = append(origins, [2]float64{float64(g.PageX) * .75, float64(g.PageY) * .75})
		return nil
	})
	if err != nil || index != len(frames) {
		t.Fatal(err)
	}
	var got [][2]float64
	err = paintty.WalkPage(t.Context(), p, renderot.New(), paint.Decorations{Page: func(template.PageInfo) error { return nil }, Frame: func(template.FrameInfo) error { return nil }, Box: func(content.FitContainer, layout.Rect) error { return nil }}, func(result *render.FragmentResult, r render.IndexRange, x, y float64) error {
		got = append(got, [2]float64{x, y})
		glyphCount += r.End - r.Start
		return nil
	})
	if err != nil || glyphCount == 0 || !slices.Equal(origins, got) {
		t.Fatal("paint translation", err, origins, got)
	}
}
func TestFC09RealFontPublicationReuseAndLifetime(t *testing.T) {
	for _, family := range []struct {
		columns    int
		transitive bool
	}{{1, false}, {2, false}, {2, true}} {
		t.Run(fmt.Sprint(family), func(t *testing.T) {
			reused := makeFC09RealProof(t, family.columns, family.transitive, true)
			fresh := makeFC09RealProof(t, family.columns, family.transitive, false)
			if !reflect.DeepEqual(reused.geometry, fresh.geometry) || !reflect.DeepEqual(reused.proofs, fresh.proofs) {
				t.Fatal("reused preparation differs from fresh fitting")
			}
			for range 5 {
				runtime.GC()
			}
			for name, collected := range reused.collected {
				if !collected() {
					t.Error("output retained", name)
				}
			}
			for i, p := range reused.pages {
				if !reflect.DeepEqual(reused.proofs[i], pageProofs(t, p)) {
					t.Fatal("frozen output changed")
				}
				fc09Paint(t, p)
			}
			runtime.KeepAlive(reused)
			runtime.KeepAlive(fresh)
		})
	}
}
