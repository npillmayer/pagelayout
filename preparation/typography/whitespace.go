package typography

import (
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/pagelayout/content"
	retainedlayout "github.com/npillmayer/typography/layout"
)

// Public admission stays closed until PRE-5; internal preparation exercises the
// detached PRE-4 contract without a loader or configurable backend bypass.
func admitWhitespace(g content.GroupInput) error {
	if g.AllowTextOverflow || g.TextStyle.WhiteSpace != "normal" || !g.Whitespace.NormalOnly() {
		return groupError(g, content.StagePreflight, unsupported("document whitespace admission requires normal"))
	}
	for _, s := range g.Styles {
		if s.Style.WhiteSpace != "normal" {
			return inputError(g, s.Start, unsupported("document whitespace admission requires normal"))
		}
	}
	return nil
}

// Use frozen knot advances, never ink or new font/shaper queries. Atomic and
// generated-marker boxes keep their separate strict geometry. Their advances
// still move the pen for subsequent text. Fill is not source text.
func retainedTextBounds(f *khipu.FrozenKhipu, lines []retainedlayout.Line, height float32) (*layout.Rect, error) {
	left, right := 0.0, 0.0
	found := false
	for _, line := range lines {
		x := line.X + line.Horizontal.LeftSkip.Points()
		for k := line.Horizontal.FirstKnot; k < line.Horizontal.FirstKnot+line.Horizontal.KnotCount; k++ {
			knot, ok := f.Knot(k)
			if !ok {
				return nil, content.ErrPreparationProtocol
			}
			next := x + knot.W.Points()
			_, atomic := f.Atomic(k)
			_, generated := f.Generated(k)
			if !atomic && !generated && knot.Material != khipu.ParagraphFillMaterial {
				a, b := math.Min(x, next)/.75, math.Max(x, next)/.75
				if !found {
					left, right, found = a, b, true
				} else {
					left, right = math.Min(left, a), math.Max(right, b)
				}
			}
			x = next
		}
	}
	x := float32(left)
	if float64(x) > left {
		x = math.Nextafter32(x, float32(math.Inf(-1)))
	}
	w := float32(right - float64(x))
	if float64(w) < right-float64(x) {
		w = math.Nextafter32(w, float32(math.Inf(1)))
	}
	if math.IsInf(float64(x), 0) || math.IsNaN(float64(x)) || math.IsInf(float64(w), 0) || math.IsNaN(float64(w)) {
		return nil, invalidMeasurement("text bounds outside finite CSS range")
	}
	return &layout.Rect{X: x, W: w, H: height}, nil
}
