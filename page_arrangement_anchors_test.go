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
