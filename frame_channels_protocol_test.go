package pagelayout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func fc08Fixture(t *testing.T, id string) fc08Scenario {
	t.Helper()
	for _, s := range fc08Scenarios(t) {
		if s.ID == id {
			return s
		}
	}
	t.Fatal(id)
	return fc08Scenario{}
}
func TestFC08TransitiveRemaindersAndDelivery(t *testing.T) {
	for _, kind := range []string{"owner-split", "owner-drained"} {
		t.Run(kind, func(t *testing.T) {
			s := fc08Fixture(t, "target-before-owner")
			s.Main = "A"
			s.Height = 40
			s.Branches = []fc08Branch{
				{ID: "n", Channel: "notes", Owner: "main", fc05Note: fc05Note{Text: "abcd", Anchor: 1}},
				{ID: "f", Channel: "figures", Owner: "n", fc05Note: fc05Note{Text: "e", Anchor: 3}},
			}
			if kind == "owner-drained" {
				s.Height = 30
				s.Split = 0
				s.Branches[0].Text = "a"
				s.Branches[1].Text = "bc"
				s.Branches[1].Anchor = 1
			}
			r, p, b := fc08Run(t, s)
			initial := r.InitialState()
			first := attempt(t, r, initial, p.ID())
			input := first.Successor()
			before := input.Info()
			cuts := fc08Cuts(t, s, r, first)
			want := []int{1, 2, 0}
			active := []bool{true, false}
			if kind == "owner-drained" {
				want = []int{1, 1, 1}
				active = []bool{true, true}
			}
			if !slices.Equal(cuts, want) || input.SpanComplete() {
				t.Fatal("unexpected first page", cuts, input.Info())
			}
			start := fc08Start{main: cuts[0], consumed: slices.Clone(cuts[1:]), active: active}
			cause := errors.New("retry after a selected page")
			b.before = func(content.GroupFitRequest) error { return cause }
			failed, err := r.Paginate(t.Context(), input)
			if !errors.Is(err, cause) || failed.State().data != input.data || len(failed.Spans()) != 0 {
				t.Fatal("lost exact retry", failed, err)
			}
			b.before = nil
			all, err := fc05Explore(t.Context(), r, input, p, 100000)
			if err != nil {
				t.Fatal(err)
			}
			fc08Compare(t, s, start, r, all)
			selected, err := r.Paginate(t.Context(), failed.State())
			if err != nil || !selected.Complete() || !reflect.DeepEqual(before, input.Info()) {
				t.Fatal(selected, err)
			}
			calls := b.calls
			if err := r.session.Close(); err != nil {
				t.Fatal(err)
			}
			deliveries := 0
			out, err := selected.Spans()[0].Selected().Shipout(t.Context(), func(page *Page) error {
				deliveries++
				if page.Number() != 2 || flowText(page, "main") != "" {
					t.Fatal("replayed main", page)
				}
				for _, f := range page.Frames() {
					if f.Extent().H > f.Frame.ContentBox.H {
						t.Fatal("unfitted publication")
					}
				}
				return nil
			})
			if err != nil || !out.Complete() || deliveries != 1 || b.calls != calls {
				t.Fatal(out, err)
			}
			if !slices.Equal(fc08Cuts(t, s, r, first), want) {
				t.Fatal("changed earlier page")
			}
		})
	}
}

