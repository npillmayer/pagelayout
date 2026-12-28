package paint_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// Fixtures use only public loading, fitting and pagination APIs. Text takes ten
// CSS pixels per ASCII byte; atomics each occupy one line at a nonzero offset.
// This is structural output, with no glyph or rendering backend involved.
type backend struct{}
type handle struct{ input content.GroupInput }

func (h *handle) Release() error                     { h.input = content.GroupInput{}; return nil }
func (backend) Preflight([]content.GroupInput) error { return nil }
func (backend) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &handle{g}}, nil
}
func (backend) MeasureGroup(context.Context, content.GroupHandle, content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	return layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}, nil
}

type payload struct {
	text   []byte
	lines  uint64
	events []content.GroupEvent
}

func (p *payload) Clone() layout.FitPayload {
	c := *p
	c.text, c.events = slices.Clone(p.text), slices.Clone(p.events)
	return &c
}
func (p *payload) LineCount() uint64                  { return p.lines }
func (p *payload) PlacedEvents() []content.GroupEvent { return slices.Clone(p.events) }

func (backend) FitGroup(_ context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	g := h.(*handle).input
	var width, height float32
	var lines uint64
	var placements []layout.AtomicPlacement
	emit := func(end uint64, complete bool) bool {
		p := &payload{text: []byte(g.Text[r.From.Offset:end]), lines: lines}
		for _, e := range g.Events {
			if e.Start < end && e.End > r.From.Offset {
				p.events = append(p.events, e)
			}
		}
		a := layout.ParagraphAlternative{End: layout.ParagraphPosition{Offset: end}, Complete: complete,
			Extent: layout.InlineExtent{W: width, H: height}, Output: p,
			Atomics: slices.Clone(placements), AllowsMarginCollapse: lines == 0}
		if !complete {
			a.Checkpoint = p
		}
		return yield(a)
	}
	if len(r.Atomics) == 0 {
		for end := r.From.Offset; ; {
			if end < uint64(len(g.Text)) {
				end++
				lines++
				height += 10
			}
			complete := end == uint64(len(g.Text))
			if !emit(end, complete) {
				return layout.FitStopped, nil
			}
			if complete {
				break
			}
		}
	} else {
		for i, a := range r.Atomics {
			if a.Consumed {
				continue
			}
			placements = append(placements, layout.AtomicPlacement{BoxID: a.BoxID, X: 5, Y: height + 3})
			height += 3 + a.BorderHeight
			width = max(width, 5+a.BorderWidth)
			lines++
			end, complete := g.Occurrences[i].End, i == len(r.Atomics)-1
			if complete {
				end = uint64(len(g.Text))
			}
			if !emit(end, complete) {
				return layout.FitStopped, nil
			}
		}
	}
	return layout.FitExhausted, nil
}

