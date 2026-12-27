package content

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Use the same native executor for raw and sequenced slots. Only the
// inputs change. The parent installs one formatted leaf.
func sequenceColumns(t *testing.T, s *PreparationSession, panel PreparedInput, inputs ...PreparedInput) columnProgram {
	t.Helper()
	p := panel.Prepared()
	key := arrangementKey(t)
	in, err := BindArrangement(panel, key, inputs...)
	if err != nil {
		t.Fatal(err)
	}
	exec := &nativeColumns{inputs: map[layout.Capability][]PreparedInput{key: slices.Clone(inputs)}}
	refs := in.arrangement.block.Children()
	for i, slot := range in.arrangement.children {
		if slot.root != inputs[i].Root() || slot.sequence != inputs[i].sequence || refs[i] != slot.root.SourceIdentity() {
			t.Fatalf("lost child %d at binding", i)
		}
	}
	f, err := NewFitterWithInteriors(p, s, p.Document().Residual().Root, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.id.bound.arrangements) != 1 || len(f.groups) != 0 || len(f.id.bound.extra) != 0 || !f.Contains(panel.Root()) {
		t.Fatal("only the panel belongs in the parent program")
	}
	return columnProgram{p, s, f, exec, in}
}

func (x sequenceTrial) columns(t *testing.T) columnProgram {
	t.Helper()
	_, _, right := sequencePanelInputs(t, x.p)
	return sequenceColumns(t, x.s, x.panel, x.bound, right)
}

func (x columnProgram) selectedRow(t *testing.T, width float32, backend GroupFitter) (*FitFragment, layout.Box) {
	t.Helper()
	all := selectedFit(t, x.p, x.s, x.f, FitRequest{Width: width, Complete: true, Containers: x.exec}, backend)
	if len(all) != 1 || !all[0].Complete() {
		t.Fatal("expected a single complete row")
	}
	frag := all[0].Fragment()
	host, ok := frag.Selected(x.in.host)
	if !ok || !host.Interior().Valid() || len(host.Children()) != 0 || len(frag.Paragraphs()) != 0 {
		t.Fatal("lost the single indivisible host")
	}
	return frag, host.Interior()
}

func arrangedPart(t *testing.T, row layout.Box, slot int) *FitFragment {
	t.Helper()
	part, err := BoxFragment(row.Children()[2*slot].Box.Children()[0].Box)
	if err != nil || part == nil {
		t.Fatal("missing selected child", err)
	}
	return part
}

func TestArrangementSequenceFit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		heading bool
		height  float32
	}{{"heading and keep", true, 56}, {"keep alone", false, 46}} {
		t.Run(tc.name, func(t *testing.T) {
			x := newSequenceTrial(t, tc.heading)
			cols := x.columns(t)
			cols.ordinary(t)
			// C adds 8 px on each side and a 12 px gap. W contributes
			// 3 px on each side, leaving two characters or one per line.
			for _, track := range []float32{26, 16, 26} {
				width, height := 2*track+28, tc.height
				if track == 16 {
					height += 20
				}
				frag, row := cols.selectedRow(t, width, sequenceLines{})
				left, right := arrangedPart(t, row, 0), arrangedPart(t, row, 1)
				if frag.Extent().H != height+16 || left.Extent() != (layout.InlineExtent{W: track, H: height}) ||
					left.Root().SourceIdentity() != x.raw.Root().SourceIdentity() || len(left.Paragraphs()) != len(x.order) ||
					len(right.Paragraphs()) != 1 || right.Paragraphs()[0].Group.SourceIdentity() != x.p.Groups()[3].Group.SourceIdentity() {
					t.Fatalf("track %g: parent %+v, left %+v, right %+v", track, frag.Extent(), left.Extent(), right.Extent())
				}
				for i, part := range left.Paragraphs() {
					g := x.order[i]
					if part.Group.SourceIdentity() != g.Group.SourceIdentity() || part.Owner.SourceIdentity() != g.Owner.SourceIdentity() ||
						part.Extent.W != track-6 || part.From.Offset != 0 || cols.f.Contains(g.Owner) || cols.f.Contains(g.Group) {
						t.Fatalf("lost whole paragraph %d at %g", i, track)
					}
					authored := !tc.heading || i > 0
					if frag.arranged.blocks[g.Owner.SourceIdentity()] != authored {
						t.Fatalf("unexpected structural claim for paragraph %d", i)
					}
				}
				if events, err := x.p.PlacedEvents(frag); err != nil || len(events) != 0 {
					t.Fatal("unexpected placed events", events, err)
				}
				// An opening or a partial section would fit here. The row
				// is all or nothing even though W fits independently.
				req := FitRequest{Width: width, Height: math.Nextafter32(height+16, 0), IncludeEmpty: true, Containers: cols.exec}
				short := selectedFit(t, x.p, x.s, cols.f, req, sequenceLines{})
				if len(short) != 1 || short[0].Progress() || len(short[0].Fragment().arranged.blocks) != 0 {
					t.Fatal("short allocation accepted part of the panel")
				}
				req.Height = height + 16
				exact := selectedFit(t, x.p, x.s, cols.f, req, sequenceLines{})
				if len(exact) != 2 || !exact[0].Complete() || exact[1].Progress() {
					t.Fatal("row did not fit exactly")
				}
			}
			cols.ordinary(t)
		})
	}
}

