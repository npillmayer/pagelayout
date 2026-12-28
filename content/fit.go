package content

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// ErrFitInterrupted means fitting stopped before all alternatives were enumerated.
// An interrupted enumeration cannot establish that no fitting alternative exists.
var ErrFitInterrupted = errors.New("content fitting interrupted before exhaustion")

// GroupFitRequest borrows only value views and an opaque checkpoint. Geometry
// is in CSS pixels; Height is a conservative ceiling before fragment edges and
// margins. Complete requests (including atomic interiors) have no height cut;
// Height is zero and the provider must include a complete suffix. Partial
// choices may also be yielded, but completion ignores them.
// At a fixed width and exact input checkpoint, height only limits acceptance:
// raising it must preserve legal prefixes and their continuation behavior.
type GroupFitRequest struct {
	Markers         []layout.InlineMarker
	ConsumedMarkers []layout.BoxID

	FirstLine         layout.FirstLineMinimum
	Group, Owner      Box
	Width, Height     float32
	AllowTextOverflow bool
	Complete          bool
	From              layout.ParagraphPosition
	Checkpoint        layout.FitPayload
	Used              layout.UsedValuesView
	Atomics           []layout.ParagraphAtomic
}

// GroupFitter executes retained preparation synchronously under the session's
// reservation. Honor the core prefix/payload protocol and a false yield. Never
// retain borrowed views/handles, release handles, or reenter the session.
type GroupFitter interface {
	GroupMeasurer
	FitGroup(context.Context, GroupHandle, GroupFitRequest, func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error)
}

// ParagraphOutput supplies the line count used to assess a frozen fragment.
// Zero lines is valid for empty material. The count describes this occurrence,
// not the entire source paragraph or its previously accepted prefix.
type ParagraphOutput interface {
	layout.FitPayload
	LineCount() uint64
}

// ParagraphEvents exposes annotations actually reached by the rendered prefix.
// Implement it for groups with owning-anchor events. Logical byte advancement
// alone is insufficient for silent discretionary material. Return copied events.
type ParagraphEvents interface{ PlacedEvents() []GroupEvent }

type fitIdentity struct {
	preparation PreparationID
	root        Box
	bound       *fitTree // nil when source membership and order are unchanged
}

// Fitter owns one immutable structural program and its preparation identity.
// It retains no session or backend between calls. Opening a whole input
// creates a distinct program. A continuation binds its exact program.
type Fitter struct {
	id            *fitIdentity
	core          *layout.StructuralFitter
	relay         *fitRelay
	groups        map[Box]GroupInfo
	order         []Box
	boxes         map[layout.BoxID]Box
	before, after map[Box]layout.StructuralBoundary
}

// NewFitter checks the live pair and complete subtree preparation coverage,
// without executing any backend. The root must be a covered normal-flow block.
func NewFitter(p *PreparedSnapshot, s *PreparationSession, root Box) (*Fitter, error) {
	return NewFitterForInput(p.fitterInput(root, FitContinuation{}), s)
}

// NewFitterForInput opens a prepared scope using its matching idle session.
// A whole input starts a fresh program. For a [BindSequenceChild] result,
// the program covers the child with its own edges, paragraph order, optional
// heading and keeps. Its parent and siblings are outside the program.
//
// An input with a continuation reopens its exact program as in [NewFitterFrom].
// Pass input.Continuation() to [Fit] or [Fitter.MeasureIntrinsic] to resume.
// A zero request checkpoint always starts at the program root.
// Construction performs no measurement or layout. Failure returns a nil
// fitter. A zero input or mismatched preparation gives [ErrInvalidPreparation].
// A closed or busy session gives [ErrClosedSession] or [ErrSessionBusy].
func NewFitterForInput(input PreparedInput, s *PreparationSession) (*Fitter, error) {
	return input.openFitter(s, nil)
}

