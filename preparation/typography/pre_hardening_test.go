package typography

import (
	"html"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func TestPreInsideMarkerNoWrapAndContinuation(t *testing.T) {
	for _, source := range []string{"abcde  abcde", "abcde  abcde\nnext"} {
		t.Run(source, func(t *testing.T) {
			b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
			d := load(t, `<body style="hyphens:none;font-size:20px"><ul><li style="white-space:pre;list-style-position:inside">`+html.EscapeString(source)+`</li></ul></body>`)
			p, s, err := content.Prepare(d, b)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			widths, err := MeasureIntrinsic(p, s, d.Residual().Root, layout.ResolveContext{ContainingBlock: layout.Rect{W: 500}})
			if err != nil || widths.MinContent != widths.MaxContent || widths.MinContent <= 104.23828 {
				t.Fatal("marker gap split intrinsic minimum", widths, err)
			}
			f, err := content.NewFitter(p, s, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			before := calls.counts()
			var full []*Fragment
			var first content.FitAlternative
			wantLines := 1
			if len(source) > 12 {
				wantLines = 2
			}
			for _, w := range []float32{500, 40} {
				choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: w, Height: 1000}, FittingAdapter())
				if err != nil || len(choices) != wantLines {
					t.Fatal("extra marker-only choice", len(choices), err)
				}
				for _, a := range choices {
					g, err := InspectFragment(a.Fragment())
					if err != nil {
						t.Fatal(err)
					}
					part, _ := g.Group(g.Groups()[0])
					if part.Info.To.Offset == 0 || len(a.Fragment().Markers()) != 1 {
						t.Fatal("marker-only progress or missing marker", part.Info)
					}
					if !a.Complete() {
						first = a
						continue
					}
					if part.Info.Lines != wantLines {
						t.Fatal("pre wrapped without LF", part.Info)
					}
					composed, err := content.ComposeFragments(w, 1000, []*content.FitFragment{a.Fragment()})
					if err != nil || !composed.Fits {
						t.Fatal("permitted text overflow", err)
					}
					full = append(full, g)
				}
			}
			tooNarrow, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 10, Height: 1000}, FittingAdapter())
			if err != nil || len(tooNarrow) != 0 {
				t.Fatal("marker overflow admitted", err)
			}
			var suffix *Fragment
			if wantLines == 2 {
				choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 80, Height: 1000, Continuation: first.Continuation()}, FittingAdapter())
				if err != nil || len(choices) != 1 || !choices[0].Complete() {
					t.Fatal("suffix", err)
				}
				if len(choices[0].Fragment().Markers()) != 0 {
					t.Fatal("marker repeated")
				}
				suffix, err = InspectFragment(choices[0].Fragment())
				if err != nil {
					t.Fatal(err)
				}
				g, _ := suffix.Group(suffix.Groups()[0])
				if g.Info.From.Offset != 13 || g.Info.To.Offset != uint64(len(source)) {
					t.Fatal("source continuity", g.Info)
				}
			}
			if calls.counts() != before {
				t.Fatal("refit reshaped")
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			calls.sealed.Store(true)
			wide, narrow := realFragmentProofs(t, full[0])[0], realFragmentProofs(t, full[1])[0]
			if !reflect.DeepEqual(wide.Glyphs, narrow.Glyphs) {
				t.Fatal("width moved pre glyphs")
			}
			if suffix != nil {
				got := realFragmentProofs(t, suffix)[0]
				var want = wide.Glyphs[:0:0]
				for _, g := range wide.Glyphs {
					if g.Line == 1 {
						g.Line = 0
						g.Y -= wide.Lines[1].Top
						want = append(want, g)
					}
				}
				if !reflect.DeepEqual(got.Glyphs, want) {
					t.Fatal("suffix glyphs differ from retained full line", got.Glyphs, want)
				}
			}
		})
	}
}

