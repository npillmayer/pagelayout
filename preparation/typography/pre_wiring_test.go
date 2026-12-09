package typography

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	typestyle "github.com/npillmayer/typography/style"
)

func pre4Input(t *testing.T, b *Backend, source string) content.GroupInput {
	t.Helper()
	// Stable qualified identities from an admitted source; build only private
	// processed fixture data here, never a document-loading option.
	d := load(t, `<p style="hyphens:none;font-size:20px;color:red">fixture</p>`)
	p, s, e := content.Prepare(d, b)
	if e != nil {
		t.Fatal(e)
	}
	g, _ := p.Input(p.Groups()[0].Group)
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	in := boxtext.InlineInput{Source: source, Scopes: []boxtext.InlineScope{{Parent: -1, WhiteSpace: boxtext.WhiteSpacePre}}, Tabs: boxtext.ExpandTabsToFourSpaces}
	if source != "" {
		in.Runs = []boxtext.InlineRun{{Range: boxtext.TextRange{End: uint64(len(source))}, Scope: 0}}
	}
	plan, e := boxtext.PrepareInline(in)
	if e != nil {
		t.Fatal(e)
	}
	origin := g.TextSources[0]
	g.Text = plan.Text
	g.TextStyle.WhiteSpace = "pre"
	g.AllowTextOverflow = true
	g.Whitespace = content.WhitespaceLayout{Scopes: plan.Scopes, Runs: plan.Runs, Boundaries: plan.Boundaries}
	g.Styles = nil
	g.Paint = nil
	g.Hyphens = nil
	g.TextSources = nil
	if len(g.Text) > 0 {
		g.Styles = []content.TextStyleSpan{{End: uint64(len(g.Text)), Style: g.TextStyle}}
		g.Paint = []content.TextPaintSpan{{End: uint64(len(g.Text)), Color: g.TextStyle.Foreground}}
	}
	for _, span := range plan.Spans {
		m := origin
		m.Start, m.End = span.Start, span.End
		m.Range = boxtext.TextRange{Start: span.SourceStart, End: span.SourceEnd}
		m.Kind = span.Kind
		m.Style = g.TextStyle
		g.TextSources = append(g.TextSources, m)
		if m.Start < m.End {
			g.Hyphens = append(g.Hyphens, content.HyphenationSpan{Start: m.Start, End: m.End, Policy: "none", Box: m.Box, Source: m.Source, Range: m.Range})
		}
	}
	return g
}
func TestPRE4TypographyPreservesSpacesAndContinuation(t *testing.T) {
	for _, breaker := range []paragraph.Breaker{paragraph.FirstFit, paragraph.KnuthPlass} {
		b, svc := testBackend(t)
		g := pre4Input(t, b, "\talpha  \n\nbeta\t")
		g.Events = []content.GroupEvent{{Source: g.Source, Kind: content.SourceFlowAnchor, Affinity: content.AffinityVisible, Start: 11, End: uint64(len(g.Text)), CoverageSource: g.TextSources[0].Source, Range: boxtext.TextRange{Start: 8, End: 9}}}
		before := svc.created
		if e := b.Preflight([]content.GroupInput{g}); !errors.Is(e, khipu.ErrUnsupportedPolicy) || svc.created != before {
			t.Fatal("public preflight opened", e)
		}
		if _, e := b.PrepareGroup(g); !errors.Is(e, khipu.ErrUnsupportedPolicy) || svc.created != before {
			t.Fatal("public prepare opened", e)
		}
		p, e := b.prepareGroup(g)
		if e != nil {
			t.Fatal(e)
		}
		h := p.Handle.(*preparedGroup)
		count := svc.created
		invoke := fitInvocation{breaker: breaker}
		run := func(r content.GroupFitRequest) []layout.ParagraphAlternative {
			t.Helper()
			r.Group, r.Owner = g.Group, g.Owner
			r.Used = usedView{}
			r.AllowTextOverflow = true
			var out []layout.ParagraphAlternative
			status, e := invoke.FitGroup(t.Context(), h, r, func(a layout.ParagraphAlternative) bool { out = append(out, a); return true })
			if e != nil || status != layout.FitExhausted {
				t.Fatal(status, e)
			}
			return out
		}
		if out := run(content.GroupFitRequest{Width: 10, Height: 0}); len(out) != 0 {
			t.Fatal("no-room consumed material")
		}
		all := run(content.GroupFitRequest{Width: 10, Height: 200})
		if len(all) != 3 {
			t.Fatal("unwrapped LF partition", len(all))
		}
		var first, whole layout.ParagraphAlternative
		for _, a := range all {
			o := a.Output.(*fitOutput)
			if o.info.Lines == 1 {
				first = a
			}
			if a.Complete {
				whole = a
			}
		}
		if first.End.Offset != 12 || whole.End.Offset != uint64(len(g.Text)) || whole.Extent.W != 10 || whole.TextBounds.W <= 10 {
			t.Fatal("source/allocation", first.End, whole)
		}
		// Checkpoint suffix trials deliberately use first-fit, including after a KP prefix.
		invoke.breaker = paragraph.FirstFit
		if events := first.Output.(*fitOutput).events; len(events) != 1 || events[0].Line != 0 {
			t.Fatal("LF event left terminating line", events)
		}
		tail := run(content.GroupFitRequest{Width: 30, Height: 200, From: first.End, Checkpoint: first.Checkpoint})
		var last layout.ParagraphAlternative
		for _, a := range tail {
			if a.Complete {
				last = a
			}
		}
		if len(last.Output.(*fitOutput).events) != 0 {
			t.Fatal("LF event repeated in suffix")
		}
		if last.Output.(*fitOutput).info.Lines != 2 || svc.created != count {
			t.Fatal("changed-width suffix reshaped/wrapped")
		}
		copy := copyInput(g)
		copy.Whitespace.Runs[0].Preserve = false
		if !h.input.Whitespace.Runs[0].Preserve {
			t.Fatal("borrowed whitespace slices")
		}
		frozen := whole.Output.(*fitOutput)
		if e = h.Release(); e != nil {
			t.Fatal(e)
		}
		if len(frozen.fragment.Lines()) != 3 || frozen.input.Text != g.Text {
			t.Fatal("release changed retained output")
		}
		tab := false
		for _, c := range frozen.coverage {
			if c.Range.Start == 0 && c.Range.End == 1 && c.End > c.Start {
				tab = true
			}
		}
		if !tab {
			t.Fatal("expanded tab source mapping lost")
		}
	}
}
func TestPRE4RealFontRenderAfterRelease(t *testing.T) {
	b, calls, _ := realBackend(t, "GentiumPlus-R.ttf")
	g := pre4Input(t, b, "  ffi  \n\né  ")
	p, e := b.prepareGroup(g)
	if e != nil {
		t.Fatal(e)
	}
	h := p.Handle.(*preparedGroup)
	var output *fitOutput
	_, e = (fitInvocation{breaker: paragraph.FirstFit}).FitGroup(t.Context(), h, content.GroupFitRequest{Group: g.Group, Owner: g.Owner, Width: 10, Height: 200, AllowTextOverflow: true, Used: usedView{}}, func(a layout.ParagraphAlternative) bool {
		if a.Complete {
			output = a.Output.(*fitOutput)
		}
		return true
	})
	if e != nil || output == nil {
		t.Fatal(e)
	}
	if e = h.Release(); e != nil {
		t.Fatal(e)
	}
	calls.sealed.Store(true) // proof must not re-enter preparation services
	backend := renderot.New()
	proof, e := render.BuildFragmentProof(render.FragmentInput{Fragment: output.fragment, Text: output.input.Text, Paint: []typestyle.PaintSpan{{End: uint64(len(output.input.Text)), Paint: typestyle.Paint{Color: "#ff0000"}}}}, render.Services{Backend: backend, Identity: backend})
	if e != nil || proof == nil || !strings.Contains(output.input.Text, "ffi") {
		t.Fatal("retained proof", e)
	}
}