// NewFitterWithInteriors builds one structural program for the document's
// residual main root using bindings from [BindSequence], [BindSequenceWithKeeps]
// or [BindArrangement].
// Each binding must belong to p and claim a distinct subtree below root.
// Hosts can share ordinary ancestors. A host cannot contain another
// document binding, even inside a panel slot. Use [BindSequenceChild]
// for a sequence owned by a panel.
// Registration order does not change document order. The original source
// boxes and prepared paragraphs retain their identities.
// Stops inside a keep return [layout.ErrUnsupportedFit] from [Fitter.Boundary].
// A formatted host has only its outer cuts. Its children are fitted through
// [ArrangementExecutor] under the parent's reservation.
//
// Like [NewFitter], construction checks the live pair without backend work.
// Resume with this fitter or [NewFitterFrom] and the exact continuation.
func NewFitterWithInteriors(p *PreparedSnapshot, s *PreparationSession, root Box, interiors ...PreparedInterior) (*Fitter, error) {
	if len(interiors) == 0 {
		return nil, fitFailure(root, fmt.Errorf("%w: at least one prepared interior required", ErrInvalidPreparation))
	}
	return p.fitterInput(root, FitContinuation{}).openFitter(s, interiors)
}

// NewFitterFrom binds a retained exact continuation's program to the matching
// live preparation. It checks subtree coverage without executing a backend.
// This also binds programs produced by PreparedSnapshot.BlockChild or ParagraphChild.
// Pass from to Fit to resume; a zero FitRequest.Continuation still starts at the
// program root. The returned fitter shares from's exact program qualification.
func NewFitterFrom(p *PreparedSnapshot, s *PreparationSession, from FitContinuation) (*Fitter, error) {
	if !from.Valid() {
		return nil, &PreparationError{Stage: StageAccess, Err: ErrInvalidPreparation}
	}
	return NewFitterForInput(p.fitterInput(from.id.root, from), s)
}

// The root-based constructors check coverage and checkpoint ownership
// under the same reservation as the prepared-input constructor.
func (p *PreparedSnapshot) fitterInput(root Box, from FitContinuation) PreparedInput {
	if p == nil {
		return PreparedInput{}
	}
	return PreparedInput{prepared: *p, root: root, from: from}
}

func (input PreparedInput) openFitter(s *PreparationSession, interiors []PreparedInterior) (*Fitter, error) {
	var out *Fitter
	err := s.withAccess(&input.prepared, func(st *preparationState) error {
		var err error
		out, err = st.newFitter(input, interiors)
		return err
	})
	return out, err
}

// newFitter uses the preparation already reserved by withAccess. A child
// gets a separate structural program and relay under that same reservation.
func (st *preparationState) newFitter(input PreparedInput, interiors []PreparedInterior) (*Fitter, error) {
	p := &input.prepared
	root, from := input.root, input.from
	if st == nil || !st.busy || p.data != st.prepared || !p.Covers(root) ||
		!layout.IsBlockLevel(root.node().Box) && !(from.Valid() && root.node().Box == layout.BoxAnonymousInline) {
		return nil, &PreparationError{Stage: StageAccess, Err: ErrInvalidPreparation}
	}
	var tree *fitTree
	var err error
	switch {
	case from.Valid():
		if from.id.preparation != p.ID() || from.id.root != root || input.sequence != nil || len(interiors) != 0 {
			return nil, fitFailure(root, ErrInvalidPreparation)
		}
	case input.sequence != nil:
		if len(interiors) != 0 {
			return nil, fitFailure(root, ErrInvalidPreparation)
		}
		tree, err = p.sequenceRoot(root, input.sequence)
	case len(interiors) != 0:
		tree, err = p.interiorRoot(root, interiors)
	}
	if err != nil {
		return nil, err
	}
	return st.fitterForTree(p, root, from, tree)
}

