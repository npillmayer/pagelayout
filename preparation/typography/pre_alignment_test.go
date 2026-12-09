package typography

import (
	"fmt"
	"html"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
)

func TestMixedPreAlignmentLayoutFitAndContinuation(t *testing.T) {
	for _, tc := range []struct{ dir, font, words string }{
		{"ltr", "GentiumPlus-R.ttf", "ab cd"},
		{"rtl", "NotoSansHebrew-Regular.ttf", "אבג דהו"},
	} {
		for _, terminal := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/terminal-LF=%v", tc.dir, terminal), func(t *testing.T) {
				b, calls, _ := realBackend(t, tc.font)
				source := func(mode string) string {
					line := `  <span style="white-space:` + mode + `;color:red">` + html.EscapeString(tc.words) + `</span>  `
					end := ""
					if terminal {
						end = "\n"
					}
					return `<body style="hyphens:none;font-size:20px"><pre dir="` + tc.dir + `">` + line + "\n" + line + end + `</pre></body>`
				}
				d := load(t, source("normal"))
				p, s, err := content.Prepare(d, b)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				// All-pre text is an independent natural-advance control. The single
				// interword spaces survive normal processing, so processed bytes match.
				control := load(t, source("pre"))
				cp, cs, err := content.Prepare(control, b)
				if err != nil {
					t.Fatal(err)
				}
				defer cs.Close()
				oracle, err := Layout(cp, cs, control.Residual().Root, LayoutRequest{180, paragraph.FirstFit})
				if err != nil {
					t.Fatal(err)
				}
				wantBounds := oracle.ParagraphBounds()[0].TextBounds
				input, _ := p.Input(p.Groups()[0].Group)
				reference, _ := cp.Input(cp.Groups()[0].Group)
				if input.Text != reference.Text {
					t.Fatal("control source mismatch")
				}
				cut := uint64(strings.IndexByte(input.Text, '\n') + 1)
				f, err := content.NewFitter(p, s, d.Residual().Root)
				if err != nil {
					t.Fatal(err)
				}
				before := calls.counts()
				var layouts []*Result
				var fits []*Fragment
				var prefix content.FitAlternative
				var prefixProof *render.ParagraphProof
				for _, width := range []float32{180, 100} {
					result, err := Layout(p, s, d.Residual().Root, LayoutRequest{width, paragraph.FirstFit})
					if err != nil {
						t.Fatal(err)
					}
					layouts = append(layouts, result)
					bounds := result.ParagraphBounds()
					if len(bounds) != 1 || bounds[0].Extent.W != width || bounds[0].TextBounds != wantBounds {
						t.Fatal("whole layout conflated allocation and source bounds", bounds)
					}
					group, _ := result.Group(result.Groups()[0].Group)
					lines := group.Paragraph.VList.Lines()
					if len(lines) != 2 {
						t.Fatal("changed explicit line partition", len(lines))
					}
					for i, line := range lines {
						natural := line.Horizontal.Width - line.Horizontal.RightSkip
						if line.X != 0 || line.Horizontal.LeftSkip != 0 || line.Horizontal.RightSkip <= 0 || line.Horizontal.RightSkip != line.Horizontal.TargetWidth-natural {
							t.Fatalf("line %d did not retain physical right slack: %+v", i, line.Horizontal)
						}
					}
					if lines[0].Horizontal.Source.End != cut || lines[1].Horizontal.Source.End != uint64(len(input.Text)) {
						t.Fatal("LF/EOF source consumption changed")
					}
					choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: width, Height: 1000}, FittingAdapter())
					if err != nil {
						t.Fatal(err)
					}
					if len(choices) != 2 {
						t.Fatal("expected two explicit-line choices", len(choices))
					}
					for _, a := range choices {
						bundle, err := InspectFragment(a.Fragment())
						if err != nil {
							t.Fatal(err)
						}
						if a.Complete() {
							fits = append(fits, bundle)
							placed := a.Fragment().Paragraphs()[0]
							if placed.Extent.W != width || placed.TextBounds != wantBounds {
								t.Fatal("slack became text bounds", placed)
							}
							composed, err := content.ComposeFragments(width, 1000, []*content.FitFragment{a.Fragment()})
							if err != nil || !composed.Fits {
								t.Fatal("composition", err)
							}
						} else if width == 180 {
							prefix = a
							prefixProof = realFragmentProofs(t, bundle)[0]
						}
					}
				}
				if len(fits) != 2 || !prefix.Continuation().Valid() {
					t.Fatal("missing complete/prefix choices")
				}
				// Consume a line at 180px, then retain it while fitting a suffix at 100px.
				tail, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 100, Height: 1000, Continuation: prefix.Continuation()}, FittingAdapter())
				if err != nil || len(tail) != 1 || !tail[0].Complete() {
					t.Fatal("changed-width continuation", err)
				}
				suffix, err := InspectFragment(tail[0].Fragment())
				if err != nil {
					t.Fatal(err)
				}
				g, _ := suffix.Group(suffix.Groups()[0])
				if g.Info.From.Offset != cut || g.Info.To.Offset != uint64(len(input.Text)) || g.Info.Lines != 1 {
					t.Fatal("suffix source continuity", g.Info)
				}
				if calls.counts() != before {
					t.Fatal("layout or continuation reshaped")
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				if err := cs.Close(); err != nil {
					t.Fatal(err)
				}
				calls.sealed.Store(true)
				want := realProofs(t, oracle)[0]
				for i, result := range layouts {
					assertPreAlignedGlyphs(t, realProofs(t, result)[0].Glyphs, want.Glyphs)
					assertPreAlignedGlyphs(t, realFragmentProofs(t, fits[i])[0].Glyphs, want.Glyphs)
				}
				got := realFragmentProofs(t, suffix)[0]
				expected := make([]render.Glyph, 0)
				for _, glyph := range want.Glyphs {
					if glyph.Line == 1 {
						glyph.Line = 0
						glyph.Y -= want.Lines[1].Top
						expected = append(expected, glyph)
					}
				}
				assertPreAlignedGlyphs(t, got.Glyphs, expected)
				retained, err := InspectFragment(prefix.Fragment())
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(realFragmentProofs(t, retained)[0], prefixProof) {
					t.Fatal("continuation mutated retained prefix")
				}
			})
		}
	}
}

