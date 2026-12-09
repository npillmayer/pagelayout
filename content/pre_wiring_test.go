package content

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
)

// Fixture construction changes detached computed facts before normalization;
// there is no public source-profile option or loader bypass.
func pre4Document(t *testing.T, source string) *Document {
	t.Helper()
	p, e := loadProjection(strings.NewReader(source), LoadOptions{})
	if e != nil {
		t.Fatal(e)
	}
	for id := 1; id < len(p.sources); id++ {
		r := &p.sources[id]
		if r.typography.FontSize == 0 {
			continue
		}
		mode := "normal"
		if r.parent > 0 && p.sources[r.parent].typography.WhiteSpace == "pre" {
			mode = "pre"
		}
		for _, a := range r.attributes {
			if a.Key == "data-pre" {
				mode = "pre"
			}
			if a.Key == "data-normal" {
				mode = "normal"
			}
		}
		r.typography.WhiteSpace = mode
		if n := p.nodes[sourceID(id)]; n != nil && n.Style != nil {
			n.Style.WhiteSpace = projectedWhitespace(mode)
		}
	}
	part, e := partitionSource(p)
	if e != nil {
		t.Fatal(e)
	}
	d, e := normalizePartition(part)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestPRE4ExtractionAndOwnership(t *testing.T) {
	d := pre4Document(t, "<body style='hyphens:none'><div data-pre>\té<span style='color:red'> \tאב</span>\n\nend </div><div>normal <span data-pre> x  y </span> end</div><div data-pre>before<p data-normal>normal</p>after</div></body>")
	p, s, e := Prepare(d, &mockPreparer{})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var inputs []GroupInput
	for _, g := range p.Groups() {
		v, _ := p.Input(g.Group)
		inputs = append(inputs, v)
	}
	if len(inputs) != 5 {
		t.Fatal("groups", len(inputs))
	}
	g := inputs[0]
	if g.Text != "    é     אב\n\nend " || !g.AllowTextOverflow || g.Whitespace.NormalOnly() {
		t.Fatal(g.Text, g.AllowTextOverflow)
	}
	var expanded int
	for _, m := range g.TextSources {
		if m.Kind == "expanded" {
			expanded++
			if g.Text[m.Start:m.End] != "    " || m.Range.End-m.Range.Start != 1 {
				t.Fatal(m)
			}
		}
	}
	if expanded != 2 || len(g.Paint) != 3 {
		t.Fatal("tab/paint correspondence", expanded, g.Paint)
	}
	if inputs[1].AllowTextOverflow || inputs[1].Whitespace.NormalOnly() {
		t.Fatal("inline pre granted owner permission")
	}
	if !inputs[2].AllowTextOverflow || inputs[3].AllowTextOverflow || !inputs[4].AllowTextOverflow {
		t.Fatal("anonymous/nested owner qualification")
	}
	g.Whitespace.Scopes[0].WhiteSpace = boxtext.WhiteSpaceNormal
	g.Whitespace.Runs[0].Preserve = false
	again, _ := p.Input(g.Group)
	if again.Whitespace.NormalOnly() || !again.Whitespace.Runs[0].Preserve {
		t.Fatal("borrowed policy storage")
	}
	broken := cloneGroupInput(again)
	broken.Whitespace.Runs[0].Range.End++
	if !errors.Is(validateGroupInput(broken), ErrInvalidPreparation) {
		t.Fatal("invalid policy accepted")
	}
	broken = cloneGroupInput(again)
	broken.AllowTextOverflow = false
	if !errors.Is(validateGroupInput(broken), ErrInvalidPreparation) {
		t.Fatal("owner policy detached")
	}
	if d, e := Load(strings.NewReader("<pre> x </pre>"), LoadOptions{}); e == nil || d != nil {
		t.Fatal("public admission opened")
	}
}

type pre4Fitter struct {
	neutralFitter
	calls int
}

func (b *pre4Fitter) FitGroup(ctx context.Context, h GroupHandle, r GroupFitRequest, y func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.calls++
	g := h.(*mockGroupHandle).input
	if r.AllowTextOverflow != g.AllowTextOverflow {
		return layout.FitFailed, ErrPreparationProtocol
	}
	end := uint64(len(g.Text))
	complete := true
	if at := strings.IndexByte(g.Text[r.From.Offset:], '\n'); at >= 0 {
		end = r.From.Offset + uint64(at) + 1
		complete = end == uint64(len(g.Text))
	}
	bounds := layout.Rect{X: -2, W: 122, H: 10}
	a := layout.ParagraphAlternative{End: layout.ParagraphPosition{Offset: end}, Complete: complete, Extent: layout.InlineExtent{W: r.Width, H: 10}, TextBounds: &bounds, Output: &neutralFitPayload{end: end, text: []byte(g.Text[r.From.Offset:end])}}
	if !complete {
		a.Checkpoint = &neutralFitPayload{end: end}
	}
	if len(r.Atomics) > 0 {
		for _, atom := range r.Atomics {
			a.Atomics = append(a.Atomics, layout.AtomicPlacement{BoxID: atom.BoxID})
		}
	}
	if !y(a) {
		return layout.FitStopped, nil
	}
	bounds.W = 999
	return layout.FitExhausted, nil
}
func TestPRE4FitCompositionContinuationAndLifetime(t *testing.T) {
	d := pre4Document(t, "<body style='hyphens:none'><aside data-pre style='flow-into:notes;margin-bottom:3px'>alpha\nbeta</aside><aside data-pre style='flow-into:notes;margin-top:5px'>gamma</aside></body>")
	p, s, e := Prepare(d, &mockPreparer{})
	if e != nil {
		t.Fatal(e)
	}
	b := &pre4Fitter{}
	root := d.Branches("notes")[0].Root
	f, e := NewFitter(p, s, root)
	if e != nil {
		t.Fatal(e)
	}
	no, e := Fit(t.Context(), p, s, f, FitRequest{Width: 40, Height: 9, IncludeEmpty: true}, b)
	if e != nil || len(no) != 1 || no[0].Progress() {
		t.Fatal("no-room", e)
	}
	first, e := Fit(t.Context(), p, s, f, FitRequest{Width: 40, Height: 10}, b)
	if e != nil || len(first) != 1 || first[0].Complete() {
		t.Fatal("prefix", e, len(first))
	}
	saved := first[0].Fragment()
	before := saved.ContentBounds()
	last, e := Fit(t.Context(), p, s, f, FitRequest{Width: 30, Height: 20, Continuation: first[0].Continuation(), DeferVerticalBounds: true}, b)
	if e != nil || len(last) != 1 || !last[0].Complete() {
		t.Fatal("resume", e)
	}
	if last[0].Fragment().Paragraphs()[0].From.Offset != 6 || saved.ContentBounds() != before {
		t.Fatal("source carry")
	}
	f2, e := NewFitter(p, s, d.Branches("notes")[1].Root)
	if e != nil {
		t.Fatal(e)
	}
	second, e := Fit(t.Context(), p, s, f2, FitRequest{Width: 30, Height: 20, DeferVerticalBounds: true}, b)
	if e != nil || len(second) != 1 {
		t.Fatal(e)
	}
	parts := []*FitFragment{last[0].Fragment(), second[0].Fragment()}
	calls := b.calls
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	composed, e := ComposeFragments(30, 25, parts)
	if e != nil || !composed.Fits || b.calls != calls {
		t.Fatal("compose", composed, e)
	}
	if composed.AllocationBounds.W != 30 || composed.ContentBounds.X != -2 || composed.ContentBounds.W != 122 || composed.Extent.W != 30 {
		t.Fatal("bounds conflated", composed)
	}
	short, e := ComposeFragments(30, 24, parts)
	if e != nil || short.Fits {
		t.Fatal("vertical bounds waived", e)
	}
	if composed.Fragments[1].Paragraphs()[0].Y != 15 || parts[1].Paragraphs()[0].Y != 5 {
		t.Fatal("translation mutated input")
	}
	again, e := ComposeFragments(30, 25, composed.Fragments)
	if e != nil || !again.Fits || !reflect.DeepEqual(again.ContentBounds, composed.ContentBounds) {
		t.Fatal("recomposition", e)
	}
	// A strict sibling with the same physical text remains too wide after composition.
	strict := *parts[1]
	strict.paragraphs = parts[1].Paragraphs()
	strict.paragraphs[0].AllowTextOverflow = false
	rejected, e := ComposeFragments(30, 25, []*FitFragment{parts[0], &strict})
	if e != nil || rejected.Fits {
		t.Fatal("permission leaked", e)
	}
}

func TestPRE4SourceEventsOnExpandedTabsAndLF(t *testing.T) {
	d := pre4Document(t, "<body style='hyphens:none'><div data-pre><a href='#note' data-flow-anchor>\t\n</a>X</div><aside id='note' style='flow-into:notes'>Note</aside></body>")
	p, s, e := Prepare(d, &mockPreparer{})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	g, _ := p.Input(p.Groups()[0].Group)
	if g.Text != "    \nX" {
		t.Fatal(g.Text)
	}
	var tab, lf bool
	for _, ev := range g.Events {
		if ev.Affinity != AffinityVisible {
			continue
		}
		if ev.Start == 0 && ev.End == 4 && ev.Range.Start == 0 && ev.Range.End == 1 {
			tab = true
		}
		if ev.Start == 4 && ev.End == 5 && ev.Range.Start == 1 && ev.Range.End == 2 {
			lf = true
		}
	}
	if !tab || !lf {
		t.Fatal("event source expansion/control mapping", g.Events)
	}
}

func TestPRE4StructuralAtomicsAndLocatedFailure(t *testing.T) {
	for _, width := range []string{"20", "200"} {
		d := pre4Document(t, `<body style="hyphens:none"><div data-pre><span style="display:inline-block;width:`+width+`px">atom</span></div></body>`)
		p, s, e := Prepare(d, &mockPreparer{})
		if e != nil {
			t.Fatal(e)
		}
		f, e := NewFitter(p, s, d.Residual().Root)
		if e != nil {
			t.Fatal(e)
		}
		out, e := Fit(t.Context(), p, s, f, FitRequest{Width: 40, Height: 20}, &pre4Fitter{})
		if e != nil {
			t.Fatal(e)
		}
		if (len(out) > 0) != (width == "20") {
			t.Fatal("atomic bounds waived", width, len(out))
		}
		if len(out) > 0 {
			v, e := ComposeFragments(40, 20, []*FitFragment{out[0].Fragment()})
			if e != nil || !v.Fits || v.ContentBounds.X != -2 {
				t.Fatal("nested composition", v, e)
			}
			for _, p := range out[0].Fragment().Paragraphs() {
				if !p.AllowTextOverflow || p.TextBounds.W != 122 {
					t.Fatal("atomic interior metadata", p)
				}
			}
		}
		if e = s.Close(); e != nil {
			t.Fatal(e)
		}
	}
	d := pre4Document(t, `<body style="hyphens:none"><div data-pre>x<span>&#13;</span></div></body>`)
	p, s, e := Prepare(d, &mockPreparer{})
	var located *PreparationError
	if p != nil || s != nil || !errors.Is(e, boxtext.ErrPreservedSeparator) || !errors.As(e, &located) || !located.HasRange || located.Range != (boxtext.TextRange{End: 1}) || !strings.Contains(located.Source.Path, "span") {
		t.Fatal("located processing error", e)
	}
}

// Exported only in the test build for client-path extension verification.
func PRE4Fixture(t *testing.T) (*Document, *PreparedSnapshot, *PreparationSession, GroupFitter) {
	d := pre4Document(t, "<body data-pre style='hyphens:none'>alpha\nbeta</body>")
	p, s, e := Prepare(d, &mockPreparer{})
	if e != nil {
		t.Fatal(e)
	}
	return d, p, s, &pre4Fitter{}
}

type pre4Layouter struct{ neutralFitter }

func (pre4Layouter) LayoutGroup(h GroupHandle, r InlineLayoutRequest) (layout.InlineResult, error) {
	g := h.(*mockGroupHandle).input
	if !r.AllowTextOverflow || !g.AllowTextOverflow {
		return layout.InlineResult{}, ErrPreparationProtocol
	}
	b := layout.Rect{X: -2, W: 122, H: 10}
	return layout.InlineResult{Extent: layout.InlineExtent{W: r.Width, H: 10}, TextBounds: &b}, nil
}
func TestPRE4WholeLayoutBoundsInspection(t *testing.T) {
	d := pre4Document(t, "<body data-pre style='hyphens:none'>wide</body>")
	p, s, e := Prepare(d, &mockPreparer{})
	if e != nil {
		t.Fatal(e)
	}
	r, e := Layout(p, s, d.Residual().Root, 30, pre4Layouter{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	ps := r.Paragraphs()
	if len(ps) != 1 || ps[0].Extent.W != 30 || ps[0].TextBounds.W != 122 || !ps[0].AllowTextOverflow {
		t.Fatal(ps)
	}
	ps[0].TextBounds.W = 0
	if r.Paragraphs()[0].TextBounds.W != 122 {
		t.Fatal("bounds accessor aliases")
	}
}
