// Package paint visits frozen pages and finished boxes in painting order.
// The caller supplies synchronous callbacks for decoration and paragraph output.
//
// # Using the traversal
//
// Use [WalkPage] with a pagelayout.Sequence.Shipout consumer. Provide Page,
// Frame and Box callbacks in [Decorations]. To draw a finished assembly
// directly, call [WalkBox] with a Box callback and an origin in CSS pixels.
// For either walk, supply a paragraph consumer and the Marker and Image
// callbacks whenever those resources occur, including in selected interiors.
// Use explicit no-ops to omit drawing. Draw backgrounds before borders.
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
	// Required when an image attachment is present in either walk.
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
	// Occurrence qualifies the containing finished Box, including inside
	// selected page interiors. Ordinary page paragraphs leave it invalid.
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
// geometry, image, marker, paragraph or atomic work. A bridge may add names for its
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
// across all selected roots before visiting their contents. A custom wrapper
// or an authored block with an arrangement plays its selected interior at
// the block's content origin in structural order. Atomic interiors repeat
// these two phases only when entered by their parent paragraph.
// Source paint is unchanged, including root backgrounds; no implicit clip or
// CSS-to-output-unit conversion is applied. Empty selected material is included.
//
// Supply a nonnil ctx, a valid frozen page, the Page, Frame and Box callbacks
// and a paragraph consumer. Supply Marker and Image when those resources
// occur anywhere on the page. Missing inputs return an [Error]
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
	w := walker{ctx: ctx, decorations: decorations, paragraph: paragraph}
	info, frames := page.Info(), page.Frames()
	// Check every selected interior before even the page background is drawn.
	plans := make([][]*fragmentWalk, len(frames))
	for i, frame := range frames {
		location := Error{Page: where.Page, Frame: frame.Frame.ID}
		origin := frame.Frame.ContentBox
		for _, fragment := range frame.Fragments() {
			f, err := w.prepareFragment(location, fragment, float64(origin.X), float64(origin.Y))
			if err != nil {
				return err
			}
			plans[i] = append(plans[i], f)
		}
	}
	if err := w.call(where, "page", func() error { return decorations.Page(info) }); err != nil {
		return err
	}
	for i, frame := range frames {
		where.Frame = frame.Frame.ID
		if err := w.call(where, "frame", func() error { return decorations.Frame(frame.Frame) }); err != nil {
			return err
		}
		for _, f := range plans[i] {
			if err := f.decorate(f.fragment.SelectedRoot()); err != nil {
				return err
			}
		}
		for _, f := range plans[i] {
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

// fragmentWalk binds one selection to the origin of its frame or finished box.
// Coordinate lookup keys are local to that fragment's source tree.
type fragmentWalk struct {
	*walker
	fragment         *content.FitFragment
	where            Error
	geometry         map[layout.BoxID]layout.LayoutGeometry
	markers          map[content.Box][]content.PlacedMarker
	interiors        map[content.Box][]boxItem
	offsetX, offsetY float64
}

func (w *walker) prepareFragment(where Error, fragment *content.FitFragment, x, y float64) (*fragmentWalk, error) {
	if err := w.ctx.Err(); err != nil {
		return nil, failure(where, "input", err)
	}
	f := &fragmentWalk{walker: w, fragment: fragment, where: where, offsetX: x, offsetY: y,
		geometry: make(map[layout.BoxID]layout.LayoutGeometry), markers: make(map[content.Box][]content.PlacedMarker)}
	for _, m := range fragment.Markers() {
		if w.decorations.Marker == nil {
			return nil, failure(where, "input", ErrInvalidRequest)
		}
		key := m.Marker.Item
		if m.Marker.Position == layout.ListPositionInside {
			key = m.Marker.Group
		}
		f.markers[key] = append(f.markers[key], m)
	}
	// Build the coordinate index before resolving any wrapper origins.
	for box, g := range fragment.Geometry() {
		info, _ := box.Info()
		f.geometry[info.ID] = g
	}
	// An arrangement preserves the host's ordinary CSS box kind. Only the
	// frozen selection tells us which containers own a finished interior.
	for _, c := range fragment.Containers() {
		node, _ := fragment.Selected(c.Box)
		inner := node.Interior()
		if !inner.Valid() {
			continue
		}
		location := where
		location.Box = c.Box
		ox, oy, err := f.origin(c.Geometry.Content, c.Geometry.RelativeTo)
		if err != nil {
			return nil, failure(location, "geometry", err)
		}
		items, err := w.prepareBox(location, inner, ox, oy)
		if err != nil {
			return nil, err
		}
		if f.interiors == nil {
			f.interiors = make(map[content.Box][]boxItem)
		}
		f.interiors[c.Box] = items
	}
	return f, nil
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
	rect, err := f.pageRect(container.Geometry.Frame, container.Geometry.RelativeTo)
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

// Follow coordinate parents, which can differ from inspection parents. Keep
// the accumulated origin in float64 until publishing a callback rectangle.
func (f *fragmentWalk) origin(rect layout.Rect, parent layout.BoxID) (float64, float64, error) {
	x, y := f.offsetX+float64(rect.X), f.offsetY+float64(rect.Y)
	for steps := 0; parent != 0; steps++ {
		g, ok := f.geometry[parent]
		if !ok || steps >= len(f.geometry) {
			return 0, 0, fmt.Errorf("missing or cyclic coordinate parent %d", parent)
		}
		x += float64(g.Content.X)
		y += float64(g.Content.Y)
		parent = g.RelativeTo
	}
	if !finiteBoxCoordinate(float32(x)) || !finiteBoxCoordinate(float32(y)) {
		return 0, 0, ErrInvalidRequest
	}
	return x, y, nil
}

func (f *fragmentWalk) pageRect(rect layout.Rect, parent layout.BoxID) (layout.Rect, error) {
	x, y, err := f.origin(rect, parent)
	rect.X, rect.Y = float32(x), float32(y)
	return rect, err
}

func (f *fragmentWalk) contents(node content.SelectedBox) error {
	if !node.Valid() {
		return nil
	}
	for _, m := range f.markers[node.Box()] {
		rect, err := f.pageRect(m.Geometry.Rect, m.Geometry.RelativeTo)
		if err != nil {
			return failure(f.where, "marker", err)
		}
		where := f.where
		where.Box = node.Box()
		if err := f.call(where, "marker", func() error { return f.decorations.Marker(m, rect) }); err != nil {
			return err
		}
	}
	if items, ok := f.interiors[node.Box()]; ok {
		return f.paintBox(items)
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
		PageX: float32(f.offsetX + float64(info.X)),
		PageY: float32(f.offsetY + float64(info.Y))}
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
