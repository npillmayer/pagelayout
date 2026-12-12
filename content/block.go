package content

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// Block is an engine-owned, indivisible flow entry. It retains copied CSS and
// paint plus fixed geometry or a capability, never a facade or execution service.
// Source paragraphs inside it are prepared explicitly before admission. This
// entry has its own identity without fabricating a DOM node or source position.
type Block struct{ data *blockData }
type blockData struct {
	content layout.CustomBlock
	style   layout.ComputedStyle
	source  Box // detached custom identity and copied inspection facts
}

type BlockSpec struct {
	Content layout.CustomBlock
	Style   layout.ComputedStyle // use layout.DefaultComputedStyle for auto width
	Paint   Paint
}

// NewBlock checks a static custom boundary without invoking the formatter.
// Margin collapse applies outside; the complete interior is always contained.
func NewBlock(spec BlockSpec) (Block, error) {
	style := cloneComputedStyle(spec.Style)
	n := &layout.LayoutNode{BoxID: 1, Box: layout.BoxCustom, FC: layout.FCBlock, EstablishesBFC: true, Style: &style, Custom: spec.Content}
	if _, err := layout.NewStructuralFitter(n, nil); err != nil {
		return Block{}, err
	}
	if spec.Content.Fixed().Valid() {
		if err := ValidateBox(spec.Content.Fixed()); err != nil {
			return Block{}, err
		}
	}
	scope := layout.NewBoxSourceScope()
	info := BoxInfo{ID: 1, Kind: layout.BoxCustom, FormattingContext: layout.FCBlock, EstablishesBFC: true, Constraints: style, Paint: spec.Paint}
	owner := &snapshot{trees: []materialTree{{scope: scope}}, retained: map[retainedSourceKey]BoxInfo{{tree: 0, id: 1}: info}}
	return Block{&blockData{content: spec.Content, style: style, source: Box{owner: owner, tree: 0, id: 1}}}, nil
}
func (b Block) Valid() bool { return b.data != nil }
func (b Block) SourceIdentity() layout.BoxSourceRef {
	if !b.Valid() {
		return layout.BoxSourceRef{}
	}
	return b.data.source.SourceIdentity()
}
func (b Block) Info() (BoxInfo, bool) {
	if !b.Valid() {
		return BoxInfo{}, false
	}
	return b.data.source.Info()
}
func (b Block) Custom() layout.CustomBlock {
	if !b.Valid() {
		return layout.CustomBlock{}
	}
	return b.data.content
}

func (b Block) node(id layout.BoxID) *layout.LayoutNode {
	style := b.data.style
	return &layout.LayoutNode{BoxID: id, Box: layout.BoxCustom, FC: layout.FCBlock, EstablishesBFC: true, Style: &style, Custom: b.data.content}
}

// BlockRequest selects a whole FIFO prefix. Complete removes finite bounds and
// requires all inputs. Finite requests include CSS wrapper edges, margins and
// every retained descendant. MaxSteps zero imposes no structural work cap.
type BlockRequest struct {
	Width, Height float32
	Complete      bool
	MaxSteps      uint64
}

// BlockSelection retains frozen output and the exact number of admitted entries
// consumed. No fit is a valid selection with Count zero and invalid Box.
type BlockSelection struct {
	box   layout.Box
	count int
}

func (s BlockSelection) Box() layout.Box { return s.box }
func (s BlockSelection) Count() int      { return s.count }

