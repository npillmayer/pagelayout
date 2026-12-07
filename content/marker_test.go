package content

import (
	"errors"
	"image/color"
	"reflect"
	"sync"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestOutsideMarkerSnapshotsAndPolicy(t *testing.T) {
	d := loaded(t, `<body style="font-size:20px;color:red"><ul><li id="one"><span style="font-size:5px;color:blue">one</span><ul><li id="two">two<ul><li id="three">three</li></ul></li></ul></li></ul></body>`, LoadOptions{})
	tree := d.material.trees[1]
	if len(tree.markerOrder) != 3 {
		t.Fatal(tree.markerOrder)
	}
	for i, typ := range []layout.ListMarkerType{layout.ListMarkerDisc, layout.ListMarkerCircle, layout.ListMarkerSquare} {
		m := tree.markers[tree.markerOrder[i]]
		if m.Type != typ || m.Color != (color.NRGBA{R: 255, A: 255}) || m.FontSize != 20 || m.Metrics != (layout.MarkerMetrics{Width: 7, Height: 10, Baseline: 10, Gap: 10}) || m.Source.NodeID == 0 || m.Item.id == m.ID {
			t.Fatalf("source marker: %+v", m)
		}
		if typ != layout.ListMarkerCircle && m.Ink != (layout.Rect{Y: 1.5, W: 7, H: 7}) {
			t.Fatal(m.Ink)
		}
		if typ == layout.ListMarkerCircle && (m.Stroke != 1.2 || m.Ink.X != .6 || m.Ink.Y != 2.1) {
			t.Fatal(m)
		}
		service := markerService{d.Residual().Root}
		valid := layout.MarkerMeasureRequest{Marker: layout.MarkerOccurrence{ID: m.ID, Item: m.Item.id, Source: m.Source.NodeID, Type: m.Type, Position: layout.ListPositionOutside}, FontSizePx: 20}
		for _, corrupt := range []func(*layout.MarkerMeasureRequest){
			func(r *layout.MarkerMeasureRequest) { r.Marker.ID = 0 },
			func(r *layout.MarkerMeasureRequest) { r.Marker.Item = 0 },
			func(r *layout.MarkerMeasureRequest) { r.Marker.Source = 0 },
			func(r *layout.MarkerMeasureRequest) { r.Marker.Position = layout.ListPositionInside },
			func(r *layout.MarkerMeasureRequest) { r.FontSizePx++ },
		} {
			r := valid
			corrupt(&r)
			if _, err := service.MeasureMarker(r); !errors.Is(err, layout.ErrMarkerProtocol) {
				t.Fatal("foreign measurement request accepted", err)
			}
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 10 {
					v, err := service.MeasureMarker(layout.MarkerMeasureRequest{Marker: layout.MarkerOccurrence{ID: m.ID, Item: m.Item.id, Source: m.Source.NodeID, Type: m.Type, Position: layout.ListPositionOutside}, FontSizePx: 20})
					if err != nil || v != m.Metrics {
						t.Error(v, err)
					}
				}
			}()
		}
		wg.Wait()
	}
	for _, source := range []string{`<ul><li>x</li></ul>`, `<ul style="list-style:none"><li style="list-style:initial">x</li></ul>`, `<ul><li style="list-style:square!important;list-style:none">x</li></ul>`} {
		loaded(t, source, LoadOptions{})
	}
	p, s := prepared(t, d, &mockPreparer{})
	backend := testLayouter{flow: func(_ GroupHandle, r InlineLayoutRequest) (layout.InlineResult, error) {
		v := layout.InlineResult{Extent: layout.InlineExtent{W: r.Width, H: 20}}
		if r.FirstLine.Active {
			v.FirstLine = layout.FirstLineAnchor{Present: true, Baseline: 16, Bottom: 20}
		}
		return v, nil
	}}
	r, err := Layout(p, s, d.Residual().Root, 200, backend)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Markers()
	if len(before) != 3 {
		t.Fatal(before)
	}
	for _, m := range before {
		if m.Geometry.Rect.X != -17 || m.Geometry.Rect.Y != 6 {
			t.Fatal(m.Geometry)
		}
	}
	cause := errors.New("line target failed")
	failed, err := Layout(p, s, d.Residual().Root, 200, testLayouter{flow: func(GroupHandle, InlineLayoutRequest) (layout.InlineResult, error) {
		return layout.InlineResult{}, cause
	}})
	if failed != nil || !errors.Is(err, cause) || !reflect.DeepEqual(before, r.Markers()) {
		t.Fatal("failed target published output or invalidated retained markers", err)
	}
	if retry, err := Layout(p, s, d.Residual().Root, 200, backend); err != nil || !reflect.DeepEqual(before, retry.Markers()) {
		t.Fatal("target retry changed markers", err)
	}
	altered := r.Markers()
	altered[0].Marker.Color = color.NRGBA{}
	altered[0].Geometry.Rect.X = 999
	if !reflect.DeepEqual(before, r.Markers()) {
		t.Fatal("mutable marker output")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, r.Markers()) {
		t.Fatal("close changed output")
	}
}
