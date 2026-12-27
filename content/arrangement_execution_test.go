package content

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Deliberately bypass the adapter's own checks. The fitter must enforce
// issuance even when the executor has assembled a geometrically valid box.
type arrangementProbe struct {
	layout.ContainerExecutor
	measure func(ChildMeasurements) (layout.IntrinsicWidths, error)
	compose func(context.Context, ChildLayouts) (layout.Box, error)
}

func (e arrangementProbe) MeasureArrangement(_ context.Context, _ layout.Capability, _ layout.ContainerRequest, v ChildMeasurements) (layout.IntrinsicWidths, error) {
	return e.measure(v)
}

func (e arrangementProbe) ComposeArrangement(ctx context.Context, _ layout.Capability, _ layout.ContainerRequest, v ChildLayouts) (layout.Box, error) {
	return e.compose(ctx, v)
}

func (x columnProgram) checkFailure(t *testing.T, op string, err, want error) {
	t.Helper()
	stage := StageFitting
	if op == "measure" {
		stage = StageMeasurement
	}
	var where *PreparationError
	var ext *layout.ExtensionError
	info, _ := x.in.host.Info()
	if !errors.Is(err, want) || !errors.As(err, &where) || where.Owner != x.in.host || where.Source != info.Source || where.Stage != stage ||
		!errors.As(err, &ext) || ext.Capability != x.in.arrangement.block.Capability() || ext.Op != op {
		t.Fatalf("expected %s at %s with %v, got %v", op, info.Source.Path, want, err)
	}
	x.ordinary(t)
}

func TestArrangementFitFailures(t *testing.T) {
	x := newColumnProgram(t, columnHost, 0)
	other := arrangementKey(t)
	fault := errors.New("callback failure")
	for _, tc := range []struct {
		name string
		exec layout.ContainerExecutor
		want error
	}{
		{"missing", nil, layout.ErrUnsupportedCapability},
		{"typed nil", (*nativeColumns)(nil), layout.ErrUnsupportedCapability},
		{"generated only", uncheckedExecutor{}, layout.ErrUnsupportedCapability},
		{"wrong key", arrangementProbe{
			measure: func(v ChildMeasurements) (layout.IntrinsicWidths, error) {
				_ = v.Check(other)
				return layout.IntrinsicWidths{}, nil
			},
			compose: func(_ context.Context, v ChildLayouts) (layout.Box, error) {
				_ = v.Check(other)
				return layout.EmptyBox(412, 0)
			},
		}, layout.ErrInvalidCapability},
		{"callback", arrangementProbe{
			measure: func(ChildMeasurements) (layout.IntrinsicWidths, error) {
				return layout.IntrinsicWidths{MaxContent: 1}, fault
			},
			compose: func(context.Context, ChildLayouts) (layout.Box, error) { return layout.Box{}, fault },
		}, fault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, err := x.f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 412, Containers: tc.exec}, neutralFitter{})
			if w != (layout.IntrinsicWidths{}) {
				t.Fatal("failed measurement leaked widths")
			}
			x.checkFailure(t, "measure", err, tc.want)
			all, err := Fit(t.Context(), x.p, x.s, x.f, FitRequest{Width: 412, Height: 20, IncludeEmpty: true, Containers: tc.exec}, neutralFitter{})
			if all != nil {
				t.Fatal("failed composition leaked a choice")
			}
			x.checkFailure(t, "compose", err, tc.want)
		})
	}
	for _, bad := range []layout.IntrinsicWidths{{MinContent: -1}, {MinContent: 2, MaxContent: 1}, {MinContent: float32(math.NaN())}, {MaxContent: float32(math.Inf(1))}} {
		exec := arrangementProbe{measure: func(ChildMeasurements) (layout.IntrinsicWidths, error) { return bad, nil }}
		w, err := x.f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 412, Containers: exec}, neutralFitter{})
		if w != (layout.IntrinsicWidths{}) {
			t.Fatal("invalid bounds escaped", w)
		}
		x.checkFailure(t, "measure", err, layout.ErrInvalidBox)
	}
}

