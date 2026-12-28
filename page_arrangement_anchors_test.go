package pagelayout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

const rowNote = `<aside id="n" style="flow-into:notes">N</aside>`
const emptyRowLink = `<a href="#n" data-flow-anchor></a>`

func TestPageArrangementAnchors(t *testing.T) {
	short, exact, note := channelFrame{"main", 100, 10}, channelFrame{"main", 100, 20}, channelFrame{"notes", 100, 10}
	catalog := channelCatalog(t, []channelFrame{short, note}, []channelFrame{exact},
		[]channelFrame{exact, note}, []channelFrame{note}, []channelFrame{{"main", 100, 50}, note})
	for _, tc := range []struct {
		name, right string
		affinity    content.EventAffinity
	}{
		{"visible", `<a href="#n" data-flow-anchor>R<em>R</em></a>`, content.AffinityVisible},
		{"empty before text", emptyRowLink + "RR", content.AffinityFollowing},
		{"empty after text", "RR" + emptyRowLink, content.AffinityPreceding},
		{"empty paragraph", emptyRowLink, content.AffinityStructural},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := new(pageBackend)
			body := "<p>A</p><article><div>LL</div><div><p>" + tc.right + "</p></div></article>" + rowNote
			cfg := interiorPageConfig(t, body, catalog, b)
			probe := bindPageColumns(t, &cfg, 1)
			cfg.Containers = probe
			cfg.Policy.OneLineSplit = 50
			a := cfg.Plan.Anchors()[0]
			if a.Affinity != tc.affinity || a.Position.IsText() != (tc.affinity != content.AffinityStructural) {
				t.Fatal("wrong source affinity", a)
			}
			target := []BranchID{a.Target}
			r := structuredRun(t, cfg)
			input := r.InitialState()
			main := r.fitters[cfg.Plan.Document().Residual().Root]
			if _, err := main.MeasureIntrinsic(t.Context(), cfg.Prepared, cfg.Session, content.IntrinsicRequest{Containers: probe, Width: 100}, b); err != nil {
				t.Fatal(err)
			}
			first := attempt(t, r, input, "t0")
			before := first.Successor()
			if pageText(first.Page()) != "A" || len(before.Info().Activated) != 0 || !main.Owns(before.data.fits["main"].continuation) {
				t.Fatal("measurement or the short receiver activated the note", before.Info())
			}
			pending := before.Info()
			checkInteriorNoFit(t, r, before, "t0")
			checkInteriorNoFit(t, r, before, "t3")

			// A co-located note and a deferred note are both possible
			// from the exact same checkpoint before C.
			together := attempt(t, r, before, "t2")
			if flowText(together.Page(), "notes") != "N" || !together.Successor().DocumentComplete() ||
				!slices.Equal(together.Successor().Info().Activated, target) {
				t.Fatal("R did not activate its note on the same page", together.Successor().Info())
			}
			row := attempt(t, r, before, "t1")
			frag := selectedPageRow(t, row, probe.host)
			if len(frag.Paragraphs()) != 0 || len(row.Score().Facts.Fragments) != 0 || row.Score().Split != FiniteLoss(0) {
				t.Fatal("column paragraphs escaped into the outer page assessment")
			}
			hits, err := r.fragmentAnchors(before, frag.Root(), frag)
			if err != nil || !slices.Equal(hits, []content.SourceRef{a.Source}) || frag.ContainsBoundary(a.Position) == a.Position.IsText() {
				t.Fatal("expected exactly one placement at the planned text or edge", hits, err)
			}
			after := row.Successor()
			if !slices.Equal(after.Info().Activated, target) || !slices.Equal(after.Info().Pending, target) || after.SpanComplete() ||
				after.mainRemaining() || !reflect.DeepEqual(before.Info(), pending) {
				t.Fatal("lost the pending note or changed the input", after.Info())
			}
			trials := len(probe.widths)
			last := attempt(t, r, after, "t3")
			if pageText(last.Page()) != "N" || !last.Successor().DocumentComplete() || len(last.Successor().Info().Pending) != 0 ||
				!slices.Equal(last.Successor().Info().Activated, target) || len(probe.widths) != trials || b.prepared != 4 {
				t.Fatal("draining the note repeated the row or preparation", last.Successor().Info())
			}
			cfg.Interiors, cfg.Containers = nil, nil
			ordinary := structuredRun(t, cfg)
			control := attempt(t, ordinary, ordinary.InitialState(), "t4")
			if !control.Successor().DocumentComplete() || flowText(control.Page(), "notes") != "N" ||
				!slices.Equal(control.Successor().Info().Activated, target) || b.prepared != 4 {
				t.Fatal("ordinary placement lost the owning event")
			}
		})
	}
}

