package paint_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
)

// Use the same paragraph backend and two equal tracks as the ordinary
// paint controls. Count the services that must be idle during delivery.
type wrappedPaintBackend struct {
	backend
	paintColumns
	calls struct{ produced, preflight, prepared, measured, fitted, formatted int }
}

// Produce each heading from the styled source once, before preparation.
func (b *wrappedPaintBackend) heading(src content.SourceInfo, text string) content.TextRequest {
	b.calls.produced++
	return content.TextRequest{Text: text, Style: src.TextStyle, Origin: content.GeneratedOrigin{Name: "heading"}}
}

func (b *wrappedPaintBackend) Preflight(inputs []content.GroupInput) error {
	b.calls.preflight++
	return b.backend.Preflight(inputs)
}
func (b *wrappedPaintBackend) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	b.calls.prepared++
	return b.backend.PrepareGroup(g)
}
func (b *wrappedPaintBackend) MeasureGroup(ctx context.Context, h content.GroupHandle, q content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	b.calls.measured++
	return b.backend.MeasureGroup(ctx, h, q)
}
func (b *wrappedPaintBackend) FitGroup(ctx context.Context, h content.GroupHandle, q content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.calls.fitted++
	return b.backend.FitGroup(ctx, h, q, yield)
}
func (b *wrappedPaintBackend) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	b.calls.formatted++
	return b.paintColumns.ComposeArrangement(ctx, key, q, v)
}

type wrappedPaintSelection struct {
	seq                           *pagelayout.Sequence
	main, article, warning, panel content.Box
	heading, childHeading, child  content.Box
}