// Knot partitions may differ between policies; source anchors, font, paint and
// physical glyph placement must not. This compares against fixed-space material,
// not against another width run of the same elastic-space policy.
func assertPreAlignedGlyphs(t *testing.T, got, want []render.Glyph) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("glyph count %d, want %d", len(got), len(want))
	}
	for i := range got {
		a, b := got[i], want[i]
		a.Knot, b.Knot = 0, 0
		if a != b {
			t.Fatalf("glyph %d differs from natural-advance control: got %+v, want %+v", i, a, b)
		}
	}
}

func TestMixedPreNormalSpanStillWraps(t *testing.T) {
	b, _ := testBackend(t)
	for _, mode := range []string{"normal", "pre"} {
		d := load(t, `<body style="hyphens:none;font-size:20px"><pre><span style="white-space:`+mode+`">aa aa aa</span></pre></body>`)
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		result, err := Layout(p, s, d.Residual().Root, LayoutRequest{25, paragraph.FirstFit})
		if err != nil {
			t.Fatal(err)
		}
		g, _ := result.Group(result.Groups()[0].Group)
		want := 1
		if mode == "normal" {
			want = 3
		}
		if len(g.Paragraph.VList.Lines()) != want {
			t.Fatal("owner alignment changed span wrapping", mode, g.Paragraph.VList.Lines())
		}
		for _, line := range g.Paragraph.VList.Lines() {
			if mode == "pre" && line.Horizontal.RightSkip != 0 {
				t.Fatal("overflow was hidden in right skip")
			}
		}
		f, err := content.NewFitter(p, s, d.Residual().Root)
		if err != nil {
			t.Fatal(err)
		}
		choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 25, Height: 1000}, FittingAdapter())
		if err != nil || len(choices) != want {
			t.Fatal("fitting changed span wrapping", mode, len(choices), err)
		}
	}
}

func TestNormalOwnerKeepsZeroSideSkips(t *testing.T) {
	b, _ := testBackend(t)
	d := load(t, `<body style="hyphens:none;font-size:20px"><p>aa aa aa</p></body>`)
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	result, err := Layout(p, s, d.Residual().Root, LayoutRequest{60, paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := result.Group(result.Groups()[0].Group)
	for _, line := range g.Paragraph.VList.Lines() {
		if line.Horizontal.LeftSkip != 0 || line.Horizontal.RightSkip != 0 {
			t.Fatal("pre policy leaked to normal owner")
		}
	}
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 60, Height: 1000}, FittingAdapter())
	if err != nil || len(choices) == 0 {
		t.Fatal("normal fit", err)
	}
	for _, a := range choices {
		bundle, err := InspectFragment(a.Fragment())
		if err != nil {
			t.Fatal(err)
		}
		part, _ := bundle.Group(bundle.Groups()[0])
		for _, line := range part.Paragraph.Lines() {
			if line.Horizontal.LeftSkip != 0 || line.Horizontal.RightSkip != 0 {
				t.Fatal("pre policy leaked into normal fitting")
			}
		}
	}
}
