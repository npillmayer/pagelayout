package pagelayout

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

func prefixPageConfig(t *testing.T, body string, catalog *template.Catalog, b *pageBackend) PaginationConfig {
	t.Helper()
	cfg := preparePagePrefix(t, body, catalog, b)
	cfg.Interiors = bindPageSections(t, cfg.Prepared, []layout.ParagraphKeep{{Start: 0, End: 2}})
	return cfg
}

// Declare H for the single section before binding it independently
// or as a child of the enclosing article.
func preparePagePrefix(t *testing.T, body string, catalog *template.Catalog, b *pageBackend) PaginationConfig {
	t.Helper()
	var section content.SourceInfo
	plan := interiorPagePlan(t, body, content.LoadOptions{
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			if src.Name == "section" {
				section = src
			}
			return layout.Box{}, false, nil
		},
	})
	doc := plan.Document()
	var parent content.SourceRef
	if enclosing, ok := doc.NodeSource(section.Parent); ok && enclosing.Name == "article" {
		parent = enclosing.Source
	}
	p, session, err := content.PrepareWithPrefixes(doc, b, content.ParagraphPrefix{
		Document: doc.SourceID(), Parent: parent, Host: section.Source,
		Text: content.TextRequest{Text: "H", Style: section.TextStyle, Origin: content.GeneratedOrigin{Name: "heading"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: session, Fitter: b,
		Policy: &LossPolicy{Page: 1}}
}

func TestPageInteriorPrefixForcedStops(t *testing.T) {
	const body = `<p>A</p><section style="padding:2px;border:1px solid red;background-color:#fff1cf">
		<p style="break-before:page">1</p><p style="break-before:page">23</p><p>4</p></section><p>B</p>`
	b := new(pageBackend)
	cfg := prefixPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 100}}), b)
	root := cfg.Plan.Document().Residual().Root
	spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
	groups := cfg.Prepared.Groups()
	p1, p2, h := groups[1], groups[2], groups[5]
	if len(spans) != 3 || len(stops) != 3 || !stops[2].Terminal ||
		!slices.Equal(stops[0].Sources, []content.SourceRef{p1.Source}) ||
		!slices.Equal(stops[1].Sources, []content.SourceRef{p2.Source}) {
		t.Fatal("expected authored page breaks on P1 and P2", stops)
	}
	host := stops[0].Position.Info().Box
	if host.SourceIdentity() != h.Generated.Template || stops[0].Position.Info().Edge != layout.BoundaryBefore ||
		stops[1].Position.Info().Box != p2.Owner || stops[1].Position.Info().Edge != layout.BoundaryBefore ||
		spans[0].End != stops[0].Position || spans[1].End != stops[1].Position {
		t.Fatal("only P1's break should propagate to the section", stops)
	}

	// Extending the opening to P2 makes the second stop illegal. Reuse
	// the same plan, preparation and session with the original keep below.
	conflict := cfg
	conflict.Interiors = bindPageSections(t, cfg.Prepared, []layout.ParagraphKeep{{Start: 0, End: 3}})
	checkInteriorStopConflict(t, conflict, b, spans[1].End)
	r := structuredRun(t, cfg)
	f := r.fitters[root]
	if _, err := f.Boundary(p1.Owner, layout.BoundaryBefore); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("accepted the direct cut between H and P1", err)
	}
	if _, err := f.Boundary(h.Owner, layout.BoundaryAfter); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("accepted the end of H in isolation", err)
	}
	state := r.InitialState()
	for i, want := range []struct {
		text        string
		top, bottom float32
	}{{"A", 0, 0}, {"H1", 3, 0}, {"234B", 0, 3}} {
		c := attempt(t, r, state, "t0")
		checkInteriorFrame(t, host, c.Page().Frames()[0], want.text, want.top, want.bottom)
		cut := c.Successor()
		if !cut.SpanComplete() || cut.DocumentComplete() != (i == len(spans)-1) {
			t.Fatalf("wrong completion at stop %d", i+1)
		}
		if !cut.DocumentComplete() {
			pos := cut.Info().Heads[0].Position
			if order, ok := pos.Compare(spans[i].End); !ok || order != 0 || !f.Owns(cut.data.fits["main"].continuation) {
				t.Fatal("lost the planned position or main checkpoint", pos.Info())
			}
			var err error
			state, err = r.AdvanceSpan(cut)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	checkInteriorSpanPages(t, cfg, "A", "H1", "234B")
	cfg.Interiors = nil
	checkInteriorSpanPages(t, cfg, "A", "1", "234B")
	if b.prepared != 6 || !reflect.DeepEqual(stops, cfg.Plan.Boundaries()) || !reflect.DeepEqual(spans, cfg.Plan.Spans()) {
		t.Fatal("binding or pagination changed the original plan or repeated preparation")
	}
}

func TestPageInteriorPrefixEmptyOpening(t *testing.T) {
	// The initial breaks on the section and P1 coalesce at the root.
	// An empty P1 still travels with H when P2 forces a new page.
	const body = `<section style="break-before:page"><p style="break-before:page"></p><p style="break-before:page">2</p></section>`
	b := new(pageBackend)
	cfg := prefixPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 10}}), b)
	stops := cfg.Plan.Boundaries()
	if len(stops) != 3 || !stops[0].Initial || len(stops[0].Sources) != 2 ||
		stops[0].Position.Info().Box != cfg.Plan.Document().Residual().Root ||
		stops[1].Position.Info().Box != cfg.Prepared.Groups()[1].Owner || !stops[2].Terminal {
		t.Fatal("expected an initial section and a single effective stop at P2", stops)
	}
	r := structuredRun(t, cfg)
	initial := r.InitialState()
	first := attempt(t, r, initial, "t0")
	if pageText(first.Page()) != "H" || !first.Successor().SpanComplete() {
		t.Fatal("manual trial lost the heading or crossed the break before P2")
	}
	checkInteriorSpanPages(t, cfg, "H", "2")
	// With the heading unbound, search must still drain the first span
	// without a page and start numbering at P2.
	cfg.Interiors = nil
	ordinary := structuredRun(t, cfg)
	result, err := ordinary.Paginate(t.Context(), ordinary.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 2 || len(result.Spans()[0].Selected().Pages()) != 0 {
		t.Fatal("expected an empty first span without the binding", err)
	}
	pages := result.Spans()[1].Selected().Pages()
	if len(pages) != 1 || pages[0].Page().Number() != 1 || pageText(pages[0].Page()) != "2" {
		t.Fatal("an unbound heading changed the ordinary page")
	}
}

