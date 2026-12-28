package content

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestArrangementSequenceBinding(t *testing.T) {
	x := newSequenceTrial(t, true)
	cols := x.columns(t)
	_, _, right := sequencePanelInputs(t, x.p)
	key := cols.in.arrangement.block.Capability()
	other := newSequenceTrial(t, true)
	// The second load uses the same local box IDs. A checked slot must
	// retain the original sources even when the text matches exactly.
	if other.order[0].Owner.id != x.order[0].Owner.id || other.order[1].Owner.id != x.order[1].Owner.id {
		t.Fatal("expected equal local IDs across loads")
	}
	for _, tc := range []struct {
		name   string
		change func(*childSequence)
	}{
		{"raw child", nil},
		{"different parent", func(seq *childSequence) { seq.interior.panel = other.panel.Root() }},
		{"wrong slot", func(seq *childSequence) { seq.ordinal = 1 }},
		{"different preparation", func(seq *childSequence) { seq.interior.preparation = other.p.ID() }},
		{"different host", func(seq *childSequence) { seq.interior.host = other.raw.Root() }},
		{"different heading", func(seq *childSequence) { seq.interior.prefix = other.order[0].Owner }},
		{"different paragraph", func(seq *childSequence) { seq.interior.children[0] = other.order[1].Owner.node() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := x.raw
			if tc.change != nil {
				seq := *x.bound.sequence
				seq.interior.children = slices.Clone(seq.interior.children)
				tc.change(&seq)
				bad.sequence = &seq
			}
			got, err := BindArrangement(x.panel, key, bad, right)
			checkInteriorError(t, x.panel, got, err, 0, ErrInvalidPreparation)

			// Also exercise the installation check with a damaged private
			// copy. No public call can mutate a successful declaration.
			broken := cols.in
			a := *broken.arrangement
			a.children = slices.Clone(a.children)
			a.children[0].sequence = bad.sequence
			broken.arrangement = &a
			err = rejectInteriorBatch(t, x.p, x.s, x.panel.Root(), ErrInvalidPreparation, broken)
			var slot *InteriorChildError
			if !errors.As(err, &slot) || slot.Ordinal != 0 {
				t.Fatal("missing left slot", err)
			}
		})
	}
	cols.ordinary(t)
}

func TestArrangementSequenceDispatch(t *testing.T) {
	x := newSequenceTrial(t, true)
	cols := x.columns(t)
	key := cols.in.arrangement.block.Capability()
	args := cols.exec.inputs[key]
	h, _ := x.p.Prefix(x.raw.Root())
	leaves := slices.Insert(interiorChildren(t, x.p, x.raw.Root()), 0, h)
	another, err := BindSequenceChild(x.panel, x.raw, x.bound.sequence.interior.keeps, leaves...)
	if err != nil {
		t.Fatal(err)
	}
	rest := interiorInput(t, x.p, x.raw.Root(), x.split(t, x.open(t, x.bound)).Continuation())
	for _, tc := range []struct {
		name  string
		input PreparedInput
	}{
		{"raw", x.raw}, {"rebound", another}, {"continued", rest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args[0] = tc.input
			defer func() { args[0] = x.bound }()
			w, err := cols.f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 80, Containers: cols.exec}, sequenceLines{})
			if w != (layout.IntrinsicWidths{}) {
				t.Fatal("invalid input published widths")
			}
			cols.checkFailure(t, "measure", err, ErrInvalidPreparation)
			all, err := Fit(t.Context(), x.p, x.s, cols.f, FitRequest{Width: 80, Complete: true, Containers: cols.exec}, sequenceLines{})
			if all != nil {
				t.Fatal("invalid input published a row")
			}
			cols.checkFailure(t, "compose", err, ErrInvalidPreparation)
		})
	}
	cols.selectedRow(t, 80, sequenceLines{})
}

func TestArrangementSequenceReceipts(t *testing.T) {
	x := newSequenceTrial(t, true)
	cols := x.columns(t)
	_, prior := cols.selectedRow(t, 80, sequenceLines{})
	earlier := prior.Children()[0].Box.Children()[0].Box
	partial, err := x.split(t, x.open(t, x.bound)).Box()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := selectedFit(t, x.p, x.s, x.open(t, x.raw), FitRequest{Width: 26, Complete: true}, sequenceLines{})[0].Box()
	if err != nil {
		t.Fatal(err)
	}
	// Each rejected result has the correct outer allocation. The stack
	// with declared cuts uses the entire row width for both children.
	gap, err := layout.EmptyBox(12, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		build func(layout.Box, layout.Box) (layout.Box, error)
		want  error
	}{
		{"omitted heading", func(a, b layout.Box) (layout.Box, error) { return layout.HBox(raw, gap, b) }, ErrIncompleteComposition},
		{"partial warning", func(a, b layout.Box) (layout.Box, error) { return layout.HBox(partial, gap, b) }, ErrIncompleteComposition},
		{"earlier selection", func(a, b layout.Box) (layout.Box, error) { return layout.HBox(earlier, gap, b) }, ErrIncompleteComposition},
		{"reconstructed warning", func(a, b layout.Box) (layout.Box, error) {
			info, _ := a.Info()
			empty, err := layout.EmptyBox(info.Width, info.Height)
			if err != nil {
				return layout.Box{}, err
			}
			return layout.HBox(empty, gap, b)
		}, ErrIncompleteComposition},
		{"missing sibling", func(a, b layout.Box) (layout.Box, error) {
			return layout.Compose(layout.CompositionSpec{Width: 64, Height: 56, Children: []layout.Placement{{Box: a}}})
		}, ErrIncompleteComposition},
		{"duplicate sibling", func(a, b layout.Box) (layout.Box, error) {
			twice, err := layout.VBox(b, b)
			if err != nil {
				return layout.Box{}, err
			}
			return layout.HBox(a, gap, twice)
		}, ErrOverlappingContent},
		{"declared cuts", func(a, b layout.Box) (layout.Box, error) {
			stack, err := layout.VBox(a, b)
			if err != nil {
				return layout.Box{}, err
			}
			return layout.WithVerticalBreaks(stack)
		}, layout.ErrUnsupportedCapability},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec := arrangementProbe{compose: func(ctx context.Context, v ChildLayouts) (layout.Box, error) {
				width := float32(26)
				if tc.want == layout.ErrUnsupportedCapability {
					width = 64
				}
				left, err := v.Layout(ctx, 0, width, 0)
				if err != nil {
					return layout.Box{}, err
				}
				right, err := v.Layout(ctx, 1, width, 0)
				if err != nil {
					return layout.Box{}, err
				}
				return tc.build(left, right)
			}}
			all, err := Fit(t.Context(), x.p, x.s, cols.f, FitRequest{Width: 80, Complete: true, Containers: exec}, sequenceLines{})
			if all != nil {
				t.Fatal("invalid result published")
			}
			cols.checkFailure(t, "compose", err, tc.want)
		})
	}
	cols.selectedRow(t, 80, sequenceLines{})
}
