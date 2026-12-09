package typography

import (
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func TestPrePublicPipelineWidthsContinuationAndRetainedPaint(t *testing.T) {
	b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
	d := load(t, "<body style='hyphens:none;font-size:20px'><pre>\n\t<span style='color:red'>alpha  </span><span style='color:blue'>beta</span>  \n<a href='#note' data-flow-anchor>\n</a><span style='unicode-bidi:isolate;direction:rtl'>éé\nff</span> \n</pre><aside id='note' style='flow-into:notes'>note</aside></body>")
	p, s, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	input, _ := p.Input(p.Groups()[0].Group)
	const expected = "    alpha  beta  \n\néé\nff \n"
	if input.Text != expected || !input.AllowTextOverflow || len(input.Isolates) != 1 {
		t.Fatalf("input %q isolates=%v", input.Text, input.Isolates)
	}
	if m := input.TextSources[0]; m.Kind != "expanded" || m.Start != 0 || m.End != 4 || m.Range.End-m.Range.Start != 1 {
		t.Fatal("tab provenance", m)
	}
	intrinsic, err := MeasureIntrinsic(p, s, d.Residual().Root, layout.ResolveContext{ContainingBlock: layout.Rect{W: 500}})
	if err != nil || intrinsic.MinContent != intrinsic.MaxContent || intrinsic.MinContent <= 80 {
		t.Fatal("pre intrinsic widths", intrinsic, err)
	}
	f, err := content.NewFitter(p, s, d.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	before := calls.counts()
	var full []*Fragment
	var first content.FitAlternative
	for _, width := range []float32{500, 80} {
		choices, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: width, Height: 1000}, FittingAdapter())
		if err != nil {
			t.Fatal(err)
		}
		if len(choices) != 4 {
			t.Fatalf("width %g: %d explicit-line prefixes", width, len(choices))
		}
		for _, a := range choices {
			bundle, err := InspectFragment(a.Fragment())
			if err != nil {
				t.Fatal(err)
			}
			g, _ := bundle.Group(bundle.Groups()[0])
			if g.Info.Lines == 1 {
				first = a
			}
			if !a.Complete() {
				continue
			}
			selected := a.Fragment().Paragraphs()[0]
			if selected.Extent.W != width || selected.TextBounds.W != intrinsic.MaxContent || g.Info.Lines != 4 || g.Info.To.Offset != uint64(len(expected)) {
				t.Fatal("allocation/source partition", selected, g.Info)
			}
			ends := []uint64{}
			for i, c := range []byte(expected) {
				if c == '\n' {
					ends = append(ends, uint64(i+1))
				}
			}
			for i, l := range g.Paragraph.Lines() {
				if l.Horizontal.Source.End != ends[i] || l.Horizontal.HardBreak.Bytes.End != ends[i] {
					t.Fatal("LF source consumption", i, l)
				}
			}
			if len(g.Events) != 1 || g.Events[0].Line != 1 || g.Events[0].HasCoverage {
				t.Fatal("blank-line event affinity", g.Events)
			}
			composed, err := content.ComposeFragments(width, 1000, []*content.FitFragment{a.Fragment()})
			if err != nil || !composed.Fits {
				t.Fatal("permitted text rejected", err)
			}
			full = append(full, bundle)
		}
	}
	if len(full) != 2 {
		t.Fatal("missing complete results")
	}
	if out, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 80, Height: 0}, FittingAdapter()); err != nil || len(out) != 0 {
		t.Fatal("no-room consumed source", err)
	}
	tail, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 65, Height: 1000, Continuation: first.Continuation()}, FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	var suffix *Fragment
	for _, a := range tail {
		if a.Complete() {
			suffix, err = InspectFragment(a.Fragment())
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if suffix == nil {
		t.Fatal("missing suffix")
	}
	g, _ := suffix.Group(suffix.Groups()[0])
	if g.Info.Lines != 3 || g.Info.From.Offset != uint64(strings.IndexByte(expected, '\n')+1) || g.Info.To.Offset != uint64(len(expected)) || len(g.Events) != 1 || g.Events[0].Line != 0 {
		t.Fatal("changed-width continuation", g.Info, g.Events)
	}
	if calls.counts() != before {
		t.Fatal("width trials reshaped source")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed.Store(true)
	wide, narrow := realFragmentProofs(t, full[0])[0], realFragmentProofs(t, full[1])[0]
	if !reflect.DeepEqual(wide.Glyphs, narrow.Glyphs) || len(wide.Lines) != 4 || len(wide.Glyphs) == 0 {
		t.Fatal("width changed retained glyphs")
	}
	red, blue := false, false
	for _, glyph := range narrow.Glyphs {
		if glyph.SourceByte >= 4 && glyph.SourceByte < 9 {
			red = true
			if glyph.Color != "#ff0000ff" {
				t.Fatal("red source paint lost", glyph)
			}
		}
		if glyph.SourceByte >= 11 && glyph.SourceByte < 15 {
			blue = true
			if glyph.Color != "#0000ffff" {
				t.Fatal("blue source paint lost", glyph)
			}
		}
	}
	if !red || !blue || calls.counts() != before {
		t.Fatal("missing retained paint or live service access")
	}
	_ = realFragmentProofs(t, suffix)
}

func TestPreInlineOverflowDoesNotEscapeNormalOwner(t *testing.T) {
	b, _, _ := realBackend(t, "GentiumPlus-R.ttf")
	for _, source := range []string{`<p><span style="white-space:pre">a long preserved line</span></p>`, `<pre style="white-space:normal"><span style="white-space:pre">a long preserved line</span></pre>`} {
		d := load(t, `<body style="hyphens:none;font-size:20px">`+source+`</body>`)
		p, s, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		f, err := content.NewFitter(p, s, d.Residual().Root)
		if err != nil {
			t.Fatal(err)
		}
		out, err := content.Fit(t.Context(), p, s, f, content.FitRequest{Width: 10, Height: 1000}, FittingAdapter())
		if err != nil || len(out) != 0 {
			t.Fatal("inline pre granted owner permission", err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
