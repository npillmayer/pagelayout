package pagelayout

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func TestPageArrangementStops(t *testing.T) {
	catalog := channelCatalog(t, []channelFrame{{"main", 100, 80}})
	const br = ` style="break-before:page"`
	for _, tc := range []struct {
		name, host, left string
		contributors     int
	}{
		{"before host", br, "", 1},
		{"propagated first child", "", br, 1},
		{"coincident", br, br, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "<p>A</p><article" + tc.host + "><div" + tc.left + ">L</div><div>RR</div></article><p" + br + ">B</p>"
			b := new(pageBackend)
			cfg := interiorPageConfig(t, body, catalog, b)
			probe := bindPageColumns(t, &cfg, 1)
			cfg.Containers = probe
			spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
			if len(spans) != 3 || len(stops[0].Sources) != tc.contributors || spans[0].End.Info().Box != probe.host ||
				spans[1].End.Info().Box != cfg.Prepared.Groups()[3].Owner {
				t.Fatal("expected effective stops before C and B", stops)
			}
			r := structuredRun(t, cfg)
			main := r.fitters[cfg.Plan.Document().Residual().Root]
			for _, edge := range []layout.BoundaryEdge{layout.BoundaryBefore, layout.BoundaryAfter} {
				if _, err := main.Boundary(probe.host, edge); err != nil {
					t.Fatal(err)
				}
			}
			input := r.InitialState()
			for i, want := range []string{"A", "", "B"} {
				c := attempt(t, r, input, "t0")
				if pageText(c.Page()) != want || !c.Successor().SpanComplete() ||
					c.Successor().DocumentComplete() != (i == 2) || c.Page().Number() != uint64(i+1) {
					t.Fatalf("span %d crossed an edge or lost its material", i+1)
				}
				if i == 1 {
					selectedPageRow(t, c, probe.host)
				}
				if i == 2 {
					break
				}
				cut := c.Successor()
				if order, ok := cut.Info().Heads[0].Position.Compare(spans[i].End); !ok || order != 0 || !main.Owns(cut.data.fits["main"].continuation) {
					t.Fatal("lost the planned edge or exact checkpoint")
				}
				var err error
				input, err = r.AdvanceSpan(cut)
				if err != nil {
					t.Fatal(err)
				}
			}
			if len(probe.widths) != 1 || !reflect.DeepEqual(stops, cfg.Plan.Boundaries()) || !reflect.DeepEqual(spans, cfg.Plan.Spans()) {
				t.Fatal("unexpected trial or changes to the plan", probe.widths)
			}
			cfg.Interiors, cfg.Containers = nil, nil
			checkInteriorSpanPages(t, cfg, "A", "LRR", "B")
			if b.prepared != 4 {
				t.Fatal("repeated preparation")
			}
		})
	}
	t.Run("inside host", func(t *testing.T) {
		const body = `<article><div>L</div><div style="break-before:page">RR</div></article>`
		b := new(pageBackend)
		cfg, probe := arrangementPageConfig(t, body, catalog, b)
		stop := cfg.Plan.Spans()[0].End
		if stop.Info().Box != probe.inputs[1].Root() {
			t.Fatal("expected a cut before R")
		}
		checkInteriorStopConflict(t, cfg, b, stop)
		if len(probe.widths) != 0 {
			t.Fatal("formatter ran during construction")
		}
		// The same local box number in another source has no standing.
		other, _ := arrangementPageConfig(t, body, catalog, new(pageBackend))
		f, err := content.NewFitterWithInteriors(cfg.Prepared, cfg.Session, cfg.Plan.Document().Residual().Root, cfg.Interiors...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.BoundaryAt(other.Plan.Spans()[0].End); !errors.Is(err, content.ErrInvalidPreparation) || errors.Is(err, layout.ErrUnsupportedFit) {
			t.Fatal("foreign stop classified as a hidden descendant", err)
		}
		cfg.Interiors, cfg.Containers = nil, nil
		checkInteriorSpanPages(t, cfg, "L", "RR")
	})
}

