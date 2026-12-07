package typography

import (
	"context"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

const insideWords = `<span style="font-size:24px">aa</span><span style="font-size:8px"> </span><span style="font-size:24px">aa</span>`

func TestInsideNumericAndDetachedContinuation(t *testing.T) {
	b, svc := testBackend(t)
	d := load(t, `<body style="font-size:20px;hyphens:none"><div style="display:list-item;list-style:disc inside">`+insideWords+`</div></body>`)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g := p.Groups()[0]
	input, _ := p.Input(g.Group)
	if input.Text != "aa aa" || len(input.Markers) != 1 || len(input.Occurrences) != 0 {
		t.Fatal(input)
	}
	w, err := MeasureIntrinsic(p, s, g.Owner, layout.ResolveContext{})
	if err != nil || w != (layout.IntrinsicWidths{MinContent: 24, MaxContent: 69}) {
		t.Fatal(w, err)
	}
	scope, err := p.ParagraphChild(g.Owner, content.FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	fitter, err := content.NewFitterFrom(p, s, scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, wh := range [][2]float32{{16, 100}, {17, 19}} {
		a := fitted(t, p, s, fitter, fitRequest(wh[0], wh[1], scope))
		if len(a) != 0 {
			t.Fatal("illegal finite fit", wh, a)
		}
	}
	a := fitted(t, p, s, fitter, fitRequest(17, 20, scope))
	if len(a) != 1 || a[0].Complete() {
		t.Fatal("marker-only prefix", a)
	}
	first := a[0].Fragment()
	fg, _ := first.Group(first.Groups()[0])
	markers := a[0].css.Fragment().Markers()
	if len(markers) != 1 || len(fg.Coverage) != 0 || fg.Info.To.Offset != 0 || fg.Info.To.NextKnot != 1 || fg.Info.Height != 15 || len(fg.Paragraph.GeneratedPlacements()) != 1 {
		t.Fatal(markers, fg)
	}
	if markers[0].Geometry.RelativeTo != 0 || markers[0].Geometry.Rect != (layout.Rect{X: 0, Y: 6, W: 7, H: 10}) {
		t.Fatal(markers)
	}
	before := append([]content.PlacedMarker(nil), markers...)
	for _, width := range []float32{52, 100} {
		w, err := fitter.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: width, Continuation: a[0].Continuation()}, FittingAdapter())
		if err != nil || w != (layout.IntrinsicWidths{MinContent: 24, MaxContent: 52}) {
			t.Fatal("suffix intrinsic", w, err)
		}
	}
	tail := fitted(t, p, s, fitter, fitRequest(52, 24, a[0].Continuation()))
	if len(tail) == 0 || !tail[0].Complete() || len(tail[0].css.Fragment().Markers()) != 0 {
		t.Fatal("suffix marker repeated", tail)
	}
	group, _ := tail[0].Fragment().Group(tail[0].Fragment().Groups()[0])
	if group.Info.From.Offset != 0 || group.Info.From.NextKnot != 1 || group.Info.To.Offset != 5 {
		t.Fatal(group.Info)
	}
	if !reflect.DeepEqual(before, a[0].css.Fragment().Markers()) || svc.created != 1 {
		t.Fatal("retained prefix/service mutation")
	}
	// The exact opaque checkpoint must attest the marker prefix, independently of text offset.
	var cp *fitCheckpoint
	var req content.GroupFitRequest
	m := input.Markers[0]
	item, _ := m.Item.Info()
	req = content.GroupFitRequest{Group: g.Group, Owner: g.Owner, Width: 17, Height: 20, Used: usedView{}, Markers: []layout.InlineMarker{{Marker: layout.MarkerOccurrence{ID: m.ID, Item: item.ID, Source: m.Source.NodeID, Type: m.Type, Position: m.Position}, Metrics: m.Metrics}}}
	err = s.WithGroup(p, g.Group, g.Owner, func(h content.GroupHandle) error {
		_, err := (fitInvocation{breaker: paragraph.FirstFit}).FitGroup(context.Background(), h, req, func(a layout.ParagraphAlternative) bool {
			if a.Checkpoint != nil {
				cp = a.Checkpoint.(*fitCheckpoint)
			}
			return true
		})
		return err
	})
	if err != nil || cp == nil {
		t.Fatal(err)
	}
	for _, ids := range [][]layout.BoxID{nil, {m.ID, m.ID}, {m.ID + 1}} {
		if err := validateMarkers(input, nil, ids, cp.markers); err == nil {
			t.Fatal("accepted foreign consumed marker", ids)
		}
	}
}
func TestInsideEmptyAndBlockFirst(t *testing.T) {
	for _, body := range []string{"", `<p>child</p>`} {
		b, _ := testBackend(t)
		d := load(t, `<body style="font-size:20px;hyphens:none"><div style="display:list-item;list-style:circle inside">`+body+`</div></body>`)
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		g := p.Groups()[0]
		in, _ := p.Input(g.Group)
		if in.Text != "" || len(in.Markers) != 1 {
			t.Fatal(in)
		}
		if body == "" {
			w, err := MeasureIntrinsic(p, s, g.Owner, layout.ResolveContext{})
			if err != nil || w != (layout.IntrinsicWidths{MinContent: 17, MaxContent: 17}) {
				t.Fatal(w, err)
			}
		}
		r, err := Layout(p, s, d.Residual().Root, LayoutRequest{100, paragraph.FirstFit})
		if err != nil {
			t.Fatal(err)
		}
		v, _ := r.Group(g.Group)
		if len(v.Paragraph.VList.Lines()) != 1 || v.Paragraph.VList.Lines()[0].Height != 15 || len(r.Markers()) != 1 {
			t.Fatal(v, r.Markers())
		}
		if body != "" {
			last, _ := r.Group(p.Groups()[1].Group)
			if len(last.Input.Markers) != 0 || last.Input.Text != "child" {
				t.Fatal(last.Input)
			}
		}
	}
}