// Bind the checked structural program under the caller's session reservation.
// On resume the CSS checkpoint already owns the exact program, including
// any keeps. The native tree supplies membership and source identities.
func (st *preparationState) fitterForTree(p *PreparedSnapshot, root Box, from FitContinuation, tree *fitTree) (*Fitter, error) {
	var id *fitIdentity
	if from.Valid() {
		id = from.id
		tree = id.bound
	} else {
		id = &fitIdentity{preparation: p.ID(), root: root}
		if tree != nil && len(tree.hosts) != 0 {
			id.bound = tree
		}
	}
	f := &Fitter{id: id}
	sourceRoot := root.node()
	if tree != nil {
		sourceRoot = tree.root
	}
	// A detached group's preparation still belongs to its original owner.
	// Enumerate that single-group source container for coverage and identity;
	// the core program independently supplies the undecorated layout role.
	if sourceRoot.Box == layout.BoxAnonymousInline {
		index, ok := p.data.index[root]
		if !ok {
			return nil, fitFailure(root, ErrInvalidPreparation)
		}
		owner := p.data.inputs[index].Owner
		sourceRoot = owner.node()
		if sourceRoot == nil || !layout.IsBlockLevel(sourceRoot.Box) || len(sourceRoot.Children) != 1 || sourceRoot.Children[0].BoxID != root.id {
			return nil, fitFailure(root, ErrInvalidPreparation)
		}
	}
	if err := f.indexTree(sourceRoot, st); err != nil {
		return nil, err
	}
	f.before, f.after = map[Box]layout.StructuralBoundary{}, map[Box]layout.StructuralBoundary{}
	for _, b := range root.owner.trees[root.tree].provenance.Boundaries() {
		box := Box{root.owner, root.tree, b.Box}
		if b.Edge == layout.BoundaryBefore {
			f.before[box] = b
		} else {
			f.after[box] = b
		}
	}
	f.relay = &fitRelay{fitter: f}
	options := layout.StructuralFitOptions{Intrinsic: f.relay, Markers: markerService{root}, Containers: f.relay}
	var err error
	if from.Valid() {
		f.core, err = layout.NewStructuralFitterFrom(from.core, f.relay, options)
	} else {
		f.core, err = layout.NewStructuralFitterWithOptions(sourceRoot, f.relay, options)
	}
	if err != nil {
		return nil, fitFailure(root, err)
	}
	if root.owner.standalone {
		// Standalone text has no normalization provenance. Reuse the
		// core program's real paragraph cuts for logical inspection instead
		// of inventing source boundaries or reconstructing a checkpoint.
		for _, box := range append([]Box{root}, f.order...) {
			before, err := f.core.Boundary(box.id, layout.BoundaryBefore)
			if err != nil {
				return nil, fitFailure(root, err)
			}
			after, err := f.core.Boundary(box.id, layout.BoundaryAfter)
			if err != nil {
				return nil, fitFailure(root, err)
			}
			f.before[box], f.after[box] = before.Info(), after.Info()
		}
	}
	return f, nil
}

// Root returns the source block or detached paragraph group covered by this
// fitter, or an invalid Box for a nil fitter.
func (f *Fitter) Root() Box {
	if f == nil || f.id == nil {
		return Box{}
	}
	return f.id.root
}

// FitContinuation is an immutable checkpoint qualified by program and preparation.
// The zero value requests the beginning of the fitted root; logical positions cannot
// replace a continuation. Resumption requires the matching live session.
type FitContinuation struct {
	id   *fitIdentity
	core layout.FitContinuation
}

// Valid reports whether this value contains an exact fitting checkpoint.
func (c FitContinuation) Valid() bool { return c.id != nil && c.core.Valid() }

// A partially qualified checkpoint cannot stand for a whole input.
func (c FitContinuation) isZero() bool { return c.id == nil && !c.core.Valid() }

// FitPosition is inspection/comparison only, never resumption authority.
type FitPosition struct {
	id      *fitIdentity
	core    layout.FitPosition
	logical LogicalPosition
}

// Logical returns the source-qualified inspection coordinate, including the
// backend's within-offset step. It is never resumption authority.
func (p FitPosition) Logical() LogicalPosition { return p.logical }

// Owns checks opaque continuation identity without executing a backend.
func (f *Fitter) Owns(c FitContinuation) bool {
	return f != nil && f.id != nil && c.id == f.id && c.Valid()
}

// Contains reports whether box is part of this fitter's structural program.
// An arranged host is present. Its children belong to separate child fitters.
// Membership alone does not guarantee a legal page cut.
func (f *Fitter) Contains(box Box) bool {
	return f != nil && f.id != nil && box.Valid() && f.boxes[box.id] == box
}

// FitPositionInfo describes a structural endpoint or paragraph position for inspection.
// Complete means the entire fitted root has been consumed.
type FitPositionInfo struct {
	Next      Box
	Paragraph layout.ParagraphPosition
	Complete  bool
}

