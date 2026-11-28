package typography

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"golang.org/x/text/unicode/bidi"
)

// Only tests choose concrete adapters. Preparation is closed and services are
// sealed before any traversal, while the retained font resources remain valid.
type services struct {
	sealed                      bool
	shapes, factories, coverage int
}
type stream struct {
	contracts.StreamingShaper
	services *services
}

func (s *stream) Shape(ctx context.Context, p contracts.ShapeParams, r contracts.RuneReader, o contracts.ShapeBufferOptions) error {
	if s.services.sealed {
		return errors.New("shaping after preparation closed")
	}
	s.services.shapes++
	return s.StreamingShaper.Shape(ctx, p, r, o)
}
func (s *services) Discretionaries(word string, _ *khipu.Params) ([]khipu.HyphenationFragment, error) {
	if s.sealed || word != "\u00ad" {
		return nil, errors.New("unexpected hyphenation request")
	}
	return []khipu.HyphenationFragment{{PreBreak: "-"}}, nil
}

func fixture(t *testing.T, source, font string, widths []int, height int, override ...content.GroupFitter) (*content.Document, []*pagelayout.Page, *services) {
	t.Helper()
	svc := &services{}
	fonts := glyphot.Services{}
	face, err := fonts.Load(t.Context(), "../../../opentype/testdata/fonts/"+font, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantSHA := map[string]string{
		"GentiumPlus-R.ttf":          "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8",
		"NotoSansHebrew-Regular.ttf": "a7fa16fffb27bedb060a0866267c29e9859aeb9c21cc33f5b3aaf6eb062eca85",
	}[font]
	if wantSHA == "" || face.Resource.SHA256() != wantSHA {
		t.Fatalf("font fixture changed: %s", font)
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face}}, glyphing.CoverageFuncs{Check: fonts.CheckFace, Lookup: func(f contracts.FontFace, r rune) (uint32, error) {
		if svc.sealed {
			return 0, errors.New("coverage after preparation closed")
		}
		svc.coverage++
		return fonts.GlyphIndex(f, r)
	}})
	if err != nil {
		t.Fatal(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, Hyphenator: svc, NewShaper: func() (contracts.StreamingShaper, error) {
		if svc.sealed {
			return nil, errors.New("new shaper after preparation closed")
		}
		svc.factories++
		s, err := glyphot.NewStream(32)
		if err != nil {
			return nil, err
		}
		return &stream{s, svc}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	var html strings.Builder
	html.WriteString(`<style>.page{width:500px;height:500px}.frame{position:fixed;left:10px;top:20px;padding:2px;border:1px solid black;flow-from:main}</style><body>`)
	for i, w := range widths {
		fmt.Fprintf(&html, `<template id="t%d" data-type="page"><div class="page"><div class="frame" style="width:%dpx;height:%dpx"></div></div></template>`, i, w, height)
	}
	html.WriteString(`</body>`)
	catalog, err := template.Load(strings.NewReader(html.String()), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fitter := prep.FittingAdapter()
	if len(override) > 0 {
		fitter = override[0]
	}
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: fitter, Policy: &pagelayout.LossPolicy{Page: 1}})
	if err != nil {
		t.Fatal(err)
	}
	state := run.InitialState()
	var pages []*pagelayout.Page
	for !state.SpanComplete() && len(pages) < 10 {
		attempt, err := run.PageAttempt(t.Context(), state, fmt.Sprint("t", min(len(pages), len(widths)-1)))
		if err != nil || attempt.Outcome() != pagelayout.Constructed {
			t.Fatalf("fixture page %d: %v, %v", len(pages)+1, attempt.Outcome(), err)
		}
		pages = append(pages, attempt.Candidate().Page())
		state = attempt.Candidate().Successor()
	}
	if !state.SpanComplete() {
		t.Fatal("fixture did not finish")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	svc.sealed = true
	return doc, pages, svc
}

func quiet() paint.Decorations {
	return paint.Decorations{Page: func(template.PageInfo) error { return nil }, Frame: func(template.FrameInfo) error { return nil }, Box: func(content.FitContainer, layout.Rect) error { return nil }}
}

type orderFunc func([]contracts.ShapedGlyph, bidi.Direction) ([]int, error)

func (f orderFunc) VisualPermutation(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
	return f(g, d)
}

type submission struct {
	result *render.FragmentResult
	span   render.IndexRange
	x, y   float64
}

func record(out *[]submission) func(*render.FragmentResult, render.IndexRange, float64, float64) error {
	return func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
		*out = append(*out, submission{r, s, x, y})
		return nil
	}
}

func label(doc *content.Document, box content.Box) string {
	info, _ := box.Info()
	source, _ := doc.NodeSource(info.Source.NodeID)
	for _, a := range source.Attributes {
		if a.Key == "id" {
			return a.Val
		}
	}
	return source.Name
}

const nestedSource = `<body id="root" style="font-size:20px;hyphens:none;color:#010203;padding:4px;border:2px solid black">A<span id="a" style="display:inline-block;width:60px;padding:2px;border:1px solid red;color:#224488">X<span id="n" style="display:inline-block;width:15px;color:#771122">Z</span>Y</span><span id="e" style="display:inline-block;width:4px;padding:1px"></span>B<span id="c" style="display:inline-block;width:20px;color:#887711">C</span></body>`

func TestNestedAnchorsAndCoordinates(t *testing.T) {
	doc, pages, svc := fixture(t, nestedSource, "GentiumPlus-R.ttf", []int{240}, 150)
	if len(pages) != 1 {
		t.Fatal("fixture split")
	}
	before := *svc
	var got []string
	d := quiet()
	d.Page = func(template.PageInfo) error { got = append(got, "page"); return nil }
	d.Frame = func(template.FrameInfo) error { got = append(got, "frame"); return nil }
	d.Box = func(c content.FitContainer, _ layout.Rect) error { got = append(got, label(doc, c.Box)); return nil }
	colors := map[color.NRGBA]string{{R: 1, G: 2, B: 3, A: 255}: "outer", {R: 0x22, G: 0x44, B: 0x88, A: 255}: "inner", {R: 0x77, G: 0x11, B: 0x22, A: 255}: "nested", {R: 0x88, G: 0x77, B: 0x11, A: 255}: "last"}
	// Expected origins are published paragraph coordinates, independent of the
	// glyph anchors' additional border origins and baselines.
	origins := map[color.NRGBA][2]float64{}
	frame := pages[0].Frames()[0]
	for _, part := range frame.Fragments() {
		bundle, err := prep.InspectFragment(part)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range bundle.Groups() {
			g, _ := bundle.Group(id)
			if g.Input.Text == "" {
				continue
			}
			origins[g.Input.TextStyle.Foreground] = [2]float64{.75 * float64(frame.Frame.ContentBox.X+g.X), .75 * float64(frame.Frame.ContentBox.Y+g.Y)}
		}
	}
	var retained []submission
	err := WalkPage(t.Context(), pages[0], renderot.New(), d, func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
		if s.Start >= s.End {
			t.Fatal("empty glyph callback")
		}
		glyph, _ := r.Glyph(s.Start)
		got = append(got, fmt.Sprintf("%s:%d-%d", colors[glyph.Color], s.Start, s.End))
		if [2]float64{x, y} != origins[glyph.Color] {
			t.Fatal("origin applied twice", x, y, origins[glyph.Color])
		}
		if colors[glyph.Color] == "outer" {
			a, _ := r.Atomic(0)
			b, _ := r.Atomic(1)
			c, _ := r.Atomic(2)
			if a.BeforeGlyph != b.BeforeGlyph || c.BeforeGlyph != r.GlyphCount() {
				t.Fatal("fixture needs equal and end anchors")
			}
		}
		copy := *r
		retained = append(retained, submission{&copy, s, x, y})
		*r = render.FragmentResult{} // Later ranges and atomic entries must survive.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"page", "frame", "root", "outer:0-1", "a", "inner:0-1", "n", "nested:0-1", "inner:1-2", "e", "outer:1-2", "c", "last:0-1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if *svc != before {
		t.Fatal("traversal called preparation services")
	}
	for _, s := range retained {
		g, ok := s.result.Glyph(s.span.Start)
		f, found := s.result.Font(g.Font)
		if !ok || !found || !f.Instance.Valid() || f.UnitsToBP <= 0 {
			t.Fatal("retained font/result invalid")
		}
	}
}

func TestContinuedAtomicIDsAndGlyphFreeParent(t *testing.T) {
	doc, pages, _ := fixture(t, `<body id="root" style="font-size:20px;hyphens:none"><span id="a" style="display:inline-block;width:60px">A</span> <span id="b" style="display:inline-block;width:60px">B</span></body>`, "GentiumPlus-R.ttf", []int{100, 120}, 40)
	if len(pages) != 2 {
		t.Fatalf("pages %d", len(pages))
	}
	var got []string
	for i, page := range pages {
		part := page.Frames()[0].Fragments()[0]
		bundle, err := prep.InspectFragment(part)
		if err != nil {
			t.Fatal(err)
		}
		g, _ := bundle.Group(part.Paragraphs()[0].ID)
		r, err := render.BuildFragmentResult(g.Paragraph, render.TextPaint{}, renderot.New())
		if err != nil {
			t.Fatal(err)
		}
		a, _ := r.Atomic(0)
		if r.GlyphCount() != 0 || r.AtomicCount() != 1 || uint64(a.ID) != uint64(i+1) || len(g.Input.Occurrences) != 2 {
			t.Fatal("fixture occurrence retention", a)
		}
		d := quiet()
		d.Box = func(c content.FitContainer, _ layout.Rect) error { got = append(got, label(doc, c.Box)); return nil }
		calls := 0
		err = WalkPage(t.Context(), page, renderot.New(), d, func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
			calls++
			if r.GlyphCount() != 1 || s != (render.IndexRange{Start: 0, End: 1}) || x < 9.75 || y < 17.25 {
				t.Fatal("interior glyphs", s, x, y)
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatal("interior visited incorrectly", calls, err)
		}
	}
	if !reflect.DeepEqual(got, []string{"root", "a", "root", "b"}) {
		t.Fatal(got)
	}
}

func TestRetainedTextPlayback(t *testing.T) {
	for _, tc := range []struct {
		name, source, font string
		widths             []int
		height             int
	}{
		{"ligature", `<body style="font-size:20px;hyphens:none;color:#010203">o<span style="color:red">f</span>fice</body>`, "GentiumPlus-R.ttf", []int{200}, 100},
		{"rtl", `<body dir="rtl" style="font-size:20px;hyphens:none;color:#123456">אבג</body>`, "NotoSansHebrew-Regular.ttf", []int{200}, 100},
		{"manual", `<body style="font-size:20px;hyphens:manual;color:#010203">co<span style="color:red">&shy;</span>operate</body>`, "GentiumPlus-R.ttf", []int{40, 120}, 30},
		{"transparent", `<body style="font-size:20px;hyphens:none;color:transparent">AB</body>`, "GentiumPlus-R.ttf", []int{200}, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, pages, svc := fixture(t, tc.source, tc.font, tc.widths, tc.height)
			before := *svc
			if tc.name == "manual" && len(pages) != 2 {
				t.Fatalf("manual pages %d", len(pages))
			}
			var directions []bidi.Direction
			orderer := orderFunc(func(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
				directions = append(directions, d)
				return renderot.New().VisualPermutation(g, d)
			})
			var all []render.PositionedGlyph
			for _, page := range pages {
				var got []submission
				if err := WalkPage(t.Context(), page, orderer, quiet(), record(&got)); err != nil {
					t.Fatal(err)
				}
				if len(got) != 1 {
					t.Fatal("text-only paragraph submissions", len(got))
				}
				s := got[0]
				frame := page.Frames()[0]
				part := frame.Fragments()[0]
				bundle, err := prep.InspectFragment(part)
				if err != nil {
					t.Fatal(err)
				}
				p := part.Paragraphs()[0]
				g, _ := bundle.Group(p.ID)
				paints := render.TextPaint{Default: g.Input.TextStyle.Foreground}
				for _, p := range g.Input.Paint {
					paints.Spans = append(paints.Spans, render.SolidPaintSpan{Start: p.Start, End: p.End, Color: p.Color})
				}
				want, err := render.BuildFragmentResult(g.Paragraph, paints, renderot.New())
				if err != nil {
					t.Fatal(err)
				}
				if s.span != (render.IndexRange{Start: 0, End: want.GlyphCount()}) || s.x != .75*float64(frame.Frame.ContentBox.X+p.X) || s.y != .75*float64(frame.Frame.ContentBox.Y+p.Y) {
					t.Fatal("range/origin", s)
				}
				for i := s.span.Start; i < s.span.End; i++ {
					a, _ := s.result.Glyph(i)
					b, _ := want.Glyph(i)
					if a != b {
						t.Fatal("glyph playback changed", a, b)
					}
					all = append(all, a)
				}
			}
			red := color.NRGBA{R: 255, A: 255}
			reds := 0
			for _, g := range all {
				if g.Color == red {
					reds++
				}
			}
			if tc.name == "ligature" && (len(all) >= 6 || reds != 1) {
				t.Fatal("ligature paint not retained", all)
			}
			if tc.name == "manual" && reds != 1 {
				t.Fatal("replacement paint not retained", all)
			}
			if tc.name == "rtl" && !slices.Contains(directions, bidi.RightToLeft) {
				t.Fatal("retained direction lost", directions)
			}
			if tc.name == "transparent" {
				for _, g := range all {
					if g.Color.A != 0 {
						t.Fatal("transparent source paint replaced", g)
					}
				}
			}
			if *svc != before {
				t.Fatal("paragraph work repeated")
			}
		})
	}
}

func TestFailuresAndCancellation(t *testing.T) {
	_, pages, _ := fixture(t, nestedSource, "GentiumPlus-R.ttf", []int{240}, 150)
	fault := errors.New("consumer failed")
	for _, at := range []string{"orderer", "permutation", "glyphs", "interior", "cancel-orderer", "cancel-glyphs"} {
		t.Run(at, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			orders, outputs := 0, 0
			stopped := false
			orderer := orderFunc(func(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
				if stopped {
					t.Fatal("ordering after failure")
				}
				orders++
				switch at {
				case "orderer":
					stopped = true
					return nil, fault
				case "permutation":
					stopped = true
					return nil, nil
				case "cancel-orderer":
					stopped = true
					cancel()
				}
				return renderot.New().VisualPermutation(g, d)
			})
			d := quiet()
			d.Box = func(content.FitContainer, layout.Rect) error {
				if stopped {
					t.Fatal("decoration after failure")
				}
				return nil
			}
			err := WalkPage(ctx, pages[0], orderer, d, func(r *render.FragmentResult, s render.IndexRange, _, _ float64) error {
				if stopped {
					t.Fatal("glyphs after failure")
				}
				outputs++
				g, _ := r.Glyph(s.Start)
				if at == "glyphs" || at == "interior" && g.Color.R == 0x22 {
					stopped = true
					return fault
				}
				if at == "cancel-glyphs" {
					stopped = true
					cancel()
				}
				return nil
			})
			want := fault
			if at == "permutation" {
				want = contracts.ErrIllegalArguments
			}
			if strings.HasPrefix(at, "cancel-") {
				want = context.Canceled
			}
			var detail *paint.Error
			if !errors.Is(err, want) || !errors.As(err, &detail) || detail.Page != 1 || detail.Frame != 1 || !detail.Paragraph.Valid() || !detail.Box.Valid() {
				t.Fatal("failure context", err)
			}
			if (at == "orderer" || at == "permutation" || at == "cancel-orderer") && (orders != 1 || outputs != 0) {
				t.Fatal("construction failure emitted output", orders, outputs)
			}
			if at == "interior" {
				part := pages[0].Frames()[0].Fragments()[0]
				p := part.Paragraphs()[1]
				if detail.Paragraph != p.ID {
					t.Fatal("lost interior occurrence")
				}
			}
		})
	}
}