func fc08SpanSource(obstruct bool) string {
	main := `<p style="margin:0"><a data-flow-anchor href="#a">A</a></p>
<p style="margin:0;break-before:page"><a data-flow-anchor href="#later">B</a></p>`
	a := `<aside id="a" style="flow-into:notes"><a data-flow-anchor href="#f">a</a></aside>`
	later := `<aside id="later" style="flow-into:notes">z</aside>`
	if obstruct {
		a = later + a
	} else {
		a += later
	}
	return `<body style="hyphens:none">` + main + a + `<aside id="f" style="flow-into:figures">bc</aside></body>`
}
func TestFC08SpanStopsAndFutureFIFO(t *testing.T) {
	for _, obstruct := range []bool{false, true} {
		t.Run(map[bool]string{false: "drain-before-advance", true: "future-head"}[obstruct], func(t *testing.T) {
			s := fc08Fixture(t, "independent")
			s.Height = 30
			s.Split = 0
			r, p, b := fc08RunSource(t, s, fc08SpanSource(obstruct))
			if len(r.context.plan.spans) != 2 {
				t.Fatal("missing source spans")
			}
			future := branchNamed(t, r.context.plan, "later")
			b.before = func(req content.GroupFitRequest) error {
				info, _ := req.Group.Info()
				in, _ := r.prepared.Input(req.Group)
				if info.Tree == future.Material.Tree || in.Text == "B" {
					t.Fatal("future span fitted")
				}
				return nil
			}
			first := attempt(t, r, r.InitialState(), p.ID())
			if flowText(first.Page(), "main") != "A" || first.Successor().mainRemaining() || first.Successor().SpanComplete() {
				t.Fatal("passed main stop or skipped draining", first.Successor().Info())
			}
			if _, err := r.AdvanceSpan(first.Successor()); !errors.Is(err, ErrInvalidRequest) {
				t.Fatal("advanced undrained span", err)
			}
			if obstruct {
				out, err := r.PageAttempt(t.Context(), first.Successor(), p.ID())
				if err != nil || out.Outcome() != NoFit || out.Candidate() != nil {
					t.Fatal(out, err)
				}
				found := false
				for _, o := range out.Obstructions() {
					if o.Channel == "notes" && o.Reason == FutureSpanHead && len(o.PendingBehind) == 1 {
						found = true
					}
				}
				if !found {
					t.Fatal("missing authored FIFO obstruction", out.Obstructions())
				}
				return
			}
			if flowText(first.Page(), "notes") != "a" || flowText(first.Page(), "figures") != "b" {
				t.Fatal("wrong span prefix", pageText(first.Page()))
			}
			second := attempt(t, r, first.Successor(), p.ID())
			if flowText(second.Page(), "main") != "" || flowText(second.Page(), "figures") != "c" || !second.Successor().SpanComplete() {
				t.Fatal("did not drain transitive suffix", pageText(second.Page()))
			}
			next, err := r.AdvanceSpan(second.Successor())
			if err != nil || next.Info().NextPage != 3 {
				t.Fatal(next.Info(), err)
			}
			b.before = nil
			third := attempt(t, r, next, p.ID())
			if flowText(third.Page(), "main") != "B" || flowText(third.Page(), "notes") != "z" || !third.Successor().DocumentComplete() {
				t.Fatal("wrong resumed span", pageText(third.Page()), third.Successor().Info())
			}
		})
	}
}

// Equal logical endpoints carry different rendered events. The silent variant
// must not activate a target, even though provisional graph closure includes it.
type fc08EventsBackend struct {
	content.GroupFitter
	owner content.TreeID
}

