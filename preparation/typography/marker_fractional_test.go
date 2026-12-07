package typography

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestInsideFractionalIntrinsicWidthsFit(t *testing.T) {
	for _, size := range []float64{20, 20.1, 20.3, 20.7, 19.37, 63.997} {
		for _, text := range []string{"", "aa aa"} {
			for depth := 0; depth <= 2; depth++ {
				t.Run(fmt.Sprintf("%g/%q/depth%d", size, text, depth), func(t *testing.T) {
					body := fmt.Sprintf(`<div style="display:list-item;list-style:disc inside">%s</div>`, text)
					for range depth {
						body = `<span style="display:inline-block">` + body + `</span>`
					}
					d := load(t, fmt.Sprintf(`<body style="hyphens:none;margin:0;font-size:%gpx">%s</body>`, size, body))
					b, svc := testBackend(t)
					p, s, err := content.Prepare(d, b)
					if err != nil {
						t.Fatal(err)
					}
					defer s.Close()
					root := d.Residual().Root
					w, err := MeasureIntrinsic(p, s, root, layout.ResolveContext{})
					if err != nil {
						t.Fatal(err)
					}
					f, err := content.NewFitter(p, s, root)
					if err != nil {
						t.Fatal(err)
					}
					for _, width := range []float32{w.MinContent, w.MaxContent} {
						choices := fitted(t, p, s, f, fitRequest(width, 1000, content.FitContinuation{}))
						if len(choices) == 0 || !choices[0].Complete() {
							t.Fatalf("cannot fit intrinsic width %.9f, bounds=%+v", width, w)
						}
						if len(choices[0].css.Fragment().Markers()) != 1 {
							t.Fatal("lost marker")
						}
						if scoped, err := f.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: width}, FittingAdapter()); err != nil || scoped != w {
							t.Fatal("scope width disagreement", scoped, w, err)
						}
					}
					full, err := Layout(p, s, root, LayoutRequest{w.MaxContent, paragraph.FirstFit})
					if err != nil {
						t.Fatal(err)
					}
					for _, g := range full.Groups() {
						v, _ := full.Group(g.Group)
						if len(v.Paragraph.VList.Lines()) != 1 {
							t.Fatal("max-content wrapped", g, v.Paragraph.VList.Lines())
						}
					}
					if svc.created != depth+1 {
						t.Fatal("reprepared during measurement/layout", svc.created)
					}
					old := full.Markers()
					if err := s.Close(); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(old, full.Markers()) {
						t.Fatal("retained geometry changed")
					}
				})
			}
		}
	}
}

func TestInsideFractionalMarkerRejectsPhysicalOverflow(t *testing.T) {
	d := load(t, `<body style="hyphens:none;margin:0;font-size:20.1px"><div style="display:list-item;list-style:disc inside"></div></body>`)
	b, _ := testBackend(t)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// This float32 receiver is below the frozen advance by less than one DU.
	// Rounded CSS summaries used to hide that overflow and certify a finite fit.
	width := float32(17.085000992)
	full, err := Layout(p, s, d.Residual().Root, LayoutRequest{width, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := full.Group(full.Groups()[0].Group)
	if float64(v.Paragraph.VList.Lines()[0].Horizontal.Width)/float64(dimen.BP) <= float64(width)*.75 {
		t.Fatal("fixture no longer exercises sub-DU overflow")
	}
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	if a := fitted(t, p, s, f, fitRequest(width, 100, content.FitContinuation{})); len(a) != 0 {
		t.Fatal("physical overflow accepted", a)
	}
}

func TestInsideFractionalContinuationDropsOnlyConsumedAdvance(t *testing.T) {
	d := load(t, `<body style="font-size:20.3px;hyphens:none;margin:0"><div style="display:list-item;list-style:disc inside">`+insideWords+`</div></body>`)
	b, svc := testBackend(t)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	first := fitted(t, p, s, f, fitRequest(18, 21, content.FitContinuation{}))
	if len(first) != 1 || first[0].Complete() || len(first[0].css.Fragment().Markers()) != 1 {
		t.Fatal("missing marker-only prefix", first)
	}
	g, _ := first[0].Fragment().Group(first[0].Fragment().Groups()[0])
	if g.Info.To.Offset != 0 || g.Info.To.NextKnot != 1 || len(g.Coverage) != 0 {
		t.Fatal("invented source progress", g)
	}
	old := first[0].css.Fragment().Markers()
	w, err := f.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: 52, Continuation: first[0].Continuation()}, FittingAdapter())
	if err != nil || w != (layout.IntrinsicWidths{MinContent: 24, MaxContent: 52}) {
		t.Fatal("consumed marker still affects widths", w, err)
	}
	tail := fitted(t, p, s, f, fitRequest(w.MaxContent, 100, first[0].Continuation()))
	if len(tail) != 1 || !tail[0].Complete() || len(tail[0].css.Fragment().Markers()) != 0 {
		t.Fatal("suffix changed marker consumption", tail)
	}
	if svc.created != 1 || !reflect.DeepEqual(old, first[0].css.Fragment().Markers()) {
		t.Fatal("reprepared or changed retained prefix")
	}
}

func TestIntrinsicWidthsRoundOutward(t *testing.T) {
	// Include DU values whose nearest float32 CSS conversion falls below the
	// physical width, and values on both sides of float32 precision transitions.
	for _, du := range []dimen.DU{0, 1, 2, 7, 839000, 839001, 848000, 848001, 16777215, 16777216, 16777217, 500000001} {
		w, err := intrinsicSummary(khipu.IntrinsicWidths{MinContent: du, MaxContent: du})
		if err != nil {
			t.Fatal(err)
		}
		px := w.MaxContent
		if w.MinContent != px || float64(px)*duPerCSSPixel < float64(du) {
			t.Fatal("intrinsic bound rounded inward", du, w)
		}
		if du > 0 && float64(math.Nextafter32(px, float32(math.Inf(-1))))*duPerCSSPixel >= float64(du) {
			t.Fatal("unnecessary bound inflation", du, w)
		}
	}
}

func TestInsideFractionalRealFontRetainsOutput(t *testing.T) {
	d := load(t, `<body style="hyphens:none;font-size:20.3px;margin:0"><div style="display:list-item;list-style:circle inside">office café</div></body>`)
	b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := calls.counts()
	w, err := MeasureIntrinsic(p, s, d.Residual().Root, layout.ResolveContext{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := Layout(p, s, d.Residual().Root, LayoutRequest{w.MaxContent, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	group, _ := full.Group(full.Groups()[0].Group)
	if len(group.Paragraph.VList.Lines()) != 1 || group.Input.Text != "office café" || len(full.Markers()) != 1 {
		t.Fatal("source/line/marker changed")
	}
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	choices := fitted(t, p, s, f, fitRequest(w.MaxContent, 100, content.FitContinuation{}))
	if len(choices) != 1 || !choices[0].Complete() || len(choices[0].css.Fragment().Markers()) != 1 {
		t.Fatal("real-font intrinsic width does not fit")
	}
	proofs, markers := realProofs(t, full), full.Markers()
	if calls.counts() != base {
		t.Fatal("layout repeated font preparation")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed.Store(true)
	if !reflect.DeepEqual(proofs, realProofs(t, full)) || !reflect.DeepEqual(markers, full.Markers()) {
		t.Fatal("retained output changed after close")
	}
}