func TestPreRTLLeftAlignmentAcrossLFAndEOF(t *testing.T) {
	for _, source := range []string{"אבג", "אבג\n", "אבג\nאבג", "אבג\nאבג\n", "\nאבג\n\nאבג\n"} {
		t.Run(source, func(t *testing.T) {
			b, calls, _ := realBackend(t, "NotoSansHebrew-Regular.ttf")
			d := load(t, "<body style='hyphens:none;font-size:20px'><pre dir='rtl' style='color:red'>\n"+html.EscapeString(source)+"</pre></body>")
			p, s, err := content.Prepare(d, b)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			f, err := content.NewFitter(p, s, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			before := calls.counts()
			var full []*Fragment
			var prefix content.FitAlternative
			for _, w := range []float32{180, 20} {
				choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: w, Height: 1000}, FittingAdapter())
				if err != nil {
					t.Fatal(err)
				}
				for _, a := range choices {
					g, err := InspectFragment(a.Fragment())
					if err != nil {
						t.Fatal(err)
					}
					part, _ := g.Group(g.Groups()[0])
					if part.Info.Lines == 1 && !a.Complete() {
						prefix = a
					}
					if a.Complete() {
						full = append(full, g)
					}
				}
			}
			if len(full) != 2 {
				t.Fatal("missing complete fit")
			}
			var suffix *Fragment
			var from uint64
			if prefix.Continuation().Valid() {
				choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 65, Height: 1000, Continuation: prefix.Continuation()}, FittingAdapter())
				if err != nil {
					t.Fatal(err)
				}
				for _, a := range choices {
					if a.Complete() {
						suffix, err = InspectFragment(a.Fragment())
						if err != nil {
							t.Fatal(err)
						}
						g, _ := suffix.Group(suffix.Groups()[0])
						from = g.Info.From.Offset
					}
				}
				if suffix == nil {
					t.Fatal("no suffix")
				}
			}
			if calls.counts() != before {
				t.Fatal("layout reshaped")
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			calls.sealed.Store(true)
			wide, narrow := realFragmentProofs(t, full[0])[0], realFragmentProofs(t, full[1])[0]
			if !reflect.DeepEqual(wide.Glyphs, narrow.Glyphs) {
				t.Fatal("width changed physical-left pre placement")
			}
			var expected []uint64
			for start := 0; start < len(source); {
				if source[start] == '\n' {
					start++
					continue
				}
				expected = append(expected, uint64(start+4), uint64(start+2), uint64(start))
				start += 6
			}
			if len(wide.Glyphs) != len(expected) {
				t.Fatal("glyph count", len(wide.Glyphs), expected)
			}
			firstX := [3]float64{}
			for i, g := range wide.Glyphs {
				if g.SourceByte != expected[i] || g.Color != "#ff0000ff" {
					t.Fatal("bidi/source/paint", g)
				}
				if i < 3 {
					firstX[i] = g.X
				}
				if g.X != firstX[i%3] || i%3 == 0 && g.X != 0 {
					t.Fatal("LF/EOF changed horizontal origin", g)
				}
			}
			if suffix != nil {
				got := realFragmentProofs(t, suffix)[0]
				want := wide.Glyphs[:0:0]
				for _, g := range wide.Glyphs {
					if g.SourceByte >= from {
						g.Line -= 1
						g.Y -= wide.Lines[1].Top
						want = append(want, g)
					}
				}
				if !reflect.DeepEqual(got.Glyphs, want) {
					t.Fatal("continued bidi/paint placement changed", got.Glyphs, want)
				}
			}
		})
	}
}

func TestInsideMarkerBreakUsesOwnerWhitespace(t *testing.T) {
	for _, tc := range []struct {
		owner, run string
		markerOnly bool
	}{{"pre", "normal", false}, {"normal", "pre", true}} {
		t.Run(tc.owner+"-owner", func(t *testing.T) {
			b, _ := testBackend(t)
			d := load(t, `<body style="hyphens:none;font-size:20px"><li style="list-style-position:inside;white-space:`+tc.owner+`"><span style="white-space:`+tc.run+`">aa aa</span></li></body>`)
			p, s, err := content.Prepare(d, b)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			f, err := content.NewFitter(p, s, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 20, Height: 1000}, FittingAdapter())
			if err != nil || len(choices) == 0 {
				t.Fatal("missing prefix", err)
			}
			found := false
			for _, a := range choices {
				g, err := InspectFragment(a.Fragment())
				if err != nil {
					t.Fatal(err)
				}
				v, _ := g.Group(g.Groups()[0])
				found = found || v.Info.To.Offset == 0
			}
			if found != tc.markerOnly {
				t.Fatal("first inline run changed owner gap policy", found)
			}
		})
	}
}