func TestPageArrangementSequenceStops(t *testing.T) {
	catalog := channelCatalog(t, []channelFrame{{"main", 100, 50}}, []channelFrame{{"main", 80, 49}})
	const body = `<p>A</p><article><section><p style="break-before:page">1</p><p>23</p><p>4</p></section>
		<div>R</div></article><p style="break-before:page">B</p>`
	b := new(pageBackend)
	cfg := preparePagePrefix(t, body, catalog, b, true)
	probe := bindPageColumns(t, &cfg, 1)
	cfg.Containers = probe
	root := cfg.Plan.Document().Residual().Root
	spans := cfg.Plan.Spans()
	groups := cfg.Prepared.Groups()
	if len(spans) != 3 || spans[0].End.Info().Box != probe.host || spans[1].End.Info().Box != groups[5].Owner {
		t.Fatal("expected the first paragraph's stop to propagate to C and the next stop to precede B", spans)
	}
	r := structuredRun(t, cfg)
	main := r.fitters[root]
	for _, edge := range []layout.BoundaryEdge{layout.BoundaryBefore, layout.BoundaryAfter} {
		if _, err := main.Boundary(probe.host, edge); err != nil {
			t.Fatal(err)
		}
		for _, hidden := range []content.Box{probe.inputs[0].Root(), groups[1].Owner, groups[2].Owner, probe.inputs[1].Root()} {
			if _, err := main.Boundary(hidden, edge); !errors.Is(err, layout.ErrUnsupportedFit) {
				t.Fatal("accepted a stop inside the row", hidden, err)
			}
		}
	}
	if _, err := main.Boundary(groups[6].Owner, layout.BoundaryAfter); err == nil {
		t.Fatal("accepted a stop after the generated heading")
	}
	first := attempt(t, r, r.InitialState(), "t0")
	if pageText(first.Page()) != "A" || !first.Successor().SpanComplete() || len(probe.widths) != 0 {
		t.Fatal("first span crossed the stop before C")
	}
	entry, err := r.AdvanceSpan(first.Successor())
	if err != nil {
		t.Fatal(err)
	}
	from := entry.data.fits["main"].continuation
	pending, err := cfg.Prepared.Children(root, from)
	if err != nil || !main.Owns(from) || len(pending) != 2 || pending[0] != (content.ChildInfo{Box: probe.host, Ordinal: 1}) {
		t.Fatal("expected the whole original C followed by B", pending, err)
	}
	scope, err := cfg.Prepared.BlockChild(root, from, probe.host)
	if err != nil {
		t.Fatal(err)
	}
	if children, err := cfg.Prepared.Children(probe.host, scope); err != nil || len(children) != 0 {
		t.Fatal("projected C exposed a second path to its children", children, err)
	}
	projected, err := content.NewFitterFrom(cfg.Prepared, cfg.Session, scope)
	if err != nil {
		t.Fatal(err)
	}
	q := content.FitRequest{Width: 80, Height: 50, Continuation: scope, Containers: probe}
	all, err := content.Fit(t.Context(), cfg.Prepared, cfg.Session, projected, q, b)
	if err != nil || len(all) != 1 || !all[0].Complete() || !all[0].Fragment().SelectedRoot().Interior().Valid() ||
		all[0].Fragment().Extent().H != 50 {
		t.Fatal("projected row lost its heading or arrangement", err)
	}
	checkInteriorNoFit(t, r, entry, "t1")
	row := attempt(t, r, entry, "t0")
	if selectedPageRow(t, row, probe.host).Extent().H != 50 || !row.Successor().SpanComplete() || row.Successor().DocumentComplete() {
		t.Fatal("expected exactly H, 1, 23 and 4 beside R")
	}
	last, err := r.AdvanceSpan(row.Successor())
	if err != nil {
		t.Fatal(err)
	}
	end := attempt(t, r, last, "t0")
	if !end.Successor().DocumentComplete() || pageText(end.Page()) != "B" || b.prepared != 7 {
		t.Fatal("lost the final span or repeated preparation")
	}
}

func TestPageArrangementSequenceInternalStop(t *testing.T) {
	const body = `<article><section><p>1</p><p style="break-before:page">23</p><p>4</p></section><div>R</div></article>`
	b := new(pageBackend)
	cfg := preparePagePrefix(t, body, channelCatalog(t, []channelFrame{{"main", 100, 50}}), b, true)
	probe := bindPageColumns(t, &cfg, 0)
	cfg.Containers = probe
	stop := cfg.Plan.Spans()[0].End
	if stop.Info().Box != cfg.Prepared.Groups()[1].Owner || stop.Info().Edge != layout.BoundaryBefore {
		t.Fatal("expected a stop before P2")
	}
	checkInteriorStopConflict(t, cfg, b, stop)
	if len(probe.widths) != 0 {
		t.Fatal("formatter ran despite the hidden stop")
	}

	// The same stop is legal when the section is fitted on its own.
	w, err := content.NewFitterForInput(probe.inputs[0], cfg.Session)
	if err != nil {
		t.Fatal(err)
	}
	cut, err := w.BoundaryAt(stop)
	if err != nil {
		t.Fatal(err)
	}
	q := content.FitRequest{Width: 50, Height: 50, Stop: cut}
	all, err := content.Fit(t.Context(), cfg.Prepared, cfg.Session, w, q, b)
	if err != nil || len(all) != 1 || all[0].Complete() || all[0].Fragment().Extent().H != 20 ||
		all[0].End().Info().Next != stop.Info().Box {
		t.Fatal("expected only the kept opening before P2", err)
	}
}

// Even two empty paragraphs can produce physical content in their row.
type spacedPageColumns struct{ *pageColumns }

func (p spacedPageColumns) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	row, err := p.pageColumns.ComposeArrangement(ctx, key, q, v)
	if err != nil {
		return layout.Box{}, err
	}
	space, err := layout.EmptyBox(0, 6)
	if err != nil {
		return layout.Box{}, err
	}
	return layout.HBox(row, space)
}

