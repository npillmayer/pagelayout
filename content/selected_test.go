package content

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func selectedFit(t *testing.T, p *PreparedSnapshot, s *PreparationSession, f *Fitter, r FitRequest, backend GroupFitter) []FitAlternative {
	t.Helper()
	all, err := Fit(t.Context(), p, s, f, r, backend)
	if err != nil || len(all) == 0 {
		t.Fatalf("fit: %d alternatives, %v", len(all), err)
	}
	return all
}

func TestSelectedCustomInteriors(t *testing.T) {
	image, err := NewImageBox(ImageSpec{Name: "chart", Width: 40, Height: 20, Output: &neutralFitPayload{text: []byte("sales")}})
	if err != nil {
		t.Fatal(err)
	}
	spacer, err := layout.EmptyBox(30, 10)
	if err != nil {
		t.Fatal(err)
	}
	d := loaded(t, `<body><div></div><section></section></body>`, LoadOptions{
		ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
			switch src.Name {
			case "div":
				return image, true, nil
			case "section":
				return spacer, true, nil
			}
			return layout.Box{}, false, nil
		},
	})
	p, s := prepared(t, d, &mockPreparer{})
	f, err := NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	options := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 30, IncludeEmpty: true}, neutralFitter{})
	if len(options) != 3 || !options[0].Complete() || options[1].Complete() || options[2].Progress() {
		t.Fatal("expected a full selection, a prefix and an empty alternative")
	}
	full, prefix, empty := options[0].Fragment(), options[1].Fragment(), options[2].Fragment()
	suffix := selectedFit(t, p, s, f, FitRequest{Width: 80, Height: 10, Continuation: options[1].Continuation()}, neutralFitter{})[0].Fragment()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	children := full.SelectedRoot().Children()
	if len(children) != 2 || children[0].Interior() != image || children[1].Interior() != spacer {
		t.Fatal("lost the association between wrappers and finished interiors")
	}
	if full.SelectedRoot().Interior().Valid() || empty.SelectedRoot().Interior().Valid() {
		t.Fatal("ordinary or unselected container has an interior")
	}
	for i, fragment := range []*FitFragment{prefix, suffix} {
		node, ok := fragment.Selected(children[i].Box())
		if !ok || node.Interior() != children[i].Interior() || len(node.Children()) != 0 {
			t.Fatalf("fragment %d lost its selected custom leaf", i)
		}
		if other, ok := fragment.Selected(children[1-i].Box()); ok || other.Interior().Valid() {
			t.Fatalf("fragment %d exposed the other wrapper", i)
		}
	}
	// Detaching the selection replaces the wrapper's source handle while
	// preserving the finished image and its claim on the generated source.
	box, err := options[0].Box()
	if err != nil {
		t.Fatal(err)
	}
	detached, err := BoxFragment(box)
	if err != nil || detached == nil {
		t.Fatal(detached, err)
	}
	chart := detached.SelectedRoot().Children()[0]
	if chart.Box().node() != nil || chart.Box().SourceIdentity() != children[0].Box().SourceIdentity() || chart.Interior() != image {
		t.Fatal("detached custom interior retained a source tree or lost its association")
	}
	for _, pair := range [][]layout.Box{{box, image}, {image, box}} {
		duplicate, err := layout.HBox(pair...)
		if err != nil {
			t.Fatal(err)
		}
		var conflict *CoverageError
		if err := ValidateBox(duplicate); !errors.As(err, &conflict) || !slices.Equal(conflict.Path, []int{1}) {
			t.Fatal("detaching lost the image claim or its placement", err)
		}
	}
	// A selected handle survives replacement of the caller's fragment wrapper.
	*full = FitFragment{}
	got, ok, err := BoxImage(children[0].Interior())
	if err != nil || !ok || string(got.Output.(*neutralFitPayload).text) != "sales" {
		t.Fatal("lost frozen image", got, err)
	}
}

