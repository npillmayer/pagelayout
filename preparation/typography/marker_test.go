package typography

import (
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestOutsideMarkersRealFontRetainedAndContinued(t *testing.T) {
	const source = `<style>body{font-size:20px;hyphens:none}ul{padding-left:24px}li{color:#204060}</style><ul><li>office café alpha beta gamma delta epsilon zeta eta theta iota kappa lambda</li><li></li><li>last<ul><li>nested</li></ul></li></ul>`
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
		t.Fatal("outside marker reshaped")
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
	// Outside markers contribute no intrinsic advance.
	none := load(t, strings.Replace(source, "li{color:", "ul{list-style:none}li{color:", 1))
	controlBackend, _, _ := realBackend(t, "GentiumPlus-R.ttf")
	plain, session, err := content.Prepare(none, controlBackend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	ctrl, err := Layout(plain, session, none.Residual().Root, LayoutRequest{180, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	if len(ctrl.Markers()) != 0 {
		t.Fatal("none generated marker")
	}
	plainWidths, err := MeasureIntrinsic(plain, session, none.Residual().Root, layout.ResolveContext{})
	if err != nil || plainWidths != widths {
		t.Fatal("outside intrinsic advance", widths, plainWidths, err)
	}
	a, _ := full.Group(full.Groups()[0].Group)
	c, _ := ctrl.Group(ctrl.Groups()[0].Group)
	if !reflect.DeepEqual(a.Paragraph.BreakPositions, c.Paragraph.BreakPositions) {
		t.Fatal("outside changed breaks")
	}
	for i := 0; i < a.Paragraph.Frozen.KnotCount(); i++ {
		x, _ := a.Paragraph.Frozen.CopyText(i)
		y, _ := c.Paragraph.Frozen.CopyText(i)
		if !reflect.DeepEqual(x.Glyphs, y.Glyphs) {
			t.Fatal("outside changed glyphs")
		}
	}
}

func TestOutsideMarkerEmptyMinimaFallbackAndFractional(t *testing.T) {
	for _, source := range []string{
		`<body style="hyphens:none;font-size:20px"><ul style="padding-left:24px"><li>ab <bdi dir="rtl">אב</bdi> 12</li></ul></body>`,
		`<body style="hyphens:none;font-size:20.3px"><ul style="padding-left:24px"><li></li><li>text</li></ul></body>`,
		`<body style="hyphens:none;font-size:80.3px"><ul style="padding-left:80px"><li><p style="font-size:8px;margin:3px 0 -1px">small</p></li></ul></body>`,
		`<body style="hyphens:none;font-size:20px"><ul style="padding-left:24px"><li><div style="display:flow-root">barrier</div></li><li><ul><li>nested</li></ul></li></ul></body>`,
		`<body style="hyphens:none;font-size:20px">before <span style="display:inline-block;width:100px"><ul style="padding-left:24px"><li>atomic</li></ul></span> after</body>`,
	} {
		b, _ := testBackend(t)
		d := load(t, source)
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		full, err := Layout(p, s, d.Residual().Root, LayoutRequest{250, paragraph.FirstFit})
		if err != nil {
			t.Fatal(err)
		}
		f, err := content.NewFitter(p, s, d.Residual().Root)
		if err != nil {
			t.Fatal(err)
		}
		choices := fitted(t, p, s, f, fitRequest(250, 500, content.FitContinuation{}))
		if len(choices) == 0 || !choices[0].Complete() || len(choices[0].css.Fragment().Markers()) != len(full.Markers()) {
			t.Fatal("lost fallback/atomic marker")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOutsideMarkerPendingOverflowAndParagraphScope(t *testing.T) {
	b, _ := testBackend(t)
	d := load(t, `<body style="hyphens:none;font-size:20px"><ul style="padding-left:24px"><li>one two three four five six</li></ul></body>`)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := d.Residual().Root
	f, err := content.NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	rejected := fitted(t, p, s, f, fitRequest(140, 0, content.FitContinuation{}))
	for _, a := range rejected {
		if len(a.css.Fragment().Markers()) != 0 || a.Progress() {
			t.Fatal("rejected frame consumed marker")
		}
	}
	accepted := fitted(t, p, s, f, fitRequest(140, 20, content.FitContinuation{}))
	if len(accepted) == 0 || len(accepted[0].css.Fragment().Markers()) != 1 {
		t.Fatal("pending marker lost")
	}
	cursor := accepted[0].Continuation()
	resumed, err := content.NewFitterFrom(p, s, cursor)
	if err != nil {
		t.Fatal(err)
	}
	tail := fitted(t, p, s, resumed, fitRequest(180, 200, cursor))
	if len(tail) == 0 || !tail[0].Complete() || len(tail[0].css.Fragment().Markers()) != 0 {
		t.Fatal("marker repeated after rebind")
	}
	group := p.Groups()[0]
	detached, err := p.ParagraphChild(group.Owner, content.FitContinuation{}, group.Group)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := content.NewFitterFrom(p, s, detached)
	if err != nil {
		t.Fatal(err)
	}
	scoped := fitted(t, p, s, scope, fitRequest(100, 200, detached))
	if len(scoped) == 0 || len(scoped[0].css.Fragment().Markers()) != 0 {
		t.Fatal("paragraph inherited outside decoration")
	}
	// With no ancestor gutter, the marker lies left of the receiving rectangle.
	naked, err := content.NewFitter(p, s, group.Owner)
	if err != nil {
		t.Fatal(err)
	}
	over := fitted(t, p, s, naked, fitRequest(100, 200, content.FitContinuation{}))
	for _, a := range over {
		if a.Progress() {
			t.Fatal("outside left overflow certified fitting")
		}
	}
}
