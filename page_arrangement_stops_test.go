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