func TestSelectedBoxContinuedContainer(t *testing.T) {
	const source = `<body><section style="flow-into:article;padding:4px;border:2px solid #123456">A<span>B</span></section><aside style="flow-into:notes">C</aside></body>`
	d := loaded(t, source, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Branches("article")[0].Root
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	first := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 16}, neutralFitter{})[0]
	last := selectedFit(t, p, s, f, FitRequest{Width: 80, Height: 16, Continuation: first.Continuation()}, neutralFitter{})[0]
	if first.Complete() || !last.Complete() {
		t.Fatal("fixture did not split across receivers")
	}
	var ids []FragmentID
	for i, a := range []FitAlternative{first, last} {
		fragment := a.Fragment()
		selected := fragment.SelectedRoot()
		lookup, ok := fragment.Selected(root)
		if !selected.Valid() || !ok || selected.Box() != root || lookup.Box() != root {
			t.Fatal("selected root lost source identity")
		}
		c, ok := selected.Container()
		if !ok || c.Box != root || c != fragment.Containers()[0] || c.First != (i == 0) || c.Last != (i == 1) {
			t.Fatalf("receiver %d container: %+v", i, c)
		}
		if c.Edges.Border.Left != 2 || c.Edges.Padding.Right != 4 || c.Paint.Borders[0].Color.R != 0x12 {
			t.Fatal("side edges/source paint lost", c)
		}
		wantTop, wantBottom := float32(6), float32(0)
		if i == 1 {
			wantTop, wantBottom = 0, 6
		}
		if c.Edges.Border.Top+c.Edges.Padding.Top != wantTop || c.Edges.Border.Bottom+c.Edges.Padding.Bottom != wantBottom {
			t.Fatal("crossed edges restored", c.Edges)
		}
		if _, ok := selected.Paragraph(); ok {
			t.Fatal("container returned paragraph")
		}
		children := selected.Children()
		if len(children) != 1 {
			t.Fatalf("paragraph children: %d", len(children))
		}
		group := children[0]
		para, ok := group.Paragraph()
		if !ok || para.Group != group.Box() || para.Owner != root || para.ParentAtomic.Valid() || !para.ID.Valid() || para.X != 6 || para.Y != wantTop {
			t.Fatal("paragraph ownership/coordinates", para)
		}
		if !reflect.DeepEqual(para, fragment.Paragraphs()[0]) || string(para.Output.(*neutralFitPayload).text) != []string{"A", "B"}[i] {
			t.Fatal("different selected paragraph")
		}
		ids = append(ids, para.ID)
		if _, ok := group.Container(); ok || len(group.Children()) != 0 {
			t.Fatal("ordinary inline material escaped paragraph")
		}
		// Neither mutable inspection results nor replacing the public fragment
		// wrapper may alter handles already returned by either entry point.
		children[0] = SelectedBox{}
		c.Edges.Border.Left = 900
		para.Output.(*neutralFitPayload).text[0] = '?'
		for _, n := range root.owner.trees[root.tree].nodes {
			if n.Box == layout.BoxInline || n.Box == layout.BoxText {
				if b, ok := fragment.Selected(Box{root.owner, root.tree, n.BoxID}); ok || b.Valid() {
					t.Fatal("ordinary span/text became inspection node")
				}
			}
		}
		foreign := loaded(t, source, LoadOptions{}).Branches("article")[0].Root
		for _, box := range []Box{{}, foreign, d.Branches("notes")[0].Root} {
			if got, ok := fragment.Selected(box); ok || got.Valid() {
				t.Fatal("foreign or invalid box selected")
			}
		}
		*fragment = FitFragment{}
		if again, ok := lookup.Container(); !ok || again.Edges.Border.Left != 2 {
			t.Fatal("lookup followed caller's wrapper or returned writable edges")
		}
		if again, ok := selected.Children()[0].Paragraph(); !ok || again.ID != ids[i] || string(again.Output.(*neutralFitPayload).text) != []string{"A", "B"}[i] {
			t.Fatal("retained selection/payload changed")
		}
	}
	if ids[0] == ids[1] {
		t.Fatal("continued group reused occurrence identity")
	}
}

