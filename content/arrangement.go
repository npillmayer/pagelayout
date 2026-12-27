package content

import "github.com/npillmayer/css-box-layout/layout"

// The native roots identify the whole scopes a child request can use.
// The CSS declaration carries only their qualified source references.
type preparedArrangement struct {
	block    layout.CustomBlock
	children []Box
}

// BindArrangement declares an indivisible formatted interior at a whole
// authored block directly under the residual root. Supply a distinct
// capability per host and every participating block once, in source order.
// Routed and suppressed children are absent. A child can own an ordinary
// paragraph, including an empty one, or contain nested authored blocks.
// Owning anchors can follow text coverage or a structural block edge.
// Atomic event coverage requires an unsupported inline object.
// Mixed inline and block siblings, inline atomics, visible markers, custom
// interiors, generated content and a prepared host prefix are unsupported.
//
// Binding needs no live session, measures no content and retains no callback.
// Failure returns a zero value and a [PreparationError] at the host. A child
// failure wraps an [InteriorChildError] at the first differing ordinal.
// Install with [NewFitterWithInteriors]. Supply an [ArrangementExecutor]
// through the request's Containers field for each measurement or fit.
func BindArrangement(host PreparedInput, key layout.Capability, children ...PreparedInput) (PreparedInterior, error) {
	if err := host.checkInteriorHost(); err != nil {
		return PreparedInterior{}, err
	}
	if !key.Valid() {
		return PreparedInterior{}, host.interiorError(-1, layout.ErrInvalidCapability, "arrangement requires a formatter")
	}
	p := &host.prepared
	if _, ok := p.Prefix(host.root); ok {
		return PreparedInterior{}, host.interiorError(-1, layout.ErrUnsupportedCapability, "arrangement cannot replace a prepared prefix")
	}
	// The host must also qualify as a static CSS custom leaf. Its style
	// and outer edges stay at the original position in the main tree.
	n := host.root.node()
	if n.AllowTextOverflow || n.Style != nil && (n.Style.Position != layout.PositionStatic || n.Style.List != nil || n.Style.Table != nil) {
		return PreparedInterior{}, host.interiorError(-1, layout.ErrUnsupportedCapability, "expected a static block host")
	}
	if len(children) == 0 {
		return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "empty arrangement")
	}
	if err := host.checkInteriorChildren(children, 0, p.ownsArrangementBlock); err != nil {
		return PreparedInterior{}, err
	}

	roots := make([]Box, len(children))
	refs := make([]layout.BoxSourceRef, len(children))
	for i, child := range children {
		roots[i] = child.root
		refs[i] = child.root.SourceIdentity()
	}
	block, err := layout.FormattedBlock(key, refs...)
	if err != nil {
		return PreparedInterior{}, host.interiorError(-1, err, "invalid arrangement declaration")
	}
	return PreparedInterior{
		preparation: p.ID(), host: host.root,
		arrangement: &preparedArrangement{block: block, children: roots},
	}, nil
}

// Descend only through authored block edges. Inline styling stays inside
// its prepared paragraph. An atomic would introduce another layout scope.
func (p *PreparedSnapshot) ownsArrangementBlock(block, parent Box) bool {
	n := block.node()
	if !authoredBlockUnder(block, parent) || n.Style != nil && n.Style.Position != layout.PositionStatic {
		return false
	}
	if input := p.authoredParagraph(block, parent); input != nil {
		for _, event := range input.Events {
			if event.Atomic {
				return false
			}
		}
		return len(input.Atomics) == 0 && len(input.Markers) == 0
	}
	for _, child := range n.Children {
		if !p.ownsArrangementBlock(Box{block.owner, block.tree, child.BoxID}, block) {
			return false
		}
	}
	return len(n.Children) > 0
}
