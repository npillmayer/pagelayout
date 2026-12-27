package content

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// FrameComposition places independent branch fragments in source order inside
// one receiver. Fragments keep source identity, frozen paragraph payloads
// and the immutable interiors of selected custom wrappers.
// Fits checks allocation and physical bounds, including each paragraph owner's
// width, except explicitly permitted horizontal text overflow. Finite intermediate
// arrangements can be too tall until a following branch collapses a trailing margin.
type FrameComposition struct {
	Fragments                       []*FitFragment
	Extent                          layout.InlineExtent
	AllocationBounds, ContentBounds layout.Rect
	Fits                            bool
}

type compositionReplay map[layout.BoxID]layout.InlineExtent

func (p compositionReplay) LayoutInline(r layout.InlineRequest) (layout.InlineResult, error) {
	v, ok := p[r.Group.BoxID]
	if !ok {
		return layout.InlineResult{}, ErrPreparationProtocol
	}
	return layout.InlineResult{Extent: v}, nil
}

// ComposeFragments repositions already fitted, independently rooted material.
// Each root remains a containment boundary for its frozen interior; its outside
// margins adjoin sibling roots through the core's normal FlowLayout rules.
// Complete fragments are not fit certificates: owner-local allocation/text checks
// apply again, including inside atomics. Each moved fragment's bounds are rebuilt
// from its retained placements and standalone margin envelope, rounding outwards.
// No paragraph service runs. Inputs, continuations and earlier output are unchanged.
func ComposeFragments(width, height float32, parts []*FitFragment) (FrameComposition, error) {
	fail := func() (FrameComposition, error) {
		return FrameComposition{}, fmt.Errorf("%w: invalid frame composition", ErrPreparationProtocol)
	}
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	if !finite(width) || !finite(height) || width < 0 || height < 0 {
		return fail()
	}
	style := layout.DefaultComputedStyle()
	root := &layout.LayoutNode{BoxID: 1, Box: layout.BoxBlock, FC: layout.FCBlock, Style: &style}
	used := layout.UsedValuesTable{1: {ContentWidth: width}}
	replay := compositionReplay{}
	seen := map[Box]bool{}
	for i, p := range parts {
		if p == nil || !p.root.Valid() || seen[p.root] {
			return fail()
		}
		seen[p.root] = true
		if i > 0 && parts[0].root.owner != p.root.owner {
			return fail()
		}
		g, ok := p.geometry[p.root]
		if !ok {
			return fail()
		}
		u, ok := p.used[p.root]
		if !ok {
			return fail()
		}
		id := layout.BoxID(2 + i*2)
		group := &layout.LayoutNode{BoxID: id + 1, Box: layout.BoxAnonymousInline, FC: layout.FCInline, Style: &style}
		block := &layout.LayoutNode{BoxID: id, Box: layout.BoxBlock, FC: layout.FCBlock, EstablishesBFC: true, Style: &style, Children: []*layout.LayoutNode{group}}
		root.Children = append(root.Children, block)
		used[id] = layout.UsedValues{Margin: u.Margin, ContentWidth: g.Frame.W}
		used[id+1] = layout.UsedValues{ContentWidth: g.Frame.W}
		replay[id+1] = layout.InlineExtent{W: g.Frame.W, H: g.Frame.H}
	}
	laid, err := layout.FlowLayout(root, used, replay, nil, layout.LayoutContext{}, layout.LayoutOptions{})
	if err != nil {
		return FrameComposition{}, err
	}
	out := FrameComposition{Fits: true, Extent: layout.InlineExtent{H: laid.Geometry[1].Frame.H}}
	var allocated, occupied retainedBounds
	check := func(r layout.Rect) bool {
		if !allocated.add(r, 0, 0) || !occupied.add(r, 0, 0) {
			return false
		}
		if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || !finite(r.X+r.W) || !finite(r.Y+r.H) || r.W < 0 || r.H < 0 {
			return false
		}
		out.Extent.W = max(out.Extent.W, r.X+r.W)
		out.Extent.H = max(out.Extent.H, r.Y+r.H)
		if r.X < 0 || r.Y < 0 || r.X+r.W > width || r.Y+r.H > height {
			out.Fits = false
		}
		return true
	}
	for i, p := range parts {
		old := p.geometry[p.root]
		now := laid.Geometry[layout.BoxID(2+i*2)]
		advance := now.Frame.X + now.Frame.W + p.used[p.root].Margin.Right
		if !finite(advance) {
			return fail()
		}
		out.Extent.W = max(out.Extent.W, advance)
		dx, dy := now.Frame.X-old.Frame.X, now.Frame.Y-old.Frame.Y
		q := *p
		q.geometry = maps.Clone(p.geometry)
		q.containers = slices.Clone(p.containers)
		q.paragraphs = slices.Clone(p.paragraphs)
		old.Frame.X += dx
		old.Frame.Y += dy
		old.Content.X += dx
		old.Content.Y += dy
		q.geometry[p.root] = old
		// Rebuild bounds from the published translated placements, not a shifted
		// rounded rectangle. Separate float32 position updates can enlarge the
		// envelope. Keep this fragment's standalone margins without adding them
		// again to the composed frame's collapsed-margin envelope.
		var partAllocated, partOccupied retainedBounds
		margin := p.used[p.root].Margin
		left, top := float64(old.Frame.X)-float64(margin.Left), float64(old.Frame.Y)-float64(margin.Top)
		right := max(left, float64(old.Frame.X)+float64(old.Frame.W)+float64(margin.Right))
		bottom := max(top, float64(old.Frame.Y)+float64(old.Frame.H)+float64(margin.Bottom))
		if !partAllocated.addEdges(left, top, right, bottom) || !partOccupied.addEdges(left, top, right, bottom) {
			return fail()
		}
		checkPart := func(r layout.Rect) bool {
			return partAllocated.add(r, 0, 0) && partOccupied.add(r, 0, 0) && check(r)
		}
		geometry, err := q.geometryByID()
		if err != nil {
			return fail()
		}
		checkRelative := func(r layout.Rect, parent layout.BoxID) bool {
			x, y, err := receiverPoint(geometry, parent, r.X, r.Y)
			r.X, r.Y = x, y
			return err == nil && checkPart(r)
		}
		for _, g := range geometry {
			if !checkRelative(g.Frame, g.RelativeTo) {
				return fail()
			}
		}
		for _, m := range q.markers {
			if !checkRelative(m.Geometry.Rect, m.Geometry.RelativeTo) {
				return fail()
			}
		}
		// Completion may have bypassed finite fitting. Check each paragraph
		// against its own allocation, including paragraphs inside custom boxes.
		checkText := func(g layout.RetainedParagraph, x, y float64) bool {
			b := g.TextBounds
			if g.Extent.W > g.OwnerWidth || !g.AllowTextOverflow && (b.X < 0 || float64(b.X)+float64(b.W) > float64(g.OwnerWidth)) {
				out.Fits = false
			}
			left, top := x+float64(b.X), y+float64(b.Y)
			if top < 0 || top+float64(b.H) > float64(height) || !g.AllowTextOverflow && (left < 0 || left+float64(b.W) > float64(width)) {
				out.Fits = false
			}
			return partOccupied.add(b, x, y) && occupied.add(b, x, y)
		}
		for j := range q.paragraphs {
			g := &q.paragraphs[j]
			g.X += dx
			g.Y += dy
			owner, ok := q.used[g.Owner]
			if !ok || !checkText(g.retainedParagraph(owner.ContentWidth), float64(g.X), float64(g.Y)) {
				return fail()
			}
			if !checkPart(layout.Rect{X: g.X, Y: g.Y, W: g.Extent.W, H: g.Extent.H}) {
				return fail()
			}
		}
		// The wrapper has already advanced the flow. Its finished interior
		// contributes physical bounds at the translated content origin only.
		checkInterior := func(a layout.RetainedAllocation) bool {
			r, x, y := a.Bounds, a.X, a.Y
			left, top := x+float64(r.X), y+float64(r.Y)
			if left < 0 || top < 0 || left+float64(r.W) > float64(width) || top+float64(r.H) > float64(height) {
				out.Fits = false
			}
			return partAllocated.add(r, x, y) && partOccupied.add(r, x, y) && allocated.add(r, x, y) && occupied.add(r, x, y)
		}
		for j := range q.containers {
			c := &q.containers[j]
			c.Geometry = q.geometry[c.Box]
		}
		checkParagraph := func(p layout.RetainedParagraph, x, y float64) bool {
			return checkInterior(layout.RetainedAllocation{Bounds: layout.Rect{W: p.Extent.W, H: p.Extent.H}, X: x, Y: y}) &&
				checkText(p, x, y)
		}
		if err := q.visitInteriorBounds(geometry, checkInterior, checkParagraph); err != nil {
			return FrameComposition{}, err
		}
		var ok bool
		q.allocationBounds, ok = partAllocated.rect()
		if !ok {
			return fail()
		}
		q.contentBounds, ok = partOccupied.rect()
		if !ok {
			return fail()
		}
		out.Fragments = append(out.Fragments, &q)
	}
	if !finite(out.Extent.H) || !finite(out.Extent.W) || out.Extent.H < 0 {
		return fail()
	}
	if out.Extent.H > height || out.Extent.W > width {
		out.Fits = false
	}
	if !allocated.add(layout.Rect{W: out.Extent.W, H: out.Extent.H}, 0, 0) || !occupied.add(layout.Rect{W: out.Extent.W, H: out.Extent.H}, 0, 0) {
		return fail()
	}
	var ok bool
	out.AllocationBounds, ok = allocated.rect()
	if !ok {
		return fail()
	}
	out.ContentBounds, ok = occupied.rect()
	if !ok {
		return fail()
	}
	return out, nil
}

// ContainsBoundary reports whether actual selected material carries this
// structural edge, including a complete block inside a selected arrangement.
// This does not grant permission to cut the flow there.
func (f *FitFragment) ContainsBoundary(p LogicalPosition) bool {
	if f == nil || !p.Valid() || p.IsText() {
		return false
	}
	if f.arranged.blocks[p.box.SourceIdentity()] {
		return true // an arranged child places both edges together
	}
	for _, c := range f.containers {
		if c.Box == p.box {
			return p.edge == layout.BoundaryBefore && c.First || p.edge == layout.BoundaryAfter && c.Last
		}
	}
	// Geometry not in the crossing-container list is an indivisible, completely
	// consumed atomic interior. Both of its structural edges are present.
	_, ok := f.geometry[p.box]
	return ok
}