func TestPageInteriorPrefixBetweenEmptySpans(t *testing.T) {
	// All source spans are empty. Only the middle one contains the
	// opening, exactly at its start. The next span is in the same section.
	const body = `<p></p><section style="break-before:page"><p></p><p style="break-before:page"></p></section>`
	cfg := prefixPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 10}}), new(pageBackend))
	r := structuredRun(t, cfg)
	result, err := r.Paginate(t.Context(), r.InitialState())
	spans := result.Spans()
	if err != nil || !result.Complete() || len(spans) != 3 || result.State().Info().NextPage != 2 {
		t.Fatal("expected three complete spans and one physical page", result, err)
	}
	middle := spans[1].Selected().Pages()
	if len(spans[0].Selected().Pages()) != 0 || len(spans[2].Selected().Pages()) != 0 ||
		len(middle) != 1 || middle[0].Page().Number() != 1 || pageText(middle[0].Page()) != "H" {
		t.Fatal("expected only the middle span to place H")
	}
}

func TestPageInteriorPrefixTrials(t *testing.T) {
	const body = `<p>A</p><section style="padding:2px;border:1px solid #bc812c;background-color:#fff1cf">
		<p>1</p><p>2<a href="#n" data-flow-anchor>3</a></p><p>4</p></section>
		<p>B</p><aside id="n" style="flow-into:notes">N</aside>`
	main := func(height int) channelFrame { return channelFrame{"main", 100, height} }
	notes := channelFrame{"notes", 100, 10}
	catalog := channelCatalog(t,
		[]channelFrame{main(32), main(43), notes}, // A | H123
		[]channelFrame{main(22), notes},           // one pixel short of the opening
		[]channelFrame{main(23), notes},           // H1
		[]channelFrame{main(33), notes},           // H12, before the owning link
		[]channelFrame{main(43), notes})           // H123, including the link
	b := new(pageBackend)
	cfg := prefixPageConfig(t, body, catalog, b)
	root := cfg.Plan.Document().Residual().Root
	children, err := cfg.Prepared.Children(root, content.FitContinuation{})
	if err != nil || len(children) != 3 {
		t.Fatal("expected A, the section and B", err)
	}
	host := children[1].Box
	groups := cfg.Prepared.Groups()
	p2 := groups[2].Group
	h, ok := cfg.Prepared.Input(groups[len(groups)-1].Group)
	anchors := cfg.Plan.Anchors()
	if !ok || h.Text != "H" || len(h.Events) != 0 || len(anchors) != 1 || len(anchors[0].Coverage) != 1 ||
		anchors[0].Position.Info().Group != p2 || anchors[0].Coverage[0].Start != 1 || anchors[0].Coverage[0].End != 2 {
		t.Fatal("only P2's second byte should own the note")
	}
	note := cfg.Plan.Document().Branches("notes")[0].Root
	r := structuredRun(t, cfg)
	f := r.fitters[root]
	initial := r.InitialState()
	before := initial.Info()
	checkChain := func(c *Candidate) {
		t.Helper()
		frames := c.Page().Frames()
		checkInteriorFrame(t, host, frames[0], "A", 0, 0)
		checkInteriorFrame(t, host, frames[1], "H123", 3, 0)
		checkPrefixNote(t, c, anchors[0], note, "N")
	}
	// Discard an alternative that placed the link. Retrying with one
	// receiver must still begin with both original register heads.
	checkChain(attempt(t, r, initial, "t0"))
	first := attempt(t, r, initial, "t1")
	checkInteriorFrame(t, host, first.Page().Frames()[0], "A", 0, 0)
	checkPrefixNote(t, first, anchors[0], note, "")
	pending := first.Successor()
	afterA := pending.Info()
	if pos := afterA.Heads[0].Position; pos.Info().Box != host || pos.IsText() ||
		!f.Owns(pending.data.fits["main"].continuation) {
		t.Fatal("deferral must leave the opening pending at its source host", pos.Info())
	}
	checkInteriorNoFit(t, r, pending, "t1")
	for _, trial := range []struct{ id, opening, tail, last string }{
		{"t4", "H123", "4B", "t2"},
		{"t3", "H12", "34B", "t3"},
		{"t2", "H1", "234B", "t4"},
	} {
		second := attempt(t, r, pending, trial.id)
		checkInteriorFrame(t, host, second.Page().Frames()[0], trial.opening, 3, 0)
		if trial.opening == "H12" {
			pos := second.Successor().Info().Heads[0].Position
			if !pos.IsText() || pos.Info().Group != p2 || pos.Info().Offset != 1 {
				t.Fatal("expected the checkpoint immediately before the link", pos.Info())
			}
		}
		last := attempt(t, r, second.Successor(), trial.last)
		checkInteriorFrame(t, host, last.Page().Frames()[0], trial.tail, 0, 3)
		if trial.opening == "H123" {
			checkPrefixNote(t, second, anchors[0], note, "N")
			checkPrefixNote(t, last, anchors[0], note, "")
		} else {
			checkPrefixNote(t, second, anchors[0], note, "")
			checkPrefixNote(t, last, anchors[0], note, "N")
		}
		if !last.Successor().DocumentComplete() || !reflect.DeepEqual(pending.Info(), afterA) {
			t.Fatal("trial lost material or changed the checkpoint after A")
		}
	}

	report, err := r.PaginationSearch(t.Context(), initial)
	if err != nil || report.Outcome() != SearchComplete || !slices.Equal(sequenceNames(report.Selected()), []string{"t0", "t0"}) {
		t.Fatal("expected two pages with both main frames used on the first", report, err)
	}
	calls := b.calls
	for range 2 {
		pages := report.Selected().Pages()
		checkChain(pages[0])
		checkInteriorFrame(t, host, pages[1].Page().Frames()[0], "4B", 0, 3)
		checkPrefixNote(t, pages[1], anchors[0], note, "")
	}
	if !reflect.DeepEqual(initial.Info(), before) || b.prepared != 7 || b.calls != calls || r.fitters[root] != f {
		t.Fatal("search or inspection changed the entry, preparation or main program")
	}
}

