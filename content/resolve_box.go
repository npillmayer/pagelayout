package content

import (
	"github.com/npillmayer/css-box-layout/layout"
	"golang.org/x/net/html"
)

// Walk the private residual projection. SourceInfo still describes the original
// HTML children, including those omitted by styling or routed to another tree.
func resolveBoxes(p *partitionProjection, sources []SourceInfo, resolve func(SourceInfo) (layout.Box, bool, error)) error {
	claims := make(map[layout.BoxSourceRef][]boxClaim)
	var visit func(*layout.RenderNode, bool) error
	visit = func(n *layout.RenderNode, blocked bool) error {
		src := sources[n.ID]
		if src.Kind != html.ElementNode {
			return nil
		}
		box, bind, err := resolve(src.clone())
		id := sourceID(n.ID)
		if err != nil {
			return materialError(p, id, "box.resolve", "custom box resolver failed", err)
		}
		// Inline contexts, tables and visible list markers cannot contain
		// custom blocks in the structural fitter.
		d := n.Display
		blocked = blocked || d.Kind != layout.DisplayBox || d.Outer != layout.OuterBlock ||
			(d.Inner != layout.InnerFlow && d.Inner != layout.InnerFlowRoot) ||
			n.Style.Position != layout.PositionStatic ||
			(n.Style.List != nil && n.Style.List.Type != layout.ListMarkerNone)
		if bind {
			if blocked || d.ListItem || n.Replaced != nil || len(src.Children) != 0 {
				return materialError(p, id, "box.host", "custom interior requires an empty static block in normal flow", layout.ErrUnsupportedCapability)
			}
			if box.Fragmentation().Valid() {
				return materialError(p, id, "box.interior", "custom interior must be indivisible", layout.ErrUnsupportedCapability)
			}
			fixed, err := layout.FixedBlock(box)
			if err != nil {
				return materialError(p, id, "box.interior", "invalid fixed interior", err)
			}
			if err := validateBoxClaims(box, claims); err != nil {
				return materialError(p, id, "box.interior", "invalid custom box content", err)
			}
			n.Custom = fixed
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
