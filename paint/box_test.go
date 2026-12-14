package paint_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
)

type boxMarkerBackend struct{ backend }

func (b boxMarkerBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.backend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		if r.FirstLine.Active {
			baseline := max(float32(8), r.FirstLine.Above)
			bottom := max(float32(10), baseline+r.FirstLine.Below)
			a.FirstLine = layout.FirstLineAnchor{Present: true, Baseline: baseline, Bottom: bottom}
			a.Extent.H = max(a.Extent.H, bottom)
			a.AllowsMarginCollapse = false
		}
		return yield(a)
	})
}

func finishedHTML(t *testing.T, source string, width float32, opts content.LoadOptions) layout.Box {
	t.Helper()
	doc, err := content.Load(strings.NewReader(source), opts)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	fitter, err := content.NewFitter(prepared, session, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := content.Fit(t.Context(), prepared, session, fitter, content.FitRequest{Width: width, Complete: true}, boxMarkerBackend{})
	if err != nil {
		t.Fatal(err)
	}
	var box layout.Box
	for _, a := range choices {
		if a.Complete() {
			box, err = a.Box()
			break
		}
	}
	if err != nil || !box.Valid() {
		t.Fatal(box, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	return box
}

func TestFinishedBoxRetainsOutsideMarker(t *testing.T) {
	box := finishedHTML(t, `<body style="hyphens:none"><ul style="padding-left:20px;list-style-type:disc;list-style-position:outside"><li>A</li></ul></body>`, 100, content.LoadOptions{})
	fragment, err := content.BoxFragment(box)
	if err != nil || len(fragment.Markers()) != 1 {
		t.Fatal(fragment, err)
	}
	spacer, _ := layout.HSpace(12)
	panel, _ := layout.HBox(spacer, box)
	output := 0
	d := paint.Decorations{Box: func(content.FitContainer, layout.Rect) error { output++; return nil }}
	paragraph := func(p paint.Paragraph, _ func(content.Box) error) error {
		output++
		if !p.Occurrence.Valid() || len(p.Occurrence.Path()) != 1 || p.Occurrence.Path()[0] != 1 {
			t.Fatal("paragraph occurrence", p.Occurrence.Path())
		}
		return nil
	}
	if err := paint.WalkBox(t.Context(), panel, 3, 5, d, paragraph); !errors.Is(err, paint.ErrInvalidRequest) || output != 0 {
		t.Fatal("missing marker callback", err, output)
	}
	markers := 0
	d.Marker = func(m content.PlacedMarker, r layout.Rect) error {
		markers++
		if !m.Marker.Item.Valid() || m.Marker.Item.SourceIdentity() != fragment.Markers()[0].Marker.Item.SourceIdentity() || r.W <= 0 || r.H <= 0 {
			t.Fatal("marker facts", m, r)
		}
		return nil
	}
	if err := paint.WalkBox(t.Context(), panel, 3, 5, d, paragraph); err != nil || markers != 1 || output == 0 {
		t.Fatal("retained marker", err, markers, output)
	}
}