func TestSelectedBoxFittedSubtree(t *testing.T) {
	d := loaded(t, `<body><p>first</p><p>second</p></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	groups := d.Groups(d.Residual().Tree)
	root := groups[1].Owner
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	fragment := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 100}, neutralFitter{})[0].Fragment()
	if fragment.SelectedRoot().Box() != root {
		t.Fatal("selected root widened to source tree")
	}
	for _, excluded := range []Box{d.Residual().Root, groups[0].Owner, groups[0].Group} {
		if got, ok := fragment.Selected(excluded); ok || got.Valid() {
			t.Fatal("box outside fitted subtree selected")
		}
	}
}

// A neutral fixture backend places one atomic per line at a nonzero offset.
// Non-atomic text takes ten pixels, empty groups take zero. No glyph behavior
// is modeled here; the test exercises selected structural output only.
type selectedAtomicFitter struct{ neutralFitter }

func (selectedAtomicFitter) FitGroup(_ context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	input := h.(*mockGroupHandle).input
	if len(r.Atomics) == 0 {
		height := float32(0)
		if len(input.Text) > 0 {
			height = 10
		}
		if !yield(layout.ParagraphAlternative{End: layout.ParagraphPosition{Offset: uint64(len(input.Text))}, Complete: true,
			Extent: layout.InlineExtent{H: height}, Output: &neutralFitPayload{text: []byte(input.Text)}}) {
			return layout.FitStopped, nil
		}
		return layout.FitExhausted, nil
	}
	var placements []layout.AtomicPlacement
	var width, height float32
	for i, atom := range r.Atomics {
		if atom.Consumed {
			continue
		}
		placements = append(placements, layout.AtomicPlacement{BoxID: atom.BoxID, X: 5, Y: height + 3})
		height += 3 + atom.BorderHeight
		width = max(width, 5+atom.BorderWidth)
		end, complete := input.Occurrences[i].End, i == len(r.Atomics)-1
		if complete {
			end = uint64(len(input.Text))
		}
		a := layout.ParagraphAlternative{End: layout.ParagraphPosition{Offset: end}, Complete: complete,
			Extent: layout.InlineExtent{W: width, H: height}, Atomics: placements,
			Output: &neutralFitPayload{text: []byte(input.Text[r.From.Offset:end])}}
		if !complete {
			a.Checkpoint = &neutralFitPayload{end: end}
		}
		if !yield(a) {
			return layout.FitStopped, nil
		}
	}
	return layout.FitExhausted, nil
}

func TestSelectedBoxAtomicInteriorsAndCoordinates(t *testing.T) {
	d := loaded(t, `<body><section style="flow-into:article;padding:4px;border:2px solid black"><span><span style="display:inline-block;width:30px;padding:3px;border:1px solid red"><p style="margin:5px 0;padding:1px;border:1px solid blue">First</p></span></span><span style="display:inline-block;width:50%;padding:3px;border:1px solid red"><p style="margin:5px 0;padding:1px;border:1px solid blue">Second<span style="display:inline-block;width:8px">nested</span></p></span></section></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Branches("article")[0].Root
	groups := d.Groups(root.tree)
	if len(groups) != 4 || len(groups[0].Atomics) != 2 || len(groups[2].Atomics) != 1 {
		t.Fatal("unexpected fixture structure", groups)
	}
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	all := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 1000}, selectedAtomicFitter{})
	fullAtoms := all[0].Fragment().SelectedRoot().Children()[0].Children()
	if !all[0].Complete() || len(fullAtoms) != 2 || fullAtoms[0].Box() != groups[0].Atomics[0] || fullAtoms[1].Box() != groups[0].Atomics[1] {
		t.Fatal("immediate atomic order changed or nested atomic flattened")
	}
	var first FitAlternative
	for _, a := range all {
		if _, ok := a.Fragment().Selected(groups[0].Atomics[0]); !ok {
			continue
		}
		if _, ok := a.Fragment().Selected(groups[0].Atomics[1]); !ok {
			first = a
			break
		}
	}
	if first.Fragment() == nil || first.Complete() {
		t.Fatal("no prefix containing only the first atomic")
	}
	last := selectedFit(t, p, s, f, FitRequest{Width: 80, Height: 1000, Continuation: first.Continuation()}, selectedAtomicFitter{})[0]
	if !last.Complete() {
		t.Fatal("suffix did not complete")
	}
	// Closing execution must not affect structural inspection or frozen output.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for i, a := range []FitAlternative{first, last} {
		fragment := a.Fragment()
		outer := fragment.SelectedRoot().Children()[0]
		atoms := outer.Children()
		if len(atoms) != 1 || atoms[0].Box() != groups[0].Atomics[i] {
			t.Fatal("unselected atomic leaked, or inline wrapper retained")
		}
		if absent, ok := fragment.Selected(groups[0].Atomics[1-i]); ok || absent.Valid() {
			t.Fatal("atomic from other receiver selected")
		}
		innerGroup := groups[i+1]
		if _, ok := fragment.Selected(groups[2-i].Group); ok {
			t.Fatal("atomic interior from other receiver selected")
		}
		atom, ok := atoms[0].Container()
		if !ok || !atom.First || !atom.Last || atom.Edges.Border.Top != 1 || atom.Edges.Padding.Top != 3 || atom.Paint.Borders[0].Color.R != 255 {
			t.Fatal("atomic lost complete edges/paint", atom)
		}
		for _, c := range fragment.Containers() {
			if c.Box == atom.Box || c.Box == innerGroup.Owner {
				t.Fatal("fixture must exercise containers absent from crossing list")
			}
		}
		innerBlocks := atoms[0].Children()
		if len(innerBlocks) != 1 || innerBlocks[0].Box() != innerGroup.Owner {
			t.Fatal("explicit inner paragraph block omitted")
		}
		block, ok := innerBlocks[0].Container()
		if !ok || !block.First || !block.Last || block.Edges.Border.Top != 1 || block.Edges.Padding.Top != 1 || block.Paint.Borders[0].Color.B != 255 {
			t.Fatal("interior block lost edges/paint", block)
		}
		inner := innerBlocks[0].Children()
		if len(inner) != 1 || inner[0].Box() != innerGroup.Group {
			t.Fatal("inner group omitted")
		}
		paragraph, ok := inner[0].Paragraph()
		if !ok || !paragraph.Complete || paragraph.Owner != block.Box || paragraph.ParentAtomic != atom.Box || paragraph.Group != innerGroup.Group {
			t.Fatal("interior ownership", paragraph)
		}
		// Inspection parent of the atomic is a group, but its coordinate parent
		// is the outer container. All rectangles use parent-content coordinates.
		container, _ := fragment.SelectedRoot().Container()
		wantY := float32(20)
		if i == 1 {
			wantY = 14 // continuation omits only the outer container's top edge
		}
		if atom.Geometry.RelativeTo != root.id || atom.Geometry.Frame.X != 5 || atom.Geometry.Frame.Y != 3 || block.Geometry.RelativeTo != atom.Box.id || block.Geometry.Content.X != 2 || block.Geometry.Content.Y != 7 {
			t.Fatal("parent-content geometry", atom.Geometry, block.Geometry)
		}
		if paragraph.X != 17 || paragraph.Y != wantY || paragraph.X != container.Geometry.Content.X+atom.Geometry.Content.X+block.Geometry.Content.X || paragraph.Y != container.Geometry.Content.Y+atom.Geometry.Content.Y+block.Geometry.Content.Y {
			t.Fatal("receiver-relative paragraph origin", paragraph.X, paragraph.Y)
		}
		if i == 0 && len(inner[0].Children()) != 0 {
			t.Fatal("text exposed as children")
		}
		if i == 1 {
			nested := inner[0].Children()
			if len(nested) != 1 || nested[0].Box() != groups[2].Atomics[0] || nested[0].Children()[0].Box() != groups[3].Group {
				t.Fatal("nested atomic flattened or lost")
			}
		}
	}
}

