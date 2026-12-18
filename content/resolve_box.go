package content

import (
	"github.com/npillmayer/css-box-layout/layout"
	"golang.org/x/net/html"
)

// Walk the private residual projection. SourceInfo still describes the original
// HTML children, including those omitted by styling or routed to another tree.
func resolveBoxes(p *partitionProjection, s *snapshot, opts LoadOptions) error {
	claims := make(map[layout.BoxSourceRef][]boxClaim)

	var visit func(*layout.RenderNode, bool) error
	visit = func(n *layout.RenderNode, blocked bool) error {
		src := s.sources[n.ID]
		if src.Kind != html.ElementNode {
			return nil
		}
		id := sourceID(n.ID)
		var box layout.Box
		var custom ContainerDeclaration
		var structure Structure
		var fixed, formatted, structured bool
		var err error
		if opts.ResolveBox != nil {
			box, fixed, err = opts.ResolveBox(src.clone())
			if err != nil {
				return materialError(p, id, "box.resolve", "custom box resolver failed", err)
			}
		}
		if !fixed && opts.ResolveContainer != nil {
			custom, formatted, err = opts.ResolveContainer(src.clone())
			if err != nil {
				return materialError(p, id, "box.resolve", "container resolver failed", err)
			}
		}
		if !fixed && !formatted && opts.ResolveStructure != nil {
			structure, structured, err = opts.ResolveStructure(src.clone())
			if err != nil {
				return materialError(p, id, "box.resolve", "structure resolver failed", err)
			}
		}
		// All three bindings require a static block path, without
		// inline contexts, tables or visible list markers.
		d := n.Display
		blocked = blocked || d.Kind != layout.DisplayBox || d.Outer != layout.OuterBlock ||
			(d.Inner != layout.InnerFlow && d.Inner != layout.InnerFlowRoot) ||
			n.Style.Position != layout.PositionStatic ||
			(n.Style.List != nil && n.Style.List.Type != layout.ListMarkerNone)
		if fixed || formatted || structured {
			if blocked || d.ListItem || n.Replaced != nil || len(src.Children) != 0 {
				return materialError(p, id, "box.host", "custom interior requires an empty static block in normal flow", layout.ErrUnsupportedCapability)
			}
			if structured {
				if err := p.bindStructure(n, structure); err != nil {
					return materialError(p, id, "box.interior", "invalid structured content", err)
				}
				return nil
			}
			if formatted {
				key := custom.block.Capability()
				if !key.Valid() {
					return materialError(p, id, "box.interior", "formatted declaration required", layout.ErrInvalidCapability)
				}
				if _, exists := s.containers[key]; exists {
					return materialError(p, id, "box.interior", "formatter capability already bound to another host", layout.ErrInvalidCapability)
				}
				if err := custom.reserve(claims); err != nil {
					return materialError(p, id, "box.interior", "responsive input already claimed", err)
				}
				if s.containers == nil {
					s.containers = make(map[layout.Capability]ContainerDeclaration)
				}
				s.containers[key] = custom
				n.Custom = custom.block
				return nil
			}
			if box.Fragmentation().Valid() {
				return materialError(p, id, "box.interior", "custom interior must be indivisible", layout.ErrUnsupportedCapability)
			}
			interior, err := layout.FixedBlock(box)
			if err != nil {
				return materialError(p, id, "box.interior", "invalid fixed interior", err)
			}
			if err := validateBoxClaims(box, claims); err != nil {
				return materialError(p, id, "box.interior", "invalid custom box content", err)
			}
			n.Custom = interior
			return nil
		}
		for _, child := range n.ChildrenNodes {
			if err := visit(child, blocked); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(p.residual, false)
}