// FitBlocks completes custom interiors at their resolved CSS width, then fits
// whole entries using the core structural fitter. Prior entries and wrapper
// edges participate in the final physical budget; a trial consumes no inputs.
// The executor is borrowed for this call only. Output is detached for playback.
func FitBlocks(ctx context.Context, inputs []Block, req BlockRequest, executor layout.ContainerExecutor) (BlockSelection, error) {
	if ctx == nil {
		return BlockSelection{}, layout.ErrInvalidFit
	}
	style := layout.DefaultComputedStyle()
	root := &layout.LayoutNode{BoxID: 1, Box: layout.BoxBlock, FC: layout.FCBlock, EstablishesBFC: true, Style: &style}
	seen := map[Block]bool{}
	for i, b := range inputs {
		if err := ctx.Err(); err != nil {
			return BlockSelection{}, err
		}
		if !b.Valid() || seen[b] {
			return BlockSelection{}, fmt.Errorf("%w: invalid or repeated block entry", ErrInvalidPreparation)
		}
		seen[b] = true
		root.Children = append(root.Children, b.node(layout.BoxID(i+2)))
	}
	if len(inputs) == 0 { // Validate receiving dimensions even for an empty queue.
		if _, err := layout.EmptyBox(req.Width, req.Height); err != nil {
			return BlockSelection{}, err
		}
		if req.Complete && req.Height != 0 {
			return BlockSelection{}, layout.ErrInvalidFit
		}
		return BlockSelection{}, ctx.Err()
	}
	fitter, err := layout.NewStructuralFitterWithOptions(root, nil, layout.StructuralFitOptions{Containers: executor})
	if err != nil {
		return BlockSelection{}, err
	}
	var best BlockSelection
	var freezeErr error
	status, err := fitter.Enumerate(ctx, layout.FitRequest{Width: req.Width, Height: req.Height, Complete: req.Complete, MaxSteps: req.MaxSteps}, func(a layout.FitAlternative) bool {
		if len(a.Custom()) <= best.count {
			return true
		}
		candidate, err := freezeBlockSelection(inputs, a)
		if err != nil {
			freezeErr = err
			return false
		}
		if !req.Complete {
			fits, err := layout.BoxFits(candidate.box, req.Width, req.Height)
			if err != nil {
				freezeErr = err
				return false
			}
			if !fits {
				return true
			}
		}
		best = candidate
		return true
	})
	if freezeErr != nil {
		return BlockSelection{}, freezeErr
	}
	if err != nil {
		return BlockSelection{}, err
	}
	if err := ctx.Err(); err != nil {
		return BlockSelection{}, err
	}
	if status != layout.FitExhausted || req.Complete && best.count != len(inputs) {
		return BlockSelection{}, ErrPreparationProtocol
	}
	return best, nil
}

// Validate the finally published placements too: receiver acceptance must not
// depend on rounding an inner origin differently when detaching its wrapper.
func freezeBlockSelection(inputs []Block, best layout.FitAlternative) (BlockSelection, error) {
	count := len(best.Custom())
	geometry, used, custom := best.Geometry(), best.UsedValues(), best.Custom()
	var children []layout.Placement
	for i, b := range inputs[:count] {
		id := layout.BoxID(i + 2)
		g, ok := geometry[id]
		if !ok {
			return BlockSelection{}, ErrPreparationProtocol
		}
		output, err := b.retain(custom[id], g, used[id])
		if err != nil {
			return BlockSelection{}, err
		}
		children = append(children, layout.Placement{Box: output, X: g.Frame.X, Y: g.Frame.Y})
	}
	extent := best.Extent()
	output, err := layout.Compose(layout.CompositionSpec{Width: extent.W, Height: extent.H, Children: children})
	if err == nil {
		err = ValidateBox(output)
	}
	if err != nil {
		return BlockSelection{}, err
	}
	return BlockSelection{output, count}, nil
}

func (b Block) retain(interior layout.Box, g layout.LayoutGeometry, u layout.UsedValues) (layout.Box, error) {
	if err := ValidateBox(interior); err != nil {
		return layout.Box{}, err
	}
	// This local wrapper carries only its own decoration/identity. Interior
	// content is an ordinary child Box; its existing edges are not reapplied.
	g.Content.X -= g.Frame.X
	g.Content.Y -= g.Frame.Y
	g.RelativeTo = 0
	g.Frame.X = 0
	g.Frame.Y = 0
	source := b.data.source
	info, _ := source.Info()
	c := FitContainer{Box: source, First: true, Last: true, Geometry: g, Edges: layout.BoxEdges{Margin: u.Margin, Padding: u.Padding, Border: u.Border}, Paint: info.Paint}
	f := &FitFragment{allocationBounds: g.Frame, contentBounds: g.Frame, root: source, extent: layout.InlineExtent{W: g.Frame.W, H: g.Frame.H}, geometry: map[Box]layout.LayoutGeometry{source: g}, used: map[Box]layout.UsedValues{source: u}, containers: []FitContainer{c}, selected: map[Box]retainedSelection{source: {container: c, isContainer: true}}}
	ref := source.SourceIdentity()
	attachment := layout.BoxAttachment{Allocations: []layout.RetainedAllocation{{Source: ref, Bounds: g.Frame}}, Payload: &finishedBoxPayload{fragment: f, claims: []boxClaim{{source: ref, kind: 1}, {source: ref, kind: 2}}}}
	return layout.NewRetainedBox(layout.CompositionSpec{Width: g.Frame.W, Height: g.Frame.H, Children: []layout.Placement{{Box: interior, X: g.Content.X, Y: g.Content.Y}}}, attachment)
}

func MeasureBlock(ctx context.Context, b Block, width float32, executor layout.ContainerExecutor) (layout.IntrinsicWidths, error) {
	if !b.Valid() {
		return layout.IntrinsicWidths{}, ErrInvalidPreparation
	}
	return layout.MeasureIntrinsicWithContainers(ctx, b.node(1), layout.ResolveContext{ContainingBlock: layout.Rect{W: width}}, nil, nil, executor)
}