func TestPageArrangementEmptySpans(t *testing.T) {
	const body = `<p></p><article style="break-before:page"><div></div><div></div></article>
		<section style="break-before:page"><p></p><p style="break-before:page"></p></section>
		<p style="break-before:page">B</p>`
	b := new(pageBackend)
	cfg := prefixPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 20}}), b)
	probe := bindPageColumns(t, &cfg, 1)
	cfg.Containers = spacedPageColumns{probe}
	r := structuredRun(t, cfg)
	root := cfg.Plan.Document().Residual().Root
	main := r.fitters[root]
	for i, span := range cfg.Plan.Spans() {
		if i < 4 && !cfg.Prepared.EmptyRange(root, span.Start, span.End) {
			t.Fatal("expected empty source", i+1)
		}
		if main.EmptyRange(cfg.Prepared, span.Start, span.End) != (i == 0 || i == 3) {
			t.Fatal("wrong empty certification", i+1)
		}
	}
	result, err := r.Paginate(t.Context(), r.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 5 {
		t.Fatal("expected five drained spans", err)
	}
	number := uint64(1)
	for i, want := range []string{"", "", "H", "", "B"} {
		pages := result.Spans()[i].Selected().Pages()
		if i == 0 || i == 3 {
			if len(pages) != 0 {
				t.Fatal("blank page", i+1)
			}
			continue
		}
		if len(pages) != 1 || pages[0].Page().Number() != number || pageText(pages[0].Page()) != want {
			t.Fatal("wrong page", i+1)
		}
		if i == 1 {
			selectedPageRow(t, pages[0], probe.host)
			if pages[0].Page().Frames()[0].Extent().H != 6 {
				t.Fatal("lost the spacer")
			}
		}
		number++
	}
	if len(probe.widths) != 1 || b.prepared != 7 || r.fitters[root] != main {
		t.Fatal("unexpected trials, preparation or program", probe.widths, b.prepared)
	}
}

func TestPageArrangementDynamicHeightProfile(t *testing.T) {
	const body = `<article><div>L</div><div><a href="#n" data-flow-anchor>R</a></div></article><aside id="n" style="flow-into:notes">N</aside>`
	b := new(pageBackend)
	cfg, probe := arrangementPageConfig(t, body, fc05Catalog(t, fc06Fixture(t, "newly-reachable")), b)
	checkInteriorDynamicHeight(t, cfg, b)
	if len(probe.widths) != 0 {
		t.Fatal("dynamic trial invoked a formatter")
	}
}

func TestPageWrappedPanelStops(t *testing.T) {
	const open = `<main style="padding-left:2px"><article style="padding-left:4px">
 <p>A</p><div style="break-before:page;padding:2px;border:1px solid red"><section><p>1</p>`
	const close = `23</p></section><div>R</div></div><p style="break-before:page">B</p>
 </article><article style="break-before:page"><p>C</p></article></main>`
	short := channelCatalog(t, []channelFrame{{"main", 112, 45}})
	b := new(pageBackend)
	bad := preparePagePrefix(t, open+`<p style="break-before:page">`+close, short, b, true)
	invalid := bindPageColumns(t, &bad, 0, 0, 1)
	bad.Containers = invalid
	stop := bad.Plan.Spans()[1].End
	if stop.Info().Box != bad.Prepared.Groups()[2].Owner {
		t.Fatal("expected a cut before P2")
	}
	checkInteriorStopConflict(t, bad, b, stop)
	if len(invalid.widths) != 0 {
		t.Fatal("hidden stop reached the formatter")
	}

	// The cut before the panel is legal, but no frame can hold the 46px row.
	// The completed first span must survive search exhaustion and a retry.
	b = new(pageBackend)
	cfg := preparePagePrefix(t, open+"<p>"+close, short, b, true)
	panel := bindPageColumns(t, &cfg, 0, 0, 1)
	cfg.Containers = panel
	spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
	if len(spans) != 4 || spans[0].End.Info().Box != panel.host || spans[2].End.Info().Box != pageInputAt(t, cfg.Prepared, 0, 1).Root() {
		t.Fatal("wrong article or panel boundaries")
	}
	checkInteriorLaterSpan(t, cfg)
	if len(panel.widths) == 0 {
		t.Fatal("infeasible search never tried the panel")
	}
	cfg.Catalog = channelCatalog(t, []channelFrame{{"main", 112, 46}})
	// The second span has no ordinary page text. Both tracks are retained
	// in the selected interior at the panel's original position.
	reports := checkInteriorSpanPages(t, cfg, "A", "", "B", "C")
	frag := selectedPageRow(t, reports[1].Selected().Pages()[0], panel.host)
	row, _ := frag.Selected(panel.host)
	if len(row.Interior().Children()) != 2 || frag.Extent().H != 46 {
		t.Fatal("the exact-height frame lost the panel or a track")
	}
	cfg.Interiors, cfg.Containers = nil, nil
	checkInteriorSpanPages(t, cfg, "A", "123R", "B", "C")
	if b.prepared != len(cfg.Prepared.Groups()) || !reflect.DeepEqual(spans, cfg.Plan.Spans()) || !reflect.DeepEqual(stops, cfg.Plan.Boundaries()) {
		t.Fatal("row trials changed preparation or the authored span plan")
	}
}
