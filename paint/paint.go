// Package paint traverses frozen pages in box painting order. It attaches source
// fragments to template frames and delegates decoration and paragraph output to
// synchronous callbacks, without depending on a typography or drawing backend.
//
// # Using the traversal
//
// Call [WalkPage] from a pagelayout.Sequence.Shipout consumer for each selected
// page. Supply all three [Decorations] callbacks and a paragraph consumer; use an
// explicit no-op for decoration you do not draw. Each decoration callback draws
// its supplied background before its borders and does not visit descendants.
// The caller owns output resources, document finalization and retry/discard policy.
//
// The paragraph consumer receives a matching frozen fragment and occurrence ID.
// It replays that occurrence's existing horizontal output and calls enterAtomic
// at each selected atomic anchor. The entry function visits that child's box
// decoration and contents synchronously. It must be called exactly once for each
// immediate selected atomic, only during its parent paragraph callback.
// For output from preparation/typography, use the ready-made bridge in
// github.com/npillmayer/pagelayout/paint/typography instead of writing this join.
//
// # Coordinates and lifetime
//
// All callback geometry uses CSS pixels, top-left, Y down. Box rectangles and
// paragraph PageX/PageY already include frame attachment. Do not add ancestor or
// atomic offsets again. A decoration's FitContainer.Geometry retains its original
// parent-content coordinates; draw using the separately supplied page rectangle.
// Unit and axis conversion belong to the output consumer.
//
// Frozen pages need no live preparation session. Callbacks run serially and may
// retain their copied data while borrowed rendering resources remain usable.
// Atomic entry functions are call-scoped and must not be retained or invoked
// concurrently. Cancellation and callback errors stop the walk with [Error],
// preserving causes for errors.Is/errors.As; earlier output is not rolled back.
//
// # Supported painting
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
// paint. WalkPage requires Page, Frame and Box; WalkBox requires Box. Marker
// and Image are required when their corresponding resources are present.
// Use a no-op callback to deliberately omit drawing.
type Decorations struct {
	// Image draws a caller-supplied finished image at its translated allocation.
	// Required by WalkBox when an image attachment is present.
	Image func(content.ImageInfo, layout.Rect) error
	// Marker draws one selected geometric occurrence using a page-local metric
	// rectangle. Required whenever the selected page contains markers.
	Marker func(content.PlacedMarker, layout.Rect) error
	// Page receives the page dimensions and background paint, in CSS pixels.
	Page func(template.PageInfo) error
	// Frame receives page-local border/content rectangles and effective borders,
	// including for unused frames. Draw its BorderBox; add no content translation.
	Frame func(template.FrameInfo) error
	// Box receives copied paint/effective edges and a page-local border rectangle
	// in CSS pixels. The record's Geometry retains its parent-content convention.
	Box func(container content.FitContainer, pageBorder layout.Rect) error
}

// Paragraph describes one selected occurrence. Info is copied with a cloned
// payload; Fragment is an independent wrapper over matching frozen data. These
// values may be retained while their borrowed rendering resources remain valid.
type Paragraph struct {
	// Occurrence qualifies the containing finished Box during WalkBox.
	// WalkPage leaves it invalid; that path uses page/frame/fragment identity.
	Occurrence layout.BoxOccurrence
	// Fragment is the matching composed selection for typed payload inspection.
	Fragment *content.FitFragment
	// Info identifies the selected occurrence, group, owner and atomic parent.
	// Its X/Y remain receiver-relative; use PageX/PageY for page-local placement.
	Info content.FitParagraph
	// PageX/PageY add the frame content origin or finished Box placement to Info.X/Y once.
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
// geometry, paragraph or atomic work. A bridge may add operation names for its
// own stages. Frame/Box/Paragraph are zero when that context is unavailable.
// Use errors.As to inspect this record and errors.Is to inspect wrapped causes;
// do not parse the formatted message. Earlier output is not rolled back.
type Error struct {
	Occurrence layout.BoxOccurrence
	Page       uint64
	Frame      template.FrameID
	Box        content.Box
	Paragraph  content.FragmentID
	Operation  string
	Err        error
}

// Error formats the operation, page/frame location and underlying cause.
func (e *Error) Error() string {
	return fmt.Sprintf("paint %s (page %d, frame %d): %v", e.Operation, e.Page, e.Frame, e.Err)
}

// Unwrap returns the underlying cause, including any joined callback errors.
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
// ctx must be nonnil, page must be a valid frozen page, and every decoration
// callback and paragraph must be nonnil. Missing inputs return an [Error]
// wrapping [ErrInvalidRequest] before any output callback. Use a Shipout consumer
// to deliver selected pages in document order.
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
	if decorations.Marker == nil {
		for _, frame := range frames {
			for _, f := range frame.Fragments() {
				if len(f.Markers()) != 0 {
					return failure(where, "input", ErrInvalidRequest)
				}
			}
		}
	}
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
				geometry: make(map[layout.BoxID]layout.LayoutGeometry), markers: make(map[content.Box][]content.PlacedMarker)}
			for _, m := range fragment.Markers() {
				key := m.Marker.Item
				if m.Marker.Position == layout.ListPositionInside {
					key = m.Marker.Group
				}
				f.markers[key] = append(f.markers[key], m)
			}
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