func paintConfig(t *testing.T, source, frames string, opts content.LoadOptions) pagelayout.PaginationConfig {
	t.Helper()
	doc, err := content.Load(strings.NewReader(source), opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return pagelayout.PaginationConfig{Plan: plan, Catalog: paintCatalog(t, frames), Prepared: prepared, Session: session, Fitter: backend{}, Policy: &pagelayout.LossPolicy{Page: 1}}
}

func paintCatalog(t *testing.T, frames string) *template.Catalog {
	t.Helper()
	catalog, err := template.Load(strings.NewReader(`<style>.page{width:1000px;height:1000px;background-color:#abcdef}.frame{position:fixed;padding:2px;border:1px solid #123456;background-color:#fedcba}</style><body><template id="test" data-type="page"><div class="page">`+frames+`</div></template></body>`), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func preparePages(t *testing.T, source, frames string, opts content.LoadOptions) (*content.Document, *pagelayout.Pagination, *content.PreparationSession) {
	t.Helper()
	cfg := paintConfig(t, source, frames, opts)
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Plan.Document(), run, cfg.Session
}

func pages(t *testing.T, source, frames string) (*content.Document, []*pagelayout.Page) {
	t.Helper()
	doc, run, session := preparePages(t, source, frames, content.LoadOptions{})
	var out []*pagelayout.Page
	state := run.InitialState()
	for !state.SpanComplete() && len(out) < 8 {
		r, err := run.PageAttempt(t.Context(), state, "test")
		if err != nil || r.Outcome() != pagelayout.Constructed {
			t.Fatalf("page attempt: %v, %v", r.Outcome(), err)
		}
		out = append(out, r.Candidate().Page())
		state = r.Candidate().Successor()
	}
	if !state.SpanComplete() {
		t.Fatal("fixture did not finish")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	return doc, out
}

func frame(flow string, x, y, w, h int) string {
	return fmt.Sprintf(`<div class="frame" style="flow-from:%s;left:%dpx;top:%dpx;width:%dpx;height:%dpx"></div>`, flow, x, y, w, h)
}

func quiet() paint.Decorations {
	return paint.Decorations{Page: func(template.PageInfo) error { return nil }, Frame: func(template.FrameInfo) error { return nil }, Box: func(content.FitContainer, layout.Rect) error { return nil }}
}

func children(p paint.Paragraph) []content.SelectedBox {
	s, _ := p.Fragment.Selected(p.Info.Group)
	return s.Children()
}

func enterAll(p paint.Paragraph, enter func(content.Box) error) error {
	for _, child := range children(p) {
		if err := enter(child.Box()); err != nil {
			return err
		}
	}
	return nil
}

func TestFrameAttachmentAndSharedPhases(t *testing.T) {
	// The notes frame precedes main in catalog order, but sits to its right.
	// Its separate branch roots must share decoration/content phases.
	doc, output := pages(t, `<body style="background-color:#102030"><a href="#a" data-flow-anchor>A</a><a href="#b" data-flow-anchor>B</a><section id="a" style="flow-into:notes;margin-bottom:10px;background-color:#234567">X</section><section id="b" style="flow-into:notes;margin-top:20px;background-color:#345678">Y</section></body>`, frame("notes", 300, 20, 100, 100)+frame("main", 10, 20, 100, 100)+frame("unused", 600, 20, 100, 100))
	if len(output) != 1 || len(output[0].Frames()[0].Fragments()) != 2 {
		t.Fatal("fixture needs two roots in one frame")
	}
	var got []string
	var received []paint.Paragraph
	frameID := template.FrameID(0)
	d := quiet()
	d.Page = func(p template.PageInfo) error {
		got = append(got, "page")
		if p.Paint.Background.R != 0xab {
			t.Fatal(p)
		}
		return nil
	}
	d.Frame = func(f template.FrameInfo) error {
		frameID = f.ID
		got = append(got, fmt.Sprint("frame", f.ID))
		if f.BorderBox.X != f.ContentBox.X-3 {
			t.Fatal(f)
		}
		return nil
	}
	d.Box = func(c content.FitContainer, rect layout.Rect) error {
		got = append(got, fmt.Sprint("box", frameID))
		if frameID == 1 {
			if rect.X != 303 {
				t.Fatal("frame origin", rect)
			}
			wantY := float32(23)
			if c.Box == doc.Branches("notes")[1].Root {
				wantY = 53
			}
			if rect.Y != wantY {
				t.Fatal("composed branch origin", rect)
			}
		} else if c.Paint.Background.R != 0x10 {
			t.Fatal("source root was restyled", c.Paint)
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
		got = append(got, fmt.Sprint("text", frameID))
		received = append(received, p)
		return enterAll(p, enter)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"page", "frame1", "box1", "box1", "text1", "text1", "frame2", "box2", "text2", "frame3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order: %v, want %v", got, want)
	}
	if received[0].PageX != 303 || received[0].PageY != 23 || received[1].PageY != 53 || received[2].PageX != 13 {
		t.Fatal("paragraph attachment", received)
	}
}

func TestContinuedBoxEdgesAndOwnership(t *testing.T) {
	_, output := pages(t, `<body style="padding:4px;border:2px solid #123456">AB</body>`, frame("main", 10, 20, 100, 16))
	if len(output) != 2 {
		t.Fatalf("pages: %d", len(output))
	}
	var ids []content.FragmentID
	var root content.Box
	for i, page := range output {
		d := quiet()
		var count int
		d.Page = func(template.PageInfo) error { *page = pagelayout.Page{}; return nil }
		d.Box = func(c content.FitContainer, rect layout.Rect) error {
			count++
			if i == 0 {
				root = c.Box
			}
			if c.Box != root || c.First != (i == 0) || c.Last != (i == 1) || rect.X != 13 || rect.Y != 23 {
				t.Fatal("continued box", i, c, rect)
			}
			if c.Edges.Border.Left != 2 || c.Edges.Padding.Right != 4 || c.Edges.Border.Top != []float32{2, 0}[i] || c.Edges.Border.Bottom != []float32{0, 2}[i] {
				t.Fatal("fragment edges", c.Edges)
			}
			return nil
		}
		err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
			ids = append(ids, p.Info.ID)
			if string(p.Info.Output.(*payload).text) != []string{"A", "B"}[i] || p.PageX != 19 || p.PageY != []float32{29, 23}[i] {
				t.Fatal("selected paragraph", p)
			}
			p.Info.Output.(*payload).text[0] = '?'
			if string(p.Fragment.Paragraphs()[0].Output.(*payload).text) != []string{"A", "B"}[i] {
				t.Fatal("payload alias")
			}
			*p.Fragment = content.FitFragment{}
			return nil
		})
		if err != nil || count != 1 {
			t.Fatal("walk", count, err)
		}
	}
	if ids[0] == ids[1] {
		t.Fatal("continued paragraph reused ID")
	}
}

const atomicSource = `<body style="padding:4px;border:2px solid black"><span><span style="display:inline-block;width:30px;padding:3px;border:1px solid red"><p style="margin:5px 0;padding:1px;border:1px solid blue">A</p><p style="margin:0">B</p></span></span><span style="display:inline-block;width:40px;padding:3px;border:1px solid red"><p style="margin:5px 0;padding:1px;border:1px solid blue"><span style="display:inline-block;width:8px">C</span></p></span><span style="display:inline-block;width:4px;border:1px solid red"></span></body>`

func TestAtomicInteriorsAndCoordinates(t *testing.T) {
	doc, output := pages(t, atomicSource, frame("main", 10, 20, 150, 300))
	groups := doc.Groups(doc.Residual().Tree)
	if len(output) != 1 || len(groups) != 6 || len(groups[0].Atomics) != 3 {
		t.Fatalf("fixture groups=%d pages=%d", len(groups), len(output))
	}
	labels := map[content.Box]string{doc.Residual().Root: "root", groups[0].Atomics[0]: "a", groups[0].Atomics[1]: "b", groups[0].Atomics[2]: "empty", groups[4].Owner: "nested"}
	for i, g := range groups {
		labels[g.Group] = fmt.Sprint("p", i)
	}
	labels[groups[1].Owner] = "a1"
	labels[groups[2].Owner] = "a2"
	labels[groups[3].Owner] = "b1"
	var got []string
	var expired func(content.Box) error
	d := quiet()
	d.Box = func(c content.FitContainer, rect layout.Rect) error {
		got = append(got, labels[c.Box])
		if !c.First || !c.Last {
			t.Fatal("atomic interior edges", c)
		}
		if c.Box == groups[0].Atomics[0] && (rect.X != 24 || rect.Y != 32) {
			t.Fatal("atomic border must use coordinate parent", rect)
		}
		if c.Box == groups[1].Owner && (rect.X != 28 || rect.Y != 41) {
			t.Fatal("inner block origin", rect)
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
		got = append(got, labels[p.Info.Group])
		if p.Info.Group == groups[1].Group && (p.PageX != 30 || p.PageY != 43 || p.Info.ParentAtomic != groups[0].Atomics[0]) {
			t.Fatal("inner paragraph translated twice", p)
		}
		cs := children(p)
		if p.Info.Group == groups[0].Group {
			expired = enter
			slices.Reverse(cs)
		}
		// The walk must not depend on the callback's fragment wrapper.
		*p.Fragment = content.FitFragment{}
		for _, c := range cs {
			if err := enter(c.Box()); err != nil {
				return err
			}
		}
		got = append(got, "end"+labels[p.Info.Group])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"root", "p0", "empty", "p5", "endp5", "b", "b1", "p3", "nested", "p4", "endp4", "endp3", "a", "a1", "a2", "p1", "endp1", "p2", "endp2", "endp0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("atomic order:\n%v\nwant %v", got, want)
	}
	n := len(got)
	if err := expired(groups[0].Atomics[0]); !errors.Is(err, paint.ErrAtomicEntry) || len(got) != n {
		t.Fatal("expired entry", err)
	}
}

func TestContinuedParentSelectsOnlyItsAtomicInteriors(t *testing.T) {
	doc, output := pages(t, `<body style="padding:4px;border:2px solid black"><span style="display:inline-block;width:20px;padding:1px;border:1px solid red">A</span><span style="display:inline-block;width:20px;padding:1px;border:1px solid red">B</span></body>`, frame("main", 10, 20, 100, 23))
	groups := doc.Groups(doc.Residual().Tree)
	if len(output) != 2 {
		t.Fatalf("pages: %d", len(output))
	}
	for i, page := range output {
		var boxes []content.Box
		var paragraphs []content.Box
		d := quiet()
		d.Box = func(c content.FitContainer, rect layout.Rect) error {
			boxes = append(boxes, c.Box)
			if c.Box == groups[0].Atomics[i] && (!c.First || !c.Last || c.Edges.Border.Top != 1 || c.Edges.Border.Bottom != 1 || rect.Y != []float32{32, 26}[i]) {
				t.Fatal("complete atomic under continued parent", c, rect)
			}
			return nil
		}
		err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, enter func(content.Box) error) error {
			paragraphs = append(paragraphs, p.Info.Group)
			if p.Info.Group == groups[0].Group {
				cs := children(p)
				if len(cs) != 1 || cs[0].Box() != groups[0].Atomics[i] {
					t.Fatal("selection crossed continuation")
				}
			} else if p.PageX != 26 || p.PageY != []float32{34, 28}[i] {
				t.Fatal("continued atomic origin", p)
			}
			return enterAll(p, enter)
		})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(boxes, []content.Box{doc.Residual().Root, groups[0].Atomics[i]}) || !reflect.DeepEqual(paragraphs, []content.Box{groups[0].Group, groups[i+1].Group}) {
			t.Fatal("interior painted twice or unselected material entered")
		}
		err = paint.WalkPage(t.Context(), page, quiet(), func(p paint.Paragraph, enter func(content.Box) error) error {
			if p.Info.Group == groups[0].Group {
				return enter(groups[0].Atomics[1-i])
			}
			return nil
		})
		if !errors.Is(err, paint.ErrAtomicEntry) {
			t.Fatal("unselected sibling accepted", err)
		}
	}
}

func TestAtomicEntryFailures(t *testing.T) {
	doc, output := pages(t, atomicSource, frame("main", 10, 20, 150, 300))
	foreign, _ := pages(t, atomicSource, frame("main", 10, 20, 150, 300))
	groups := doc.Groups(doc.Residual().Tree)
	foreignAtomic := foreign.Groups(foreign.Residual().Tree)[0].Atomics[0]
	for _, tc := range []struct {
		name string
		act  func(paint.Paragraph, func(content.Box) error) error
	}{
		{"unknown", func(_ paint.Paragraph, enter func(content.Box) error) error { return enter(content.Box{}) }},
		{"foreign", func(_ paint.Paragraph, enter func(content.Box) error) error { return enter(foreignAtomic) }},
		{"container", func(_ paint.Paragraph, enter func(content.Box) error) error { return enter(doc.Residual().Root) }},
		{"non-immediate", func(_ paint.Paragraph, enter func(content.Box) error) error { return enter(groups[3].Atomics[0]) }},
		{"omitted", func(_ paint.Paragraph, _ func(content.Box) error) error { return nil }},
		{"duplicate", func(_ paint.Paragraph, enter func(content.Box) error) error {
			if err := enter(groups[0].Atomics[0]); err != nil {
				return err
			}
			return enter(groups[0].Atomics[0])
		}},
		{"ignored", func(_ paint.Paragraph, enter func(content.Box) error) error {
			_ = enter(content.Box{})
			// A rejected entry must prevent subsequent valid entries too.
			_ = enter(groups[0].Atomics[0])
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var boxes int
			d := quiet()
			d.Box = func(content.FitContainer, layout.Rect) error { boxes++; return nil }
			err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
				if p.Info.Group == groups[0].Group {
					return tc.act(p, enter)
				}
				return enterAll(p, enter)
			})
			var detail *paint.Error
			if !errors.Is(err, paint.ErrAtomicEntry) || !errors.As(err, &detail) || detail.Page != 1 || detail.Frame != 1 || !detail.Paragraph.Valid() {
				t.Fatal("atomic error context", err)
			}
			if tc.name != "duplicate" && boxes != 1 {
				t.Fatal("output after bad entry", boxes)
			}
		})
	}
	// A parent's entry point cannot be reentered while an interior is active.
	var parent func(content.Box) error
	var boxes int
	d := quiet()
	d.Box = func(c content.FitContainer, _ layout.Rect) error {
		boxes++
		if c.Box == groups[0].Atomics[0] {
			_ = parent(groups[0].Atomics[1])
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
		if p.Info.Group == groups[0].Group {
			parent = enter
		}
		return enterAll(p, enter)
	})
	if !errors.Is(err, paint.ErrAtomicEntry) || boxes != 2 {
		t.Fatal("reentry was not stopped immediately", boxes, err)
	}
	// Preserve an additional callback cause even when it wraps the entry failure.
	additional := errors.New("paragraph output failed too")
	err = paint.WalkPage(t.Context(), output[0], quiet(), func(_ paint.Paragraph, enter func(content.Box) error) error {
		return errors.Join(enter(content.Box{}), additional)
	})
	if !errors.Is(err, paint.ErrAtomicEntry) || !errors.Is(err, additional) {
		t.Fatal("joined callback cause lost", err)
	}
	d = quiet()
	d.Box = func(c content.FitContainer, _ layout.Rect) error {
		if c.Box == groups[0].Atomics[0] {
			return errors.Join(parent(groups[0].Atomics[1]), additional)
		}
		return nil
	}
	err = paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
		if p.Info.Group == groups[0].Group {
			parent = enter
		}
		return enterAll(p, enter)
	})
	if !errors.Is(err, paint.ErrAtomicEntry) || !errors.Is(err, additional) {
		t.Fatal("nested callback cause lost", err)
	}
}

