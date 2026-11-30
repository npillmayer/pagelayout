package pagelayout

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

func fc07Fixture(t *testing.T, id string) fc07Scenario {
	t.Helper()
	for _, s := range fc07Scenarios(t) {
		if s.ID == id {
			return s
		}
	}
	t.Fatal(id)
	return fc07Scenario{}
}

type fc07Variant struct {
	pagePayload
	mode string
}

func (p fc07Variant) Clone() layout.FitPayload {
	p.pagePayload = p.pagePayload.Clone().(pagePayload)
	return p
}

type fc07VariantBackend struct {
	fc05TextBackend
	main      content.TreeID
	obstructA bool
}

func (b fc07VariantBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	info, _ := r.Group.Info()
	if info.Tree != b.main {
		return b.fc05TextBackend.FitGroup(ctx, h, r, yield)
	}
	mode := ""
	if r.Checkpoint != nil {
		p, ok := r.Checkpoint.(fc07Variant)
		if !ok || p.mode == "" || p.end != r.From.Offset {
			return layout.FitFailed, errors.New("exact tagged checkpoint required")
		}
		mode = p.mode
		r.Checkpoint = p.pagePayload
	}
	return b.fc05TextBackend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		emit := func(tag string) bool {
			p := fc07Variant{a.Output.(pagePayload), tag}
			a.Output = p
			if !a.Complete {
				a.Checkpoint = p
			}
			if b.obstructA && mode == "a" {
				a.Extent.H = 1000
			}
			return yield(a)
		}
		if mode != "" {
			return emit(mode)
		}
		if r.Width == 50 && a.End.Offset == 1 && !a.Complete {
			// Use independent values so the second alternative retains its pagePayload.
			saved := a
			if !emit("a") {
				return false
			}
			a = saved
			return emit("b")
		}
		return emit("plain")
	})
}
func fc07OutputText(p layout.FitPayload) string {
	switch p := p.(type) {
	case pagePayload:
		return p.text
	case fc07Variant:
		return p.text
	}
	panic("unknown fixture payload")
}
func fc07OutputMode(p layout.FitPayload) string {
	if p, ok := p.(fc07Variant); ok {
		return p.mode
	}
	return ""
}

