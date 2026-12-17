package content

import (
	"context"
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// Block is an engine-owned flow entry. It retains copied CSS and
// paint plus fixed geometry or a capability, never a facade or execution service.
// Source paragraphs inside it are prepared explicitly before admission. This
// entry has its own identity without fabricating a DOM node or source position.
type Block struct{ data *blockData }
type blockData struct {
	tableBody Box // optional detached native tbody association
	content   layout.CustomBlock
	style     layout.ComputedStyle
	offset    uint64 // consumed immediate units, independent of geometry
	source    Box    // detached custom identity and copied inspection facts
}

// BlockSpec supplies a fixed or responsive interior and the style and paint
// of the enclosing block. [NewBlock] copies the style on admission.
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

// Valid reports whether b is an admitted entry, including a partial remainder.
func (b Block) Valid() bool { return b.data != nil }

// SourceIdentity identifies the original entry across its fragments.
func (b Block) SourceIdentity() layout.BoxSourceRef {
	if !b.Valid() {
		return layout.BoxSourceRef{}
	}
	return b.data.source.SourceIdentity()
}

// Info returns copied inspection data for the outer block.
func (b Block) Info() (BoxInfo, bool) {
	if !b.Valid() {
		return BoxInfo{}, false
	}
	return b.data.source.Info()
}

// Custom returns the available fixed interior or responsive formatter declaration.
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

// BlockRequest selects a FIFO prefix, possibly ending inside a declared assembly.
// Width and Height are CSS pixels. Complete requests all inputs and permits
// overflow. Finite requests check wrapper edges, margins and retained descendants.
// A zero MaxSteps imposes no structural work cap.
type BlockRequest struct {
	Fragments     layout.FragmenterExecutor // borrowed only for this call; never retained
	Width, Height float32
	Complete      bool
	MaxSteps      uint64
}

// BlockSelection retains frozen output and the exact available suffix. Count
// counts fully consumed entries; Progress also includes a partial or zero-height
// entry. Rest returns copied handles and never reconstructs consumption by height.
type BlockSelection struct {
	box   layout.Box
	count int
	units uint64 // logical advance within the partial final entry, if any
	rest  []Block
}

// Box returns the frozen prefix, or a zero box when nothing fits.
func (s BlockSelection) Box() layout.Box { return s.box }

// Count reports the number of fully consumed entries.
func (s BlockSelection) Count() int { return s.count }

// Progress includes partial entries and zero-height content.
func (s BlockSelection) Progress() bool { return s.box.Valid() }

// Rest returns a copied suffix beginning with any partially consumed entry.
func (s BlockSelection) Rest() []Block { return slices.Clone(s.rest) }

// FitBlocks selects most logical progress only after exhaustive enumeration.
// An error or interruption returns no provisional selection. A no-fit result
// retains all exact inputs. Services are borrowed only for this call.
func FitBlocks(ctx context.Context, inputs []Block, req BlockRequest, executor layout.ContainerExecutor) (BlockSelection, error) {
	best := BlockSelection{rest: slices.Clone(inputs)}
	status, err := EnumerateBlocks(ctx, inputs, req, executor, func(a BlockSelection) bool {
		if !best.Progress() || a.count > best.count || a.count == best.count && a.units > best.units {
			best = a
		}
		return true
	})
	if err != nil {
		return BlockSelection{}, err
	}
	if status != layout.FitExhausted || req.Complete && best.count != len(inputs) {
		return BlockSelection{}, ErrPreparationProtocol
	}
	return best, nil
}

// EnumerateBlocks exposes all fitting FIFO prefixes, including shorter declared
// cuts. The final CSS wrappers and all retained descendants are checked before
// visiting. Stopped, Failed and Exhausted retain the core protocol meanings.
func EnumerateBlocks(ctx context.Context, inputs []Block, req BlockRequest, executor layout.ContainerExecutor, yield func(BlockSelection) bool) (layout.FitEnumeration, error) {
	if ctx == nil || yield == nil {
		return layout.FitFailed, layout.ErrInvalidFit
	}
	inputs = slices.Clone(inputs)
	ctx = layout.WithWorkLimit(ctx, req.MaxSteps)
	style := layout.DefaultComputedStyle()
	root := &layout.LayoutNode{BoxID: 1, Box: layout.BoxBlock, FC: layout.FCBlock, EstablishesBFC: true, Style: &style}
	seen := map[layout.BoxSourceRef]bool{}
	for i, b := range inputs {
		if err := ctx.Err(); err != nil {
			return layout.FitFailed, err
		}
		if !b.Valid() || seen[b.SourceIdentity()] {
			return layout.FitFailed, fmt.Errorf("%w: invalid or repeated block entry", ErrInvalidPreparation)
		}
		seen[b.SourceIdentity()] = true
		root.Children = append(root.Children, b.node(layout.BoxID(i+2)))
	}
	if len(inputs) == 0 {
		if _, err := layout.EmptyBox(req.Width, req.Height); err != nil {
			return layout.FitFailed, err
		}
		if req.Complete && req.Height != 0 {
			return layout.FitFailed, layout.ErrInvalidFit
		}
		if err := ctx.Err(); err != nil {
			return layout.FitFailed, err
		}
		return layout.FitExhausted, nil
	}
	fitter, err := layout.NewStructuralFitterWithOptions(root, nil, layout.StructuralFitOptions{Containers: executor, Fragments: req.Fragments})
	if err != nil {
		return layout.FitFailed, err
	}
	var freezeErr error
	status, err := fitter.Enumerate(ctx, layout.FitRequest{Width: req.Width, Height: req.Height, Complete: req.Complete, MaxSteps: req.MaxSteps}, func(a layout.FitAlternative) bool {
		if !a.Progress() {
			return true
		}
		candidate, e := freezeBlockSelection(inputs, a)
		if e != nil {
			freezeErr = e
			return false
		}
		if !req.Complete {
			fits, e := layout.BoxFits(candidate.box, req.Width, req.Height)
			if e != nil {
				freezeErr = e
				return false
			}
			if !fits {
				return true
			}
		}
		return yield(candidate)
	})
	if freezeErr != nil {
		return layout.FitFailed, freezeErr
	}
	return status, err
}

func freezeBlockSelection(inputs []Block, best layout.FitAlternative) (BlockSelection, error) {
	geometry, used, custom := best.Geometry(), best.UsedValues(), best.CustomSelections()
	selected := BlockSelection{}
	var children []layout.Placement
	for i := 0; i < len(custom); i++ {
		b := inputs[i]
		id := layout.BoxID(i + 2)
		a, ok := custom[id]
		if !ok || !a.Matches(b.Custom()) {
			return BlockSelection{}, ErrPreparationProtocol
		}
		g, ok := geometry[id]
		if !ok {
			return BlockSelection{}, ErrPreparationProtocol
		}
		output, err := b.retain(a, g, used[id])
		if err != nil {
			return BlockSelection{}, err
		}
		children = append(children, layout.Placement{Box: output, X: g.Frame.X, Y: g.Frame.Y})
		if a.Last() {
			selected.count++
		} else {
			if i != len(custom)-1 {
				return BlockSelection{}, ErrPreparationProtocol
			}
			rest := *b.data
			rest.content = a.Rest()
			rest.offset += a.Progress()
			selected.rest = append(selected.rest, Block{&rest})
			selected.units = a.Progress()
		}
	}
	selected.rest = append(selected.rest, inputs[len(custom):]...)
	extent := best.Extent()
	output, err := layout.Compose(layout.CompositionSpec{Width: extent.W, Height: extent.H, Children: children})
	if err == nil {
		err = ValidateBox(output)
	}
	if err != nil {
		return BlockSelection{}, err
	}
	selected.box = output
	return selected, nil
}

func (b Block) retain(selection layout.CustomSelection, g layout.LayoutGeometry, u layout.UsedValues) (layout.Box, error) {
	interior := selection.Box()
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
	c := FitContainer{Box: source, First: selection.First(), Last: selection.Last(), Geometry: g, Edges: layout.BoxEdges{Margin: u.Margin, Padding: u.Padding, Border: u.Border}, Paint: info.Paint}
	f := &FitFragment{allocationBounds: g.Frame, contentBounds: g.Frame, root: source, extent: layout.InlineExtent{W: g.Frame.W, H: g.Frame.H}, geometry: map[Box]layout.LayoutGeometry{source: g}, used: map[Box]layout.UsedValues{source: u}, containers: []FitContainer{c}, selected: map[Box]retainedSelection{source: {container: c, isContainer: true}}}
	ref := source.SourceIdentity()
	claims := []boxClaim{{source: ref, kind: claimCustomRange, from: layout.ParagraphPosition{Step: b.data.offset}, to: layout.ParagraphPosition{Step: b.data.offset + selection.Progress()}}}
	if selection.First() {
		claims = append(claims, boxClaim{source: ref, kind: claimOpening})
	}
	if selection.Last() {
		claims = append(claims, boxClaim{source: ref, kind: claimClosing})
	}
	if b.data.tableBody.Valid() {
		body := b.data.tableBody.SourceIdentity()
		if selection.First() {
			claims = append(claims, boxClaim{source: body, kind: claimOpening})
		}
		if selection.Last() {
			claims = append(claims, boxClaim{source: body, kind: claimClosing})
		}
	}
	attachment := layout.BoxAttachment{Allocations: []layout.RetainedAllocation{{Source: ref, Bounds: g.Frame}}}
	spec := layout.CompositionSpec{Width: g.Frame.W, Height: g.Frame.H, Children: []layout.Placement{{Box: interior, X: g.Content.X, Y: g.Content.Y}}}
	return newFinishedBox(spec, attachment, finishedBoxPayload{fragment: f, claims: claims})
}

// MeasureBlock returns intrinsic border-box widths in CSS pixels. Width
// provides the containing width. A responsive block needs a matching executor.
func MeasureBlock(ctx context.Context, b Block, width float32, executor layout.ContainerExecutor) (layout.IntrinsicWidths, error) {
	if !b.Valid() {
		return layout.IntrinsicWidths{}, ErrInvalidPreparation
	}
	return layout.MeasureIntrinsicWithContainers(ctx, b.node(1), layout.ResolveContext{ContainingBlock: layout.Rect{W: width}}, nil, nil, executor)
}
