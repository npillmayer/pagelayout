package content_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/warningtest"
)

func TestResponsiveWarningCore(t *testing.T) {
	w := warningtest.New(t)
	style := layout.DefaultComputedStyle()
	edges := func(px float32) layout.EdgeLengths {
		v := layout.Length{Value: px}
		return layout.EdgeLengths{Top: v, Right: v, Bottom: v, Left: v}
	}
	style.Padding, style.Border = edges(6), edges(1)
	node := &layout.LayoutNode{BoxID: 1, Box: layout.BoxCustom, FC: layout.FCBlock, EstablishesBFC: true, Style: &style, Custom: w.Block}
	f, err := layout.NewStructuralFitterWithOptions(node, nil, layout.StructuralFitOptions{Containers: w})
	if err != nil {
		t.Fatal(err)
	}
	widths, err := f.MeasureIntrinsic(t.Context(), layout.IntrinsicRequest{Width: 214}, nil)
	if err != nil || widths != (layout.IntrinsicWidths{MinContent: 134, MaxContent: 214}) || !slices.Equal(w.Calls, []warningtest.Call{{Key: w.Block.Capability(), Op: "measure", Width: 214}}) {
		t.Fatal(widths, w.Calls, err)
	}
	// Retry from the same unconsumed input after a one-pixel miss and a width change.
	for _, tc := range []struct{ width, height, wantHeight float32 }{
		{214, 49, 0}, {214, 50, 36}, {134, 69, 0}, {134, 70, 56}, {214, 50, 36},
	} {
		w.Calls = nil
		var got []layout.FitAlternative
		status, err := f.Enumerate(t.Context(), layout.FitRequest{Width: tc.width, Height: tc.height}, func(a layout.FitAlternative) bool { got = append(got, a); return true })
		if err != nil || status != layout.FitExhausted || !slices.Contains(w.Calls, warningtest.Call{Key: w.Block.Capability(), Op: "compose", Width: tc.width - 14}) {
			t.Fatal(tc, status, w.Calls, err)
		}
		if tc.wantHeight == 0 {
			if len(got) != 0 {
				t.Fatal("partial warning", tc, got)
			}
			continue
		}
		if len(got) != 1 || !got[0].Complete() || !got[0].Progress() {
			t.Fatal(tc, got)
		}
		sel := got[0].CustomSelections()[1]
		info, ok := sel.Box().Info()
		if !ok || !sel.Matches(w.Block) || !sel.First() || !sel.Last() || sel.Rest().Valid() || info.Width != tc.width-14 || info.Height != tc.wantHeight {
			t.Fatal(tc, info, sel)
		}
	}
}

func warningDocument(t *testing.T, w *warningtest.Formatter, story string) (*content.PreparedSnapshot, *content.PreparationSession, *content.Fitter) {
	t.Helper()
	doc, err := content.Load(strings.NewReader(story), w.Options())
	if err != nil {
		t.Fatal(err)
	}
	p, s, err := content.Prepare(doc, &w.Backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f, err := content.NewFitter(p, s, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	return p, s, f
}

func TestResponsiveWarningDocumentFit(t *testing.T) {
	w := warningtest.New(t)
	p, s, f := warningDocument(t, w, "<body style='margin:0'>"+warningtest.Host+"</body>")
	key := w.Block.Capability()
	widths, err := f.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: 214, Containers: w}, &w.Backend)
	if err != nil || widths != (layout.IntrinsicWidths{MinContent: 134, MaxContent: 214}) || !slices.Equal(w.Calls, []warningtest.Call{{Key: key, Op: "measure", Width: 214}}) {
		t.Fatal(widths, w.Calls, err)
	}
	if _, err := f.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: 214}, &w.Backend); !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatal("retained measurement executor", err)
	}
	for _, tc := range []struct {
		width, height float32
		fits          bool
	}{
		{214, 49, false}, {214, 50, true}, {134, 69, false}, {134, 70, true}, {214, 0, true},
	} {
		w.Calls = nil
		got, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: tc.width, Height: tc.height, Complete: tc.height == 0, Containers: w}, &w.Backend)
		if err != nil || !slices.Contains(w.Calls, warningtest.Call{Key: key, Op: "compose", Width: tc.width - 14}) {
			t.Fatal(tc, w.Calls, err)
		}
		if tc.fits && (len(got) != 1 || !got[0].Complete()) || !tc.fits && len(got) != 0 {
			t.Fatal(tc, got)
		}
	}
}