// Enumerate core fitter paths directly for the ceiling-coverage proof. The key
// includes payload mode as well as source cuts; it never substitutes positions
// for the actual checkpoint used to fit the following receiver.
func fc07Paths(t *testing.T, r *Pagination, f *content.Fitter, widths, heights [2]float32) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	var walk func(int, content.FitContinuation, [2]string)
	walk = func(i int, cp content.FitContinuation, keys [2]string) {
		choices, err := content.Fit(t.Context(), r.prepared, r.session, f, content.FitRequest{Width: widths[i], Height: heights[i], Continuation: cp}, r.backend)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range choices {
			p := a.Fragment().Paragraphs()[0]
			next := keys
			next[i] = fmt.Sprintf("%s:%s:%d:%d", fc07OutputText(p.Output), fc07OutputMode(p.Output), p.From.Offset, p.To.Offset)
			if i == 1 || a.Complete() {
				out[fmt.Sprint(next)] = true
			} else {
				walk(1, a.Continuation(), next)
			}
		}
		if i == 0 {
			walk(1, cp, keys)
		} else {
			out[fmt.Sprint(keys)] = true
		}
	}
	walk(0, content.FitContinuation{}, [2]string{})
	return out
}
func TestFC07CeilingCoverage(t *testing.T) {
	for _, widths := range [][2]float32{{50, 50}, {50, 100}, {100, 50}} {
		s := fc07Fixture(t, "unequal-columns")
		s.Widths = widths
		r, p, _ := fc07Run(t, s)
		root := r.context.plan.document.Branches("main")[0]
		r.backend = fc07VariantBackend{fc05TextBackend: r.backend.(fc05TextBackend), main: root.Tree}
		f, err := content.NewFitter(r.prepared, r.session, root.Root)
		if err != nil {
			t.Fatal(err)
		}
		frames := p.Frames()
		sizing := p.Sizing()
		var ceiling [2]float32
		for i := range 2 {
			ceiling[i], err = receivingCeiling(p.Page(), frames[i], sizing[i])
			if err != nil {
				t.Fatal(err)
			}
		}
		high := fc07Paths(t, r, f, widths, ceiling)
		for _, h0 := range []float32{5, 10, 20, 30} {
			for _, h1 := range []float32{5, 10, 20, 30} {
				for path := range fc07Paths(t, r, f, widths, [2]float32{h0, h1}) {
					if !high[path] {
						t.Fatal("ceiling lost path or continuation behavior", widths, h0, h1, path)
					}
				}
			}
		}
	}
}
func TestFC07EqualEndpointsRetainContinuationBehavior(t *testing.T) {
	for _, obstruct := range []bool{false, true} {
		s := fc07Scenario{Height: 40, Preferred: 10, Minimum: 10, Widths: [2]float32{50, 100}, MainEdges: [2]float32{20, 0}, Main: "AB", Notes: []fc05Note{{Text: "a", Anchor: 2}}, Carry: 10}
		r, p, _ := fc07Run(t, s)
		root := r.context.plan.document.Branches("main")[0]
		r.backend = fc07VariantBackend{r.backend.(fc05TextBackend), root.Tree, obstruct}
		for range 2 {
			all, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
			if err != nil {
				t.Fatal(err)
			}
			modes := map[string]bool{}
			for _, c := range all.Choices {
				frames := c.Page().Frames()
				if len(frames[0].Fragments()) == 1 && len(frames[1].Fragments()) == 1 && flowText(c.Page(), "notes") == "a" {
					a := frames[0].Fragments()[0].Paragraphs()[0].Output.(fc07Variant)
					b := frames[1].Fragments()[0].Paragraphs()[0].Output.(fc07Variant)
					if a.mode != b.mode || a.text+b.text != "AB" {
						t.Fatal("changed exact continuation", a, b)
					}
					modes[a.mode] = true
				}
			}
			if !modes["b"] || modes["a"] == obstruct {
				t.Fatal("lost or invented a checkpoint path", modes)
			}
			out, err := r.PageAttempt(t.Context(), r.InitialState(), p.ID())
			if err != nil {
				t.Fatal(err)
			}
			mode := out.Candidate().Page().Frames()[0].Fragments()[0].Paragraphs()[0].Output.(fc07Variant).mode
			want := "a"
			if obstruct {
				want = "b"
			}
			if mode != want {
				t.Fatal("wrong continuation or stable tie", mode, want)
			}
		}
	}
}
func TestFC07ExactRemainderRetryAndDraining(t *testing.T) {
	for _, kind := range []string{"main-and-notes", "notes-only"} {
		t.Run(kind, func(t *testing.T) {
			s := fc07Fixture(t, "equal-columns")
			s.Main = "ABCDEFGHIJKL"
			s.Notes[0].Text = "ab"
			start := fc05Start{main: 6, notes: []int{1}}
			if kind == "notes-only" {
				s = fc07Fixture(t, "notes-split-edges")
				start = fc05Start{main: 2, notes: []int{4}}
			}
			r, p, b := fc07Run(t, s)
			first, err := r.PageAttempt(t.Context(), r.InitialState(), p.ID())
			if err != nil {
				t.Fatal(err)
			}
			initialPage := first.Candidate().Page()
			beforeFrames := initialPage.Frames()
			input := first.Candidate().Successor()
			before := input.Info()
			if len(flowText(initialPage, "main")) != start.main || len(flowText(initialPage, "notes")) != start.notes[0] {
				t.Fatal("unexpected first split", fc07Cuts(first.Candidate()))
			}
			cause := errors.New("retry required")
			b.before = func(content.GroupFitRequest) error { return cause }
			failed, err := r.Paginate(t.Context(), input)
			if !errors.Is(err, cause) || failed.State().data != input.data || len(failed.Spans()) != 0 {
				t.Fatal("retry state changed", failed, err)
			}
			b.before = nil
			all, err := fc05Explore(t.Context(), r, failed.State(), p, 100000)
			if err != nil {
				t.Fatal(err)
			}
			fc07Compare(t, s, start, r, all)
			fc07CheckPublic(t, r, p, input, all.Best)
			if !all.Best.Successor().DocumentComplete() {
				t.Fatal("suffix not drained")
			}
			if !reflect.DeepEqual(before, input.Info()) || !reflect.DeepEqual(beforeFrames, initialPage.Frames()) {
				t.Fatal("changed earlier state/page")
			}
			selected, err := r.Paginate(t.Context(), failed.State())
			if err != nil || !selected.Complete() {
				t.Fatal(selected, err)
			}
			end, err := r.PageAttempt(t.Context(), selected.State(), p.ID())
			if err != nil || end.Outcome() != SpanComplete {
				t.Fatal(end, err)
			}
			if _, err := r.AdvanceSpan(selected.State()); !errors.Is(err, ErrInvalidRequest) {
				t.Fatal("advanced terminal span", err)
			}
			if err := r.session.Close(); err != nil {
				t.Fatal(err)
			}
			calls := 0
			delivery, err := selected.Spans()[0].Selected().Shipout(t.Context(), func(page *Page) error {
				calls++
				if page.Number() != 2 || len(page.Frames()) != 3 {
					t.Fatal("replayed page")
				}
				return nil
			})
			if err != nil || !delivery.Complete() || calls != 1 {
				t.Fatal(delivery, err)
			}
		})
	}
}
func TestFC07InterruptionsDiscardProvisionalBest(t *testing.T) {
	s := fc07Fixture(t, "equal-columns")
	r, p, b := fc07Run(t, s)
	m, err := newConstrainedEnumeration(t.Context(), r, r.InitialState(), p)
	if err != nil {
		t.Fatal(err)
	}
	firstCalls := 0
	m.visit = func(*Candidate) {
		if firstCalls == 0 {
			firstCalls = b.calls
		}
	}
	if err := m.enumerate(); err != nil {
		t.Fatal(err)
	}
	if firstCalls == 0 || firstCalls >= b.calls {
		t.Fatal("fixture needs work after provisional winner")
	}
	for _, kind := range []string{"cancel", "backend", "limit"} {
		t.Run(kind, func(t *testing.T) {
			r, p, b := fc07Run(t, s)
			if kind == "limit" {
				limits := r.Limits()
				limits.LocalSteps = m.work.total() - 1
				r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: &r.catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend, Policy: &r.context.policy, Limits: &limits})
				if err != nil {
					t.Fatal(err)
				}
			}
			input := r.InitialState()
			before := input.Info()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cause := errors.New("fit service failure")
			want := ErrLimit
			if kind != "limit" {
				want = cause
				if kind == "cancel" {
					want = context.Canceled
				}
				b.before = func(content.GroupFitRequest) error {
					if b.calls == firstCalls+1 {
						if kind == "cancel" {
							cancel()
						} else {
							return cause
						}
					}
					return nil
				}
			}
			out, err := r.PageAttempt(ctx, input, p.ID())
			if !errors.Is(err, want) || out.Outcome() != 0 || out.Candidate() != nil || !reflect.DeepEqual(before, input.Info()) {
				t.Fatal("published interrupted enumeration", out, err)
			}
		})
	}
}
func TestFC07OptInDoesNotAdmitSecondaryChains(t *testing.T) {
	for _, marked := range []bool{false, true} {
		r, _, b := fc07Run(t, fc07Fixture(t, "equal-columns"))
		directive := ""
		if marked {
			directive = ` data-frame-sizing="content-height"`
		}
		source := `<body><template id="extra" data-type="page"><div style="width:100px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:20px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;top:20px;width:100px;height:20px;flow-from:notes"></div><div` + directive + ` style="position:fixed;left:0;top:40px;width:100px;height:20px;flow-from:notes"></div></div></template>`
		catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{Constraints: fc03PinnedLoader{}})
		if err != nil {
			t.Fatal(err)
		}
		r, err = NewPagination(PaginationConfig{Plan: r.context.plan, Catalog: catalog, Prepared: r.prepared, Session: r.session, Fitter: r.backend})
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.PageAttempt(t.Context(), r.InitialState(), "extra")
		if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || b.calls != 0 {
			t.Fatal("unsupported secondary family was explored", out, err)
		}
	}
}

