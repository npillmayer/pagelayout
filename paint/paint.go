// Package paint traverses frozen pages in box painting order. It attaches source
// fragments to template frames and delegates decoration and paragraph output to
// synchronous callbacks, without depending on a typography or drawing backend.
//
// The supported order covers static normal-flow blocks and inline-block interiors.
// Paragraphs retain their existing horizontal playback; the paragraph consumer
// enters selected atomic interiors at its existing anchors. General stacking
// levels, effects, semantic text and a display-list representation are outside
// this package's current scope.
package paint

import (
	"context"
	"errors"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

// Decorations supplies output callbacks, each responsible for a complete
// decoration: background before borders. Page currently has only background
// paint. All three callbacks are required; use a no-op to omit drawing.
type Decorations struct {
	Page  func(template.PageInfo) error
	Frame func(template.FrameInfo) error
	// Box receives copied paint/effective edges and a page-local border rectangle
	// in CSS pixels. The record's Geometry retains its parent-content convention.
	Box func(container content.FitContainer, pageBorder layout.Rect) error
}

// Paragraph describes one selected occurrence. Info is copied with a cloned
// payload; Fragment is an independent wrapper over matching frozen data. These
// values may be retained while their borrowed rendering resources remain valid.
type Paragraph struct {
	Fragment *content.FitFragment
	Info     content.FitParagraph
	// PageX/PageY add the receiving frame's content origin to Info.X/Y once.
	// All four coordinates use CSS pixels. Atomic offsets are already included.
	PageX, PageY float32
}

var (
	// ErrInvalidRequest denotes missing inputs, including a zero page.
	ErrInvalidRequest = errors.New("invalid paint traversal request")
	// ErrAtomicEntry denotes an unknown, unselected, non-immediate, duplicate or
	// omitted atomic child, or use of an expired or already executing entry point.
	ErrAtomicEntry = errors.New("invalid atomic entry")
)

// Error adds the selected page and, where applicable, frame, box and paragraph
// occurrence to a failure. Operation identifies input, page, frame, box,
// geometry, paragraph or atomic work. Unwrap preserves the original cause.
// Earlier output callbacks are not rolled back.
type Error struct {
	Page      uint64
	Frame     template.FrameID
	Box       content.Box
	Paragraph content.FragmentID
	Operation string
	Err       error
}

func (e *Error) Error() string {
	return fmt.Sprintf("paint %s (page %d, frame %d): %v", e.Operation, e.Page, e.Frame, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func failure(where Error, operation string, err error) error {
	where.Operation, where.Err = operation, err
	return &where
}

// WalkPage paints the page decoration, then each frame in catalog order,
// including unused frames. Within a frame it visits ordinary block decorations
// across all selected roots before visiting their paragraph contents. Atomic
// interiors repeat these two phases only when entered by their parent paragraph.
// Source paint is unchanged, including root backgrounds; no implicit clip or
// CSS-to-output-unit conversion is applied. Empty selected material is included.
//
// paragraph is required. Its enterAtomic function accepts only immediate selected
// inline-block children of that occurrence, once each, in the consumer's playback
// order. Every such child must be entered before returning success. Entries are
// synchronous and call-scoped: do not retain them, use them concurrently, or call
// a parent's entry point from inside an atomic callback. An entry failure stops
// the walk even if the paragraph callback ignores it.
//
// Inputs are snapshotted before output starts. Callbacks may retain their copied
// arguments; replacing a Page or Fragment wrapper does not alter the walk.
// No preparation session is needed. Cancellation and callback failures stop
// traversal with an Error, without rolling back earlier output.
func WalkPage(ctx context.Context, page *pagelayout.Page, decorations Decorations,
	paragraph func(p Paragraph, enterAtomic func(content.Box) error) error,
) error {
	where := Error{Page: page.Number()}
	if ctx == nil || page.Number() == 0 || decorations.Page == nil || decorations.Frame == nil || decorations.Box == nil || paragraph == nil {
		return failure(where, "input", ErrInvalidRequest)
	}
	info, frames := page.Info(), page.Frames()
	w := walker{ctx: ctx, decorations: decorations, paragraph: paragraph}
	if err := w.call(where, "page", func() error { return decorations.Page(info) }); err != nil {
		return err
	}
	for _, frame := range frames {
		where.Frame = frame.Frame.ID
		if err := w.call(where, "frame", func() error { return decorations.Frame(frame.Frame) }); err != nil {
			return err
		}
		var fragments []*fragmentWalk
		for _, fragment := range frame.Fragments() {
			f := &fragmentWalk{walker: &w, fragment: fragment, frame: frame.Frame, where: where,
				geometry: make(map[layout.BoxID]layout.LayoutGeometry)}
			// BoxIDs are scoped to this fragment's tree. Maps are lookup indexes,
			// never traversal order; selected children supply structural order.
			for box, geometry := range fragment.Geometry() {
				info, _ := box.Info()
				f.geometry[info.ID] = geometry
			}
			fragments = append(fragments, f)
			if err := f.decorate(fragment.SelectedRoot()); err != nil {
				return err
			}
		}
		for _, f := range fragments {
			if err := f.contents(f.fragment.SelectedRoot()); err != nil {
				return err
			}
		}
	}
	return nil
}

type walker struct {
	ctx         context.Context
	decorations Decorations
	paragraph   func(Paragraph, func(content.Box) error) error
	stopped     error
}

func (w *walker) call(where Error, operation string, callback func() error) error {
	if w.stopped != nil {
		return w.stopped
	}
	if err := w.ctx.Err(); err != nil {
		return failure(where, operation, err)
	}
	err := callback()
	if w.stopped != nil {
		if err == nil || err == w.stopped {
			return w.stopped
		}
		err = errors.Join(w.stopped, err)
	}
	if err = errors.Join(err, w.ctx.Err()); err != nil {
		return failure(where, operation, err)
	}
	return nil
}

type fragmentWalk struct {
	*walker
	fragment *content.FitFragment
	frame    template.FrameInfo
	where    Error
	geometry map[layout.BoxID]layout.LayoutGeometry
}

func (f *fragmentWalk) decorate(node content.SelectedBox) error {
	if !node.Valid() {
		return nil
	}
	container, ok := node.Container()
	if !ok { // Paragraph: atomics belong to its later playback.
		return nil
	}
	where := f.where
	where.Box = node.Box()
	rect, err := f.pageBorder(container.Geometry)
	if err != nil {
		return failure(where, "geometry", err)
	}
	if err := f.call(where, "box", func() error { return f.decorations.Box(container, rect) }); err != nil {
		return err
	}
	for _, child := range node.Children() {
		if err := f.decorate(child); err != nil {
			return err
		}
	}
	return nil
}

func (f *fragmentWalk) pageBorder(g layout.LayoutGeometry) (layout.Rect, error) {
	rect := g.Frame
	rect.X += f.frame.ContentBox.X
	rect.Y += f.frame.ContentBox.Y
	for parent, steps := g.RelativeTo, 0; parent != 0; steps++ {
		g, ok := f.geometry[parent]
		if !ok || steps >= len(f.geometry) {
			return layout.Rect{}, fmt.Errorf("missing or cyclic coordinate parent %d", parent)
		}
		rect.X += g.Content.X
		rect.Y += g.Content.Y
		parent = g.RelativeTo
	}
	return rect, nil
}

func (f *fragmentWalk) contents(node content.SelectedBox) error {
	if !node.Valid() {
		return nil
	}
	if _, ok := node.Container(); ok {
		for _, child := range node.Children() {
			if err := f.contents(child); err != nil {
				return err
			}
		}
		return nil
	}
	info, ok := node.Paragraph()
	if !ok {
		return failure(f.where, "paragraph", errors.New("selected paragraph missing"))
	}
	where := f.where
	where.Box, where.Paragraph = info.Group, info.ID
	scope := &atomicScope{fragment: f, where: where, children: node.Children(), entered: make(map[content.Box]bool)}
	// Retaining an expired entry point must not retain the walk, callbacks or
	// fragment payloads. The lightweight error location survives for diagnostics.
	defer func() { scope.fragment, scope.children, scope.entered = nil, nil, nil }()
	copy := *f.fragment
	arg := Paragraph{Fragment: &copy, Info: info,
		PageX: f.frame.ContentBox.X + info.X, PageY: f.frame.ContentBox.Y + info.Y}
	err := f.call(where, "paragraph", func() error { return f.paragraph(arg, scope.enter) })
	if err != nil {
		return err
	}
	for _, child := range scope.children {
		if !scope.entered[child.Box()] {
			return scope.reject(child.Box(), "selected child omitted")
		}
	}
	return nil
}

type atomicScope struct {
	fragment *fragmentWalk
	where    Error
	children []content.SelectedBox
	entered  map[content.Box]bool
	busy     bool
}

func (s *atomicScope) reject(box content.Box, reason string) error {
	where := s.where
	where.Box = box
	err := failure(where, "atomic", fmt.Errorf("%w: %s", ErrAtomicEntry, reason))
	if s.fragment != nil && s.fragment.stopped == nil {
		s.fragment.stopped = err
	}
	return err
}

func (s *atomicScope) enter(box content.Box) error {
	if s.fragment == nil {
		return s.reject(box, "entry point expired")
	}
	if s.fragment.stopped != nil {
		return s.fragment.stopped
	}
	if s.busy {
		return s.reject(box, "entry point already executing")
	}
	if s.entered[box] {
		return s.reject(box, "child already entered")
	}
	var selected content.SelectedBox
	for _, child := range s.children {
		if child.Box() == box {
			selected = child
			break
		}
	}
	if !selected.Valid() {
		return s.reject(box, "not an immediate selected child")
	}
	s.entered[box], s.busy = true, true
	defer func() { s.busy = false }()
	err := s.fragment.decorate(selected)
	if err == nil {
		err = s.fragment.contents(selected)
	}
	if err != nil {
		s.fragment.stopped = err
	}
	return s.fragment.stopped
}