// Info returns a copied description of the fitted endpoint.
func (p FitPosition) Info() FitPositionInfo {
	if p.id == nil {
		return FitPositionInfo{}
	}
	i := p.core.Info()
	next := Box{}
	if i.Next != 0 {
		next = p.id.box(i.Next)
	}
	return FitPositionInfo{next, i.Paragraph, i.Complete}
}

// Compare orders positions from the same program. It returns false for different
// or invalid program identities; equal coordinates do not authorize cursor exchange.
func (p FitPosition) Compare(q FitPosition) (int, bool) {
	if p.id == nil || p.id != q.id {
		return 0, false
	}
	return p.core.Compare(q.core)
}

// FitBoundary is a structural stop qualified by one fitter. Its zero value imposes no stop.
type FitBoundary struct {
	id   *fitIdentity
	core layout.FitBoundary
}

// Boundary identifies the before/after edge of a box in this fitter. A cut
// inside an arrangement returns [layout.ErrUnsupportedFit] at the original
// descendant. A foreign box returns [ErrInvalidPreparation].
func (f *Fitter) Boundary(box Box, edge layout.BoundaryEdge) (FitBoundary, error) {
	if !f.Contains(box) {
		if f.hiddenByArrangement(box) {
			return FitBoundary{}, fitFailure(box, layout.ErrUnsupportedFit)
		}
		return FitBoundary{}, fitFailure(f.Root(), ErrInvalidPreparation)
	}
	b, err := f.core.Boundary(box.id, edge)
	if err != nil {
		return FitBoundary{}, fitFailure(box, err)
	}
	return FitBoundary{f.id, b}, nil
}

// BoundaryAt accepts structural source-plan positions. Text positions require
// paragraph coverage and cannot be turned into structural stop authority.
func (f *Fitter) BoundaryAt(p LogicalPosition) (FitBoundary, error) {
	if !p.Valid() {
		return FitBoundary{}, fitFailure(f.Root(), ErrInvalidPreparation)
	}
	if p.textPosition {
		return FitBoundary{}, fitFailure(p.box, layout.ErrUnsupportedFit)
	}
	return f.Boundary(p.box, p.edge)
}

// FitRequest supplies receiving dimensions in CSS pixels and an exact starting cursor.
// Zero Continuation starts at the root; zero Stop permits fitting to the root end.
// IncludeEmpty permits the core's nonprogressing alternative. MaxSteps zero imposes
// no core work cap. Dimensions must be finite and nonnegative.
type FitRequest struct {
	// Containers is borrowed only for this call. Supply it again when resuming
	// responsive hosts. Authored arrangements require [ArrangementExecutor].
	Containers    layout.ContainerExecutor
	Width, Height float32
	// Complete lays out the entire available scope, retaining finite overflow.
	// Height, Stop, IncludeEmpty and DeferVerticalBounds must be zero.
	Complete     bool
	Continuation FitContinuation
	Stop         FitBoundary
	IncludeEmpty bool
	MaxSteps     uint64
	// DeferVerticalBounds is for intermediate same-frame branch composition.
	// Call ComposeFragments and require Fits before publishing the result.
	DeferVerticalBounds bool
}

// Fit enumerates a complete candidate set transactionally. Interrupted/failed
// runs return nil, even if core discovered earlier alternatives. Prior cursors,
// source banks and frozen fragments remain valid. Serialize all session use.
func Fit(ctx context.Context, p *PreparedSnapshot, s *PreparationSession, f *Fitter, req FitRequest, backend GroupFitter) ([]FitAlternative, error) {
	var out []FitAlternative
	err := s.withAccess(p, func(st *preparationState) error {
		var err error
		out, err = st.fit(ctx, f, req, backend)
		return err
	})
	return out, err
}