// An indivisible wide word fits only in the later receiver. Empty first-frame
// placement must preserve the starting cursor and still discover its owner event.
type fc07WideBackend struct {
	fc05TextBackend
	main content.TreeID
}

func (b fc07WideBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.fc05TextBackend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		info, _ := r.Group.Info()
		if info.Tree == b.main {
			a.Extent.W = 75
		}
		return yield(a)
	})
}
func TestFC07EmptyFirstForWiderReceiver(t *testing.T) {
	s := fc07Scenario{Height: 30, Preferred: 10, Minimum: 10, Widths: [2]float32{50, 100}, Main: "AB", Notes: []fc05Note{{Text: "a", Anchor: 2}}, Carry: 10}
	r, p, b := fc07Run(t, s)
	b.whole = true
	r.backend = fc07WideBackend{r.backend.(fc05TextBackend), r.context.plan.document.Branches("main")[0].Tree}
	out, err := r.PageAttempt(t.Context(), r.InitialState(), p.ID())
	if err != nil || out.Outcome() != Constructed {
		t.Fatal(out, err)
	}
	c := out.Candidate()
	if fc07Cuts(c) != ([3]int{0, 2, 1}) || !c.Successor().DocumentComplete() {
		t.Fatal("lost material/owner behind empty receiver", fc07Cuts(c))
	}
	second := c.Page().Frames()[1].Fragments()[0].Paragraphs()[0]
	if second.From.Offset != 0 || second.Extent.W != 75 {
		t.Fatal("changed source/width", second)
	}
}