// Exercise selection independently of the shape of the callback's output.
// A valid discarded trial covers the link. Only the trial actually packed
// into the row can report placement.
type retryPageColumns struct{ *pageColumns }

func (p retryPageColumns) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	if err := v.Check(key, p.inputs...); err != nil {
		return layout.Box{}, err
	}
	if _, err := v.Layout(ctx, 1, 25, 0); err != nil {
		return layout.Box{}, err
	}
	return p.pageColumns.ComposeArrangement(ctx, key, q, v)
}

type rowEventBackend struct {
	*pageBackend
	mode string
}

type missingRowEvents struct{}

func (missingRowEvents) Clone() layout.FitPayload { return missingRowEvents{} }

func (b *rowEventBackend) FitGroup(ctx context.Context, h content.GroupHandle, q content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.pageBackend.FitGroup(ctx, h, q, func(a layout.ParagraphAlternative) bool {
		payload := a.Output.(pagePayload)
		if len(payload.events) > 0 && q.Width == 50 {
			switch b.mode {
			case "silent":
				payload.events = nil
				a.Output = payload
			case "foreign":
				payload.events[0].Start++
				a.Output = payload
			case "missing":
				a.Output = missingRowEvents{}
			}
		}
		return yield(a)
	})
}

func TestPageArrangementSelectedEvents(t *testing.T) {
	const body = `<article><div>L</div><div><a href="#n" data-flow-anchor>R</a></div></article>` + rowNote
	b := &rowEventBackend{pageBackend: new(pageBackend)}
	cfg, probe := arrangementPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 10}, {"notes", 100, 10}}), b.pageBackend)
	cfg.Fitter, cfg.Containers = b, retryPageColumns{probe}
	r := structuredRun(t, cfg)
	input := r.InitialState()
	b.mode = "silent"
	silent := attempt(t, r, input, "t0")
	if b.calls != 3 || len(silent.Successor().Info().Activated) != 0 || flowText(silent.Page(), "notes") != "" {
		t.Fatal("a discarded child trial activated the note", b.calls, silent.Successor().Info())
	}
	for _, mode := range []string{"foreign", "missing"} {
		b.mode = mode
		out, err := r.PageAttempt(t.Context(), input, "t0")
		var at *content.PreparationError
		var ext *layout.ExtensionError
		if out.Candidate() != nil || !errors.Is(err, content.ErrPreparationProtocol) || !errors.Is(err, ErrExecution) ||
			!errors.As(err, &at) || at.Owner != probe.host || !errors.As(err, &ext) || ext.Capability != probe.key {
			t.Fatalf("%s: selected backend output escaped validation: %v", mode, err)
		}
	}
	b.mode = ""
	selected := attempt(t, r, input, "t0")
	if !selected.Successor().DocumentComplete() || flowText(selected.Page(), "notes") != "N" || len(input.Info().Activated) != 0 {
		t.Fatal("retry failed", selected.Successor().Info())
	}
	frag := selectedPageRow(t, selected, probe.host)
	events, err := cfg.Prepared.PlacedEvents(frag)
	if err != nil || len(events) != 1 {
		t.Fatal("unselected trial or missing event", events, err)
	}
	clear(events)
	again, err := cfg.Prepared.PlacedEvents(frag)
	if err != nil || len(again) != 1 || again[0].Source != cfg.Plan.Anchors()[0].Source {
		t.Fatal("mutable event inspection", again, err)
	}
}

