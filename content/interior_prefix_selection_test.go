package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Moving a section must preserve the heading's own source and resolve
// its coordinates through the authored section in the same fragment.
func TestInteriorPrefixFrameComposition(t *testing.T) {
	source := strings.Replace(interiorFitSource("456"), "<section ",
		`<aside style="flow-into:lead">L</aside><section id="warning" `, 1)
	d := loaded(t, source, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	root := d.Residual().Root
	host := interiorChildren(t, p, root)[1]
	prefix, ok := p.Prefix(host.Root())
	if !ok {
		t.Fatal("missing heading")
	}
	in := bindTestPrefix(t, p, host, layout.ParagraphKeep{Start: 0, End: 2})
	main, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil {
		t.Fatal(err)
	}
	lead, err := NewFitter(p, s, d.Branches("lead")[0].Root)
	if err != nil {
		t.Fatal(err)
	}
	var parts []*FitFragment
	for _, fitter := range []*Fitter{lead, main} {
		req := FitRequest{Width: 100, Height: 33}
		parts = append(parts, selectedFit(t, p, s, fitter, req, neutralFitter{})[0].Fragment())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, height := range []float32{42, 43} {
		frame, err := ComposeFragments(100, height, parts)
		if err != nil || frame.Fits != (height == 43) || frame.Extent.H != 43 {
			t.Fatalf("height %g: expected a 10px lead and a 33px opening: %+v, %v", height, frame, err)
		}
		moved := frame.Fragments[1]
		section, ok := moved.Selected(host.Root())
		if !ok || len(section.Children()) != 2 || section.Children()[0].Box() != prefix.Root() {
			t.Fatal("expected the generated heading followed by P1")
		}
		h := moved.Paragraphs()[1]
		if h.Owner != prefix.Root() || h.X != 3 || h.Y != 23 || parts[1].Paragraphs()[1].Y != 13 {
			t.Fatal("wrong heading placement or changed original selection", h)
		}
	}

	// A missing parent must not silently place the heading at the origin.
	broken := *parts[1]
	broken.geometry = parts[1].Geometry()
	delete(broken.geometry, host.Root())
	if frame, err := ComposeFragments(100, 43, []*FitFragment{&broken}); !errors.Is(err, ErrPreparationProtocol) || len(frame.Fragments) != 0 {
		t.Fatal("accepted an incomplete coordinate chain", err)
	}
	broken.geometry = parts[1].Geometry()
	g := broken.geometry[host.Root()]
	g.RelativeTo = prefix.Root().id
	broken.geometry[host.Root()] = g
	if frame, err := ComposeFragments(100, 43, []*FitFragment{&broken}); !errors.Is(err, ErrPreparationProtocol) || len(frame.Fragments) != 0 {
		t.Fatal("accepted a cycle between the section and its heading", err)
	}
}

func TestInteriorPrefixFrozenSelection(t *testing.T) {
	x := newPrefixTrial(t)
	first := x.fit(t, x.f, FitContinuation{}, 43, "AH12", "AH1", "A")[0]
	from := first.Continuation()
	last := x.fit(t, x.rebound(t, from), from, 53, "3456B", "3456", "345", "34", "3")[0]
	heading, err := NewFitter(x.p, x.s, x.h.Owner)
	if err != nil {
		t.Fatal(err)
	}
	h := selectedFit(t, x.p, x.s, heading, FitRequest{Width: 94, Complete: true}, neutralFitter{})[0]
	d := x.p.Document()
	other, session := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	foreign, _ := other.Prefix(x.host)
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Close(); err != nil {
		t.Fatal(err)
	}

	groups := x.p.Groups()
	input, _ := x.p.Input(x.h.Group)
	foreignGroup := other.Groups()[5].Group
	var boxes []layout.Box
	for _, tc := range []struct {
		choice  FitAlternative
		groups  []GroupInfo
		section []Box
	}{
		{first, []GroupInfo{groups[0], x.h, x.p1, x.p2}, []Box{x.h.Owner, x.p1.Owner, x.p2.Owner}},
		{last, []GroupInfo{x.p2, x.p3, groups[4]}, []Box{x.p2.Owner, x.p3.Owner}},
	} {
		native := tc.choice.Fragment()
		var owners []Box
		section, ok := native.Selected(x.host)
		if !ok {
			t.Fatal("lost the section")
		}
		for _, child := range section.Children() {
			owners = append(owners, child.Box())
		}
		if !slices.Equal(owners, tc.section) {
			t.Fatalf("selected owners %v, want %v", owners, tc.section)
		}
		for _, b := range []Box{x.h.Owner, x.h.Group} {
			if _, ok := native.Selected(b); ok != (tc.choice.Fragment() == first.Fragment()) {
				t.Fatal("heading must occur only in the opening", b)
			}
		}
		for _, b := range []Box{foreign.Root(), foreignGroup, input.TextSources[0].Box} {
			if _, ok := native.Selected(b); ok {
				t.Fatal("selected a foreign occurrence or text leaf", b)
			}
		}
		box, err := tc.choice.Box()
		if err != nil {
			t.Fatal(err)
		}
		boxes = append(boxes, box)
		detached, err := BoxFragment(box)
		if err != nil || detached == nil {
			t.Fatal("missing detached selection", err)
		}
		checkPrefixSelection(t, native, native, tc.groups)
		checkPrefixSelection(t, detached, native, tc.groups)
	}
	// The heading is qualified by its own source. Its coordinate parent
	// is the authored section, whose content starts below A and the top edge.
	g := first.Fragment().Geometry()[x.h.Owner]
	para := first.Fragment().Paragraphs()[1]
	if g.RelativeTo != x.host.id || x.h.Owner.SourceIdentity().Scope() == x.host.SourceIdentity().Scope() ||
		para.X != 3 || para.Y != 13 || first.Fragment().UsedValues()[x.h.Owner].ContentWidth != 94 {
		t.Fatal("wrong cross-source heading placement", g, para)
	}
	facts, err := boxes[0].Attachment()
	if err != nil || !slices.Contains(facts.Allocations, layout.RetainedAllocation{
		Source: x.h.Owner.SourceIdentity(), Bounds: g.Frame, X: 3, Y: 13,
	}) {
		t.Fatal("detached heading allocation lost its coordinate parent", err)
	}
	joined, err := layout.VBox(boxes...)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBox(joined); err != nil {
		t.Fatal("successive fragments must have disjoint source claims", err)
	}
	headingBox, err := h.Box()
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := layout.VBox(joined, headingBox)
	if err != nil {
		t.Fatal(err)
	}
	var conflict *CoverageError
	if err := ValidateBox(repeated); !errors.As(err, &conflict) || conflict.Source != x.h.Owner.SourceIdentity() {
		t.Fatal("missing structural claim for the generated owner", err)
	}
}

// Walk the inspection graph independently of the flat paragraph inventory.
// Detached handles preserve qualified source facts, never the source tree.
func checkPrefixSelection(t *testing.T, f, native *FitFragment, want []GroupInfo) {
	t.Helper()
	var walked []FitParagraph
	var walk func(SelectedBox)
	walk = func(node SelectedBox) {
		b := node.Box()
		if _, ok := f.Selected(b); !ok || f != native && b.node() != nil {
			t.Fatal("invalid selection or retained live tree", b)
		}
		if p, ok := node.Paragraph(); ok {
			walked = append(walked, p)
		}
		for _, child := range node.Children() {
			walk(child)
		}
	}
	walk(f.SelectedRoot())
	if len(walked) != len(want) || !reflect.DeepEqual(walked, f.Paragraphs()) {
		t.Fatal("selection traversal and flat paragraph order disagree")
	}
	original := native.Paragraphs()
	for i, p := range walked {
		if p.Group.SourceIdentity() != want[i].Group.SourceIdentity() || p.Owner.SourceIdentity() != want[i].Owner.SourceIdentity() ||
			p.ID != original[i].ID || p.X != original[i].X || p.Y != original[i].Y || p.From != original[i].From || p.To != original[i].To {
			t.Fatal("wrong source, occurrence or placement", i, p)
		}
	}
	geometry := make(map[layout.BoxSourceRef]layout.LayoutGeometry)
	for b, g := range native.Geometry() {
		geometry[b.SourceIdentity()] = g
	}
	for b, g := range f.Geometry() {
		ref := b.SourceIdentity()
		if expected, ok := geometry[ref]; !ok || expected != g {
			t.Fatal("changed geometry", ref)
		}
		delete(geometry, ref)
	}
	if len(geometry) != 0 {
		t.Fatal("missing geometry", geometry)
	}
}