// walker holds call-scoped services and the first atomic-entry failure. Latching
// that failure prevents output from continuing if a consumer ignores its error.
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

// fragmentWalk binds one composed selection to its receiving frame. Coordinate
// lookup keys are local to that fragment's source tree, not page-wide BoxIDs.
type fragmentWalk struct {
	*walker
	fragment         *content.FitFragment
	frame            template.FrameInfo
	where            Error
	geometry         map[layout.BoxID]layout.LayoutGeometry
	markers          map[content.Box][]content.PlacedMarker
	offsetX, offsetY float64 // manual composition translation, independent of frame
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

// pageBorder follows coordinate parents, which can differ from inspection
// parents, then attaches the result to the frame's content origin once.
func (f *fragmentWalk) pageBorder(g layout.LayoutGeometry) (layout.Rect, error) {
	rect := g.Frame
	x := float64(rect.X) + float64(f.frame.ContentBox.X) + f.offsetX
	y := float64(rect.Y) + float64(f.frame.ContentBox.Y) + f.offsetY
	for parent, steps := g.RelativeTo, 0; parent != 0; steps++ {
		g, ok := f.geometry[parent]
		if !ok || steps >= len(f.geometry) {
			return layout.Rect{}, fmt.Errorf("missing or cyclic coordinate parent %d", parent)
		}
		x += float64(g.Content.X)
		y += float64(g.Content.Y)
		parent = g.RelativeTo
	}
	rect.X, rect.Y = float32(x), float32(y)
	if !finiteBoxCoordinate(rect.X) || !finiteBoxCoordinate(rect.Y) {
		return layout.Rect{}, ErrInvalidRequest
	}
	return rect, nil
}

func (f *fragmentWalk) contents(node content.SelectedBox) error {
	if !node.Valid() {
		return nil
	}
	for _, m := range f.markers[node.Box()] {
		rect, err := f.pageBorder(layout.LayoutGeometry{Frame: m.Geometry.Rect, RelativeTo: m.Geometry.RelativeTo})
		if err != nil {
			return failure(f.where, "marker", err)
		}
		where := f.where
		where.Box = node.Box()
		if err := f.call(where, "marker", func() error { return f.decorations.Marker(m, rect) }); err != nil {
			return err
		}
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
	arg := Paragraph{Fragment: &copy, Info: info, Occurrence: f.where.Occurrence,
		PageX: float32(float64(f.frame.ContentBox.X) + float64(info.X) + f.offsetX),
		PageY: float32(float64(f.frame.ContentBox.Y) + float64(info.Y) + f.offsetY)}
	if !finiteBoxCoordinate(arg.PageX) || !finiteBoxCoordinate(arg.PageY) {
		return failure(where, "geometry", ErrInvalidRequest)
	}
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

// atomicScope is one paragraph callback's entry capability. The child list is
// selected membership, not horizontal paint order; the consumer supplies order.
// busy prevents reentry while an interior is executing, and a nil fragment marks
// expiration without retaining the walk or its borrowed services.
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