func TestPageArrangementSequenceAnchors(t *testing.T) {
	const body = `<p>A</p><article>
		<section><p>1</p><p><a href="#w" data-flow-anchor>2</a></p><p><a href="#edge" data-flow-anchor></a></p></section>
		<div><p><a href="#r" data-flow-anchor>R</a></p></div></article>
		<aside id="w" style="flow-into:notes">W</aside>
		<aside id="edge" style="flow-into:notes">E</aside>
		<aside id="r" style="flow-into:notes">R</aside>`
	catalog := channelCatalog(t, []channelFrame{{"main", 100, 29}, {"notes", 100, 30}},
		[]channelFrame{{"main", 100, 30}}, []channelFrame{{"notes", 100, 30}})
	b := &rowEventBackend{pageBackend: new(pageBackend)}
	cfg := preparePagePrefix(t, body, catalog, b.pageBackend, true)
	probe := bindPageColumns(t, &cfg, 1)
	cfg.Fitter, cfg.Containers = b, retryPageColumns{probe}
	r := structuredRun(t, cfg)
	a := cfg.Plan.Anchors()
	groups := cfg.Prepared.Groups()
	if len(a) != 3 || a[0].Position.Info().Group != groups[2].Group || a[1].Affinity != content.AffinityStructural ||
		a[1].Position.Info().Box != groups[3].Owner || a[2].Position.Info().Group != groups[4].Group {
		t.Fatal("expected authored anchors in P2, empty P3 and R", a)
	}
	h, ok := cfg.Prepared.Input(groups[len(groups)-1].Group)
	if !ok || !h.Generated.Valid() || len(h.Events) != 0 {
		t.Fatal("expected an event-free generated heading")
	}
	first := attempt(t, r, r.InitialState(), "t0")
	before := first.Successor()
	if pageText(first.Page()) != "A" || len(probe.widths) == 0 || len(before.Info().Activated) != 0 {
		t.Fatal("rejected row activated a note or was never tried")
	}
	checkInteriorNoFit(t, r, before, "t0")
	checkInteriorNoFit(t, r, before, "t2")

	// The discarded 25 px trial of R reports its event. When the selected
	// 50 px children report none, only the structural edge of P3 counts.
	b.mode = "silent"
	silent := attempt(t, r, before, "t1")
	if !slices.Equal(silent.Successor().Info().Activated, []BranchID{a[1].Target}) {
		t.Fatal("unselected text coverage activated a note", silent.Successor().Info())
	}
	b.mode = ""
	row := attempt(t, r, before, "t1")
	frag := selectedPageRow(t, row, probe.host)
	var expected []content.GroupEvent
	for _, g := range groups[1:5] {
		input, _ := cfg.Prepared.Input(g.Group)
		expected = append(expected, input.Events...)
	}
	events, err := cfg.Prepared.PlacedEvents(frag)
	if err != nil || !slices.Equal(events, expected) || frag.ContainsBoundary(a[0].Position) ||
		!frag.ContainsBoundary(a[1].Position) || frag.ContainsBoundary(a[2].Position) {
		t.Fatal("wrong selected text events or structural coverage", events, err)
	}
	hits, err := r.fragmentAnchors(before, frag.Root(), frag)
	if err != nil || !slices.Equal(hits, []content.SourceRef{a[0].Source, a[1].Source, a[2].Source}) {
		t.Fatal("expected each authored source once in order", hits, err)
	}
	targets := []BranchID{a[0].Target, a[1].Target, a[2].Target}
	after := row.Successor()
	if len(before.Info().Activated) != 0 || !slices.Equal(after.Info().Activated, targets) ||
		!slices.Equal(after.Info().Pending, targets) || after.mainRemaining() || after.SpanComplete() {
		t.Fatal("expected all three notes pending after the selected row", after.Info())
	}
	calls := len(probe.widths)
	last := attempt(t, r, after, "t2")
	end := last.Successor()
	if flowText(last.Page(), "notes") != "WER" || !end.DocumentComplete() || len(end.Info().Pending) != 0 ||
		!slices.Equal(end.Info().Activated, targets) || calls != len(probe.widths) || b.prepared != 9 {
		t.Fatal("failed to drain the notes exactly once", end.Info())
	}
}

type siblingPageColumns struct {
	pageContainerProbe
	hosts map[layout.Capability]*pageColumns
}

func (s *siblingPageColumns) MeasureArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	return s.hosts[key].MeasureArrangement(ctx, key, q, v)
}

func (s *siblingPageColumns) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	return s.hosts[key].ComposeArrangement(ctx, key, q, v)
}

