package content

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestComposeFragmentsCustomInterior(t *testing.T) {
	// A descendant extends 4px below the 20px interior. Its bounds must
	// travel with the padded wrapper without increasing the CSS advance.
	child, err := layout.EmptyBox(5, 5)
	if err != nil {
		t.Fatal(err)
	}
	panel, err := layout.Compose(layout.CompositionSpec{Width: 40, Height: 20,
		Children: []layout.Placement{{Box: child, Y: 19}}})
	if err != nil {
		t.Fatal(err)
	}
	const source = `<body><aside style="flow-into:lead">A</aside><div style="padding-top:3px"></div></body>`
	d := loaded(t, source, LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		return panel, src.Name == "div", nil
	}})
	p, s := prepared(t, d, &mockPreparer{})
	var parts []*FitFragment
	for _, root := range []Box{d.Branches("lead")[0].Root, d.Residual().Root} {
		f, err := NewFitter(p, s, root)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})[0].Fragment())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	before := parts[1].SelectedRoot()
	for _, height := range []float32{36, 37} {
		frame, err := ComposeFragments(100, height, parts)
		if err != nil {
			t.Fatal(err)
		}
		moved := frame.Fragments[1].SelectedRoot()
		wrapper := moved.Children()[0]
		parent, _ := moved.Container()
		host, _ := wrapper.Container()
		if wrapper.Interior() != panel || parent.Geometry.Content.Y+host.Geometry.Content.Y != 13 {
			t.Fatal("lost custom interior or translated its origin twice")
		}
		want := layout.Rect{Y: 10, W: 100, H: 27}
		if frame.Fits != (height == 37) || frame.Extent.H != 33 || frame.AllocationBounds.H != 37 ||
			frame.Fragments[1].AllocationBounds() != want || frame.Fragments[1].ContentBounds() != want {
			t.Fatalf("height %g: wrong composed bounds %+v, part %+v", height, frame, frame.Fragments[1].AllocationBounds())
		}
	}
	if root, _ := before.Container(); root.Geometry.Content.Y != 0 || before.Children()[0].Interior() != panel {
		t.Fatal("composition changed the original selection")
	}
}

func TestComposeFragmentsPreservesSnapshotsAndBounds(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><aside style="flow-into:notes;margin-bottom:10px;margin-right:10px">A</aside><aside style="flow-into:notes;margin-top:20px;margin-right:10px">B</aside></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	var parts []*FitFragment
	for _, b := range d.Branches("notes") {
		f, err := NewFitter(p, s, b.Root)
		if err != nil {
			t.Fatal(err)
		}
		choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Height: 40, DeferVerticalBounds: true}, neutralFitter{})
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, choices[0].Fragment())
	}
	before := parts[1].Geometry()
	selectedBefore := parts[1].SelectedRoot()
	paragraphBefore, ok := selectedBefore.Children()[0].Paragraph()
	if !ok || paragraphBefore.Y != 20 {
		t.Fatal("standalone selected paragraph")
	}
	a, err := ComposeFragments(100, 40, parts)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Fits || a.Extent.W != 100 || a.Extent.H != 40 || a.Fragments[1].Paragraphs()[0].Y != 30 || parts[1].Paragraphs()[0].Y != 20 || !reflect.DeepEqual(before, parts[1].Geometry()) {
		t.Fatal("composed geometry changed input")
	}
	short, err := ComposeFragments(100, 39, parts)
	if err != nil || short.Fits {
		t.Fatal(short, err)
	}
	if a.Fragments[1].Paragraphs()[0].ID != parts[1].Paragraphs()[0].ID {
		t.Fatal("recomposition lost occurrence identity")
	}
	selectedAfter := a.Fragments[1].SelectedRoot()
	paragraphAfter, ok := selectedAfter.Children()[0].Paragraph()
	containerAfter, containerOK := selectedAfter.Container()
	if !ok || !containerOK || paragraphAfter.ID != paragraphBefore.ID || paragraphAfter.Y != 30 || containerAfter.Geometry.Frame.Y != 30 {
		t.Fatal("selected view lost composed placement/identity")
	}
	if unchanged, _ := selectedBefore.Children()[0].Paragraph(); unchanged.Y != 20 {
		t.Fatal("existing handle followed later composition")
	}
	for _, bad := range []struct {
		w, h  float32
		parts []*FitFragment
	}{{float32(math.NaN()), 40, parts}, {100, -1, parts}, {100, 40, []*FitFragment{nil}}, {100, 40, []*FitFragment{parts[0], parts[0]}}} {
		if out, err := ComposeFragments(bad.w, bad.h, bad.parts); !errors.Is(err, ErrPreparationProtocol) || len(out.Fragments) != 0 {
			t.Fatal(out, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := ComposeFragments(100, 40, a.Fragments)
	if err != nil || !again.Fits || !reflect.DeepEqual(again.Fragments[1].Geometry(), a.Fragments[1].Geometry()) {
		t.Fatal("closed-session recompose", err)
	}
	// PageFrame.Fragments likewise exposes caller-owned wrappers. Overwriting
	// one must not retarget handles obtained from it before the assignment.
	*a.Fragments[1] = *parts[0]
	if retained, _ := selectedAfter.Children()[0].Paragraph(); !reflect.DeepEqual(retained, paragraphAfter) {
		t.Fatal("selected handle followed overwritten composed wrapper")
	}
}