func TestCallbackFailuresAndCancellation(t *testing.T) {
	doc, output := pages(t, atomicSource, frame("main", 10, 20, 150, 300))
	groups := doc.Groups(doc.Residual().Tree)
	fault := errors.New("output failed")
	for _, stage := range []string{"page", "frame", "box", "paragraph", "inner-box", "inner-paragraph"} {
		t.Run(stage, func(t *testing.T) {
			failed := false
			check := func(match bool) error {
				if failed {
					t.Fatal("output after failure")
				}
				if match {
					failed = true
					return fault
				}
				return nil
			}
			d := paint.Decorations{
				Page:  func(template.PageInfo) error { return check(stage == "page") },
				Frame: func(template.FrameInfo) error { return check(stage == "frame") },
				Box: func(c content.FitContainer, _ layout.Rect) error {
					return check(stage == "box" || stage == "inner-box" && c.Box == groups[1].Owner)
				},
			}
			err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
				if err := check(stage == "paragraph" || stage == "inner-paragraph" && p.Info.Group == groups[1].Group); err != nil {
					return err
				}
				// Ignoring a nested failure cannot turn the walk into success.
				_ = enterAll(p, enter)
				return nil
			})
			var detail *paint.Error
			if !errors.Is(err, fault) || !errors.As(err, &detail) || detail.Page != 1 {
				t.Fatal(err)
			}
			if stage == "inner-box" && detail.Box != groups[1].Owner {
				t.Fatal("lost failing box")
			}
			if stage == "inner-paragraph" && (detail.Box != groups[1].Group || !detail.Paragraph.Valid()) {
				t.Fatal("lost failing paragraph")
			}
		})
	}
	for _, at := range []string{"before", "page", "frame", "box", "paragraph", "atomic"} {
		t.Run("cancel-"+at, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			check := func(stage string) {
				if ctx.Err() != nil {
					t.Fatal("callback after cancellation")
				}
				calls++
				if stage == at {
					cancel()
				}
			}
			d := paint.Decorations{Page: func(template.PageInfo) error { check("page"); return nil }, Frame: func(template.FrameInfo) error { check("frame"); return nil }, Box: func(c content.FitContainer, _ layout.Rect) error {
				if c.Box == groups[0].Atomics[0] {
					check("atomic")
				} else {
					check("box")
				}
				return nil
			}}
			if at == "before" {
				cancel()
			}
			err := paint.WalkPage(ctx, output[0], d, func(p paint.Paragraph, enter func(content.Box) error) error {
				check("paragraph")
				return enterAll(p, enter)
			})
			if !errors.Is(err, context.Canceled) || at == "before" && calls != 0 {
				t.Fatal("cancellation", calls, err)
			}
		})
	}
}