func TestPageArrangementSiblingAnchors(t *testing.T) {
	// Two identical rows own notes in reverse queue order. Until the
	// second row activates 1, the first row's 2 must wait behind it.
	// The separate sequence and an ordinary paragraph own the side flow.
	const body = `<article><div>L</div><div><a href="#two" data-flow-anchor>R</a></div></article>
		<section><p><a href="#x" data-flow-anchor>S</a></p></section>
		<article><div>L</div><div><a href="#one" data-flow-anchor>R</a></div></article>
		<p style="break-before:page"><a href="#y" data-flow-anchor>B</a></p>
		<aside id="one" style="flow-into:notes">1</aside>
		<aside id="two" style="flow-into:notes">2</aside>
		<aside id="x" style="flow-into:side">X</aside>
		<aside id="y" style="flow-into:side">Y</aside>`
	b := new(pageBackend)
	frames := []channelFrame{{"main", 100, 10}, {"notes", 100, 10}, {"side", 100, 10}}
	together := []channelFrame{{"main", 100, 30}, {"notes", 100, 20}, {"side", 100, 10}}
	cfg := interiorPageConfig(t, body, channelCatalog(t, frames, together), b)
	anchors, spans := cfg.Plan.Anchors(), cfg.Plan.Spans()
	two, x, one, y := anchors[0].Target, anchors[1].Target, anchors[2].Target, anchors[3].Target
	if len(spans) != 2 || !slices.Equal(spans[0].Targets, []BranchID{one, two, x}) || !slices.Equal(spans[1].Targets, []BranchID{y}) {
		t.Fatal("expected source order and a stop before B", spans)
	}
	second := bindPageColumns(t, &cfg, 2)
	first := bindPageColumns(t, &cfg, 0)
	if first.key == second.key {
		t.Fatal("sibling capability collision")
	}
	cfg.Containers = &siblingPageColumns{hosts: map[layout.Capability]*pageColumns{first.key: first, second.key: second}}
	for range 2 {
		slices.Reverse(cfg.Interiors)
		r := structuredRun(t, cfg)
		s := r.InitialState()
		// In one fragment, merge both rows' coverage with the intervening
		// ordinary sequence. Follow the plan even for reversed bindings.
		all := attempt(t, r, s, "t1")
		frag := selectedPageRow(t, all, first.host)
		selectedPageRow(t, all, second.host)
		hits, err := r.fragmentAnchors(s, frag.Root(), frag)
		wantHits := []content.SourceRef{anchors[0].Source, anchors[1].Source, anchors[2].Source}
		if err != nil || !slices.Equal(hits, wantHits) || !all.Successor().SpanComplete() ||
			flowText(all.Page(), "main") != "S" || flowText(all.Page(), "notes") != "12" || flowText(all.Page(), "side") != "X" {
			t.Fatal("lost placement or reordered the mixed fragment", hits, err)
		}
		for i, want := range []struct {
			main, notes, side string
			row               *pageColumns
			active, pending   []BranchID
		}{
			{"", "", "", first, []BranchID{two}, []BranchID{two}},
			{"S", "", "X", nil, []BranchID{two, x}, []BranchID{two}},
			{"", "1", "", second, []BranchID{one, two, x}, []BranchID{two}},
			{"", "2", "", nil, []BranchID{one, two, x}, nil},
			{"B", "", "Y", nil, []BranchID{one, two, x, y}, nil},
		} {
			c := attempt(t, r, s, "t0")
			p := c.Page()
			if flowText(p, "main") != want.main || flowText(p, "notes") != want.notes || flowText(p, "side") != want.side {
				t.Fatalf("page %d: unexpected flows %q, %q, %q", i+1, flowText(p, "main"), flowText(p, "notes"), flowText(p, "side"))
			}
			if want.row != nil {
				f := selectedPageRow(t, c, want.row.host)
				if _, ok := f.Selected(want.row.inputs[1].Root()); ok || len(f.Paragraphs()) != 0 {
					t.Fatal("second path to R")
				}
			}
			s = c.Successor()
			info := s.Info()
			if !slices.Equal(info.Activated, want.active) || !slices.Equal(info.Pending, want.pending) || s.SpanComplete() != (i >= 3) {
				t.Fatalf("page %d: wrong activation or FIFO state %+v", i+1, info)
			}
			if i == 3 {
				s, err = r.AdvanceSpan(s)
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		if !s.DocumentComplete() || b.prepared != 10 || !reflect.DeepEqual(anchors, cfg.Plan.Anchors()) || !reflect.DeepEqual(spans, cfg.Plan.Spans()) {
			t.Fatal("sibling run lost progress, changed the plan or prepared twice", b.prepared)
		}
	}
}

// The outer blocks consume 6px per side and the panel consumes another
// 3px. Its 40px warning must fit beside R as a single 46px row. The
// routed note between the tracks has no slot in the arrangement.
func TestPageWrappedPanelAnchors(t *testing.T) {
	// List routed roots in anchor order so each note can drain on its page.
	const body = `<aside id="before" style="flow-into:notes">U</aside>
 <main style="padding:2px"><article style="padding:3px;border:1px solid red">
  <p><a href="#before" data-flow-anchor>A</a></p>
  <div style="padding:2px;border:1px solid blue">
    <section><p>1</p><p>2<a href="#inside" data-flow-anchor>3</a></p></section>
    <aside id="inside" style="flow-into:notes">W</aside>
    <div><a href="#right" data-flow-anchor>R</a></div>
  </div>
  <p><a href="#after" data-flow-anchor>B</a></p>
 </article></main>
 <aside id="right" style="flow-into:notes">R</aside>
 <aside id="after" style="flow-into:notes">Z</aside>`
	catalog := channelCatalog(t,
		[]channelFrame{{"main", 218, 61}, {"notes", 100, 10}},
		[]channelFrame{{"main", 118, 46}, {"notes", 100, 20}},
		[]channelFrame{{"main", 218, 46}, {"notes", 100, 20}},
		[]channelFrame{{"main", 118, 16}, {"notes", 100, 10}},
		[]channelFrame{{"main", 118, 45}})
	b := new(pageBackend)
	cfg := preparePagePrefix(t, body, catalog, b, true)
	probe := bindPageColumns(t, &cfg, 0, 0, 1)
	cfg.Containers = probe
	anchors := cfg.Plan.Anchors()
	if len(anchors) != 4 || len(cfg.Plan.Document().Branches("notes")) != 4 {
		t.Fatal("expected four owning anchors and four notes")
	}
	r := structuredRun(t, cfg)
	checkPage := func(c *Candidate, main, notes string, first, end int) {
		t.Helper()
		var sources []content.SourceRef
		for _, frame := range c.Page().Frames() {
			for _, frag := range frame.Fragments() {
				events, err := cfg.Prepared.PlacedEvents(frag)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range events {
					sources = append(sources, e.Source)
				}
			}
		}
		var want []content.SourceRef
		var active []BranchID
		for i, a := range anchors[:end] {
			active = append(active, a.Target)
			if i >= first {
				want = append(want, a.Source)
			}
		}
		state := c.Successor().Info()
		if flowText(c.Page(), "main") != main || flowText(c.Page(), "notes") != notes || !slices.Equal(sources, want) ||
			!slices.Equal(state.Activated, active) || len(state.Pending) != 0 {
			t.Fatalf("main %q notes %q, got %d events, %d active and %d pending", flowText(c.Page(), "main"), flowText(c.Page(), "notes"), len(sources), len(state.Activated), len(state.Pending))
		}
	}
	first := attempt(t, r, r.InitialState(), "t0")
	checkPage(first, "A", "U", 0, 1)
	for _, frag := range first.Page().Frames()[0].Fragments() {
		if _, ok := frag.Selected(probe.host); ok {
			t.Fatal("a deferred panel left material on the first page")
		}
	}
	if !slices.Contains(probe.widths, float32(200)) {
		t.Fatal("wide row was never tried", probe.widths)
	}
	pending := first.Successor()
	before := pending.Info()
	checkInteriorNoFit(t, r, pending, "t4")
	h, _ := cfg.Prepared.Prefix(probe.inputs[0].Root())
	for _, tc := range []struct {
		id    string
		track float32
	}{{"t1", 50}, {"t2", 100}, {"t1", 50}} {
		probe.widths = nil
		row := attempt(t, r, pending, tc.id)
		checkPage(row, "", "WR", 1, 3)
		frag := selectedPageRow(t, row, probe.host)
		panel, _ := frag.Selected(probe.host)
		box, _ := panel.Container()
		tracks := panel.Interior().Children()
		if !slices.Equal(probe.widths, []float32{2 * tc.track}) || box.Geometry.Content.W != 2*tc.track ||
			frag.Extent().H != 46 || len(tracks) != 2 || tracks[0].X != 0 || tracks[1].X != tc.track {
			t.Fatalf("%s: wrong row width or offsets, trials %v", tc.id, probe.widths)
		}
		for i, track := range tracks {
			child, err := content.BoxFragment(track.Box)
			info, ok := track.Box.Info()
			if err != nil || !ok || info.Width != tc.track || child.Root().SourceIdentity() != probe.inputs[i].Root().SourceIdentity() {
				t.Fatalf("track %d lost width or source: %v", i, err)
			}
			text := ""
			for j, p := range child.Paragraphs() {
				if !p.Complete || p.From.Offset != 0 || i == 0 && j == 0 && p.Owner.SourceIdentity() != h.Root().SourceIdentity() {
					t.Fatalf("track %d incomplete or foreign paragraph %d", i, j)
				}
				text += p.Output.(pagePayload).text
			}
			if text != []string{"H123", "R"}[i] {
				t.Fatalf("track %d: %q", i, text)
			}
		}
		last := attempt(t, r, row.Successor(), "t3")
		checkPage(last, "B", "Z", 3, 4)
		if !last.Successor().DocumentComplete() || !reflect.DeepEqual(before, pending.Info()) || b.prepared != len(cfg.Prepared.Groups()) {
			t.Fatal("retry changed the pending row, lost the suffix or repeated preparation")
		}
	}
}
