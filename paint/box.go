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
	w := walker{ctx: ctx, decorations: decorations, paragraph: paragraph}
	items, err := w.prepareBox(where, box, float64(x), float64(y))
	if err != nil {
		return err
	}
	if err := w.paintBox(items); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return failure(where, "output", err)
	}
	return nil
}

type boxItem struct {
	fragment *fragmentWalk
	image    *content.ImageInfo
	rect     layout.Rect
	where    Error
}

// WalkBox validates its input directly. WalkPage receives interiors checked
// at load time or during fitting, including arrangements on authored blocks.
// Snapshot drawing inputs so nested resources are checked before any output.
func (w *walker) prepareBox(where Error, box layout.Box, x, y float64) ([]boxItem, error) {
	var items []boxItem
	err := layout.WalkBox(box, func(v layout.BoxVisit) error {
		where.Occurrence = v.Occurrence
		if err := w.ctx.Err(); err != nil {
			return failure(where, "input", err)
		}
		ox, oy := x+v.X, y+v.Y
		if !finiteBoxCoordinate(float32(ox)) || !finiteBoxCoordinate(float32(oy)) {
			return failure(where, "input", ErrInvalidRequest)
		}
		im, image, err := content.BoxImage(v.Box)
		if err != nil {
			return failure(where, "input", err)
		}
		if image {
			if w.decorations.Image == nil {
				return failure(where, "input", ErrInvalidRequest)
			}
			rect := layout.Rect{X: float32(ox), Y: float32(oy), W: im.Width, H: im.Height}
			items = append(items, boxItem{image: &im, rect: rect, where: where})
			return nil
		}
		fragment, err := content.BoxFragment(v.Box)
		if err != nil {
			return failure(where, "input", err)
		}
		if fragment != nil {
			f, err := w.prepareFragment(where, fragment, ox, oy)
			if err != nil {
				return err
			}
			items = append(items, boxItem{fragment: f})
		}
		return nil
	})
	return items, err
}

func (w *walker) paintBox(items []boxItem) error {
	for _, item := range items {
		if item.image != nil {
			if err := w.call(item.where, "image", func() error { return w.decorations.Image(*item.image, item.rect) }); err != nil {
				return err
			}
			continue
		}
		f := item.fragment
		root := f.fragment.SelectedRoot()
		if err := f.decorate(root); err != nil {
			return err
		}
		if err := f.contents(root); err != nil {
			return err
		}
	}
	return nil
}