func TestRequiredInputsBeforeOutput(t *testing.T) {
	_, output := pages(t, `<body>A</body>`, frame("main", 10, 20, 100, 100))
	for _, missing := range []string{"context", "page", "zero-page", "page-callback", "frame-callback", "box-callback", "paragraph"} {
		t.Run(missing, func(t *testing.T) {
			ctx := t.Context()
			page := output[0]
			d := paint.Decorations{Page: func(template.PageInfo) error { t.Fatal("early output"); return nil }, Frame: func(template.FrameInfo) error { t.Fatal("early output"); return nil }, Box: func(content.FitContainer, layout.Rect) error { t.Fatal("early output"); return nil }}
			paragraph := enterAll
			switch missing {
			case "context":
				ctx = nil
			case "page":
				page = nil
			case "zero-page":
				page = &pagelayout.Page{}
			case "page-callback":
				d.Page = nil
			case "frame-callback":
				d.Frame = nil
			case "box-callback":
				d.Box = nil
			case "paragraph":
				paragraph = nil
			}
			if err := paint.WalkPage(ctx, page, d, paragraph); !errors.Is(err, paint.ErrInvalidRequest) {
				t.Fatal(err)
			}
		})
	}
}

func TestSignedChildCoordinates(t *testing.T) {
	// The child extends into its parent's padding, inside the receiving frame's
	// admitted allocation bounds. Preserve its negative parent-local coordinate.
	_, output := pages(t, `<body style="padding:20px"><p style="width:30px;margin:0 0 0 -10px">A</p></body>`, frame("main", 10, 20, 100, 100))
	var signed bool
	d := quiet()
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		if c.Geometry.Frame.X == -10 {
			signed = true
			if r.X != 23 {
				t.Fatal("signed box origin", r)
			}
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, _ func(content.Box) error) error {
		if p.PageX != 23 {
			t.Fatal("signed placement was clamped", p.PageX)
		}
		return nil
	})
	if err != nil || !signed {
		t.Fatal("signed decoration", signed, err)
	}
}

func TestFlowRootAndAnonymousBlocksSharePhases(t *testing.T) {
	doc, output := pages(t, `<body>A<div style="display:flow-root"><p style="margin:0">B</p>C</div>D</body>`, frame("main", 10, 20, 100, 100))
	groups := doc.Groups(doc.Residual().Tree)
	if len(groups) != 4 {
		t.Fatal("fixture groups", len(groups))
	}
	var boxes []content.Box
	var paragraphs []content.Box
	d := quiet()
	d.Box = func(c content.FitContainer, _ layout.Rect) error {
		if len(paragraphs) != 0 {
			t.Fatal("ordinary subtree opened a separate content phase")
		}
		boxes = append(boxes, c.Box)
		return nil
	}
	err := paint.WalkPage(t.Context(), output[0], d, func(p paint.Paragraph, _ func(content.Box) error) error {
		paragraphs = append(paragraphs, p.Info.Group)
		return nil
	})
	if err != nil || len(boxes) != 6 {
		t.Fatal("block coverage", len(boxes), err)
	}
	for i, g := range groups {
		if paragraphs[i] != g.Group || !slices.Contains(boxes, g.Owner) {
			t.Fatal("structural order or anonymous owner lost")
		}
	}
}
