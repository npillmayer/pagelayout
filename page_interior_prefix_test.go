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
	cfg := preparePagePrefix(t, body, catalog, b, false)
	cfg.Interiors = bindPageSections(t, cfg.Prepared, []layout.ParagraphKeep{{Start: 0, End: 2}})
	return cfg
}

// The fixture declares whether the section belongs to a panel. Neither
// the tag name nor the depth of its parent determines that role.
func preparePagePrefix(t *testing.T, body string, catalog *template.Catalog, b *pageBackend, inPanel bool) PaginationConfig {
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
	if inPanel {
		enclosing, ok := doc.NodeSource(section.Parent)
		if !ok {
			t.Fatal("missing parent of panel child")
		}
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

// The first frame is one pixel short of A plus H and P1. The next frame
// has room for one line of P2 at 100px. Its suffix gets only 80px, so the
// remaining two bytes need two lines. Keep the content widths and free heights
// identical in the direct-body control by removing the wrapper insets.
func TestPageWrappedHeading(t *testing.T) {
	const section = `<section style="padding:2px;border:1px solid red;background-color:#fff1cf">
   <p>1</p><p>2345</p><p>6</p></section>`
	for _, tc := range []struct {
		name, body string
		path       []int
		inset      int
		weight     int
	}{
		{"direct", "<p>A</p>" + section + "<p>B</p><p>C</p><p>D</p>", []int{1}, 0, 400},
		{"article", `<main style="padding:2px"><article style="padding:3px;border:1px solid blue;font-weight:700">
   <p>A</p>` + section + `<p>B</p></article><p>C</p></main><p>D</p>`, []int{0, 0, 1}, 6, 700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wide, narrow := 106+2*tc.inset, 86+2*tc.inset
			frames := []channelFrame{{"main", wide, 32 + tc.inset}, {"main", wide, 33}, {"main", narrow, 63 + tc.inset}}
			b := &pageBackend{widthDependent: true}
			cfg := preparePagePrefix(t, tc.body, channelCatalog(t, frames), b, false)
			host := pageInputAt(t, cfg.Prepared, tc.path...)
			cfg.Interiors = []content.PreparedInterior{bindPageSection(t, cfg.Prepared, host, []layout.ParagraphKeep{{Start: 0, End: 2}})}
			g := cfg.Prepared.Groups()
			if len(g) != 8 {
				t.Fatalf("got %d groups, want seven authored groups and one heading", len(g))
			}
			h := g[len(g)-1]
			if h.Generated.Template != host.Root().SourceIdentity() || !h.Generated.Valid() {
				t.Fatal("missing heading at the authored host")
			}
			for _, group := range []content.GroupInfo{h, g[1], g[2], g[3]} {
				input, ok := cfg.Prepared.Input(group.Group)
				if !ok || len(input.Styles) != 1 || int(input.Styles[0].Style.Weight) != tc.weight {
					t.Fatalf("expected inherited weight %d", tc.weight)
				}
			}
			r := structuredRun(t, cfg)
			result, err := r.Paginate(t.Context(), r.InitialState())
			if err != nil || !result.Complete() || len(result.Spans()) != 1 {
				t.Fatal("expected one complete span", err)
			}
			pages := result.Spans()[0].Selected().Pages()
			if len(pages) != 1 || pageText(pages[0].Page()) != "AH123456BCD" {
				t.Fatalf("unexpected page selection: %d pages", len(pages))
			}
			selected := pages[0].Page().Frames()
			if len(selected) != 3 {
				t.Fatal("expected three receivers")
			}
			for i, want := range []struct {
				height             float32
				groups             []content.GroupInfo
				top, bottom, width float32
				p2                 int
				start, end, lines  uint64
			}{
				{height: float32(10 + tc.inset), groups: g[:1]},
				{height: 33, groups: []content.GroupInfo{h, g[1], g[2]}, top: 3, width: 100, p2: 2, end: 2, lines: 1},
				{height: float32(63 + tc.inset), groups: g[2:7], bottom: 3, width: 80, start: 2, end: 4, lines: 2},
			} {
				frame := selected[i]
				if len(frame.Fragments()) != 1 || frame.Extent().H != want.height {
					t.Fatalf("frame %d: height %g, want %g", i, frame.Extent().H, want.height)
				}
				frag := frame.Fragments()[0]
				parts := frag.Paragraphs()
				if len(parts) != len(want.groups) {
					t.Fatalf("frame %d: %d paragraphs, want %d", i, len(parts), len(want.groups))
				}
				for j, w := range want.groups {
					part := parts[j]
					if part.Group != w.Group || part.Owner != w.Owner {
						t.Fatalf("frame %d paragraph %d: wrong source", i, j)
					}
				}
				warning, present := frag.Selected(host.Root())
				if _, ok := frag.Selected(h.Owner); ok != (i == 1) || present != (i != 0) {
					t.Fatalf("frame %d: heading or section repeated or omitted", i)
				}
				if i == 0 {
					continue
				}
				opening := i == 1
				box, ok := warning.Container()
				if !ok || box.First != opening || box.Last == opening || box.Paint.Background.A == 0 ||
					box.Edges.Padding.Top+box.Edges.Border.Top != want.top ||
					box.Edges.Padding.Bottom+box.Edges.Border.Bottom != want.bottom {
					t.Fatalf("frame %d: wrong section edges or decoration: %+v", i, box.Edges)
				}
				part := parts[want.p2]
				if part.X != float32(tc.inset+3) || box.Geometry.Content.W != want.width ||
					part.From.Offset != want.start || part.To.Offset != want.end || part.Complete == opening ||
					part.Output.(pagePayload).lines != want.lines {
					t.Fatalf("frame %d: wrong P2 at x=%g width=%g offsets=%d..%d lines=%d", i, part.X, box.Geometry.Content.W, part.From.Offset, part.To.Offset, part.Output.(pagePayload).lines)
				}
				if tc.inset > 0 {
					article, _ := frag.Selected(pageInputAt(t, cfg.Prepared, 0, 0).Root())
					c, ok := article.Container()
					if !ok || c.First || c.Last != part.Complete || c.Edges.Border.Left != 1 || c.Edges.Padding.Left != 3 {
						t.Fatalf("frame %d: lost article continuation", i)
					}
				}
			}
			if b.prepared != len(g) {
				t.Fatal("refitting prepared extra groups")
			}
		})
	}
}

func TestPageWrappedHeadingStops(t *testing.T) {
	const body = `<main><p></p><article style="break-before:page"><p>A</p>
  <section style="break-before:page"><p>1</p><p style="break-before:page">23</p></section>
  <p style="break-before:page">B</p></article>
  <article style="break-before:page"><p>C</p></article></main>`
	b := new(pageBackend)
	cfg := preparePagePrefix(t, body, channelCatalog(t, []channelFrame{{"main", 100, 80}}), b, false)
	p := cfg.Prepared
	article, host := pageInputAt(t, p, 0, 1), pageInputAt(t, p, 0, 1, 1)
	spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
	if len(spans) != 6 || len(stops) != 6 || !stops[5].Terminal {
		t.Fatal("expected five authored stops and exhaustion")
	}
	for i, box := range []content.Box{article.Root(), host.Root(), p.Groups()[3].Owner, p.Groups()[4].Owner, pageInputAt(t, p, 0, 2).Root()} {
		if stops[i].Position.Info().Box != box || stops[i].Position.Info().Edge != layout.BoundaryBefore || spans[i].End != stops[i].Position {
			t.Fatalf("wrong source stop %d", i)
		}
	}
	// Including P2 in the opening conflicts with its authored break.
	bind := func(end int) content.PreparedInterior {
		return bindPageSection(t, p, host, []layout.ParagraphKeep{{Start: 0, End: end}})
	}
	cfg.Interiors = []content.PreparedInterior{bind(3)}
	checkInteriorStopConflict(t, cfg, b, spans[2].End)
	for _, bound := range []bool{false, true} {
		cfg.Interiors = nil
		want := []string{"", "A", "1", "23", "B", "C"}
		if bound {
			cfg.Interiors = []content.PreparedInterior{bind(2)}
			want[2] = "H1"
		}
		r := structuredRun(t, cfg)
		f, err := r.fitterFor(cfg.Plan.Document().Residual().Root)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range []content.Box{article.Root(), host.Root()} {
			for _, edge := range []layout.BoundaryEdge{layout.BoundaryBefore, layout.BoundaryAfter} {
				if _, err := f.Boundary(block, edge); err != nil {
					t.Fatal("lost outer cut", err)
				}
			}
		}
		result, err := r.Paginate(t.Context(), r.InitialState())
		if err != nil || !result.Complete() || len(result.Spans()) != len(want) {
			t.Fatal("incomplete span sequence", err)
		}
		for i, s := range result.Spans() {
			pages := s.Selected().Pages()
			if i == 0 {
				if len(pages) != 0 {
					t.Fatal("empty opening span produced a physical page")
				}
				continue
			}
			if len(pages) != 1 || pages[0].Page().Number() != uint64(i) || pageText(pages[0].Page()) != want[i] {
				t.Fatalf("span %d: expected %q on page %d", i+1, want[i], i)
			}
		}
	}
	if b.prepared != len(p.Groups()) || !reflect.DeepEqual(spans, cfg.Plan.Spans()) || !reflect.DeepEqual(stops, cfg.Plan.Boundaries()) {
		t.Fatal("heading or rejected keep changed the authored plan or preparation")
	}
}