// fit runs and freezes the whole enumeration while the caller owns the
// session reservation. A failure discards every provisional alternative.
func (st *preparationState) fit(ctx context.Context, f *Fitter, req FitRequest, backend GroupFitter) ([]FitAlternative, error) {
	p := PreparedSnapshot{st.prepared}
	if f == nil || f.id == nil || f.id.preparation != p.ID() || !p.Covers(f.Root()) || nilInterface(backend) || ctx == nil {
		return nil, &PreparationError{Stage: StageAccess, Err: ErrInvalidPreparation}
	}
	if req.Continuation.id != nil && req.Continuation.id != f.id || req.Stop.id != nil && req.Stop.id != f.id {
		return nil, fitFailure(f.Root(), ErrInvalidPreparation)
	}
	f.relay.state, f.relay.backend, f.relay.ctx = st, backend, ctx
	f.relay.measurer = backend
	f.relay.containers = req.Containers
	defer func() { *f.relay = fitRelay{fitter: f} }()
	var choices []layout.FitAlternative
	status, err := f.core.Enumerate(ctx, layout.FitRequest{
		Width: req.Width, Height: req.Height, Complete: req.Complete,
		Continuation: req.Continuation.core, Stop: req.Stop.core,
		IncludeEmpty: req.IncludeEmpty, MaxSteps: req.MaxSteps,
		DeferVerticalBounds: req.DeferVerticalBounds,
	}, func(a layout.FitAlternative) bool {
		choices = append(choices, a)
		return true
	})
	if err != nil {
		return nil, fitFailure(f.Root(), err)
	}
	if status != layout.FitExhausted {
		return nil, fitFailure(f.Root(), ErrFitInterrupted)
	}
	var out []FitAlternative
	for _, a := range choices {
		if err := ctx.Err(); err != nil {
			return nil, fitFailure(f.Root(), err)
		}
		fragment, err := f.freezeFragment(a, st.prepared)
		if err != nil {
			return nil, fitFailure(f.Root(), err)
		}
		logical, err := f.logicalPosition(a.End(), st)
		if err != nil {
			return nil, fitFailure(f.Root(), err)
		}
		out = append(out, FitAlternative{fragment, FitContinuation{f.id, a.Continuation()}, FitPosition{f.id, a.End(), logical}, a.Progress(), a.Complete(), a.StopReached()})
	}
	return out, nil
}

func (f *Fitter) logicalPosition(end layout.FitPosition, st *preparationState) (LogicalPosition, error) {
	root := f.Root()
	s := root.owner
	before, after := f.before, f.after
	i := end.Info()
	if i.Complete {
		return s.logical(root.tree, after[root], SourceRef{}), nil
	}
	box := f.boxes[i.Next]
	if f.id.bound != nil {
		if ref, ok := f.id.bound.extra[i.Next]; ok {
			// A pending heading precedes the section's first authored
			// byte. Its mandatory opening keep rules out partial progress.
			if i.Paragraph != (layout.ParagraphPosition{}) {
				return LogicalPosition{}, ErrPreparationProtocol
			}
			box = ref.host
		}
	}
	p := s.logical(root.tree, before[box], SourceRef{})
	if !p.Valid() {
		return LogicalPosition{}, ErrPreparationProtocol
	}
	if i.Paragraph != (layout.ParagraphPosition{}) {
		index, ok := st.prepared.index[box]
		if !ok {
			return LogicalPosition{}, ErrPreparationProtocol
		}
		input := st.prepared.inputs[index]
		if i.Paragraph.Offset > uint64(len(input.Text)) {
			return LogicalPosition{}, ErrPreparationProtocol
		}
		p.group, p.offset, p.textPosition, p.step = box, i.Paragraph.Offset, true, i.Paragraph.Step
		events := []PositionedEvent{{Position: p}}
		canonicalizeEventPositions([]GroupInput{input}, before, after, events)
		p = events[0].Position
	}
	return p, nil
}

func fitFailure(root Box, err error) error {
	var detail *PreparationError
	if errors.As(err, &detail) {
		return err
	}
	i, _ := root.Info()
	return &PreparationError{Stage: StageFitting, Owner: root, Source: i.Context, Err: err}
}

type fitRelay struct {
	containers layout.ContainerExecutor
	ctx        context.Context
	fitter     *Fitter
	state      *preparationState
	backend    GroupFitter
	measurer   GroupMeasurer
}

