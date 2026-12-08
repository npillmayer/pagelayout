package typography

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func TestFractionalBoxIntrinsicReceivers(t *testing.T) {
	for _, size := range []float64{20, 20.1, 20.3} {
		for _, edge := range []string{"padding:0.1px", "border:0.1px solid", "padding:0.3px;border:0.1px solid", "padding:0.1px;margin-left:0.1px;margin-right:0.3px"} {
			for _, body := range []string{`<div style="display:list-item;list-style:disc inside;%s"></div>`, `<div style="display:list-item;list-style:circle inside;%s">aa aa</div>`, `<div style="%s">a</div>`} {
				for depth := 0; depth <= 2; depth++ {
					t.Run(fmt.Sprintf("%g/%s/%s/depth%d", size, edge, body, depth), func(t *testing.T) {
						source := fmt.Sprintf(body, edge)
						for range depth {
							source = `<span style="display:inline-block">` + source + `</span>`
						}
						d := load(t, fmt.Sprintf(`<body style="hyphens:none;margin:0;font-size:%gpx">%s</body>`, size, source))
						b, calls := testBackend(t)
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
						created, coverage := calls.created, calls.coverage
						markerCount := 0
						for _, g := range p.Groups() {
							markerCount += len(g.Markers)
						}
						for _, width := range []float32{w.MinContent, w.MaxContent, 100} {
							all := fitted(t, p, s, f, fitRequest(width, 1000, content.FitContinuation{}))
							if len(all) == 0 || !all[0].Complete() {
								t.Fatalf("width %.12f does not fit: bounds=%+v", width, w)
							}
							if len(all[0].css.Fragment().Markers()) != markerCount {
								t.Fatal("marker lost/duplicated")
							}
						}
						full, err := Layout(p, s, root, LayoutRequest{w.MaxContent, paragraph.FirstFit})
						if err != nil {
							t.Fatal(err)
						}
						for _, g := range full.Groups() {
							v, _ := full.Group(g.Group)
							if len(v.Paragraph.VList.Lines()) != 1 {
								t.Fatal("max-content wrapped", g)
							}
						}
						saved, markers := full.Geometry(), full.Markers()
						if calls.created != created || calls.coverage != coverage {
							t.Fatal("measurement/layout repeated preparation")
						}
						if err := s.Close(); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(saved, full.Geometry()) || !reflect.DeepEqual(markers, full.Markers()) {
							t.Fatal("close changed retained output")
						}
					})
				}
			}
		}
	}
}

func TestAtomicIntrinsicBoundsStayOutward(t *testing.T) {
	b, _ := testBackend(t)
	p, s, err := content.Prepare(load(t, `<body style="hyphens:none"><span style="display:inline-block"></span></body>`), b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g, _ := p.Input(p.Groups()[0].Group)
	atom, _ := g.Atomics[0].Info()
	tiny := float32(1.0 / (4 * 49152))
	for _, bound := range []float32{0, tiny, math.Nextafter32(10.25, 11), 17.455019} {
		for _, m := range []layout.Edges{{}, {Left: tiny, Right: -tiny}, {Left: -1.25, Right: 2.5}, {Left: -20, Right: 1}} {
			req := content.InlineMeasureRequest{Group: g.Group, Owner: g.Owner, Atomics: intrinsicView{atom.ID: {BoxID: atom.ID, BorderWidths: layout.IntrinsicWidths{MinContent: bound, MaxContent: bound}}}, Edges: edgesView{atom.ID: {Margin: m}}}
			out, err := atomicIntrinsics(g, req)
			if err != nil || len(out) != 1 {
				t.Fatal(out, err)
			}
			margin := math.Round(float64(m.Left)*49152) + math.Round(float64(m.Right)*49152)
			converted := float64(out[0].MinAdvance) - margin
			exact := float64(bound) * 49152
			if out[0].MinAdvance != out[0].MaxAdvance || converted < exact || converted-exact >= 1 {
				t.Fatal("bound shrank or margins changed", bound, m, out)
			}
			if bound == tiny && converted != 1 {
				t.Fatal("positive bound lost", out)
			}
		}
	}
}

func TestFractionalEdgesAfterMarkerOnlyPrefix(t *testing.T) {
	d := load(t, `<body style="font-size:20.3px;hyphens:none;margin:0"><div style="display:list-item;list-style:disc inside;padding:0.1px"><span style="display:inline-block"><div style="padding:0.1px">aa</div></span></div></body>`)
	b, calls := testBackend(t)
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
	first := fitted(t, p, s, f, fitRequest(18, 21, content.FitContinuation{}))
	if len(first) != 1 || first[0].Complete() || len(first[0].css.Fragment().Markers()) != 1 {
		t.Fatal("missing marker-only prefix", first)
	}
	g, _ := first[0].Fragment().Group(first[0].Fragment().Groups()[0])
	if g.Info.To.Offset != 0 || g.Info.To.NextKnot != 1 || len(g.Coverage) != 0 {
		t.Fatal("generated item consumed source", g.Info)
	}
	saved := first[0].css.Fragment().Markers()
	w, err := f.MeasureIntrinsic(t.Context(), p, s, content.IntrinsicRequest{Width: 100, Continuation: first[0].Continuation()}, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{w.MinContent, w.MaxContent, 100} {
		tail := fitted(t, p, s, f, fitRequest(width, 100, first[0].Continuation()))
		if len(tail) != 1 || !tail[0].Complete() || len(tail[0].css.Fragment().Markers()) != 0 {
			t.Fatal("suffix intrinsic/consumption", w, tail)
		}
	}
	if calls.created != 2 || !reflect.DeepEqual(saved, first[0].css.Fragment().Markers()) {
		t.Fatal("reprepared or changed prefix")
	}
}

func TestFractionalSignedMarginsAndOverflow(t *testing.T) {
	for _, left := range []string{"0.1px", "-0.1px"} {
		d := load(t, `<body style="font-size:20.1px;hyphens:none;margin:0"><div style="margin-left:`+left+`;margin-right:0.3px;padding:0.1px">a</div></body>`)
		b, _ := testBackend(t)
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		f, err := content.NewFitter(p, s, d.Residual().Root)
		if err != nil {
			t.Fatal(err)
		}
		all := fitted(t, p, s, f, fitRequest(100, 100, content.FitContinuation{}))
		if (len(all) != 0) != (left == "0.1px") {
			t.Fatal("physical signed margin changed", left, all)
		}
	}
	// Keep a direct control on the physical primitive contract: bounds round
	// outward, but a quarter DU of margin or realized geometry still rounds to zero.
	got, err := cssToDU(float32(1.0/(4*49152)), true, dimen.Nearest)
	if err != nil || got != dimen.DU(0) {
		t.Fatal("physical conversion changed", got, err)
	}
}
