package typography

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/uax/bidi"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestExternalIsolatesContinueAtBidiScopes(t *testing.T) {
	for _, separator := range []string{"\n", "\r\n", "\u2029"} {
		text := " -" + separator + separator + " -"
		g := content.GroupInput{Text: text, Isolates: []content.IsolateSpan{{Start: 0, End: uint64(len(text)), Direction: textstyle.RightToLeft}}}
		m, e := mapIsolates(g)
		if e != nil {
			t.Fatal(e)
		}
		g.Isolates[0].Direction = textstyle.LeftToRight
		a, e := bidi.Analyze(strings.NewReader(text), m)
		if e != nil {
			t.Fatal(e)
		}
		want := []bidi.Segment{{Dir: bidi.RightToLeft, From: 0, To: 2}, {Dir: bidi.RightToLeft, From: uint64(2 + 2*len(separator)), To: uint64(len(text))}}
		if !slices.Equal(slices.Collect(a.LogicalSegments()), want) {
			t.Fatal("external isolate did not reopen", slices.Collect(a.LogicalSegments()))
		}
	}
}
func TestExternalIsolateContinuationRejectsCoincidenceBeforeServices(t *testing.T) {
	b, services := testBackend(t)
	prepared, session, e := content.Prepare(load(t, `<p style="hyphens:none">abcdefgh</p>`), b)
	if e != nil {
		t.Fatal(e)
	}
	defer session.Close()
	g, _ := prepared.Input(prepared.Groups()[0].Group)
	g.Text = "ab\ncd\nef"
	g.Isolates = []content.IsolateSpan{{Start: 0, End: 8, Direction: textstyle.RightToLeft}, {Start: 1, End: 7, Direction: textstyle.LeftToRight}}
	beforeCreated, beforeCoverage := services.created, services.coverage
	if e = b.Preflight([]content.GroupInput{g}); !errors.Is(e, khipu.ErrUnsupportedPolicy) || services.created != beforeCreated || services.coverage != beforeCoverage {
		t.Fatal("continuation coincidence reached services", e)
	}
}
func TestBlankLinesPreventMarginCollapse(t *testing.T) {
	// Private processed inputs exercise assembly facts. The HTML loader still
	// admits only normal whitespace and cannot produce these retained LFs.
	b, _ := testBackend(t)
	for _, source := range []string{"", "\n", "\n\n"} {
		for _, height := range []dimen.DU{0, 10 * dimen.BP} {
			cfg := b.config
			p, e := paragraph.Prepare(paragraph.Input{Text: styled.TextFromString(source)}, khipu.PrepareOptions{}, khipu.Config{Streaming: &khipu.StreamingConfig{Resolver: cfg.Resolver, Defaults: cfg.Resolver.Defaults(), NewShaper: cfg.NewShaper}})
			if e != nil {
				t.Fatal(e)
			}
			out, e := p.Layout(paragraph.LayoutRequest{Params: paragraph.Params{Constraints: paragraph.Constraints{Width: 100 * dimen.BP}, Breaker: paragraph.FirstFit, Assembly: paragraph.Options{Policy: paragraph.CSSLineHeight}, LineLayout: &paragraph.LineLayout{Default: paragraph.LineHeight{Kind: paragraph.LengthHeight, Length: height}}}})
			if e != nil {
				t.Fatal(e)
			}
			summary, e := inlineSummary(content.GroupInput{}, out)
			if e != nil {
				t.Fatal(e)
			}
			if summary.AllowsMarginCollapse != (source == "") || summary.Extent.H != float32(len(source))*float32(height.Points()/0.75) {
				t.Fatal("blank line collapsed/height lost", source, summary)
			}
		}
	}
}
