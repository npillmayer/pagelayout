package typography

import (
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	typolayout "github.com/npillmayer/typography/layout"
)

// Source-fixed metrics belong to preparation, not receiver geometry or fonts.
func leadingMarker(g content.GroupInput) (*paragraph.LeadingBox, error) {
	if len(g.Markers) == 0 {
		return nil, nil
	}
	if len(g.Markers) != 1 {
		return nil, content.ErrPreparationProtocol
	}
	m := g.Markers[0]
	if m.Group != g.Group || m.Position != layout.ListPositionInside || m.ID == 0 || !m.Item.Valid() || m.Source.NodeID == 0 {
		return nil, content.ErrPreparationProtocol
	}
	// The generated gap belongs to the paragraph owner, not its first source
	// run. A normal inline override cannot reopen a pre owner's marker break.
	b := &paragraph.LeadingBox{ID: 1, NoWrapAfter: g.TextStyle.WhiteSpace == "pre"}
	for _, v := range []struct {
		px   float32
		dest *dimen.DU
	}{{m.Metrics.Width, &b.Width}, {m.Metrics.Height, &b.Height}, {m.Metrics.Baseline, &b.Baseline}, {m.Metrics.Gap, &b.Gap}} {
		n, err := cssToDU(v.px, false, dimen.Nearest)
		if err != nil {
			return nil, err
		}
		*v.dest = n
	}
	if m.Metrics.Baseline > m.Metrics.Height || int64(b.Width)+int64(b.Gap) >= int64(dimen.Fil) {
		return nil, content.ErrPreparationProtocol
	}
	return b, nil
}

// Check both the opaque checkpoint and the core's generated prefix. Text offsets
// alone cannot attest consumption of a zero-byte item.
func validateMarkers(g content.GroupInput, pending []layout.InlineMarker, consumed, checkpoint []layout.BoxID) error {
	if !slices.Equal(consumed, checkpoint) || len(consumed) > len(g.Markers) || len(pending)+len(consumed) != len(g.Markers) {
		return content.ErrPreparationProtocol
	}
	for j, m := range g.Markers {
		if j < len(consumed) {
			if consumed[j] != m.ID {
				return content.ErrPreparationProtocol
			}
			continue
		}
		v := pending[j-len(consumed)]
		item, _ := m.Item.Info()
		if v.Marker != (layout.MarkerOccurrence{ID: m.ID, Item: item.ID, Source: m.Source.NodeID, Type: m.Type, Position: m.Position}) || v.Metrics != m.Metrics {
			return content.ErrPreparationProtocol
		}
	}
	return nil
}
func markerPlacements(g content.GroupInput, generated []typolayout.GeneratedPlacement, consumed []layout.BoxID) ([]layout.MarkerPlacement, error) {
	var out []layout.MarkerPlacement
	for _, p := range generated {
		if p.ID != contracts.GeneratedID(1) || len(g.Markers) != 1 || len(consumed) != 0 || len(out) != 0 {
			return nil, content.ErrPreparationProtocol
		}
		x, err := pointsToCSS(p.X, false)
		if err != nil {
			return nil, err
		}
		y, err := pointsToCSS(p.Y, false)
		if err != nil {
			return nil, err
		}
		out = append(out, layout.MarkerPlacement{Marker: g.Markers[0].ID, X: x, Y: y})
	}
	return out, nil
}

// Outward CSS summaries contain each metric primitive in core's public domain,
// including quantization of separately converted baseline and gap.
func containMarkers(g content.GroupInput, ms []layout.MarkerPlacement, e *layout.InlineExtent) {
	for _, p := range ms {
		for _, m := range g.Markers {
			if m.ID == p.Marker {
				e.W = max(e.W, p.X+(m.Metrics.Width+m.Metrics.Gap))
				e.H = max(e.H, p.Y+m.Metrics.Height)
			}
		}
	}
}
