package typography

import (
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestInsideMarkersRealFontRetainedAndContinued(t *testing.T) {
	const source = `<style>body{font-size:20px;hyphens:none}ul{padding-left:24px;list-style-position:inside}li{color:#204060}</style><ul><li>office café alpha beta gamma delta epsilon zeta eta theta iota kappa lambda</li><li></li><li>last<ul><li>nested</li></ul></li></ul>`
	d := load(t, source)
	b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := calls.counts()
	widths, err := MeasureIntrinsic(p, s, d.Residual().Root, layout.ResolveContext{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := Layout(p, s, d.Residual().Root, LayoutRequest{180, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	markers := full.Markers()
	proofs := realProofs(t, full)
	if len(markers) != 4 {
		t.Fatal(markers)
	}
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	var cursor content.FitContinuation
	seen := map[layout.BoxID]bool{}
	done := false
	for n := 0; n < 40; n++ {
		width := float32(180)
		if n%2 == 1 {
			width = 210
		}
		choices := fitted(t, p, s, f, fitRequest(width, 45, cursor))
		if len(choices) == 0 {
			t.Fatal("no progress", n)
		}
		chosen := choices[0]
		for _, m := range chosen.css.Fragment().Markers() {
			if seen[m.Marker.ID] {
				t.Fatal("repeated marker", m)
			}
			seen[m.Marker.ID] = true
		}
		cursor = chosen.Continuation()
		if chosen.Complete() {
			done = true
			break
		}
	}
	if !done || len(seen) != 4 {
		t.Fatal("lost empty/nested marker", done, seen)
	}
	if calls.counts() != base {
		t.Fatal("inside marker reshaped")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed.Store(true)
	copy := full.Markers()
	copy[0].Marker.Ink.W = 999
	if !reflect.DeepEqual(markers, full.Markers()) || !reflect.DeepEqual(proofs, realProofs(t, full)) {
		t.Fatal("retained output changed after close")
	}
	_ = widths
}