func TestSelectedBoxEmptyAndAnonymousMaterial(t *testing.T) {
	var nilFragment *FitFragment
	for _, fragment := range []*FitFragment{nilFragment, {}} {
		invalid := fragment.SelectedRoot()
		if invalid.Valid() || invalid.Box().Valid() || len(invalid.Children()) != 0 {
			t.Fatal("zero fragment selected material")
		}
		if _, ok := invalid.Container(); ok {
			t.Fatal("invalid container")
		}
		if _, ok := invalid.Paragraph(); ok {
			t.Fatal("invalid paragraph")
		}
		if got, ok := fragment.Selected(Box{}); ok || got.Valid() {
			t.Fatal("invalid lookup")
		}
	}
	for _, tc := range []struct {
		source     string
		atomic     bool
		atomicSize float32
	}{
		{source: `<body><section style="flow-into:article"></section></body>`},
		{source: `<body><section style="flow-into:article"><span style="display:inline-block;width:0"></span></section></body>`, atomic: true},
		{source: `<body><section style="flow-into:article"><span style="display:inline-block;width:0;border:1px solid blue"></span></section></body>`, atomic: true, atomicSize: 2},
		{source: `<body><section style="flow-into:article">before<div>middle</div>after</section></body>`},
	} {
		d := loaded(t, tc.source, LoadOptions{})
		p, s := prepared(t, d, &mockPreparer{})
		root := d.Branches("article")[0].Root
		f, err := NewFitter(p, s, root)
		if err != nil {
			t.Fatal(err)
		}
		all := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 100, IncludeEmpty: true}, selectedAtomicFitter{})
		complete, empty := all[0], all[len(all)-1]
		if !complete.Complete() || !complete.Progress() || !complete.Fragment().SelectedRoot().Valid() || empty.Progress() || empty.Fragment().SelectedRoot().Valid() || empty.Fragment().Root() != root {
			t.Fatal("confused empty selection with selected empty material")
		}
		if b, ok := empty.Fragment().Selected(root); ok || b.Valid() {
			t.Fatal("source root mistaken for selected root")
		}
		children := complete.Fragment().SelectedRoot().Children()
		switch {
		case len(children) == 3:
			var kinds []layout.BoxKind
			for _, child := range children {
				info, _ := child.Box().Info()
				kinds = append(kinds, info.Kind)
				if _, ok := child.Container(); !ok || len(child.Children()) != 1 {
					t.Fatal("anonymous block projection lost")
				}
			}
			if !slices.Equal(kinds, []layout.BoxKind{layout.BoxAnonymousBlock, layout.BoxBlock, layout.BoxAnonymousBlock}) {
				t.Fatal("normalized order changed", kinds)
			}
		case tc.atomic:
			atom := children[0].Children()[0]
			c, ok := atom.Container()
			if !ok || !c.First || !c.Last || c.Geometry.Frame.W != tc.atomicSize || c.Geometry.Frame.H != tc.atomicSize {
				t.Fatal("glyph-free atomic lost", c)
			}
			if tc.atomicSize > 0 && (c.Edges.Border.Top != 1 || c.Paint.Borders[0].Color.B != 255) {
				t.Fatal("glyph-free atomic decoration lost", c)
			}
		default:
			if complete.Fragment().Extent().H != 0 {
				t.Fatal("empty fixture has nonzero height")
			}
		}
	}
}