func (r *fitRelay) ComposeContainer(ctx context.Context, key layout.Capability, req layout.ContainerRequest) (layout.Box, error) {
	if in, ok := r.fitter.id.bound.arrangement(key); ok {
		box, err := r.composeArrangement(ctx, in, key, req)
		if err != nil {
			return layout.Box{}, in.arrangementFailure(StageFitting, "compose", err)
		}
		return box, nil
	}
	d, ok := r.fitter.Root().owner.containers[key]
	if !ok || nilInterface(r.containers) {
		return layout.Box{}, &layout.ExtensionError{Capability: key, Op: "compose", Err: layout.ErrUnsupportedCapability}
	}
	box, err := d.compose(ctx, r.containers, req)
	if err != nil {
		return layout.Box{}, containerFailure(key, "compose", err)
	}
	// CSS checks exact allocation width before enumerating splits.
	return box, nil
}

func (r *fitRelay) MeasureContainer(ctx context.Context, key layout.Capability, req layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	var w layout.IntrinsicWidths
	var err error
	in, authored := r.fitter.id.bound.arrangement(key)
	if authored {
		w, err = r.measureArrangement(ctx, in, key, req)
	} else if _, ok := r.fitter.Root().owner.containers[key]; ok && !nilInterface(r.containers) {
		w, err = r.containers.MeasureContainer(ctx, key, req)
	} else {
		err = layout.ErrUnsupportedCapability
	}
	// Reject invalid bounds here so the error still identifies the formatter.
	if err == nil && (!finiteBound(float64(w.MinContent)) || !finiteBound(float64(w.MaxContent)) || w.MinContent < 0 || w.MaxContent < w.MinContent) {
		err = layout.ErrInvalidBox
	}
	if err != nil {
		if authored {
			return layout.IntrinsicWidths{}, in.arrangementFailure(StageMeasurement, "measure", err)
		}
		return layout.IntrinsicWidths{}, containerFailure(key, "measure", err)
	}
	return w, nil
}

func containerFailure(key layout.Capability, op string, err error) error {
	var detail *layout.ExtensionError
	if errors.As(err, &detail) && detail.Capability == key {
		return err
	}
	return &layout.ExtensionError{Capability: key, Op: op, Err: err}
}

func (r *fitRelay) EnumerateParagraph(ctx context.Context, req layout.ParagraphFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	g, owner := r.fitter.boxes[req.Group], r.fitter.boxes[req.Owner]
	info, ok := r.fitter.groups[g]
	if !ok || info.Owner != owner || r.state == nil || r.backend == nil {
		return layout.FitFailed, ErrPreparationProtocol
	}
	var status layout.FitEnumeration
	err := r.state.useGroup(g, owner, func(h GroupHandle) error {
		var err error
		status, err = r.backend.FitGroup(ctx, h, GroupFitRequest{Markers: slices.Clone(req.Markers), ConsumedMarkers: slices.Clone(req.ConsumedMarkers), FirstLine: req.FirstLine, Group: g, Owner: owner, AllowTextOverflow: req.AllowTextOverflow, Width: req.Width, Height: req.Height, Complete: req.Complete, From: req.From, Checkpoint: req.Checkpoint, Used: req.Used, Atomics: req.Atomics}, yield)
		if err != nil {
			return preparationFailure(StageFitting, info, err)
		}
		return nil
	})
	if err != nil {
		return layout.FitFailed, err
	}
	return status, nil
}

// FragmentID identifies one paragraph occurrence, independently of its group's
// source identity. Alternatives and successive receivers have distinct IDs.
type FragmentID struct{ token *fragmentIdentity }
type fragmentIdentity struct{ marker byte }

// Valid reports whether this ID identifies a published paragraph occurrence.
func (id FragmentID) Valid() bool { return id.token != nil }

// FitParagraph describes one placed paragraph occurrence, including an atomic interior.
// From and To are backend logical positions; X, Y and Extent use receiver-relative
// CSS pixels. Output is frozen backend data, not a continuation.
// A detached paragraph retains its source Owner without publishing that owner's
// geometry; X/Y already identify its receiving-rectangle origin.
type FitParagraph struct {
	ID                         FragmentID
	Group, Owner, ParentAtomic Box
	From, To                   layout.ParagraphPosition
	Complete                   bool
	X, Y                       float32 // receiving-rectangle coordinates, CSS pixels
	Extent                     layout.InlineExtent
	TextBounds                 layout.Rect
	AllowTextOverflow          bool
	Output                     layout.FitPayload
}