// The activated set persists after the note drains. Only the placing page
// adds the target, and only its actual P2 fragment carries the event.
func checkPrefixNote(t *testing.T, c *Candidate, anchor Anchor, note content.Box, want string) {
	t.Helper()
	events := 0
	for _, frame := range c.Page().Frames() {
		for _, fragment := range frame.Fragments() {
			for _, part := range fragment.Paragraphs() {
				for _, e := range part.Output.(pagePayload).PlacedEvents() {
					if e.Source != anchor.Source || part.Group != anchor.Position.Info().Group {
						t.Fatal("foreign owner activated the note")
					}
					events++
				}
			}
		}
	}
	active := c.Origin().Info().Activated
	wantEvents := 0
	if want == "N" {
		wantEvents = 1
		active = append(active, anchor.Target)
	}
	after := c.Successor().Info()
	head, queued := c.Successor().Bank().First("notes")
	if events != wantEvents || flowText(c.Page(), "notes") != want || len(after.Pending) != 0 ||
		!slices.Equal(after.Activated, active) || queued != (len(active) == 0) || queued && head != note {
		t.Fatalf("page %d: expected %q and %d owning events, got %d events, state %+v", c.Page().Number(), want, wantEvents, events, after)
	}
}

func TestPageInteriorPrefixDynamicHeightProfile(t *testing.T) {
	const body = `<section><p>1</p><p>2<a href="#n" data-flow-anchor>3</a></p></section>
		<aside id="n" style="flow-into:notes">N</aside>`
	b := new(pageBackend)
	cfg := prefixPageConfig(t, body, fc05Catalog(t, fc06Fixture(t, "newly-reachable")), b)
	checkInteriorDynamicHeight(t, cfg, b)
}

func TestPageInteriorPrefixExhaustion(t *testing.T) {
	// Match the 30px authored keep with H and a two-line P1.
	b := new(pageBackend)
	cfg := prefixPageConfig(t, `<p>A</p><section><p>12</p></section>`, nil, b)
	groups := cfg.Prepared.Groups()
	checkInteriorExhaustion(t, cfg, b, groups[len(groups)-1].Group, "H12")
}

func TestPageInteriorPrefixLaterSpan(t *testing.T) {
	const body = `<p>A</p><section style="break-before:page"><p>12</p></section>`
	cfg := prefixPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 29}}), new(pageBackend))
	checkInteriorLaterSpan(t, cfg)
}
