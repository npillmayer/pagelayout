package content

import (
	"fmt"
	"image/color"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// MarkerInfo is detached, width-independent geometric material. Item qualifies
// ID by source snapshot and tree; an outside marker ID is not a Box handle.
// Inside records identify their selected paragraph Group independently of Item.
// Metrics and ink use CSS pixels, with ink relative to the metric box's top-left.
// For a circle Ink is the stroke centerline rectangle; Stroke is its thickness.
// Other shapes use filled Ink. No font or drawing service is retained.
type MarkerInfo struct {
	Item     Box
	Group    Box // Inside paragraph occurrence; invalid for outside material.
	Position layout.ListMarkerPosition
	ID       layout.BoxID
	Source   SourceRef
	Type     layout.ListMarkerType
	FontSize float32
	Metrics  layout.MarkerMetrics
	Ink      layout.Rect
	Stroke   float32
	Color    color.NRGBA
}

// PlacedMarker retains the core's sole placement authority and copied drawing.
// Geometry.RelativeTo identifies a content origin within Item's source tree.
type PlacedMarker struct {
	Marker   MarkerInfo
	Geometry layout.MarkerGeometry
}

func prepareMarker(item Box, m layout.MarkerOccurrence, source SourceInfo, f float32) (MarkerInfo, error) {
	bad := func() (MarkerInfo, error) {
		return MarkerInfo{}, fmt.Errorf("item %d marker %d: %w", m.Item, m.ID, layout.ErrMarkerProtocol)
	}
	if !markerFinite(f) || f <= 0 || (m.Position != layout.ListPositionOutside && m.Position != layout.ListPositionInside) || m.Item != item.id || m.Source != source.Source.NodeID {
		return bad()
	}
	size := float64(f)
	d, g, h, stroke := float32(.35*size), float32(.5*size), float32(.5*size), float32(.06*size)
	if !markerFinite(d+g) || !markerFinite(h) || d <= 0 || h <= 0 || stroke <= 0 {
		return bad()
	}
	v := MarkerInfo{Item: item, Position: m.Position, ID: m.ID, Source: source.Source, Type: m.Type, FontSize: f,
		Metrics: layout.MarkerMetrics{Width: d, Height: h, Baseline: h, Gap: g},
		Ink:     layout.Rect{Y: .25*f - d/2, W: d, H: d}, Color: source.TextStyle.Foreground}
	switch m.Type {
	case layout.ListMarkerDisc, layout.ListMarkerSquare:
	case layout.ListMarkerCircle:
		v.Stroke = stroke
		v.Ink.X += stroke / 2
		v.Ink.Y += stroke / 2
		v.Ink.W -= stroke
		v.Ink.H -= stroke
	default:
		return bad()
	}
	return v, nil
}

type markerService struct{ root Box }

func (s markerService) MeasureMarker(r layout.MarkerMeasureRequest) (layout.MarkerMetrics, error) {
	tree := s.root.owner.trees[s.root.tree]
	m, ok := tree.markers[r.Marker.ID]
	if !ok || m.Item.id != r.Marker.Item || m.Source.NodeID != r.Marker.Source || m.Type != r.Marker.Type || r.Marker.Position != m.Position || r.FontSizePx != m.FontSize {
		return layout.MarkerMetrics{}, fmt.Errorf("%w: foreign marker request", layout.ErrMarkerProtocol)
	}
	return m.Metrics, nil
}

func retainMarkers(root Box, raw layout.MarkerGeometryTable) ([]PlacedMarker, error) {
	tree := root.owner.trees[root.tree]
	var out []PlacedMarker
	for _, id := range tree.markerOrder {
		if g, ok := raw[id]; ok {
			m := tree.markers[id]
			if m.Item.id != g.Item {
				return nil, ErrPreparationProtocol
			}
			out = append(out, PlacedMarker{m, g})
		}
	}
	if len(out) != len(raw) {
		return nil, ErrPreparationProtocol
	}
	return out, nil
}

// Markers returns selected occurrences in structural order, never source guesses.
func (r *LayoutResult) Markers() []PlacedMarker {
	if r == nil {
		return nil
	}
	return slices.Clone(r.markers)
}

// Markers returns only occurrences consumed in this frozen fragment, including
// accepted atomic interiors. No continuation or preparation session is retained.
func (r *FitFragment) Markers() []PlacedMarker {
	if r == nil {
		return nil
	}
	return slices.Clone(r.markers)
}

func markerFinite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