// Page one ends inside the standalone warning. Page two closes that
// warning, paints a separate warning beside R and ends with B.
func selectWrappedPages(t *testing.T, b *wrappedPaintBackend) wrappedPaintSelection {
	t.Helper()
	const source = `<style>body,p{margin:0;hyphens:none}</style><body>
 <main style="padding:2px;background-color:#123456">
  <article style="padding:3px;border:1px solid red;background-color:#345678">
   <p>AA</p>
   <section style="padding:2px;border:1px solid red;background-color:#56789a"><p>1</p><p>23</p></section>
   <div style="padding:2px;border:1px solid blue;background-color:#789abc">
    <section><p>L</p></section><div>R</div>
   </div>
   <p>B</p>
  </article>
 </main></body>`
	var sections []content.SourceInfo
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
		if src.Name == "section" {
			sections = append(sections, src)
		}
		return layout.Box{}, false, nil
	}})
	if err != nil || len(sections) != 2 {
		t.Fatal("expected two sections", err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	var requests []content.ParagraphPrefix
	for i, text := range []string{"H", "W"} {
		src := sections[i]
		q := content.ParagraphPrefix{Document: doc.SourceID(), Host: src.Source, Text: b.heading(src, text)}
		if i == 1 {
			parent, ok := doc.NodeSource(src.Parent)
			if !ok {
				t.Fatal("missing parent of panel child")
			}
			q.Parent = parent.Source
		}
		requests = append(requests, q)
	}
	p, s, err := content.PrepareWithPrefixes(doc, b, requests...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	main := paintChildren(t, p, doc.Residual().Root)[0].Root()
	article := paintChildren(t, p, main)[0].Root()
	blocks := paintChildren(t, p, article)
	warning, panel := blocks[1], blocks[2]
	keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
	heading, _ := p.Prefix(warning.Root())
	leaves := append([]content.PreparedInput{heading}, paintChildren(t, p, warning.Root())...)
	standalone, err := content.BindSequenceWithKeeps(warning, keeps, leaves...)
	if err != nil {
		t.Fatal(err)
	}
	b.inputs = paintChildren(t, p, panel.Root())
	child := b.inputs[0]
	title, _ := p.Prefix(child.Root())
	b.inputs[0], err = content.BindSequenceChild(panel, child, keeps, title, paintChildren(t, p, child.Root())[0])
	if err != nil {
		t.Fatal(err)
	}
	key, err := layout.NewCapability("wrapped columns")
	if err != nil {
		t.Fatal(err)
	}
	row, err := content.BindArrangement(panel, key, b.inputs...)
	if err != nil {
		t.Fatal(err)
	}
	cfg := pagelayout.PaginationConfig{Plan: plan, Catalog: paintCatalog(t, frame("main", 10, 20, 118, 59)), Prepared: p, Session: s,
		Fitter: b, Containers: b, Interiors: []content.PreparedInterior{row, standalone}, Policy: &pagelayout.LossPolicy{Page: 1}}
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 1 {
		t.Fatal("expected a complete span", err)
	}
	seq := result.Spans()[0].Selected()
	if len(seq.Pages()) != 2 || b.calls.produced != 2 || b.calls.preflight != 1 ||
		b.calls.prepared != 8 || b.calls.formatted == 0 || b.calls.fitted == 0 {
		t.Fatalf("got %d pages and calls %+v", len(seq.Pages()), b.calls)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// The native formatter has no session of its own. Discard its arguments
	// and return only the selected sequence and source identities.
	b.inputs = nil
	return wrappedPaintSelection{seq, main, article, warning.Root(), panel.Root(), heading.Root(), title.Root(), child.Root()}
}

func TestWrappedInteriorReplay(t *testing.T) {
	b := new(wrappedPaintBackend)
	x := selectWrappedPages(t, b)
	calls := b.calls
	for range 2 {
		report, err := x.seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
			return x.walk(t, page)
		})
		if err != nil || !report.Complete() || !slices.Equal(report.CompletedPages(), []uint64{1, 2}) || calls != b.calls {
			t.Fatalf("replay changed calls or failed: %+v -> %+v, %v", calls, b.calls, err)
		}
	}
}

func (x wrappedPaintSelection) walk(t *testing.T, page *pagelayout.Page) error {
	t.Helper()
	first := page.Number() == 1
	if len(page.Frames()) != 1 || len(page.Frames()[0].Fragments()) != 1 {
		t.Fatalf("page %d: expected one frame with one fragment", page.Number())
	}
	frame := page.Frames()[0]
	origin := frame.Frame.ContentBox
	frag := frame.Fragments()[0]
	body := frag.SelectedRoot()
	if len(body.Children()) != 1 || body.Children()[0].Box() != x.main {
		t.Fatal("lost main")
	}
	main := body.Children()[0]
	if len(main.Children()) != 1 || main.Children()[0].Box() != x.article {
		t.Fatal("lost article")
	}
	blocks := main.Children()[0].Children()
	if first {
		if len(blocks) != 2 || blocks[1].Box() != x.warning || len(blocks[1].Children()) != 3 ||
			blocks[1].Children()[0].Box() != x.heading {
			t.Fatal("wrong warning opening")
		}
	} else if len(blocks) != 3 || blocks[0].Box() != x.warning || len(blocks[0].Children()) != 1 ||
		blocks[1].Box() != x.panel || !blocks[1].Interior().Valid() || len(blocks[1].Children()) != 0 {
		t.Fatal("wrong continued section or panel")
	}
	type placement struct {
		text string
		x, y float32
	}
	want := []placement{{"AA", 6, 6}, {"H", 9, 29}, {"1", 9, 39}, {"2", 9, 49}}
	if !first {
		want = []placement{{"3", 9, 0}, {"W", 9, 16}, {"L", 9, 26}, {"R", 59, 16}, {"B", 6, 39}}
	}
	var got []placement
	var decorated []content.Box
	d := quiet()
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		var left, top, width float32
		var red uint8
		switch c.Box {
		case x.main:
			left, top, width, red = 0, 0, 118, 0x12
		case x.article:
			left, width, red = 2, 114, 0x34
			if first {
				top = 2
			}
		case x.warning:
			left, width, red = 6, 106, 0x56
			if first {
				top = 26
			}
		case x.panel:
			left, top, width, red = 6, 13, 106, 0x78
		default:
			return nil
		}
		decorated = append(decorated, c.Box)
		if r.X != origin.X+left || r.Y != origin.Y+top || r.W != width || c.Paint.Background.R != red ||
			c.First != (first || c.Box == x.panel) || c.Last != (!first) {
			t.Fatalf("page %d: unexpected decoration at %+v, color %+v, edges %+v", page.Number(), r, c.Paint.Background, c.Edges)
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		out, ok := p.Info.Output.(*payload)
		if !ok || len(out.text) == 0 {
			t.Fatalf("page %d: missing text payload", page.Number())
		}
		text := string(out.text)
		got = append(got, placement{text, p.PageX - origin.X, p.PageY - origin.Y})
		owner, ok := p.Info.Owner.Info()
		inPanel := text == "W" || text == "L" || text == "R"
		if !ok || p.Occurrence.Valid() != inPanel || owner.Generated.Valid() != (text == "H" || text == "W") {
			t.Fatal("wrong paragraph origin", text)
		}
		if owner.Generated.Valid() {
			heading, host := x.heading, x.warning
			if text == "W" {
				heading, host = x.childHeading, x.child
			}
			if p.Info.Owner.SourceIdentity() != heading.SourceIdentity() || owner.Generated.Template != host.SourceIdentity() {
				t.Fatal("heading belongs to the wrong host", text)
			}
		}
		out.text[0] = '?' // the following delivery must get fresh payload copies
		return nil
	})
	if err != nil {
		return err
	}
	boxes := []content.Box{x.main, x.article, x.warning}
	if !first {
		boxes = append(boxes, x.panel)
	}
	if !slices.Equal(decorated, boxes) || !slices.Equal(got, want) {
		t.Fatalf("page %d: %d decorations and %+v, want %+v", page.Number(), len(decorated), got, want)
	}
	return nil
}