func (b fc08EventsBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.GroupFitter.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		info, _ := r.Group.Info()
		if info.Tree != b.owner {
			return yield(a)
		}
		original := a.Output.(pagePayload)
		silent := original
		silent.events = nil
		a.Output = fc07Variant{silent, "silent"}
		if !yield(a) {
			return false
		}
		a.Output = fc07Variant{original, "visible"}
		return yield(a)
	})
}
func TestFC08OnlyFinalSecondaryEventsActivate(t *testing.T) {
	s := fc08Fixture(t, "target-before-owner")
	s.Main = "A"
	s.Branches = []fc08Branch{{ID: "f", Channel: "figures", Owner: "n", fc05Note: fc05Note{Text: "f", Anchor: 1}}, {ID: "n", Channel: "notes", Owner: "main", fc05Note: fc05Note{Text: "n", Anchor: 1}}}
	r, p, _ := fc08Run(t, s)
	r.backend = fc08EventsBackend{r.backend, branchNamed(t, r.context.plan, "n").Material.Tree}
	all, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]bool{}
	for _, c := range all.Choices {
		mode := ""
		for _, f := range c.Page().Frames() {
			if f.Frame.Flow == "notes" {
				for _, part := range f.Fragments() {
					mode = fc07OutputMode(part.Paragraphs()[0].Output)
				}
			}
		}
		hasFigure := flowText(c.Page(), "figures") != ""
		if mode == "silent" && (hasFigure || slices.Contains(c.Successor().Info().Activated, branchNamed(t, r.context.plan, "f").ID)) {
			t.Fatal("activated provisional owner")
		}
		if mode != "" {
			modes[mode] = true
		}
	}
	if !modes["silent"] || !modes["visible"] {
		t.Fatal("merged equal endpoints", modes)
	}
	best := attempt(t, r, r.InitialState(), p.ID())
	if flowText(best.Page(), "figures") != "f" || !best.Successor().DocumentComplete() {
		t.Fatal("lost late owner path")
	}
}
func TestFC08MixedSizingRemainsOptIn(t *testing.T) {
	s := fc08Fixture(t, "mixed-sizing")
	r, p, _ := fc08Run(t, s)
	all, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range all.Choices {
		heights, occupied := map[string]float32{}, map[string]float32{}
		for _, f := range c.Page().Frames() {
			heights[f.Frame.Flow] = f.Frame.ContentBox.H
			occupied[f.Frame.Flow] = f.Extent().H
		}
		if heights["notes"] != heights["figures"] {
			t.Fatal("supplied unmarked requirement", heights)
		}
		if occupied["figures"] > 0 && occupied["figures"] < heights["figures"] {
			found = true
		}
	}
	if !found {
		t.Fatal("missing non-shrinking unmarked choice")
	}
}
func TestFC08InterruptionsDiscardBest(t *testing.T) {
	s := fc08Fixture(t, "three-links")
	r, p, b := fc08Run(t, s)
	m, err := newConstrainedEnumeration(t.Context(), r, r.InitialState(), p)
	if err != nil {
		t.Fatal(err)
	}
	first := 0
	m.visit = func(*Candidate) {
		if first == 0 {
			first = b.calls
		}
	}
	if err := m.enumerate(); err != nil {
		t.Fatal(err)
	}
	if first == 0 || first >= b.calls {
		t.Fatal("needs work after candidate")
	}
	for _, kind := range []string{"limit", "cancel", "backend"} {
		t.Run(kind, func(t *testing.T) {
			r, p, b := fc08Run(t, s)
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
			cause := errors.New("cross-channel backend failure")
			want := ErrLimit
			if kind != "limit" {
				want = cause
				if kind == "cancel" {
					want = context.Canceled
				}
				b.before = func(content.GroupFitRequest) error {
					if b.calls == first+1 {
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
			if !errors.Is(err, want) || out.Candidate() != nil || out.Outcome() != 0 || !reflect.DeepEqual(before, input.Info()) {
				t.Fatal("partial publication", out, err)
			}
		})
	}
}
func TestFC08BoundedProfile(t *testing.T) {
	s := fc08Fixture(t, "independent")
	for _, kind := range []string{"third-secondary", "nested-main", "main-edge", "empty-main-block"} {
		t.Run(kind, func(t *testing.T) {
			source := fc08HTML(s)
			switch kind {
			case "third-secondary":
				extra := s
				extra.Branches = append(slices.Clone(s.Branches), fc08Branch{ID: "extra", Channel: "extra", Owner: "main", fc05Note: fc05Note{Text: "e", Anchor: 6}})
				source = fc08HTML(extra)
			case "nested-main":
				source = strings.Replace(source, `<body style="hyphens:none">`, `<body style="hyphens:none"><div><p>nested</p></div>`, 1)
			case "main-edge":
				source = strings.Replace(source, `<body style="hyphens:none">`, `<body style="hyphens:none"><p style="padding-top:1px">`, 1)
				source = strings.Replace(source, `<aside`, `</p><aside`, 1)
			case "empty-main-block":
				source = strings.Replace(source, `<body style="hyphens:none">`, `<body style="hyphens:none"><p></p>`, 1)
			}
			r, p, b := fc08RunSource(t, s, source)
			out, err := r.PageAttempt(t.Context(), r.InitialState(), p.ID())
			if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || b.calls != 0 {
				t.Fatal(out, err, b.calls)
			}
		})
	}
}

func TestFC08PlainMainParagraphsContinueExactly(t *testing.T) {
	s := fc08Fixture(t, "independent")
	s.Height = 40
	s.Split = 0
	source := `<body style="hyphens:none"><p style="margin:0"><a data-flow-anchor href="#n">A</a>B</p>
<p style="margin:0">C</p><aside id="n" style="flow-into:notes"><a data-flow-anchor href="#f">a</a></aside><aside id="f" style="flow-into:figures">b</aside></body>`
	r, p, _ := fc08RunSource(t, s, source)
	first := attempt(t, r, r.InitialState(), p.ID())
	if flowText(first.Page(), "main") != "AB" || flowText(first.Page(), "notes") != "a" || flowText(first.Page(), "figures") != "b" || first.Successor().SpanComplete() {
		t.Fatal("wrong paragraph prefix", pageText(first.Page()), first.Successor().Info())
	}
	second := attempt(t, r, first.Successor(), p.ID())
	if flowText(second.Page(), "main") != "C" || !second.Successor().DocumentComplete() {
		t.Fatal("wrong paragraph continuation", pageText(second.Page()))
	}
}

func TestFC08SecondaryNamesAreNotSpecial(t *testing.T) {
	s := fc08Fixture(t, "target-before-owner")
	for i := range s.Receivers {
		if s.Receivers[i].Channel == "notes" {
			s.Receivers[i].Channel = "annotations"
		} else {
			s.Receivers[i].Channel = "captions"
		}
	}
	for i := range s.Branches {
		if s.Branches[i].Channel == "notes" {
			s.Branches[i].Channel = "annotations"
		} else {
			s.Branches[i].Channel = "captions"
		}
	}
	r, p, _ := fc08Run(t, s)
	all, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
	if err != nil {
		t.Fatal(err)
	}
	fc08Compare(t, s, fc08Start{}, r, all)
}

func TestFC08SpanStopAfterMainChain(t *testing.T) {
	s := fc08Fixture(t, "independent")
	s.Height = 30
	s.Split = 0
	s.Widths = []float32{50, 50}
	source := strings.Replace(fc08SpanSource(false), `>A</a></p>`, `>A</a>BC</p>`, 1)
	source = strings.Replace(source, `>B</a></p>`, `>D</a></p>`, 1)
	r, p, b := fc08RunSource(t, s, source)
	b.before = func(req content.GroupFitRequest) error {
		in, _ := r.prepared.Input(req.Group)
		if in.Text == "D" {
			t.Fatal("main chain crossed span stop")
		}
		return nil
	}
	first := attempt(t, r, r.InitialState(), p.ID())
	if flowText(first.Page(), "main") != "AB" || !first.Successor().mainRemaining() {
		t.Fatal("wrong chain prefix", pageText(first.Page()))
	}
	second := attempt(t, r, first.Successor(), p.ID())
	if flowText(second.Page(), "main") != "C" || !second.Successor().SpanComplete() {
		t.Fatal("wrong chain stop", pageText(second.Page()), second.Successor().Info())
	}
	next, err := r.AdvanceSpan(second.Successor())
	if err != nil {
		t.Fatal(err)
	}
	b.before = nil
	third := attempt(t, r, next, p.ID())
	if flowText(third.Page(), "main") != "D" || !third.Successor().DocumentComplete() {
		t.Fatal("wrong resumed chain", pageText(third.Page()))
	}
}