func TestArrangementSequenceIntrinsic(t *testing.T) {
	x := newSequenceTrial(t, true)
	cols := x.columns(t)
	var measured []Box
	m := groupMeasureFunc(func(h GroupHandle, q InlineMeasureRequest) (layout.IntrinsicWidths, error) {
		if h.(*mockGroupHandle).input.Group != q.Group || !errors.Is(x.s.Close(), ErrSessionBusy) {
			t.Fatal("lost the parent's reservation or group")
		}
		measured = append(measured, q.Group)
		w := float32(20)
		if q.Group == x.order[0].Group {
			w = 50
		}
		return layout.IntrinsicWidths{MinContent: w, MaxContent: w}, nil
	})
	w, err := cols.f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 80, Containers: cols.exec}, m)
	// Two tracks of 50 + 6 each, plus the gap and panel edges.
	want := layout.IntrinsicWidths{MinContent: 140, MaxContent: 140}
	if err != nil || w != want || !slices.Equal(measured, []Box{x.order[0].Group, x.order[1].Group, x.order[2].Group, x.order[3].Group, x.p.Groups()[3].Group}) {
		t.Fatalf("expected heading-led bounds %+v, got %+v for %d groups: %v", want, w, len(measured), err)
	}
	if _, ok := cols.exec.measure.(ChildLayouts); ok || !errors.Is(cols.exec.measure.Check(cols.in.arrangement.block.Capability()), ErrExpiredChildAccess) {
		t.Fatal("measurement retained access or allowed layout")
	}
}

func TestArrangementSequenceAccess(t *testing.T) {
	x := newSequenceTrial(t, true)
	cols := x.columns(t)
	key := cols.in.arrangement.block.Capability()
	args := cols.exec.inputs[key]
	var saved ChildLayouts
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		boxes, err := st.withChildLayouts(t.Context(), cols.in, key, sequenceLines{}, func(v ChildLayouts) error {
			saved = v
			if err := v.Check(key, slices.Clone(args)...); err != nil {
				return err
			}
			r := v.(childLayouts).request
			if r.fitters[0] != nil || r.fitters[1] != nil {
				t.Fatal("eager child construction")
			}
			if _, err := v.Measure(t.Context(), 0, 80); err != nil {
				return err
			}
			f := r.fitters[0]
			if f == nil || f.relay == cols.f.relay || !f.Contains(x.order[0].Owner) || r.fitters[1] != nil {
				t.Fatal("wrong program or relay")
			}
			for _, width := range []float32{26, 16} {
				if _, err := v.Layout(t.Context(), 0, width, 0); err != nil {
					return err
				}
				if r.fitters[0] != f || *f.relay != (fitRelay{fitter: f}) {
					t.Fatal("replaced fitter or retained execution state")
				}
			}
			return nil
		})
		if err == nil && (len(boxes) != 2 || len(boxes[0]) != 2 || boxes[0][0] == boxes[0][1] || len(boxes[1]) != 0) {
			t.Fatal("expected one receipt per successful whole child layout")
		}
		return err
	})
	if err != nil || !errors.Is(saved.Check(key, args...), ErrExpiredChildAccess) {
		t.Fatal("child reservation or expiry", err)
	}
	for _, tc := range []struct {
		name string
		want error
		run  func(context.Context, ChildLayouts) (layout.Box, error)
	}{
		{"structural limit", layout.ErrFitLimit, func(ctx context.Context, v ChildLayouts) (layout.Box, error) { return v.Layout(ctx, 0, 26, 1) }},
		{"work limit", layout.ErrWorkLimit, func(ctx context.Context, v ChildLayouts) (layout.Box, error) {
			return v.Layout(layout.WithWorkLimit(ctx, 1), 0, 26, 0)
		}},
		{"cancellation", context.Canceled, func(ctx context.Context, v ChildLayouts) (layout.Box, error) {
			ctx, cancel := context.WithCancel(ctx)
			cancel()
			return v.Layout(ctx, 0, 26, 0)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec := arrangementProbe{compose: func(ctx context.Context, v ChildLayouts) (layout.Box, error) {
				row, err := cols.exec.ComposeArrangement(ctx, key, layout.ContainerRequest{Width: 64}, v)
				if err != nil {
					return layout.Box{}, err
				}
				if box, err := tc.run(ctx, v); box.Valid() || !errors.Is(err, tc.want) {
					t.Fatal("expected failed child trial", err)
				}
				return row, nil // Deliberately ignore the failed trial.
			}}
			all, err := Fit(t.Context(), x.p, x.s, cols.f, FitRequest{Width: 80, Complete: true, Containers: exec}, sequenceLines{})
			if all != nil {
				t.Fatal("failed trial published a row")
			}
			cols.checkFailure(t, "compose", err, tc.want)
		})
	}
}
