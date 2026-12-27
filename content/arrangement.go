package content

import "github.com/npillmayer/css-box-layout/layout"

// Only the original source references cross into the CSS declaration.
// Each native slot also identifies the program to open for that child.
type preparedArrangement struct {
	block    layout.CustomBlock
	children []arrangementChild
}

type arrangementChild struct {
	root     Box
	sequence *childSequence
}

// Check the slot both when binding the inputs and before installing the
// batch. A prepared heading is mandatory only for a bound arrangement.
func (c arrangementChild) checkSequence(p *PreparedSnapshot, parent Box, ordinal int) error {
	if c.sequence == nil {
		if _, ok := p.Prefix(c.root); ok {
			return ErrInvalidPreparation
		}
		return nil
	}
	if c.sequence.parent != parent || c.sequence.ordinal != ordinal {
		return ErrInvalidPreparation
	}
	return c.sequence.check(p, c.root)
}

// BindArrangement declares an indivisible formatted interior at a whole
// authored block directly under the residual root. Supply a distinct
// capability per host and every participating block once, in source order.
// Routed and suppressed children are absent. A child can own an ordinary
// paragraph, including an empty one, or contain nested authored blocks.
// Owning anchors can follow text coverage or a structural block edge.
// Atomic event coverage requires an unsupported inline object.
// Mixed inline and block siblings, inline atomics, visible markers, custom
// interiors, nested arrangements and a prefix on the panel are unsupported.
// A direct child may carry the result of [BindSequenceChild] for its slot.
// Supply that result whenever the child has a prepared prefix. Keep the
// same inputs for [ChildMeasurements.Check] during dispatch.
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
	if err := host.checkArrangementProfile(); err != nil {
		return PreparedInterior{}, err
	}
	p := &host.prepared
	if len(children) == 0 {
		return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "empty arrangement")
	}
	slots := make([]arrangementChild, len(children))
	refs := make([]layout.BoxSourceRef, len(children))
	err := host.checkInteriorChildren(children, 0, func(i int, child PreparedInput) error {
		if !p.ownsArrangementBlock(child.root, host.root) {
			return host.interiorError(i, layout.ErrUnsupportedCapability, "unsupported authored block or subtree")
		}
		slots[i] = arrangementChild{child.root, child.sequence}
		if err := slots[i].checkSequence(p, host.root, i); err != nil {
			return host.interiorError(i, err, "missing or conflicting child sequence")
		}
		refs[i] = child.root.SourceIdentity()
		return nil
	})
	if err != nil {
		return PreparedInterior{}, err
	}
	block, err := layout.FormattedBlock(key, refs...)
	if err != nil {
		return PreparedInterior{}, host.interiorError(-1, err, "invalid arrangement declaration")
	}
	return PreparedInterior{
		preparation: p.ID(), host: host.root,
		arrangement: &preparedArrangement{block: block, children: slots},
	}, nil
}

// A top-level arrangement host must qualify as a static CSS custom leaf.
// Its style and outer edges stay at the original position in the main tree.
func (host PreparedInput) checkArrangementProfile() error {
	if _, ok := host.prepared.Prefix(host.root); ok {
		return host.interiorError(-1, layout.ErrUnsupportedCapability, "arrangement cannot replace a prepared prefix")
	}
	n := host.root.node()
	if n.AllowTextOverflow || n.Style != nil && (n.Style.Position != layout.PositionStatic || n.Style.List != nil || n.Style.Table != nil) {
		return host.interiorError(-1, layout.ErrUnsupportedCapability, "expected a static block host")
	}
	return nil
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
