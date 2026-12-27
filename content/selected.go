package content

import "github.com/npillmayer/css-box-layout/layout"

// SelectedBox inspects one box in a frozen fragment selection. Obtain handles
// from [FitFragment.SelectedRoot], [FitFragment.Selected] or Children. The zero
// value is invalid.
//
// A handle retains the immutable selection and source facts (a source snapshot
// for native engine fragments, detached records for BoxFragment), independently
// of the caller's fragment wrapper and any preparation session. It does not
// retain a receiving frame; keep that descriptor separately for page coordinates.
// Borrowed rendering resources must remain valid as for [FitFragment]. Copying
// a handle preserves its selection; Box identifies its source, not its placement.
// Handle equality is not occurrence identity; use Box and paragraph FragmentID.
type SelectedBox struct {
	fragment *FitFragment // private wrapper sharing only frozen backing data
	box      Box
}

// SelectedRoot returns the root of the fragment's selected inspection view.
// Nil and material-empty fragments return an invalid handle, even if Root still
// names a source branch. Selected zero-height or glyph-free material is included.
func (f *FitFragment) SelectedRoot() SelectedBox {
	b, _ := f.Selected(f.Root())
	return b
}

// Selected looks up a source box in this fragment's selected inspection view.
// Foreign boxes, unselected material, ordinary inline wrappers and
// text boxes return false. A box continued across fragments resolves to this
// fragment's occurrence. Inspection does no styling, fitting or shaping.
func (f *FitFragment) Selected(box Box) (SelectedBox, bool) {
	if !f.selects(box) {
		return SelectedBox{}, false
	}
	// Capture the wrapper, not the caller's pointer: assigning to *f later must
	// not retarget an existing handle. Maps, slices and payloads are frozen and
	// can remain shared. Children reuse this private wrapper.
	frozen := *f
	return SelectedBox{fragment: &frozen, box: box}, true
}

func (f *FitFragment) selects(box Box) bool {
	if f != nil && f.selected != nil {
		_, ok := f.selected[box]
		return ok
	}
	// Geometry and paragraph occurrences are keyed by qualified Box.
	// A selected generated owner can have a different scope from the root.
	if f == nil {
		return false
	}
	n := box.node()
	if n == nil {
		return false
	}
	if layout.IsBlockContainer(n.Box) || tableKind(n.Box) {
		_, ok := f.geometry[box]
		return ok
	}
	if n.Box == layout.BoxAnonymousInline {
		for _, p := range f.paragraphs {
			if p.Group == box {
				return true
			}
		}
	}
	return false
}

// Keep only the relations present in this fragment. In particular a
// continuation inside the body must not retain an earlier heading.
func (f *FitFragment) retainBoundChildren(tree *fitTree, boxes map[layout.BoxID]Box) {
	for _, c := range f.containers {
		n := tree.hosts[c.Box]
		if n == nil {
			continue
		}
		if f.boundChildren == nil {
			f.boundChildren = make(map[Box][]Box)
		}
		var children []Box
		for _, child := range n.Children {
			box := boxes[child.BoxID]
			if _, ok := f.geometry[box]; ok {
				children = append(children, box)
			}
		}
		f.boundChildren[c.Box] = children
	}
}

// Valid reports whether b refers to a box in its retained fragment selection.
func (b SelectedBox) Valid() bool { return b.fragment != nil }

// Box returns the qualified source box, or the zero Box for an invalid handle.
func (b SelectedBox) Box() Box { return b.box }

// Interior returns the immutable finished box selected for a custom wrapper
// or an authored block with a bound arrangement.
// Its origin is the wrapper's Geometry.Content origin. It has no separate
// CSS child in Children. Invalid handles and other boxes return a zero box.
func (b SelectedBox) Interior() layout.Box {
	if !b.Valid() {
		return layout.Box{}
	}
	return b.fragment.interiors[b.box]
}

// Children returns an independent slice of immediate inspection children in
// normalized structural order, not paint order. Containers expose selected
// block/group children. Paragraph groups expose selected immediate inline-block
// roots, skipping ordinary inline wrappers without flattening atomic interiors.
// Invalid handles and leaves return nil.
//
// Paragraphs keep their existing horizontal output and atomic placement rules;
// this view introduces no glyph ordering or additional paragraph playback.
func (b SelectedBox) Children() []SelectedBox {
	if !b.Valid() {
		return nil
	}
	var children []SelectedBox
	bound, ok := b.fragment.boundChildren[b.box]
	if b.fragment.selected != nil {
		bound, ok = b.fragment.selected[b.box].children, true
	}
	if ok {
		for _, child := range bound {
			children = append(children, SelectedBox{fragment: b.fragment, box: child})
		}
		return children
	}
	appendSelected := func(box Box) {
		if b.fragment.selects(box) {
			children = append(children, SelectedBox{fragment: b.fragment, box: box})
		}
	}
	n := b.box.node()
	if n.Box == layout.BoxAnonymousInline {
		// Reuse the normalized group relationships, including immediate atomic
		// boundaries through inline wrappers. Source membership alone is not
		// selection: a later fragment may contain different atomics of this group.
		for _, g := range b.box.owner.trees[b.box.tree].groups {
			if g.Group == b.box {
				for _, atomic := range g.Atomics {
					appendSelected(atomic)
				}
				break
			}
		}
	} else {
		for _, child := range n.Children {
			appendSelected(Box{b.box.owner, b.box.tree, child.BoxID})
		}
	}
	return children
}

// Container returns copied selected geometry, effective edges and source paint
// for a block container, including inline-blocks. Invalid handles and paragraph
// groups return false. The record's Box equals b.Box().
//
// Crossing containers retain their First/Last flags. Consumed atomic interior
// containers are complete (First and Last true), including those absent from
// [FitFragment.Containers]. Geometry uses parent-content CSS pixels: RelativeTo
// names the coordinate parent, which can differ from the inspection parent.
func (b SelectedBox) Container() (FitContainer, bool) {
	if b.Valid() && b.fragment.selected != nil {
		v := b.fragment.selected[b.box]
		return v.container, v.isContainer
	}
	if !b.Valid() || !layout.IsBlockContainer(b.box.node().Box) && !tableKind(b.box.node().Box) {
		return FitContainer{}, false
	}
	for _, c := range b.fragment.containers {
		if c.Box == b.box {
			return c, true
		}
	}
	// Geometry outside the crossing-container list belongs to a completely
	// consumed atomic interior. Its own edges are independent of split ancestors.
	u := b.fragment.used[b.box]
	n := b.box.node()
	return FitContainer{
		Box: b.box, First: true, Last: true,
		Geometry: b.fragment.geometry[b.box],
		Edges:    layout.BoxEdges{Margin: u.Margin, Padding: u.Padding, Border: u.Border},
		Paint:    b.box.owner.paint[n.NodeID],
	}, true
}

// Paragraph returns a copied selected paragraph occurrence for an anonymous
// inline group, cloning its payload as [FitFragment.Paragraphs] does. Containers
// and invalid handles return false. Group equals b.Box(); occurrence identity,
// Owner and ParentAtomic are preserved. X/Y are already receiver-relative CSS
// pixels, so ancestor and atomic offsets must not be added again.
func (b SelectedBox) Paragraph() (FitParagraph, bool) {
	if !b.Valid() {
		return FitParagraph{}, false
	}
	for _, p := range b.fragment.paragraphs {
		if p.Group == b.box {
			p.Output = p.Output.Clone()
			return p, true
		}
	}
	return FitParagraph{}, false
}
