package pagelayout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc05Note struct {
	Text          string
	Anchor        int
	Zero          bool
	MarginTop     float32 `json:"margin_top"`
	MarginBottom  float32 `json:"margin_bottom"`
	PaddingTop    float32 `json:"padding_top"`
	PaddingBottom float32 `json:"padding_bottom"`
	BorderTop     float32 `json:"border_top"`
	BorderBottom  float32 `json:"border_bottom"`
}
type fc05Scenario struct {
	ID                                       string
	Height, Preferred, Minimum, Maximum, Gap float32
	MainEdges                                float32 `json:"main_edges"`
	NotesEdges                               float32 `json:"notes_edges"`
	MainMinimum                              float32 `json:"main_minimum"`
	Main                                     string
	Notes                                    []fc05Note
	Carry                                    uint64
	Best                                     string
	BestNotesHeight                          *float32 `json:"best_notes_height"`
	Choices                                  int
	Work                                     constrainedWork
}

func fc05Scenarios(t *testing.T) []fc05Scenario {
	t.Helper()
	b, err := os.ReadFile("testdata/frame-constraints/exploration.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Units string
		Cases []fc05Scenario
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(&table); err != nil {
		t.Fatal(err)
	}
	if table.Units != "css-px" {
		t.Fatal("fixture units")
	}
	return table.Cases
}

// This loader defines the entire geometric family: fixed horizontal coordinates,
// pinned outer edges and a gap between main and the content-height notes receiver.
type fc05Loader struct{ top, bottom, gap float64 }
type fc05Session struct{ system *template.ConstraintSystem }

func (l fc05Loader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	s := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.Solver)
		if err != nil {
			return nil, err
		}
		s.Boxes[f.ID] = b
	}
	frames := in.Frames()
	if len(frames) != 2 {
		return nil, ErrUnsupported
	}
	var notes template.FrameID
	for _, f := range frames {
		if f.Flow == "notes" {
			notes = f.ID
		}
	}
	for _, f := range frames {
		c := s.Boxes[f.ID].Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
		if f.Flow == "main" {
			c.Top(boxeq.Const(l.top)).Bottom(s.Boxes[notes].Top().Minus(l.gap))
		} else {
			c.Bottom(boxeq.Const(l.bottom))
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &fc05Session{s}, nil
}
func (*fc05Session) LoadFrame(template.FrameID) error              { return nil }
func (s *fc05Session) Finish() (*template.ConstraintSystem, error) { return s.system, nil }

func fc05Catalog(t *testing.T, s fc05Scenario) *template.Catalog {
	t.Helper()
	maxCSS := ""
	if s.Maximum > 0 {
		maxCSS = fmt.Sprintf("max-height:%gpx;", s.Maximum)
	}
	html := fmt.Sprintf(`<style>.page{width:100px;height:%gpx}.frame{position:fixed;left:0;width:100px}
#main{top:0;height:%gpx;padding-top:%gpx;flow-from:main;min-height:%gpx}
#notes{top:0;height:%gpx;padding-bottom:%gpx;min-height:%gpx;%sflow-from:notes}</style><body>
<template id="dynamic" data-type="page"><div class="page"><div id="main" class="frame"></div><div id="notes" class="frame" data-frame-sizing="content-height"></div></div></template>`, s.Height, s.Height-s.Preferred-s.MainEdges-s.NotesEdges-s.Gap, s.MainEdges, s.MainMinimum, s.Preferred, s.NotesEdges, s.Minimum, maxCSS)
	c, err := template.Load(strings.NewReader(html), template.LoadOptions{Constraints: fc05Loader{bottom: float64(s.Height), gap: float64(s.Gap)}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func fc05HTML(s fc05Scenario) string {
	var b strings.Builder
	b.WriteString(`<body style="hyphens:none">`)
	for i, ch := range s.Main {
		note := -1
		for j, n := range s.Notes {
			if n.Anchor == i+1 {
				note = j
				break
			}
		}
		if note >= 0 {
			fmt.Fprintf(&b, `<a data-flow-anchor href="#n%d">%c</a>`, note, ch)
		} else {
			b.WriteRune(ch)
		}
	}
	for i, n := range s.Notes {
		fmt.Fprintf(&b, `<aside id="n%d" style="flow-into:notes;margin-top:%gpx;margin-bottom:%gpx;padding-top:%gpx;padding-bottom:%gpx;border-top:%gpx solid;border-bottom:%gpx solid">%s</aside>`, i, n.MarginTop, n.MarginBottom, n.PaddingTop, n.PaddingBottom, n.BorderTop, n.BorderBottom, n.Text)
	}
	b.WriteString(`</body>`)
	return b.String()
}

type fc05TextBackend struct {
	*pageBackend
	zero map[content.TreeID]bool
}

func (b fc05TextBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.pageBackend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		info, _ := r.Group.Info()
		if b.zero[info.Tree] {
			a.Extent.H = 0
		}
		return yield(a)
	})
}
func fc05Run(t *testing.T, s fc05Scenario) (*Pagination, *template.Template, *pageBackend) {
	t.Helper()
	d, err := content.Load(strings.NewReader(fc05HTML(s)), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(d)
	if err != nil {
		t.Fatal(err)
	}
	b := &pageBackend{}
	prepared, session, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	zero := map[content.TreeID]bool{}
	for i, branch := range d.Branches("notes") {
		zero[branch.Tree] = s.Notes[i].Zero
	}
	catalog := fc05Catalog(t, s)
	page, _ := catalog.Lookup("dynamic")
	carry := s.Carry
	if carry == 0 {
		carry = 10
	}
	policy := LossPolicy{Page: 1, Underfill: 100, Carry: carry}
	r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: fc05TextBackend{b, zero}, Policy: &policy})
	if err != nil {
		t.Fatal(err)
	}
	return r, page, b
}

// The reference knows only ASCII line counts, authored anchor offsets and edge
// arithmetic. It never calls Fit, ComposeFragments, ResolveHeights, AssessPage,
// CompareLocal or the staged model. Every Cartesian choice is visited directly.
type fc05Start struct {
	main  int
	notes []int
}
type fc05Expected struct {
	main, notes                       int
	occupied, mainHeight, notesHeight float32
	cost                              uint64
	pending                           []int
}

func fc05Key(main, notes int) string { return fmt.Sprintf("%d/%d", main, notes) }
func fc05Reference(s fc05Scenario, start fc05Start) map[string]fc05Expected {
	if start.notes == nil {
		start.notes = make([]int, len(s.Notes))
	}
	remaining := 0
	for i, n := range s.Notes {
		remaining += len(n.Text) - start.notes[i]
	}
	results := map[string]fc05Expected{}
	for main := 0; main <= len(s.Main)-start.main; main++ {
		for notes := 0; notes <= remaining; notes++ {
			if main == 0 && notes == 0 {
				continue
			}
			consumed := slices.Clone(start.notes)
			left := notes
			var occupied, previousMargin float32
			valid := true
			for i, n := range s.Notes {
				count := min(left, len(n.Text)-start.notes[i])
				left -= count
				consumed[i] += count
				if count == 0 {
					continue
				}
				if n.Anchor > start.main+main {
					valid = false
					break
				}
				top, bottom, mt, mb := float32(0), float32(0), float32(0), float32(0)
				if start.notes[i] == 0 {
					top, mt = n.PaddingTop+n.BorderTop, n.MarginTop
				}
				if consumed[i] == len(n.Text) {
					bottom, mb = n.PaddingBottom+n.BorderBottom, n.MarginBottom
				}
				body := float32(count) * 10
				if n.Zero {
					body = 0
				}
				occupied += max(previousMargin, mt) + top + body + bottom
				previousMargin = mb
			}
			occupied += previousMargin
			target := max(occupied, s.Minimum)
			if occupied == 0 && s.Minimum <= 0 {
				target = s.Preferred
			}
			mh := s.Height - s.Gap - s.MainEdges - s.NotesEdges - target
			if !valid || target <= 0 || mh <= 0 || mh < s.MainMinimum || s.Maximum > 0 && target > s.Maximum || float32(main)*10 > mh {
				continue
			}
			pending := []int{}
			entryNotes := false
			for i, n := range s.Notes {
				if n.Anchor <= start.main && start.notes[i] < len(n.Text) {
					entryNotes = true
				}
				if n.Anchor <= start.main+main && consumed[i] < len(n.Text) {
					pending = append(pending, i)
				}
			}
			// Independent exact rational area-weighted squared underfill. Widths
			// are equal, so their common factor cancels from numerator/denominator.
			numerator, denominator := new(big.Rat), new(big.Rat)
			add := func(height, used float32, exempt bool) {
				h := new(big.Rat).SetFloat64(float64(height))
				denominator.Add(denominator, h)
				if !exempt {
					unused := new(big.Rat).SetFloat64(float64(height - used))
					unused.Mul(unused, unused)
					unused.Quo(unused, h)
					numerator.Add(numerator, unused)
				}
			}
			if start.main < len(s.Main) {
				add(mh, float32(main)*10, start.main+main == len(s.Main))
			}
			if entryNotes {
				add(target, occupied, false)
			}
			underfill := uint64(0)
			if denominator.Sign() > 0 {
				numerator.Quo(numerator, denominator)
				numerator.Mul(numerator, big.NewRat(100, 1))
				underfill = roundReferenceLoss(numerator)
			}
			carry := s.Carry
			if carry == 0 {
				carry = 10
			}
			results[fc05Key(main, notes)] = fc05Expected{main, notes, occupied, mh, target, 1 + underfill + carry*uint64(len(pending)), pending}
		}
	}
	return results
}

// Round the independent rational component to nearest-even, including exact
// half-unit ties. Production quantization is deliberately not called here.
func roundReferenceLoss(value *big.Rat) uint64 {
	shifted := new(big.Rat).Add(value, big.NewRat(1, 2))
	integer := new(big.Int).Quo(shifted.Num(), shifted.Denom())
	if shifted.IsInt() && integer.Bit(0) == 1 {
		integer.Sub(integer, big.NewInt(1))
	}
	return integer.Uint64()
}

func fc05ReferenceBest(all map[string]fc05Expected) string {
	var best *fc05Expected
	key := ""
	for k, e := range all {
		if best == nil || e.cost < best.cost || e.cost == best.cost && (e.main > best.main || e.main == best.main && e.notes > best.notes) {
			copy := e
			best = &copy
			key = k
		}
	}
	return key
}
func fc05CandidateKey(c *Candidate) string {
	if c == nil {
		return ""
	}
	return fc05Key(len(flowText(c.Page(), "main")), len(flowText(c.Page(), "notes")))
}
func fc05Compare(t *testing.T, s fc05Scenario, start fc05Start, r *Pagination, report fc05Report) {
	t.Helper()
	expected := fc05Reference(s, start)
	if !report.Complete || len(expected) != len(report.Choices) {
		t.Fatalf("%s: expected %d choices, got %d (complete %v)", s.ID, len(expected), len(report.Choices), report.Complete)
	}
	seen := map[string]bool{}
	for _, c := range report.Choices {
		key := fc05CandidateKey(c)
		e, ok := expected[key]
		if !ok || seen[key] {
			t.Fatal("unexpected/duplicate choice", key)
		}
		seen[key] = true
		if c.Score().Total.Info().Units != e.cost {
			t.Fatal("reference cost", key, c.Score(), e)
		}
		carry := s.Carry
		if carry == 0 {
			carry = 10
		}
		carry *= uint64(len(e.pending))
		if c.Score().Page.Info().Units != 1 || c.Score().Carry.Info().Units != carry || c.Score().Underfill.Info().Units != e.cost-1-carry || c.Score().Split.Info().Units != 0 || c.Score().MissingMain.Info().Units != 0 {
			t.Fatal("reference loss components", key, c.Score(), e)
		}
		frames := c.Page().Frames()
		if frames[0].Frame.ContentBox.H != e.mainHeight || frames[1].Frame.ContentBox.H != e.notesHeight || frames[1].Extent().H != e.occupied {
			t.Fatal("reference geometry", key, frames, e)
		}
		var pending []int
		for _, id := range c.Successor().Info().Pending {
			for i, b := range r.context.plan.document.Branches("notes") {
				if r.context.branches[b.Root].ID == id {
					pending = append(pending, i)
				}
			}
		}
		if !slices.Equal(pending, e.pending) {
			t.Fatal("reference activation", key, pending, e.pending)
		}
	}
	if got, want := fc05CandidateKey(report.Best), fc05ReferenceBest(expected); got != want {
		t.Fatal("reference selection", got, want)
	}
}

func TestFC05ExhaustiveFixtures(t *testing.T) {
	for _, s := range fc05Scenarios(t) {
		t.Run(s.ID, func(t *testing.T) {
			r, page, _ := fc05Run(t, s)
			input := r.InitialState()
			before, defaults := input.Info(), page.Frames()
			report, err := fc05Explore(t.Context(), r, input, page, 100000)
			if err != nil {
				t.Fatal(err)
			}
			fc05Compare(t, s, fc05Start{}, r, report)
			if len(report.Choices) != s.Choices || report.Work != s.Work {
				t.Fatal("enumeration/work changed", len(report.Choices), report.Work)
			}
			if fc05CandidateKey(report.Best) != s.Best {
				t.Fatal("hand-authored selection", fc05CandidateKey(report.Best), s.Best)
			}
			if s.BestNotesHeight != nil && report.Best.Page().Frames()[1].Extent().H != *s.BestNotesHeight {
				t.Fatal("hand-authored composition extent")
			}
			if !reflect.DeepEqual(input.Info(), before) || !reflect.DeepEqual(page.Frames(), defaults) {
				t.Fatal("exploration mutated input/defaults")
			}
			t.Logf("choices=%d work=%+v total=%d", len(report.Choices), report.Work, report.Work.total())
		})
	}
}

func TestFC05ExhaustiveSmallGrid(t *testing.T) {
	checked, choices := 0, 0
	for _, height := range []float32{40, 60, 80} {
		for _, mainLen := range []int{2, 4, 6} {
			for _, noteLen := range []int{1, 2, 3} {
				for _, reverse := range []bool{false, true} {
					a, b := 1, mainLen
					if reverse {
						a, b = b, a
					}
					s := fc05Scenario{ID: fmt.Sprintf("%g/%d/%d/%v", height, mainLen, noteLen, reverse), Height: height, Preferred: 20, Minimum: 10, Main: strings.Repeat("M", mainLen), MainEdges: 2, NotesEdges: 2,
						Notes: []fc05Note{{Text: strings.Repeat("a", noteLen), Anchor: a, MarginBottom: 3}, {Text: strings.Repeat("b", noteLen), Anchor: b, MarginTop: 5, PaddingTop: 1, BorderBottom: 1}}}
					r, page, _ := fc05Run(t, s)
					report, err := fc05Explore(t.Context(), r, r.InitialState(), page, 100000)
					if err != nil {
						t.Fatal(s.ID, err)
					}
					fc05Compare(t, s, fc05Start{}, r, report)
					checked++
					choices += len(report.Choices)
				}
			}
		}
	}
	t.Logf("%d independent Cartesian cases; %d accepted choices", checked, choices)
	if checked != 54 || choices != 357 {
		t.Fatal("small-grid coverage changed", checked, choices)
	}
}

func TestFC05SplitContinuationAndDraining(t *testing.T) {
	var s fc05Scenario
	for _, fixture := range fc05Scenarios(t) {
		if fixture.ID == "split-margin-edges" {
			s = fixture
		}
	}
	r, page, b := fc05Run(t, s)
	first, err := fc05Explore(t.Context(), r, r.InitialState(), page, 100000)
	if err != nil {
		t.Fatal(err)
	}
	chosen := first.Best
	prior := chosen.Page().Frames()[1].Fragments()[0]
	oldGeometry := prior.Geometry()
	paragraph := prior.Paragraphs()[0]
	if paragraph.From.Offset != 0 || paragraph.To.Offset != 3 || prior.Containers()[0].Last {
		t.Fatal("wrong first split")
	}
	next := chosen.Successor()
	before := next.Info()
	// Main is exhausted; carried material is reachable without a new anchor.
	second, err := fc05Explore(t.Context(), r, next, page, 100000)
	if err != nil {
		t.Fatal(err)
	}
	fc05Compare(t, s, fc05Start{main: 2, notes: []int{3}}, r, second)
	if fc05CandidateKey(second.Best) != "0/1" || !second.Best.Successor().SpanComplete() {
		t.Fatal("carried suffix did not drain")
	}
	part := second.Best.Page().Frames()[1].Fragments()[0]
	tail := part.Paragraphs()[0]
	if tail.From.Offset != 3 || tail.To.Offset != 4 || part.Containers()[0].First || !part.Containers()[0].Last || second.Best.Page().Frames()[1].Extent().H != 27 {
		t.Fatal("split edges or exact remainder lost", part.Containers(), tail)
	}
	if !reflect.DeepEqual(before, next.Info()) || !reflect.DeepEqual(oldGeometry, prior.Geometry()) {
		t.Fatal("resumption changed source or earlier fragment")
	}
	head, _ := next.Bank().First("notes")
	foreign, err := content.NewFitter(r.prepared, r.session, head)
	if err != nil {
		t.Fatal(err)
	}
	calls := b.calls
	_, err = content.Fit(t.Context(), r.prepared, r.session, foreign, content.FitRequest{Width: 100, Height: 100, Continuation: next.data.fits["notes"].continuation}, r.backend)
	if !errors.Is(err, content.ErrInvalidPreparation) || b.calls != calls {
		t.Fatal("logical equality replaced exact checkpoint ownership", err)
	}
}

func TestFC05CeilingsCoverPublishedGeometry(t *testing.T) {
	// A wide page increases the documented page-scale tolerance. The main
	// receiver legitimately exceeds page height, so H alone is not a ceiling.
	source := `<body><template id="wide" data-type="page"><div style="width:32768px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:60px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;top:60px;width:100px;height:40px;flow-from:notes"></div></div></template>`
	c, err := template.Load(strings.NewReader(source), template.LoadOptions{Constraints: fc05Loader{top: -.015625, bottom: 100.0078125}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := c.Lookup("wide")
	result, err := p.ResolveHeights(t.Context(), []template.HeightRequirement{{Frame: 2, Occupied: .015625}})
	if err != nil || result.Outcome() != template.GeometryResolved {
		t.Fatal(result, err)
	}
	if result.Frames()[0].ContentBox.H != 100.0078125 {
		t.Fatal("fixture no longer exercises tolerance")
	}
	for i, f := range result.Frames() {
		bound, err := receivingCeiling(p.Page(), f, p.Sizing()[i])
		if err != nil || f.ContentBox.H > bound {
			t.Fatal("bound excludes published geometry", f, bound, err)
		}
	}
	// Rounding the edge subtraction down would make the bound unsound.
	f := template.FrameInfo{Padding: template.Edges{Top: .1}}
	bound, err := receivingCeiling(template.PageInfo{Height: 100}, f, template.FrameSizing{})
	if err != nil || float64(bound) < 200-float64(f.Padding.Top) {
		t.Fatal("ceiling rounded down")
	}
	bounded, err := receivingCeiling(template.PageInfo{Height: 100}, f, template.FrameSizing{MaxHeight: template.SizeBound{Value: 17, Present: true}})
	if err != nil || bounded != 17 {
		t.Fatal("content maximum not applied")
	}
	if _, err := receivingCeiling(template.PageInfo{Height: math.MaxFloat32}, template.FrameInfo{}, template.FrameSizing{}); !errors.Is(err, ErrUnsupported) {
		t.Fatal("infinite exploration accepted", err)
	}
}

func TestFC05LimitsCancellationAndUnsupported(t *testing.T) {
	s := fc05Scenarios(t)[0]
	r, page, b := fc05Run(t, s)
	input := r.InitialState()
	before := input.Info()
	full, err := fc05Explore(t.Context(), r, input, page, 100000)
	if err != nil {
		t.Fatal(err)
	}
	for _, cap := range []uint64{0, 1, full.Work.total() - 1} {
		failed, err := fc05Explore(t.Context(), r, input, page, cap)
		if (!errors.Is(err, ErrLimit) && !errors.Is(err, layout.ErrFitLimit)) || failed.Complete || len(failed.Choices) != 0 || failed.Best != nil {
			t.Fatal("partial enumeration masqueraded as complete", cap, failed, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.calls = 0
	b.before = func(content.GroupFitRequest) error {
		if b.calls == 4 {
			cancel()
		}
		return nil
	}
	// The first final main fit (call 3) contains the valid 9/1 candidate.
	failed, err := fc05Explore(ctx, r, input, page, 100000)
	if !errors.Is(err, context.Canceled) || failed.Complete || failed.Best != nil || len(failed.Choices) != 0 || b.calls != 4 {
		t.Fatal("cancelled provisional best escaped", failed, err)
	}
	if !reflect.DeepEqual(before, input.Info()) {
		t.Fatal("interrupted enumeration consumed input")
	}
	b.before = nil
	b.calls = 0
	cause := errors.New("fitting service failed after provisional best")
	b.before = func(content.GroupFitRequest) error {
		if b.calls == 4 {
			return cause
		}
		return nil
	}
	failed, err = fc05Explore(t.Context(), r, input, page, 100000)
	if !errors.Is(err, cause) || failed.Complete || failed.Best != nil || len(failed.Choices) != 0 {
		t.Fatal("backend error exposed a provisional result", failed, err)
	}
	b.before = nil
	for _, kind := range []string{"frame-chain", "negative-margin", "nested-secondary", "multiple-groups", "atomic"} {
		t.Run(kind, func(t *testing.T) {
			r, p, b := fc05Run(t, s)
			switch kind {
			case "frame-chain":
				p, _ = channelCatalog(t, []channelFrame{{"main", 100, 20}, {"main", 100, 20}, {"notes", 100, 20}}).Lookup("t0")
			default:
				html := fc05HTML(s)
				switch kind {
				case "negative-margin":
					html = strings.Replace(html, "margin-top:0px", "margin-top:-1px", 1)
				case "nested-secondary":
					html = `<body style="hyphens:none"><a href="#a" data-flow-anchor>A</a><aside id="a" style="flow-into:notes"><p><a href="#b" data-flow-anchor>B</a></p></aside><aside id="b" style="flow-into:notes">C</aside></body>`
				case "multiple-groups":
					html = strings.Replace(html, "ABCDEFGHI", "<p>A</p><p>B</p>", 1)
					html = strings.Replace(html, "ABCDEF", "<p>ABC</p><p>DEF</p>", 1)
				case "atomic":
					html = strings.Replace(html, "ABCDEF", `<span style="display:inline-block">ABCDEF</span>`, 1)
				}
				r, _ = pageRun(t, html, [][][2]int{{{100, 100}}}, b, nil, nil)
			}
			calls := b.calls
			out, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
			if !errors.Is(err, ErrUnsupported) || out.Complete || out.Best != nil || b.calls != calls {
				t.Fatal("unsupported family was explored", out, err)
			}
		})
	}
}

type fc05DuplicateBackend struct{ fc05TextBackend }

func (b fc05DuplicateBackend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.fc05TextBackend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		p := a.Output.(pagePayload)
		if p.text != "a" {
			return yield(a)
		}
		p.text = "x"
		a.Output = p
		if !yield(a) {
			return false
		}
		p.text = "y"
		a.Output = p
		return yield(a)
	})
}
func TestFC05StableTiesKeepDistinctAlternatives(t *testing.T) {
	s := fc05Scenario{Height: 30, Preferred: 10, Minimum: 10, Main: "A", Notes: []fc05Note{{Text: "a", Anchor: 1}}}
	r, p, _ := fc05Run(t, s)
	r.backend = fc05DuplicateBackend{r.backend.(fc05TextBackend)}
	var previous constrainedWork
	for pass := range 2 {
		out, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Choices) != 3 || flowText(out.Best.Page(), "notes") != "x" {
			t.Fatal("equal progress was merged or stable order lost")
		}
		if pass > 0 && previous != out.Work {
			t.Fatal("nondeterministic enumeration counts")
		}
		previous = out.Work
	}
}