func TestMissingServicesFailBeforeOutput(t *testing.T) {
	_, pages, _ := fixture(t, `<body style="hyphens:none">A</body>`, "GentiumPlus-R.ttf", []int{100}, 100)
	var nilPointer *renderot.Services
	var nilFunction orderFunc
	for _, tc := range []struct {
		name          string
		orderer       render.GlyphOrderer
		missingGlyphs bool
	}{
		{"nil", nil, false}, {"pointer", nilPointer, false}, {"function", nilFunction, false}, {"glyphs", renderot.New(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := quiet()
			d.Page = func(template.PageInfo) error { t.Fatal("early output"); return nil }
			var out []submission
			glyphs := record(&out)
			if tc.missingGlyphs {
				glyphs = nil
			}
			err := WalkPage(t.Context(), pages[0], tc.orderer, d, glyphs)
			if !errors.Is(err, paint.ErrInvalidRequest) || len(out) != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestParagraphAssociation(t *testing.T) {
	_, pages, _ := fixture(t, nestedSource, "GentiumPlus-R.ttf", []int{240}, 150)
	part := pages[0].Frames()[0].Fragments()[0]
	p := paint.Paragraph{Fragment: part, Info: part.Paragraphs()[0]}
	for _, change := range []func(*paint.Paragraph){
		func(p *paint.Paragraph) { p.Info.ID = content.FragmentID{} },
		func(p *paint.Paragraph) { p.Info.Group = p.Info.Owner },
		func(p *paint.Paragraph) { p.Info.Owner = content.Box{} },
		func(p *paint.Paragraph) { p.Info.ParentAtomic = p.Info.Owner },
		func(p *paint.Paragraph) { p.Info.X++ },
		func(p *paint.Paragraph) { p.Fragment = nil },
	} {
		q := p
		change(&q)
		err := paintParagraph(t.Context(), q, renderot.New(), func(*render.FragmentResult, render.IndexRange, float64, float64) error {
			t.Fatal("output for mismatched paragraph")
			return nil
		}, func(content.Box) error { t.Fatal("entry for mismatched paragraph"); return nil })
		if !errors.Is(err, content.ErrPreparationProtocol) {
			t.Fatal(err)
		}
	}
}

type foreignPayload uint64

func (p foreignPayload) Clone() layout.FitPayload { return p }
func (p foreignPayload) LineCount() uint64        { return uint64(p) }

type foreignFitter struct{ content.GroupFitter }

func (f foreignFitter) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return f.GroupFitter.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		a.Output = foreignPayload(a.Output.(content.ParagraphOutput).LineCount())
		return yield(a)
	})
}

func TestForeignParagraphPayload(t *testing.T) {
	_, pages, _ := fixture(t, `<body style="hyphens:none">A</body>`, "GentiumPlus-R.ttf", []int{100}, 100, foreignFitter{prep.FittingAdapter()})
	var out []submission
	err := WalkPage(t.Context(), pages[0], renderot.New(), quiet(), record(&out))
	var detail *paint.Error
	if !errors.Is(err, content.ErrPreparationProtocol) || !errors.As(err, &detail) || !detail.Paragraph.Valid() || detail.Frame != 1 || len(out) != 0 {
		t.Fatal("foreign payload", err)
	}
}
