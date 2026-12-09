package content

import (
	"math"

	"github.com/npillmayer/css-box-layout/layout"
)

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
