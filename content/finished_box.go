package content

import (
	"errors"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ErrOverlappingContent rejects undeclared duplicate logical consumption.
var ErrOverlappingContent = errors.New("overlapping finished-box content")

// ErrUnsupportedBox denotes an attachment not owned by this content adapter.
var ErrUnsupportedBox = errors.New("unsupported finished-box attachment")

// CoverageError identifies the second occurrence of overlapping logical content.
// Source qualifies the original local ID; Path is the copied placement path.
type CoverageError struct {
	Source layout.BoxSourceRef
	Path   []int
}

func (e *CoverageError) Error() string {
	return fmt.Sprintf("%v: source box %d at placement %v", ErrOverlappingContent, e.Source.ID(), e.Path)
}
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

// A claim is source-qualified logical coverage, not an occurrence ID or a
// resumable checkpoint. Structural opening/closing obligations are distinct;
// paragraph ranges include backend steps and explicit empty completion.
type boxClaim struct {
	source   layout.BoxSourceRef
	kind     uint8 // 1 opening, 2 closing, 3 paragraph range, 4 marker, 5 image, 6 paragraph completion, 7 custom unit range
	from, to layout.ParagraphPosition
}

type finishedBoxPayload struct {
	fragment *FitFragment
	image    *ImageInfo
	claims   []boxClaim
}

func (p *finishedBoxPayload) Clone() layout.FitPayload { return p }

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
	attachment.Payload = &finishedBoxPayload{fragment: f, claims: claims}
	return layout.NewRetainedBox(layout.CompositionSpec{Width: f.extent.W, Height: f.extent.H}, attachment)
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
		attachment.Paragraphs = append(attachment.Paragraphs, layout.RetainedParagraph{Owner: p.Owner.SourceIdentity(), X: p.X, Y: p.Y,
			Extent: p.Extent, TextBounds: p.TextBounds, OwnerWidth: width, AllowTextOverflow: p.AllowTextOverflow})
		if p.From.Compare(p.To) < 0 {
			claims = append(claims, boxClaim{source: p.Group.SourceIdentity(), kind: 3, from: p.From, to: p.To})
		}
		if p.Complete {
			claims = append(claims, boxClaim{source: p.Group.SourceIdentity(), kind: 6})
		}
		p.Group, p.Owner, p.ParentAtomic, p.Output = d.retain(p.Group), d.retain(p.Owner), d.retain(p.ParentAtomic), payload
		out.paragraphs = append(out.paragraphs, p)
	}
	for _, m := range input.markers {
		m.Marker.Item, m.Marker.Group = d.retain(m.Marker.Item), d.retain(m.Marker.Group)
		out.markers = append(out.markers, m)
		ref := m.Marker.Item.SourceIdentity().Scope().Ref(m.Marker.ID)
		claims = append(claims, boxClaim{source: ref, kind: 4})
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
				structuralClaims = append(structuralClaims, boxClaim{source: v.container.Box.SourceIdentity(), kind: 1})
			}
			if v.container.Last {
				structuralClaims = append(structuralClaims, boxClaim{source: v.container.Box.SourceIdentity(), kind: 2})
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
	attachment, err := box.Attachment()
	if err != nil {
		return nil, err
	}
	if attachment.Payload == nil {
		return nil, nil
	}
	payload, ok := attachment.Payload.(*finishedBoxPayload)
	if !ok || payload == nil {
		return nil, ErrUnsupportedBox
	}
	if payload.fragment == nil {
		return nil, nil
	}
	copy := *payload.fragment
	return &copy, nil
}

// ValidateBox checks every nested native claim, including assemblies made through
// lower-level core functions. It performs no fitting or source consumption.
// Reusing alternatives is legal; duplicate claims within one result are not.
func ValidateBox(box layout.Box) error {
	seen := make(map[layout.BoxSourceRef][]boxClaim)
	return layout.WalkBox(box, func(v layout.BoxVisit) error {
		a, err := v.Box.Attachment()
		if err != nil {
			return err
		}
		if a.Payload == nil && len(a.Allocations) == 0 && len(a.Paragraphs) == 0 {
			return nil
		}
		p, ok := a.Payload.(*finishedBoxPayload)
		if !ok || p == nil {
			return ErrUnsupportedBox
		}
		for _, claim := range p.claims {
			for _, previous := range seen[claim.source] {
				if claimsOverlap(previous, claim) {
					return &CoverageError{Source: claim.source, Path: v.Occurrence.Path()}
				}
			}
			seen[claim.source] = append(seen[claim.source], claim)
		}
		return nil
	})
}

func claimsOverlap(a, b boxClaim) bool {
	if a.kind != b.kind {
		return false
	}
	if a.kind != 3 && a.kind != 7 {
		return true
	}
	return a.from.Compare(b.to) < 0 && b.from.Compare(a.to) < 0
}
