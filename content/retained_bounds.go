package content

import (
	"math"

	"github.com/npillmayer/css-box-layout/layout"
)

func (p FitParagraph) retainedParagraph(width float32) layout.RetainedParagraph {
	return layout.RetainedParagraph{Owner: p.Owner.SourceIdentity(), X: p.X, Y: p.Y,
		Extent: p.Extent, TextBounds: p.TextBounds, OwnerWidth: width, AllowTextOverflow: p.AllowTextOverflow}
}

// RelativeTo names a coordinate parent in this selection. The heading
// and its section can come from different sources. The fitter guarantees
// unique structural IDs within each fragment, even across that boundary.
func (f *FitFragment) geometryByID() (layout.LayoutGeometryTable, error) {
	index := make(layout.LayoutGeometryTable, len(f.geometry))
	for b, g := range f.geometry {
		if _, exists := index[b.id]; exists || b.id == 0 {
			return nil, ErrPreparationProtocol
		}
		index[b.id] = g
	}
	return index, nil
}

// CSS placements accumulate in float32. Detached allocation offsets
// retain float64 precision.
func receiverPoint[T float32 | float64](geometry layout.LayoutGeometryTable, parent layout.BoxID, x, y T) (T, T, error) {
	for steps := 0; parent != 0; steps++ {
		g, ok := geometry[parent]
		if !ok || steps >= len(geometry) {
			return 0, 0, ErrPreparationProtocol
		}
		x += T(g.Content.X)
		y += T(g.Content.Y)
		parent = g.RelativeTo
	}
	return x, y, nil
}

// Use the original allocation and text facts when moving or detaching a
// fragment. Translating rounded aggregate bounds can spoil an exact fit.
// The CSS wrapper supplies the origin. Placements inside it stay box-local.
func (f *FitFragment) visitInteriorBounds(geometry layout.LayoutGeometryTable, allocate func(layout.RetainedAllocation) bool,
	paragraph func(layout.RetainedParagraph, float64, float64) bool) error {
	if len(f.interiors) == 0 {
		return nil
	}
	for _, c := range f.containers {
		inner, ok := f.interiors[c.Box]
		if !ok {
			continue
		}
		x, y, err := receiverPoint[float32](geometry, c.Box.id, 0, 0)
		if err != nil {
			return err
		}
		err = layout.WalkBox(inner, func(v layout.BoxVisit) error {
			ox, oy := float64(x)+v.X, float64(y)+v.Y
			info, _ := v.Box.Info()
			if !allocate(layout.RetainedAllocation{Source: c.Box.SourceIdentity(), Bounds: layout.Rect{W: info.Width, H: info.Height}, X: ox, Y: oy}) {
				return ErrPreparationProtocol
			}
			a, err := v.Box.Attachment()
			if err != nil {
				return err
			}
			for _, r := range a.Allocations {
				r.X += ox
				r.Y += oy
				if !allocate(r) {
					return ErrPreparationProtocol
				}
			}
			for _, p := range a.Paragraphs {
				if !paragraph(p, ox+float64(p.X), oy+float64(p.Y)) {
					return ErrPreparationProtocol
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Accumulate translated edges before outward publication, without fit tolerances.
type retainedBounds struct {
	left, top, right, bottom float64
	set                      bool
}

func finiteBound(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0) && !math.IsInf(float64(float32(x)), 0)
}
func (b *retainedBounds) add(r layout.Rect, x, y float64) bool {
	l, t := x+float64(r.X), y+float64(r.Y)
	right, bottom := l+float64(r.W), t+float64(r.H)
	if r.W < 0 || r.H < 0 {
		return false
	}
	return b.addEdges(l, t, right, bottom)
}

func (b *retainedBounds) addEdges(l, t, right, bottom float64) bool {
	if right < l || bottom < t || !finiteBound(l) || !finiteBound(t) || !finiteBound(right) || !finiteBound(bottom) {
		return false
	}
	if !b.set {
		b.left, b.top, b.right, b.bottom, b.set = l, t, right, bottom, true
	} else {
		b.left, b.top, b.right, b.bottom = min(b.left, l), min(b.top, t), max(b.right, right), max(b.bottom, bottom)
	}
	return true
}
func (b retainedBounds) rect() (layout.Rect, bool) {
	down := func(x float64) float32 {
		v := float32(x)
		if float64(v) > x {
			v = math.Nextafter32(v, float32(math.Inf(-1)))
		}
		return v
	}
	up := func(x float64) float32 {
		v := float32(x)
		if float64(v) < x {
			v = math.Nextafter32(v, float32(math.Inf(1)))
		}
		return v
	}
	x, y := down(b.left), down(b.top)
	w, h := up(b.right-float64(x)), up(b.bottom-float64(y))
	return layout.Rect{X: x, Y: y, W: w, H: h}, finiteBound(float64(x)) && finiteBound(float64(y)) && finiteBound(float64(x)+float64(w)) && finiteBound(float64(y)+float64(h))
}