// FitContainer describes one container occurrence with its used fragment edges and paint.
// First and Last control opening/closing edges. Geometry uses parent-content coordinates.
type FitContainer struct {
	Box         Box
	First, Last bool
	Geometry    layout.LayoutGeometry
	Edges       layout.BoxEdges
	Paint       Paint
}

// FitFragment is renderable selected material without continuation, fitter,
// session or backend. Geometry and paint are copied. Paragraph payloads are cloned
// on inspection. Only selected atomic and custom interiors are included.
type FitFragment struct {
	selected                        map[Box]retainedSelection
	boundChildren                   map[Box][]Box // selected direct children of changed hosts only
	interiors                       map[Box]layout.Box
	arranged                        arrangementPlacement
	markers                         []PlacedMarker
	root                            Box
	extent                          layout.InlineExtent
	allocationBounds, contentBounds layout.Rect
	geometry                        map[Box]layout.LayoutGeometry
	used                            map[Box]layout.UsedValues
	containers                      []FitContainer
	paragraphs                      []FitParagraph
}

// Root returns the source block or detached paragraph group represented by this fragment.
func (f *FitFragment) Root() Box {
	if f == nil {
		return Box{}
	}
	return f.root
}

// Extent returns the standalone fitted allocation, before sibling composition.
// Use FrameComposition.Extent for the occupied extent of composed material.
func (f *FitFragment) Extent() layout.InlineExtent {
	if f == nil {
		return layout.InlineExtent{}
	}
	return f.extent
}

// Geometry returns a copied box-geometry map in CSS pixels. RelativeTo identifies
// the parent content origin; root geometry is relative to the receiver.
func (f *FitFragment) Geometry() map[Box]layout.LayoutGeometry {
	if f == nil {
		return nil
	}
	return maps.Clone(f.geometry)
}

// UsedValues returns a copied map of widths and edges resolved for this fragment.
func (f *FitFragment) UsedValues() map[Box]layout.UsedValues {
	if f == nil {
		return nil
	}
	return maps.Clone(f.used)
}

// Containers returns copied container occurrences with fragment-specific edges and paint.
func (f *FitFragment) Containers() []FitContainer {
	if f == nil {
		return nil
	}
	return slices.Clone(f.containers)
}

// Paragraphs returns copied paragraph occurrences, cloning each backend output payload.
func (f *FitFragment) Paragraphs() []FitParagraph {
	if f == nil {
		return nil
	}
	out := slices.Clone(f.paragraphs)
	for i := range out {
		out[i].Output = out[i].Output.Clone()
	}
	return out
}

// FitAlternative pairs a frozen fragment with its exact remainder and completion facts.
// Only alternatives returned by Fit are valid; inspect Progress before placing one.
type FitAlternative struct {
	fragment                 *FitFragment
	continuation             FitContinuation
	end                      FitPosition
	progress, complete, stop bool
}

// Fragment returns frozen output that can outlive the fitter and execution session.
func (a FitAlternative) Fragment() *FitFragment { return a.fragment }

// Continuation returns the exact checkpoint for resuming this alternative.
func (a FitAlternative) Continuation() FitContinuation { return a.continuation }

// End returns the fitted endpoint for inspection and comparison.
func (a FitAlternative) End() FitPosition { return a.end }

// Progress reports logical material advancement, including zero-height material.
func (a FitAlternative) Progress() bool { return a.progress }

// Complete reports exhaustion of the entire source root, not just the receiver.
func (a FitAlternative) Complete() bool { return a.complete }

// StopReached reports that fitting reached the requested structural stop.
func (a FitAlternative) StopReached() bool { return a.stop }

