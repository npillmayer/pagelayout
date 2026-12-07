package paint

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type insideFixture struct{}
type insideHandle struct{}

func (*insideHandle) Release() error                       { return nil }
func (insideFixture) Preflight([]content.GroupInput) error { return nil }
func (insideFixture) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &insideHandle{}}, nil
}

type insideOutput struct{}

func (insideOutput) Clone() layout.FitPayload { return insideOutput{} }
func (insideOutput) LineCount() uint64        { return 1 }
func (insideFixture) MeasureGroup(context.Context, content.GroupHandle, content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	return layout.IntrinsicWidths{MinContent: 17, MaxContent: 17}, nil
}
func (insideFixture) FitGroup(_ context.Context, _ content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	m := r.Markers[0]
	a := layout.ParagraphAlternative{Complete: true, End: layout.ParagraphPosition{Step: 1}, Extent: layout.InlineExtent{W: 17, H: 20}, Markers: []layout.MarkerPlacement{{Marker: m.Marker.ID, X: 0, Y: 6}}, Output: insideOutput{}}
	if !yield(a) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}
func TestInsideDetachedParagraphPainting(t *testing.T) {
	d, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none"><div style="display:list-item;list-style:disc inside"></div></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := insideFixture{}
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	g := p.Groups()[0]
	scope, err := p.ParagraphChild(g.Owner, content.FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	fitter, err := content.NewFitterFrom(p, s, scope)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := content.Fit(t.Context(), p, s, fitter, content.FitRequest{Width: 17, Height: 20, Continuation: scope}, b)
	if err != nil || len(choices) != 1 {
		t.Fatal(err)
	}
	frag := choices[0].Fragment()
	s.Close()
	if _, found := frag.Selected(g.Owner); found {
		t.Fatal("fixture retained owner container")
	}
	var order []string
	w := &walker{ctx: t.Context(), decorations: Decorations{Marker: func(m content.PlacedMarker, r layout.Rect) error {
		if m.Marker.Group != g.Group || r != (layout.Rect{X: 1.25, Y: 8.5, W: 7, H: 10}) {
			t.Fatal(m, r)
		}
		order = append(order, "marker")
		return nil
	}}, paragraph: func(p Paragraph, enter func(content.Box) error) error {
		order = append(order, "paragraph")
		if p.PageX != 1.25 || p.PageY != 2.5 {
			t.Fatal(p)
		}
		return nil
	}}
	f := &fragmentWalk{walker: w, fragment: frag, frame: template.FrameInfo{ContentBox: layout.Rect{X: 1.25, Y: 2.5}}, geometry: map[layout.BoxID]layout.LayoutGeometry{}, markers: map[content.Box][]content.PlacedMarker{g.Group: frag.Markers()}}
	for run := 0; run < 2; run++ {
		order = nil
		if err := f.contents(frag.SelectedRoot()); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(order, []string{"marker", "paragraph"}) {
			t.Fatal(order)
		}
	}
}
