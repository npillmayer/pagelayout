package pagelayout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

func TestPageInteriorKeepForcedStops(t *testing.T) {
	// The initial break creates no span. The section and P1 share a single
	// forced stop. Only the next stop, before P2, conflicts with the keep.
	const start = `<p style="break-before:page">A</p><section style="break-before:page"><p style="break-before:page">1</p>`
	const end = `<p style="break-before:page">4</p></section><p>B</p>`
	catalog := channelCatalog(t, []channelFrame{{"main", 100, 100}})
	opening := []layout.ParagraphKeep{{Start: 0, End: 2}}
	b := new(pageBackend)
	cfg := interiorPageConfig(t, start+`<p style="break-before:page">23</p>`+end, catalog, b, opening)
	spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
	p2 := cfg.Prepared.Groups()[2].Owner
	if len(spans) != 4 || len(stops) != 5 || !stops[0].Initial || len(stops[1].Sources) != 2 ||
		spans[1].End.Info().Box != p2 || !stops[4].Terminal {
		t.Fatal("expected coalesced section stop followed by P2 and P3", stops)
	}
	checkInteriorStopConflict(t, cfg, b, spans[1].End)

	// The original plan and preparation still honor the forced stop without
	// the keep. With a keep, stops immediately before and after it remain legal.
	cfg.Interiors = nil
	checkInteriorSpanPages(t, cfg, "A", "1", "23", "4B")
	legal := interiorPageConfig(t, start+`<p>23</p>`+end, catalog, new(pageBackend), opening)
	checkInteriorSpanPages(t, legal, "A", "123", "4B")
}

func checkInteriorStopConflict(t *testing.T, cfg PaginationConfig, b *pageBackend, position content.LogicalPosition) {
	t.Helper()
	spans, stops := cfg.Plan.Spans(), cfg.Plan.Boundaries()
	p2 := position.Info().Box
	for range 2 {
		r, err := NewPagination(cfg)
		var failure *PaginationError
		var detail *content.PreparationError
		if r != nil || !errors.Is(err, ErrInvalidRequest) || !errors.Is(err, layout.ErrUnsupportedFit) ||
			!errors.As(err, &failure) || failure.Location.Channel != "main" ||
			failure.Location.Box != p2 || failure.Location.Position != position ||
			!errors.As(err, &detail) || detail.Owner != p2 || detail.Stage != content.StageFitting {
			t.Fatalf("expected a construction failure at the forced stop before P2, got paginator=%t, err=%v", r != nil, err)
		}
		if b.calls != 0 || !reflect.DeepEqual(cfg.Plan.Spans(), spans) || !reflect.DeepEqual(cfg.Plan.Boundaries(), stops) {
			t.Fatal("conflict caused a page trial or changed the source plan")
		}
	}
}