func (f *Fitter) freezeFragment(a layout.FitAlternative, prepared *preparedData) (*FitFragment, error) {
	out := &FitFragment{root: f.Root(), extent: a.Extent(), allocationBounds: a.AllocationBounds(), contentBounds: a.ContentBounds(), geometry: map[Box]layout.LayoutGeometry{}, used: map[Box]layout.UsedValues{}}
	markers, err := retainMarkers(f.Root(), a.Markers())
	if err != nil {
		return nil, err
	}
	out.markers = markers
	geometry := a.Geometry()
	for id, g := range geometry {
		out.geometry[f.boxes[id]] = g
	}
	for id, u := range a.UsedValues() {
		out.used[f.boxes[id]] = u
	}
	custom := a.CustomSelections()
	if len(custom) != 0 {
		out.interiors = make(map[Box]layout.Box, len(custom))
	}
	for _, c := range a.Containers() {
		box := f.boxes[c.Box]
		info, ok := box.Info()
		if !ok {
			return nil, ErrPreparationProtocol
		}
		if input := f.id.bound.custom(box); input.Valid() {
			selection, ok := custom[c.Box]
			if !ok || !selection.Matches(input) || selection.First() != c.First || selection.Last() != c.Last {
				return nil, fmt.Errorf("%w: mismatched custom interior for box %d", ErrPreparationProtocol, c.Box)
			}
			if input.Capability().Valid() && (!c.First || !c.Last || selection.Rest().Valid()) {
				return nil, fmt.Errorf("%w: partial responsive interior for box %d", ErrPreparationProtocol, c.Box)
			}
			// Only the finished interior belongs to the page. The input and
			// any continuation stay with the fitter.
			out.interiors[box] = selection.Box()
			if in, ok := f.id.bound.arrangement(input.Capability()); ok {
				if err := out.arranged.collect(f, prepared, in, selection.Box()); err != nil {
					return nil, in.arrangementFailure(StageFitting, "compose", err)
				}
			}
			delete(custom, c.Box)
		}
		out.containers = append(out.containers, FitContainer{box, c.First, c.Last, c.Geometry, c.Edges, info.Paint})
	}
	if len(custom) != 0 {
		return nil, fmt.Errorf("%w: custom interior without a selected wrapper", ErrPreparationProtocol)
	}
	paragraphs := map[Box]layout.ParagraphFragment{}
	add := func(p layout.ParagraphFragment) error {
		box := f.boxes[p.Group]
		info, ok := f.groups[box]
		if !ok || info.Owner != f.boxes[p.Owner] || nilInterface(p.Output) {
			return ErrPreparationProtocol
		}
		if _, exists := paragraphs[box]; exists {
			return fmt.Errorf("%w: duplicate group in one fragment", ErrPreparationProtocol)
		}
		paragraphs[box] = p
		return nil
	}
	for _, p := range a.Paragraphs() {
		if err := add(p); err != nil {
			return nil, err
		}
		for _, atomic := range p.Atomics() {
			for _, inner := range atomic.Paragraphs() {
				if err := add(inner); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, box := range f.order {
		p, ok := paragraphs[box]
		if !ok {
			continue
		}
		parent := p.Owner
		if box == f.Root() {
			// A detached paragraph has no owner rectangle in the selection.
			parent = 0
		}
		x, y, err := receiverPoint[float32](geometry, parent, 0, 0)
		if err != nil {
			return nil, err
		}
		out.paragraphs = append(out.paragraphs, FitParagraph{FragmentID{&fragmentIdentity{}}, box, f.boxes[p.Owner], f.groups[box].ParentAtomic, p.From, p.To, p.Complete, x, y, p.Extent, p.TextBounds, p.AllowTextOverflow, p.Output})
	}
	if f.id.bound != nil {
		out.retainBoundChildren(f.id.bound, f.boxes)
	}
	return out, nil
}

// AllocationBounds returns copied receiver-relative allocated/structural bounds.
// Composition rebuilds these outward bounds from translated placements and the
// fragment's standalone margin envelope; Extent keeps its standalone value.
func (f *FitFragment) AllocationBounds() layout.Rect {
	if f == nil {
		return layout.Rect{}
	}
	return f.allocationBounds
}

// ContentBounds adds actual text bounds, including owner-permitted overflow.
// After composition it outwardly encloses the translated retained material.
func (f *FitFragment) ContentBounds() layout.Rect {
	if f == nil {
		return layout.Rect{}
	}
	return f.contentBounds
}
