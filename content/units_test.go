package content

import (
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestProjectionFractionalCSSPixels(t *testing.T) {
	p := projection(t, `<div id="fraction" style="font-size:.1px;width:1pt;margin-left:-.1px;padding-left:0;border-left:.1mm solid"></div>`, LoadOptions{})
	s := p.sources[projectedID(t, p, "fraction")]
	if s.typography.FontSize != 4915 || s.constraints.FontSizePx != float32(4915.0/49152) {
		t.Fatalf("source font or CSS font projection changed: %+v", s)
	}
	for _, tc := range []struct {
		name string
		got  layout.Length
		want float32
	}{
		{"width", s.constraints.Width, 4.0 / 3},
		{"margin", s.constraints.Margin.Left, -4915.0 / 49152},
		{"padding", s.constraints.Padding.Left, 0},
		{"border", s.constraints.Border.Left, 18577.0 / 49152},
	} {
		if tc.got != (layout.Length{Kind: layout.LenPx, Value: tc.want}) {
			t.Errorf("%s = %+v, want %g CSS px", tc.name, tc.got, tc.want)
		}
	}
}

func TestProjectionRelativeLengthArithmeticOrder(t *testing.T) {
	// The .1px source font rounds to 4915 DU. This magnitude reaches a
	// float32 midpoint when multiplied before division. Dividing the font
	// first reaches the adjacent lower float32 instead.
	p := projection(t, `<html style="font-size:.1px"><body>
<div id="em" style="width:10.000411090094099em"></div>
<div id="rem" style="font-size:20px;width:10.000411090094099rem"></div>
</body></html>`, LoadOptions{})
	want := math.Float32frombits(0x3f800004)
	for _, id := range []string{"em", "rem"} {
		got := p.sources[projectedID(t, p, id)].constraints.Width
		if got != (layout.Length{Kind: layout.LenPx, Value: want}) {
			t.Errorf("%s = %+v (bits %08x), want %g", id, got, math.Float32bits(got.Value), want)
		}
	}
}