func checkInteriorSpanPages(t *testing.T, cfg PaginationConfig, want ...string) []SearchReport {
	t.Helper()
	r := structuredRun(t, cfg)
	result, err := r.Paginate(t.Context(), r.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != len(want) {
		t.Fatalf("expected %d complete spans, got %d: %v", len(want), len(result.Spans()), err)
	}
	spans := result.Spans()
	for i, span := range spans {
		pages := span.Selected().Pages()
		if len(pages) != 1 || pages[0].Page().Number() != uint64(i+1) || pageText(pages[0].Page()) != want[i] {
			t.Fatalf("span %d should contain only %q", i+1, want[i])
		}
	}
	return spans
}

func TestPageInteriorKeepTrials(t *testing.T) {
	// The opening needs 33px including its top edge. The first receiver
	// can take A and some lines of the opening if the keep is ignored.
	const body = `<p>A</p><section style="padding:2px;border:1px solid #bc812c;background-color:#fff1cf">
		<p>1</p><p>2<a href="#n" data-flow-anchor>3</a></p><p>4</p></section>
		<p>B</p><aside id="n" style="flow-into:notes">N</aside>`
	short := channelFrame{"main", 100, 32}
	exact := channelFrame{"main", 100, 33}
	notes := channelFrame{"notes", 100, 10}
	catalog := channelCatalog(t, []channelFrame{short, notes}, []channelFrame{exact, notes}, []channelFrame{short, exact, notes})
	b := new(pageBackend)
	cfg := interiorPageConfig(t, body, catalog, b, []layout.ParagraphKeep{{Start: 0, End: 2}})
	root := cfg.Plan.Document().Residual().Root
	children, err := cfg.Prepared.Children(root, content.FitContinuation{})
	if err != nil || len(children) != 3 {
		t.Fatal("expected A, section and B", err)
	}
	host := children[1].Box
	target := cfg.Plan.Anchors()[0].Target
	note := cfg.Plan.Document().Branches("notes")[0].Root
	r := structuredRun(t, cfg)
	f := r.fitters[root]
	initial := r.InitialState()
	before := initial.Info()

	checkNote := func(c *Candidate, text string) {
		t.Helper()
		info := c.Successor().Info()
		if flowText(c.Page(), "notes") != text || !slices.Equal(info.Activated, []BranchID{target}) || len(info.Pending) != 0 {
			t.Fatalf("expected one activated and drained note, with %q on this page: %+v", text, info)
		}
	}

	// Discard a trial that placed the owning link in the second frame.
	chain := attempt(t, r, initial, "t2")
	frames := chain.Page().Frames()
	checkInteriorFrame(t, host, frames[0], "A", 0, 0)
	checkInteriorFrame(t, host, frames[1], "123", 3, 0)
	checkNote(chain, "N")
	if !reflect.DeepEqual(before, initial.Info()) {
		t.Fatal("speculative placement activated the note on entry")
	}

	// Try the same two receivers across a page boundary. Neither retrying
	// the short receiver nor placing the opening can change the pending state.
	first := attempt(t, r, initial, "t0")
	checkInteriorFrame(t, host, first.Page().Frames()[0], "A", 0, 0)
	pending := first.Successor()
	afterA := pending.Info()
	head, ok := pending.Bank().First("notes")
	if !ok || head != note || flowText(first.Page(), "notes") != "" || len(afterA.Activated) != 0 || len(afterA.Pending) != 0 ||
		!f.Owns(pending.data.fits["main"].continuation) {
		t.Fatal("deferral changed the note or lost the main cursor", afterA)
	}
	for range 2 {
		checkInteriorNoFit(t, r, pending, "t0")
		second := attempt(t, r, pending, "t1")
		checkInteriorFrame(t, host, second.Page().Frames()[0], "123", 3, 0)
		checkNote(second, "N")
		if !f.Owns(second.Successor().data.fits["main"].continuation) {
			t.Fatal("lost the installed program after the opening")
		}
		last := attempt(t, r, second.Successor(), "t0")
		checkInteriorFrame(t, host, last.Page().Frames()[0], "4B", 0, 3)
		checkNote(last, "")
		if !last.Successor().DocumentComplete() || !reflect.DeepEqual(afterA, pending.Info()) || r.fitters[root] != f {
			t.Fatal("retry changed the pending input or replaced the main program")
		}
	}
	report, err := r.PaginationSearch(t.Context(), initial)
	if err != nil || report.Outcome() != SearchComplete || !slices.Equal(sequenceNames(report.Selected()), []string{"t2", "t0"}) {
		t.Fatal("expected a two-page selection using both main frames on page one", report, err)
	}
	pages := report.Selected().Pages()
	selected := pages[0].Page().Frames()
	checkInteriorFrame(t, host, selected[0], "A", 0, 0)
	checkInteriorFrame(t, host, selected[1], "123", 3, 0)
	checkInteriorFrame(t, host, pages[1].Page().Frames()[0], "4B", 0, 3)
	checkNote(pages[0], "N")
	checkNote(pages[1], "")
	if !reflect.DeepEqual(before, initial.Info()) || b.prepared != 6 || r.fitters[root] != f {
		t.Fatal("search changed entry state, re-prepared content or replaced the main program")
	}
}

// Each section fragment in these trials includes at least one vertical edge.
func checkInteriorFrame(t *testing.T, host content.Box, frame PageFrame, want string, top, bottom float32) {
	t.Helper()
	height := 10*float32(len(want)) + top + bottom
	fragments := frame.Fragments()
	if len(fragments) != 1 || frame.Extent().H != height {
		t.Fatalf("frame for %q has %d fragments and height %g, want one at %g", want, len(fragments), frame.Extent().H, height)
	}
	var got string
	for _, part := range fragments[0].Paragraphs() {
		got += part.Output.(pagePayload).text
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	count := 0
	for _, box := range fragments[0].Containers() {
		if box.Box != host {
			continue
		}
		count++
		if box.First != (top > 0) || box.Last != (bottom > 0) || box.Paint.Background.A == 0 ||
			box.Edges.Border.Top+box.Edges.Padding.Top != top || box.Edges.Border.Bottom+box.Edges.Padding.Bottom != bottom {
			t.Fatalf("incorrect section edges or paint for %q: %+v", want, box)
		}
	}
	if count > 1 || (count == 1) != (top+bottom > 0) {
		t.Fatalf("unexpected section count %d for %q", count, want)
	}
}

func checkInteriorNoFit(t *testing.T, r *Pagination, pending State, id string) {
	t.Helper()
	before := pending.Info()
	out, err := r.PageAttempt(t.Context(), pending, id)
	if err != nil || out.Outcome() != NoFit || out.Candidate() != nil || !reflect.DeepEqual(before, pending.Info()) {
		t.Fatal("expected a non-consuming NoFit", id, out.Outcome(), err)
	}
}

func TestPageInteriorKeepSiblings(t *testing.T) {
	const section = `<section><p>1</p><p>2</p></section>`
	catalog := channelCatalog(t, []channelFrame{{"main", 100, 10}}, []channelFrame{{"main", 100, 20}})
	cfg := interiorPageConfig(t, section+section, catalog, new(pageBackend), nil, []layout.ParagraphKeep{{Start: 0, End: 2}})
	for _, order := range []string{"source", "reversed"} {
		t.Run(order, func(t *testing.T) {
			in := cfg
			in.Interiors = slices.Clone(cfg.Interiors)
			if order == "reversed" {
				slices.Reverse(in.Interiors)
			}
			r := structuredRun(t, in)
			first := attempt(t, r, r.InitialState(), "t0")
			second := attempt(t, r, first.Successor(), "t0")
			if pageText(first.Page()) != "1" || pageText(second.Page()) != "2" {
				t.Fatal("the first section must still split")
			}
			pending := second.Successor()
			checkInteriorNoFit(t, r, pending, "t0")
			last := attempt(t, r, pending, "t1")
			if pageText(last.Page()) != "12" || !last.Successor().DocumentComplete() {
				t.Fatal("failed to fit the second section intact")
			}
		})
	}
}

func TestPageInteriorKeepExhaustion(t *testing.T) {
	const body = `<p>A</p><section><p>1</p><p>23</p></section>`
	b := new(pageBackend)
	cfg := interiorPageConfig(t, body, nil, b, []layout.ParagraphKeep{{Start: 0, End: 2}})
	checkInteriorExhaustion(t, cfg, b, cfg.Prepared.Groups()[1].Group, "123")
}

func checkInteriorExhaustion(t *testing.T, cfg PaginationConfig, b *pageBackend, opening content.Box, want string) {
	t.Helper()
	short := []channelFrame{{"main", 100, 20}}
	almost := []channelFrame{{"main", 100, 29}}
	cfg.Catalog = channelCatalog(t, short, almost)
	// Both templates admit A. Neither can take the pending 30px pair.
	afterA := func(r *Pagination) State {
		t.Helper()
		first := attempt(t, r, r.InitialState(), "t0")
		if pageText(first.Page()) != "A" {
			t.Fatal("split the oversized opening")
		}
		pending := first.Successor()
		checkInteriorNoFit(t, r, pending, "t0")
		checkInteriorNoFit(t, r, pending, "t1")
		return pending
	}
	r := structuredRun(t, cfg)
	pending := afterA(r)
	report, err := r.PaginationSearch(t.Context(), pending)
	if err != nil || report.Outcome() != SearchInfeasible || report.Selected() != nil ||
		report.HeuristicTruncated() || report.Stats() != (SearchStats{Rounds: 1, Attempts: 2, NoFit: 2}) {
		t.Fatal("expected exhaustive failure in one round after A", report, err)
	}

	// From the span entry there are two paths through A. A narrow beam
	// discards one. A work limit or cancellation interrupts exploration.
	for _, tc := range []struct {
		name string
		want SearchOutcome
		err  error
	}{
		{"exhaustive", SearchInfeasible, nil},
		{"pruned", SearchHeuristicExhausted, nil},
		{"limited", SearchLimited, ErrLimit},
		{"cancelled", SearchCancelled, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := cfg
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch tc.want {
			case SearchHeuristicExhausted:
				in.BeamWidth = 1
			case SearchLimited:
				limits := DefaultWorkLimits()
				limits.SpanAttempts = 2
				in.Limits = &limits
			case SearchCancelled:
				b.before = func(req content.GroupFitRequest) error {
					if req.Group == opening {
						cancel()
					}
					return nil
				}
				defer func() { b.before = nil }()
			}
			run := structuredRun(t, in)
			initial := run.InitialState()
			before := initial.Info()
			result, err := run.Paginate(ctx, initial)
			report := result.LastSearch()
			if !errors.Is(err, tc.err) || report.Outcome() != tc.want || report.HeuristicTruncated() != (tc.want == SearchHeuristicExhausted) ||
				report.Selected() != nil || report.Incumbent() != nil || result.Complete() || len(result.Spans()) != 0 ||
				result.State() != initial || !reflect.DeepEqual(before, initial.Info()) {
				t.Fatalf("expected %v with the original span entry, got %+v, %v", tc.want, report, err)
			}
			if tc.want == SearchInfeasible && report.Stats() != (SearchStats{Rounds: 2, Attempts: 6, NoFit: 4}) {
				t.Fatal("expected both paths through A to be exhausted without pruning", report.Stats())
			}
		})
	}

	// Add a viable template before constructing the run. Both short trials
	// and the successful retry use the same pending checkpoint in this run.
	cfg.Catalog = channelCatalog(t, short, almost, []channelFrame{{"main", 100, 30}})
	mixed := structuredRun(t, cfg)
	retry := afterA(mixed)
	fit := attempt(t, mixed, retry, "t2")
	if fit.Origin() != retry || fit.Page().Number() != 2 || pageText(fit.Page()) != want || !fit.Successor().DocumentComplete() {
		t.Fatal("failed to retry the unchanged opening at its exact height")
	}
	report, err = mixed.PaginationSearch(t.Context(), retry)
	if err != nil || report.Outcome() != SearchComplete || !slices.Equal(sequenceNames(report.Selected()), []string{"t2"}) {
		t.Fatal("search missed the viable receiver", report, err)
	}
	selected := report.Selected().Pages()[0]
	if selected.Origin() != retry || selected.Page().Number() != 2 || pageText(selected.Page()) != want ||
		!selected.Successor().DocumentComplete() {
		t.Fatal("search changed the retry state, opening or page number")
	}
}

func TestPageInteriorKeepLaterSpan(t *testing.T) {
	const body = `<p>A</p><section style="break-before:page"><p>1</p><p>23</p></section>`
	cfg := interiorPageConfig(t, body, channelCatalog(t, []channelFrame{{"main", 100, 29}}), new(pageBackend),
		[]layout.ParagraphKeep{{Start: 0, End: 2}})
	checkInteriorLaterSpan(t, cfg)
}

func checkInteriorLaterSpan(t *testing.T, cfg PaginationConfig) {
	t.Helper()
	r := structuredRun(t, cfg)
	result, err := r.Paginate(t.Context(), r.InitialState())
	if err != nil || result.Complete() || len(result.Spans()) != 1 || result.LastSearch().Outcome() != SearchInfeasible ||
		result.LastSearch().Selected() != nil {
		t.Fatal("expected a selected first span and an infeasible second span", result, err)
	}
	first := result.Spans()[0].Selected()
	pending := result.State()
	f := r.fitters[cfg.Plan.Document().Residual().Root]
	entry, err := r.AdvanceSpan(first.FinalState())
	if err != nil || len(first.Pages()) != 1 || pageText(first.Pages()[0].Page()) != "A" ||
		pending.Info().Span != 2 || pending.Info().NextPage != 2 || !reflect.DeepEqual(pending.Info(), entry.Info()) ||
		!f.Owns(pending.data.fits["main"].continuation) {
		t.Fatal("lost the first page or its continuation into span two", err)
	}
	retry, err := r.Paginate(t.Context(), pending)
	if err != nil || retry.LastSearch().Outcome() != SearchInfeasible || retry.State() != pending || len(retry.Spans()) != 0 {
		t.Fatal("retry must neither repeat A nor consume the opening", retry, err)
	}
}
