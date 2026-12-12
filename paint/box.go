package paint

import (
	"context"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func finiteBoxCoordinate(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

// WalkBox paints a finished assembly at a CSS-pixel origin. It validates native
// coverage, attachment kinds and required callbacks before any output. Manual
// children paint in declaration order, including overlapping placements. Each
// native child uses WalkPage's decoration/paragraph/atomic traversal internally.
// Source-less spacers paint nothing. No layout, preparation, fitting or clipping
// is performed. Page and Frame callbacks are unused; Box and paragraph are
// required, with Marker/Image required when those resources occur.
func WalkBox(ctx context.Context, box layout.Box, x, y float32, decorations Decorations,
	paragraph func(Paragraph, func(content.Box) error) error,
) error {
	where := Error{}
	if ctx == nil || !box.Valid() || !finiteBoxCoordinate(x) || !finiteBoxCoordinate(y) || decorations.Box == nil || paragraph == nil {
		return failure(where, "input", ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return failure(where, "input", err)
	}
	if err := content.ValidateBox(box); err != nil {
		return failure(where, "input", err)
	}
	type item struct {
		visit    layout.BoxVisit
		fragment *content.FitFragment
		image    content.ImageInfo
		hasImage bool
	}
	var items []item
	err := layout.WalkBox(box, func(v layout.BoxVisit) error {
		f, err := content.BoxFragment(v.Box)
		if err != nil {
			return err
		}
		im, image, err := content.BoxImage(v.Box)
		if err != nil {
			return err
		}
		if f != nil && len(f.Markers()) != 0 && decorations.Marker == nil || image && decorations.Image == nil {
			return ErrInvalidRequest
		}
		if !finiteBoxCoordinate(float32(float64(x)+v.X)) || !finiteBoxCoordinate(float32(float64(y)+v.Y)) {
			return ErrInvalidRequest
		}
		items = append(items, item{v, f, im, image})
		return ctx.Err()
	})
	if err != nil {
		return failure(where, "input", err)
	}
	w := walker{ctx: ctx, decorations: decorations, paragraph: paragraph}
	for _, item := range items {
		where.Occurrence = item.visit.Occurrence
		x, y := float64(x)+item.visit.X, float64(y)+item.visit.Y
		if item.hasImage {
			r := layout.Rect{X: float32(x), Y: float32(y), W: item.image.Width, H: item.image.Height}
			if err := w.call(where, "image", func() error { return decorations.Image(item.image, r) }); err != nil {
				return err
			}
		}
		if item.fragment == nil {
			continue
		}
		f := &fragmentWalk{walker: &w, fragment: item.fragment, where: where, offsetX: x, offsetY: y,
			geometry: make(map[layout.BoxID]layout.LayoutGeometry), markers: make(map[content.Box][]content.PlacedMarker)}
		for b, g := range item.fragment.Geometry() {
			info, _ := b.Info()
			f.geometry[info.ID] = g
		}
		for _, m := range item.fragment.Markers() {
			key := m.Marker.Item
			if m.Marker.Position == layout.ListPositionInside {
				key = m.Marker.Group
			}
			f.markers[key] = append(f.markers[key], m)
		}
		if err := f.decorate(item.fragment.SelectedRoot()); err != nil {
			return err
		}
		if err := f.contents(item.fragment.SelectedRoot()); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return failure(where, "output", err)
	}
	return nil
}