func TestArrangementFitCoverage(t *testing.T) {
	x := newColumnProgram(t, "<article><p>L</p><p></p></article>", 0)
	// Same preparation, same child, same width, but outside this request.
	root := x.in.arrangement.children[1].root
	other, err := NewFitter(x.p, x.s, root)
	if err != nil {
		t.Fatal(err)
	}
	substitute, err := selectedFit(t, x.p, x.s, other, FitRequest{Width: 412, Complete: true}, neutralFitter{})[0].Box()
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := layout.NewRetainedBox(layout.CompositionSpec{}, layout.BoxAttachment{Payload: &neutralFitPayload{}})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		build func(layout.Box, layout.Box) (layout.Box, error)
		want  error
	}{
		{"missing empty child", func(a, b layout.Box) (layout.Box, error) { return a, nil }, ErrIncompleteComposition},
		{"repeated empty child", func(a, b layout.Box) (layout.Box, error) { return layout.VBox(a, b, b) }, ErrOverlappingContent},
		{"substitution", func(a, b layout.Box) (layout.Box, error) { return layout.VBox(a, substitute) }, ErrIncompleteComposition},
		{"foreign attachment", func(a, b layout.Box) (layout.Box, error) { return layout.VBox(a, b, foreign) }, ErrUnsupportedBox},
		{"declared cuts", func(a, b layout.Box) (layout.Box, error) {
			stack, err := layout.VBox(a, b)
			if err != nil {
				return layout.Box{}, err
			}
			return layout.WithVerticalBreaks(stack)
		}, layout.ErrUnsupportedCapability},
		{"wrong width", func(a, b layout.Box) (layout.Box, error) {
			return layout.Compose(layout.CompositionSpec{Width: math.Nextafter32(412, 0), Children: []layout.Placement{{Box: a}, {Box: b}}})
		}, layout.ErrInvalidBox},
		{"zero result", func(a, b layout.Box) (layout.Box, error) { return layout.Box{}, nil }, layout.ErrInvalidBox},
		{"discarded alternative", func(a, b layout.Box) (layout.Box, error) { return layout.VBox(a, b) }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec := arrangementProbe{compose: func(ctx context.Context, v ChildLayouts) (layout.Box, error) {
				if _, err := v.Layout(ctx, 0, 272, 0); err != nil {
					return layout.Box{}, err
				}
				a, err := v.Layout(ctx, 0, 412, 0)
				if err != nil {
					return layout.Box{}, err
				}
				b, err := v.Layout(ctx, 1, 412, 0)
				if err != nil {
					return layout.Box{}, err
				}
				return tc.build(a, b)
			}}
			all, err := Fit(t.Context(), x.p, x.s, x.f, FitRequest{Width: 412, Complete: true, Containers: exec}, neutralFitter{})
			if tc.want == nil {
				if err != nil || len(all) != 1 || !all[0].Complete() {
					t.Fatal("valid selection rejected", err)
				}
				return
			}
			if all != nil {
				t.Fatal("invalid result published")
			}
			x.checkFailure(t, "compose", err, tc.want)
		})
	}
}

func TestArrangementFitFreshReceipts(t *testing.T) {
	// Two complete alternatives for A reach C twice in a single enumeration.
	// Returning the first row again must discard even the first success.
	x := newColumnProgram(t, "<p>A</p>"+columnHost, 1)
	var first layout.Box
	var earlier ChildLayouts
	key := x.in.arrangement.block.Capability()
	type requestKey struct{}
	ctx := context.WithValue(t.Context(), requestKey{}, key)
	exec := arrangementProbe{compose: func(call context.Context, v ChildLayouts) (layout.Box, error) {
		if call.Value(requestKey{}) != key {
			t.Fatal("lost request context")
		}
		fresh, err := x.exec.ComposeArrangement(call, key, layout.ContainerRequest{Width: 412}, v)
		if err != nil {
			return layout.Box{}, err
		}
		if !first.Valid() {
			first, earlier = fresh, v
		} else if !errors.Is(earlier.Check(key), ErrExpiredChildAccess) {
			t.Fatal("previous view revived")
		}
		return first, nil
	}}
	all, err := Fit(ctx, x.p, x.s, x.f, FitRequest{Width: 412, Height: 30, Containers: exec}, neutralFitter{repeatComplete: true})
	if all != nil || len(x.exec.composed) != 2 {
		t.Fatalf("expected two trials and no output: %v, %v", x.exec.composed, err)
	}
	x.checkFailure(t, "compose", err, ErrIncompleteComposition)
	if !x.fit(t, FitRequest{Width: 412, Complete: true})[0].Complete() {
		t.Fatal("failed to retry")
	}
}
