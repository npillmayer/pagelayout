package content

import (
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// ErrOverlappingContent rejects undeclared duplicate logical consumption.
var ErrOverlappingContent = errors.New("overlapping finished-box content")

// ErrUnsupportedBox denotes a foreign attachment or a native payload copied
// onto a different box.
var ErrUnsupportedBox = errors.New("unsupported finished-box attachment")

// CoverageError identifies the second occurrence of overlapping logical content.
// Source qualifies the original local ID; Path is the copied placement path.
type CoverageError struct {
	Source layout.BoxSourceRef
	Path   []int
}

// Error reports the conflicting source and placement path.
func (e *CoverageError) Error() string {
	return fmt.Sprintf("%v: source box %d at placement %v", ErrOverlappingContent, e.Source.ID(), e.Path)
}

// Unwrap identifies the failure as [ErrOverlappingContent].
func (e *CoverageError) Unwrap() error { return ErrOverlappingContent }

type retainedSourceKey struct {
	tree TreeID
	id   layout.BoxID
}

type retainedSelection struct {
	children    []Box
	container   FitContainer
	isContainer bool
}

// BoxOutputRetainer detaches source associations in an opaque paragraph output.
// retain returns copied source facts, preserving SourceIdentity. Invoke it only
// synchronously and never retain the callback. Returned output must obey
// layout.FitPayload's ownership contract and retain no execution/checkpoint/tree.
// Payloads already independent of source handles need only implement FitPayload.
type BoxOutputRetainer interface {
	RetainBoxOutput(retain func(Box) Box) (layout.FitPayload, error)
}

type sourceDetacher struct {
	owners map[*snapshot]*snapshot // construction-only; never stored in output
}

func (d *sourceDetacher) retain(b Box) Box {
	if !b.Valid() {
		return Box{}
	}
	owner := d.owners[b.owner]
	if owner == nil {
		owner = &snapshot{retained: make(map[retainedSourceKey]BoxInfo), trees: make([]materialTree, len(b.owner.trees))}
		for i, tree := range b.owner.trees {
			owner.trees[i].scope = tree.scope
		}
		d.owners[b.owner] = owner
	}
	key := retainedSourceKey{b.tree, b.id}
	if _, exists := owner.retained[key]; !exists {
		info, _ := b.Info()
		owner.retained[key] = info
	}
	return Box{owner, b.tree, b.id}
}

type claimKind uint8

const (
	claimOpening claimKind = iota + 1
	claimClosing
	claimParagraphRange
	claimMarker
	claimImage
	claimParagraphCompletion // includes empty paragraphs
	claimCustomRange
	claimReservation // a responsive host reserves every range and edge at load time
)

// A claim records logical consumption of one source. Paragraph ranges
// include backend steps. Custom ranges count whole fragmentation units.
type boxClaim struct {
	source   layout.BoxSourceRef
	kind     claimKind
	from, to layout.ParagraphPosition
}

type finishedBoxPayload struct {
	owner    layout.Box
	table    *retainedTable
	header   *headerPermission
	fragment *FitFragment
	image    *ImageInfo
	claims   []boxClaim
}

func (p *finishedBoxPayload) Clone() layout.FitPayload { return p }

// Bind paint data to the immutable allocation, child placements and owner
// overflow policies checked by the fitter. A copied attachment can otherwise
// retain the paint data while omitting its bounds. Set the back-reference
// once before publication. Wrapping or moving the whole box preserves it.
func newFinishedBox(spec layout.CompositionSpec, facts layout.BoxAttachment, payload finishedBoxPayload) (layout.Box, error) {
	facts.Payload = &payload
	box, err := layout.NewRetainedBox(spec, facts)
	if err != nil {
		return layout.Box{}, err
	}
	payload.owner = box
	return box, nil
}

// Plain compositions carry no native data of their own.
func nativePayload(box layout.Box) (*finishedBoxPayload, error) {
	a, err := box.Attachment()
	if err != nil {
		return nil, err
	}
	if a.Payload == nil && len(a.Allocations) == 0 && len(a.Paragraphs) == 0 {
		return nil, nil
	}
	p, ok := a.Payload.(*finishedBoxPayload)
	if !ok || p == nil || p.owner != box {
		return nil, ErrUnsupportedBox
	}
	return p, nil
}

// Box adapts a native alternative to the shared finished value. It preserves
// published extent and signed geometry, snapshots source/paint facts and clones
// output, without retaining its fitter, source tree, preparation or continuation.
// This is an engine adapter; facade clients receive Box directly from Selection.
func (a FitAlternative) Box() (layout.Box, error) {
	if !a.progress {
		return layout.Box{}, nil
	}
	if a.fragment == nil || !a.fragment.root.Valid() {
		return layout.Box{}, ErrPreparationProtocol
	}
	f, attachment, claims, err := detachFragment(a.fragment)
	if err != nil {
		return layout.Box{}, err
	}
	payload := finishedBoxPayload{fragment: f, claims: claims}
	if info, ok := a.fragment.root.Info(); ok && info.Kind == layout.BoxTable {
		payload.table, err = retainTable(a.fragment)
		if err != nil {
			return layout.Box{}, err
		}
	}
	return newFinishedBox(layout.CompositionSpec{Width: f.extent.W, Height: f.extent.H}, attachment, payload)
}

func detachFragment(input *FitFragment) (*FitFragment, layout.BoxAttachment, []boxClaim, error) {
	d := sourceDetacher{owners: make(map[*snapshot]*snapshot)}
	out := &FitFragment{root: d.retain(input.root), extent: input.extent,
		allocationBounds: input.allocationBounds, contentBounds: input.contentBounds,
		geometry: make(map[Box]layout.LayoutGeometry), used: make(map[Box]layout.UsedValues), selected: make(map[Box]retainedSelection)}
	attachment := layout.BoxAttachment{}
	var claims []boxClaim
	geometry := make(map[layout.BoxID]layout.LayoutGeometry)
	for box, g := range input.geometry {
		out.geometry[d.retain(box)] = g
		geometry[box.id] = g
	}
	for box, used := range input.used {
		out.used[d.retain(box)] = used
	}
	// Coordinate parents are structural IDs, not inspection parents.
	absolute := func(g layout.LayoutGeometry) (float64, float64, error) {
		var x, y float64
		for parent, n := g.RelativeTo, 0; parent != 0; n++ {
			p, ok := geometry[parent]
			if !ok || n >= len(geometry) {
				return 0, 0, ErrPreparationProtocol
			}
			x, y = x+float64(p.Content.X), y+float64(p.Content.Y)
			parent = p.RelativeTo
		}
		return x, y, nil
	}
	for box, g := range input.geometry {
		x, y, err := absolute(g)
		if err != nil {
			return nil, layout.BoxAttachment{}, nil, err
		}
		attachment.Allocations = append(attachment.Allocations, layout.RetainedAllocation{Source: box.SourceIdentity(), Bounds: g.Frame, X: x, Y: y})
	}
	if len(input.interiors) != 0 {
		out.interiors = make(map[Box]layout.Box, len(input.interiors))
		for wrapper, interior := range input.interiors {
			out.interiors[d.retain(wrapper)] = interior
		}
		// Keep the interior at its selected wrapper in reading order. Only
		// its physical facts enter the enclosing finished box's bounds.
		err := input.visitInteriorBounds(func(a layout.RetainedAllocation) bool {
			attachment.Allocations = append(attachment.Allocations, a)
			return true
		}, func(p layout.RetainedParagraph, x, y float64) bool {
			p.X, p.Y = float32(x), float32(y)
			attachment.Paragraphs = append(attachment.Paragraphs, p)
			return true
		})
		if err != nil {
			return nil, layout.BoxAttachment{}, nil, err
		}
	}
	for _, c := range input.containers {
		c.Box = d.retain(c.Box)
		out.containers = append(out.containers, c)
	}
	for _, p := range input.paragraphs {
		payload := p.Output
		var err error
		if retainer, ok := payload.(BoxOutputRetainer); ok {
			payload, err = retainer.RetainBoxOutput(d.retain)
			if err == nil && !nilInterface(payload) {
				payload = payload.Clone()
			}
		} else if !nilInterface(payload) {
			payload = payload.Clone()
		}
		if err != nil {
			return nil, layout.BoxAttachment{}, nil, err
		}
		if nilInterface(payload) {
			return nil, layout.BoxAttachment{}, nil, ErrPreparationProtocol
		}
		width := p.Extent.W
		if u, ok := input.used[p.Owner]; ok {
			width = u.ContentWidth
		}
		attachment.Paragraphs = append(attachment.Paragraphs, p.retainedParagraph(width))
		if p.From.Compare(p.To) < 0 {
			claims = append(claims, boxClaim{source: p.Group.SourceIdentity(), kind: claimParagraphRange, from: p.From, to: p.To})
		}
		if p.Complete {
			claims = append(claims, boxClaim{source: p.Group.SourceIdentity(), kind: claimParagraphCompletion})
		}
		p.Group, p.Owner, p.ParentAtomic, p.Output = d.retain(p.Group), d.retain(p.Owner), d.retain(p.ParentAtomic), payload
		out.paragraphs = append(out.paragraphs, p)
	}
	for _, m := range input.markers {
		m.Marker.Item, m.Marker.Group = d.retain(m.Marker.Item), d.retain(m.Marker.Group)
		out.markers = append(out.markers, m)
		ref := m.Marker.Item.SourceIdentity().Scope().Ref(m.Marker.ID)
		claims = append(claims, boxClaim{source: ref, kind: claimMarker})
		x, y, err := absolute(layout.LayoutGeometry{Frame: m.Geometry.Rect, RelativeTo: m.Geometry.RelativeTo})
		if err != nil {
			return nil, layout.BoxAttachment{}, nil, err
		}
		attachment.Allocations = append(attachment.Allocations, layout.RetainedAllocation{Source: ref, Bounds: m.Geometry.Rect, X: x, Y: y})
	}
	// The crossing-container inventory excludes consumed atomic interiors.
	// Selected topology includes those containers, even when they are empty.
	var structuralClaims []boxClaim
	var selectNode func(SelectedBox)
	selectNode = func(node SelectedBox) {
		if !node.Valid() {
			return
		}
		v := retainedSelection{}
		v.container, v.isContainer = node.Container()
		if v.isContainer {
			v.container.Box = d.retain(v.container.Box)
			if v.container.First {
				structuralClaims = append(structuralClaims, boxClaim{source: v.container.Box.SourceIdentity(), kind: claimOpening})
			}
			if v.container.Last {
				structuralClaims = append(structuralClaims, boxClaim{source: v.container.Box.SourceIdentity(), kind: claimClosing})
			}
		}
		for _, child := range node.Children() {
			v.children = append(v.children, d.retain(child.Box()))
			selectNode(child)
		}
		out.selected[d.retain(node.Box())] = v
	}
	selectNode(input.SelectedRoot())
	return out, attachment, append(structuralClaims, claims...), nil
}

// BoxFragment inspects one native attachment using the existing native accessors.
// Plain compositions return nil, nil; inspect their children through layout.Box.
// The returned wrapper is independent, contains detached source facts and keeps
// no execution state. SourceIdentity joins detached and original source handles.
func BoxFragment(box layout.Box) (*FitFragment, error) {
	payload, err := nativePayload(box)
	if err != nil {
		return nil, err
	}
	if payload == nil || payload.fragment == nil {
		return nil, nil
	}
	copy := *payload.fragment
	return &copy, nil
}

// ValidateBox checks that native payloads remain on their original boxes and
// that each nested source claim is unique within this assembly. Place whole
// boxes as children when composing. Copying a payload to another allocation
// returns [ErrUnsupportedBox]. Validation consumes no source material.
func ValidateBox(box layout.Box) error {
	return validateBoxClaims(box, make(map[layout.BoxSourceRef][]boxClaim))
}

// Share seen only among boxes that will occur together. Repetition permissions
// and placement paths remain local to each finished assembly.
func validateBoxClaims(box layout.Box, seen map[layout.BoxSourceRef][]boxClaim) error {
	type repeatScope struct {
		path     []int
		identity layout.SequenceIdentity
		first    bool
		prefix   layout.Box
	}
	var scopes []repeatScope
	var repeated [][]int
	under := func(path, parent []int) bool {
		return len(path) >= len(parent) && slices.Equal(path[:len(parent)], parent)
	}
	return layout.WalkBox(box, func(v layout.BoxVisit) error {
		path := v.Occurrence.Path()
		if sequence := v.Box.Sequence(); sequence.Valid() {
			p, err := nativePayload(sequence.Prefix())
			if err != nil {
				return err
			}
			if p == nil || p.header == nil || p.header.sequence != sequence.Identity() {
				return ErrUnsupportedRepetition
			}
			prefixPath := append(slices.Clone(path), 0)
			scopes = append(scopes, repeatScope{prefixPath, sequence.Identity(), sequence.First(), sequence.Prefix()})
		}
		p, err := nativePayload(v.Box)
		if err != nil || p == nil {
			return err
		}
		if p.header != nil {
			found := false
			for _, scope := range scopes {
				if slices.Equal(path, scope.path) && v.Box == scope.prefix && p.header.sequence == scope.identity {
					found = true
					if !scope.first {
						repeated = append(repeated, slices.Clone(path))
					}
					break
				}
			}
			if !found {
				return ErrUnsupportedRepetition
			}
		}
		for _, prefix := range repeated {
			if under(path, prefix) {
				return nil
			}
		}
		for _, claim := range p.claims {
			for _, previous := range seen[claim.source] {
				if claimsOverlap(previous, claim) {
					return &CoverageError{Source: claim.source, Path: v.Occurrence.Path()}
				}
			}
			seen[claim.source] = append(seen[claim.source], claim)
		}
		// Embedded interiors are selected by CSS wrappers, so WalkBox does
		// not encounter them as manual placements of this assembly.
		if f := p.fragment; f != nil && len(f.interiors) != 0 {
			for _, c := range f.containers {
				if inner, ok := f.interiors[c.Box]; ok {
					if err := validateBoxClaims(inner, seen); err != nil {
						// The containing native attachment is the occurrence
						// in this assembly's placement namespace.
						var conflict *CoverageError
						if errors.As(err, &conflict) {
							return &CoverageError{Source: conflict.Source, Path: path}
						}
						return err
					}
				}
			}
		}
		return nil
	})
}

func claimsOverlap(a, b boxClaim) bool {
	if a.kind == claimReservation || b.kind == claimReservation {
		return true
	}
	if a.kind != b.kind {
		return false
	}
	if a.kind != claimParagraphRange && a.kind != claimCustomRange {
		return true
	}
	return a.from.Compare(b.to) < 0 && b.from.Compare(a.to) < 0
}