func TestResponsiveWarningDocumentRetry(t *testing.T) {
	w := warningtest.New(t)
	p, s, f := warningDocument(t, w, "<body style='margin:0'><p style='margin:0'>A</p>"+warningtest.Host+"</body>")
	req := content.FitRequest{Width: 134, Height: 79, Containers: w}
	choices, err := content.Fit(t.Context(), p, s, f, req, &w.Backend)
	if err != nil || len(choices) != 1 || choices[0].Complete() {
		t.Fatal(choices, err)
	}
	from := choices[0].Continuation()
	resumed, err := content.NewFitterFrom(p, s, from)
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("formatter failed")
	for _, tc := range []struct {
		name     string
		executor layout.ContainerExecutor
		cause    error
	}{
		{"missing", nil, layout.ErrUnsupportedCapability},
		{"callback", w.Alter(func(layout.Box) (layout.Box, error) { return layout.Box{}, fault }), fault},
		{"invalid", w.Alter(func(layout.Box) (layout.Box, error) { return layout.Box{}, nil }), layout.ErrInvalidBox},
		{"width", w.Alter(func(b layout.Box) (layout.Box, error) { gap, _ := layout.EmptyBox(1, 0); return layout.HBox(b, gap) }), layout.ErrInvalidBox},
		{"copied payload", w.Alter(warningtest.StripGeometry), content.ErrUnsupportedBox},
		{"cuts", w.Alter(layout.WithVerticalBreaks), layout.ErrUnsupportedCapability},
		{"omitted", w.Alter(func(layout.Box) (layout.Box, error) { return layout.EmptyBox(200, 1) }), content.ErrIncompleteComposition},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, trial := range []struct {
				f    *content.Fitter
				from content.FitContinuation
			}{{f, content.FitContinuation{}}, {resumed, from}} {
				req := content.FitRequest{Width: 214, Height: 60, Continuation: trial.from, Containers: tc.executor}
				got, err := content.Fit(t.Context(), p, s, trial.f, req, &w.Backend)
				var detail *layout.ExtensionError
				if got != nil || !errors.Is(err, tc.cause) || !errors.As(err, &detail) || detail.Capability != w.Block.Capability() {
					t.Fatal(got, err)
				}
				req.Containers = w
				got, err = content.Fit(t.Context(), p, s, trial.f, req, &w.Backend)
				if err != nil || !slices.ContainsFunc(got, func(a content.FitAlternative) bool { return a.Complete() }) {
					t.Fatal(got, err)
				}
			}
		})
	}
}

type measurementProbe struct {
	*warningtest.Formatter
	measure func(context.Context, layout.Capability, layout.ContainerRequest) (layout.IntrinsicWidths, error)
}

func (m measurementProbe) MeasureContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return m.measure(ctx, key, q)
}

func TestResponsiveWarningMeasurementFailure(t *testing.T) {
	w := warningtest.New(t)
	p, s, f := warningDocument(t, w, warningtest.Host)
	type contextKey struct{}
	ctx := context.WithValue(t.Context(), contextKey{}, w)
	for _, cause := range []error{layout.ErrUnsupportedCapability, layout.ErrInvalidBox} {
		called := false
		executor := measurementProbe{w, func(call context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
			called = true
			if call.Value(contextKey{}) != w || key != w.Block.Capability() || q.Width != 134 {
				t.Fatal(key, q)
			}
			if cause == layout.ErrInvalidBox {
				return layout.IntrinsicWidths{MinContent: 100, MaxContent: 50}, nil
			}
			return layout.IntrinsicWidths{}, cause
		}}
		widths, err := f.MeasureIntrinsic(ctx, p, s, content.IntrinsicRequest{Width: 134, Containers: executor}, &w.Backend)
		var detail *layout.ExtensionError
		if !called || len(w.Calls) != 0 || widths != (layout.IntrinsicWidths{}) || !errors.Is(err, cause) || !errors.As(err, &detail) || detail.Capability != w.Block.Capability() {
			t.Fatal(widths, w.Calls, err)
		}
	}
}
