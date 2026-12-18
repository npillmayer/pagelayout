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
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// Each 50px of inner width fits one byte per 10px line. Only H and 12
// travel together. The final paragraph can resume at a different width.
func structuredPageConfig(t *testing.T, source string, catalog *template.Catalog, backend *pageBackend) PaginationConfig {
	t.Helper()
	style := textstyle.Initial()
	style.Hyphens = "none"
	paragraph := func(text string) content.StructuredParagraph {
		return content.StructuredParagraph{Text: content.TextRequest{
			Text: text, Style: style, Origin: content.GeneratedOrigin{Name: "warning"},
		}}
	}
	warning, err := content.NewStructure(
		content.ParagraphGroup{Paragraphs: []content.StructuredParagraph{paragraph("H"), paragraph("12")}, KeepTogether: true},
		content.ParagraphGroup{Paragraphs: []content.StructuredParagraph{paragraph("34"), paragraph("abcdefgh")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{
		ResolveStructure: func(src content.SourceInfo) (content.Structure, bool, error) {
			return warning, src.Name == "section" || src.Name == "body" && len(src.Children) == 0, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: session, Fitter: backend, Policy: &LossPolicy{Page: 1}}
}

func structuredRun(t *testing.T, cfg PaginationConfig) *Pagination {
	t.Helper()
	r, err := NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStructuredPageTrials(t *testing.T) {
	const source = `<body style="margin:0"><p style="margin:0">A</p><section style="border:1px solid red"></section><p style="margin:0">B</p></body>`
	b := &pageBackend{widthDependent: true}
	cfg := structuredPageConfig(t, source, channelCatalog(t,
		[]channelFrame{{"main", 52, 61}}, []channelFrame{{"main", 102, 61}},
		[]channelFrame{{"main", 102, 30}}), b)
	r := structuredRun(t, cfg)
	initial := r.InitialState()
	before := initial.Info()
	p3 := cfg.Prepared.Groups()[4].Group
	// Cancel during an actual trial, after the heading and kept body have
	// already been explored. The original state must still be usable.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.before = func(req content.GroupFitRequest) error {
		if req.Group == p3 {
			cancel()
		}
		return nil
	}
	if out, err := r.PageAttempt(ctx, initial, "t1"); !errors.Is(err, context.Canceled) || out.Candidate() != nil {
		t.Fatal("cancelled trial produced output", err)
	}
	b.before = nil
	short := attempt(t, r, initial, "t2")
	if pageText(short.Page()) != "A" || pageText(attempt(t, r, short.Successor(), "t1").Page()) != "H1234abcdef" {
		t.Fatal("a frame with no room for the pair consumed part of the warning")
	}
	var retained *Page
	for _, order := range [][]string{{"t0", "t1"}, {"t1", "t0"}} {
		var wide *Candidate
		for _, id := range order {
			c := attempt(t, r, initial, id)
			want := "AH1234"
			if id == "t1" {
				want += "abcd"
				wide = c
			}
			if got := pageText(c.Page()); got != want {
				t.Fatalf("%s: got %q, want %q", id, got, want)
			}
		}
		retained = wide.Page()
		state := wide.Successor()
		pos := state.Info().Heads[0].Position
		if !pos.IsText() || pos.Info().Group != p3 || pos.Info().Offset != 4 {
			t.Fatal("wrong P3 checkpoint", pos.Info())
		}
		root := cfg.Prepared.Document().Residual().Root
		cursor := state.data.fits["main"].continuation
		other, err := content.NewFitter(cfg.Prepared, cfg.Session, root)
		if err != nil || !r.fitters[root].Owns(cursor) || other.Owns(cursor) {
			t.Fatal("continuation lost its program identity", err)
		}
		for _, id := range order {
			wantWidth, wantLines := float32(50), uint64(4)
			if id == "t1" {
				wantWidth, wantLines = 100, 2
			}
			resumed := false
			b.before = func(req content.GroupFitRequest) error {
				if req.Group == p3 {
					cp, ok := req.Checkpoint.(pagePayload)
					if !ok || cp.text != "abcd" || cp.end != 4 || req.From.Offset != 4 || req.Width != wantWidth {
						t.Fatal("missing exact P3 checkpoint or new width", req)
					}
					resumed = true
				}
				return nil
			}
			c := attempt(t, r, state, id)
			b.before = nil
			fragment := c.Page().Frames()[0].Fragments()[0]
			tail := fragment.Paragraphs()[0]
			if !resumed || !c.Successor().SpanComplete() || pageText(c.Page()) != "efghB" ||
				tail.Group != p3 || tail.From.Offset != 4 || tail.To.Offset != 8 || tail.Output.(pagePayload).lines != wantLines {
				t.Fatal("incorrect suffix", id, tail)
			}
			// The wrapper has already opened on the selected first page.
			var closed bool
			for _, box := range fragment.Containers() {
				info, _ := box.Box.Info()
				if info.Source == cfg.Prepared.Groups()[4].Source {
					closed = !box.First && box.Last && box.Edges.Border.Top == 0 && box.Edges.Border.Bottom == 1
				}
			}
			if !closed || pageText(retained) != "AH1234abcd" {
				t.Fatal("lost open host or changed earlier selection")
			}
		}
	}
	report, err := r.PaginationSearch(t.Context(), initial)
	if err != nil || report.Outcome() != SearchComplete || !slices.Equal(sequenceNames(report.Selected()), []string{"t0", "t1"}) {
		t.Fatal("template competition", sequenceNames(report.Selected()), err)
	}
	pages := report.Selected().Pages()
	if pageText(pages[0].Page()) != "AH1234" || pageText(pages[1].Page()) != "abcdefghB" ||
		!reflect.DeepEqual(before, initial.Info()) || b.prepared != 6 || pageText(retained) != "AH1234abcd" {
		t.Fatal("discarded work changed selected text, preparation or input")
	}
}

func TestStructuredKeepExhaustion(t *testing.T) {
	// Both templates admit A. Neither can ever fit the pending pair.
	cfg := structuredPageConfig(t, `<body style="margin:0"><p style="margin:0">A</p><section></section></body>`,
		channelCatalog(t, []channelFrame{{"main", 50, 20}}, []channelFrame{{"main", 100, 19}}), &pageBackend{widthDependent: true})
	r := structuredRun(t, cfg)
	first := attempt(t, r, r.InitialState(), "t0")
	if pageText(first.Page()) != "A" {
		t.Fatal("oversized keep split")
	}
	for _, id := range cfg.Catalog.IDs() {
		out, err := r.PageAttempt(t.Context(), first.Successor(), id)
		if err != nil || out.Outcome() != NoFit || out.Candidate() != nil {
			t.Fatal("empty page offered", id, err)
		}
	}
	for _, tc := range []struct {
		beam  int
		limit uint64
		want  SearchOutcome
	}{
		{32, 100, SearchInfeasible},
		{1, 100, SearchHeuristicExhausted},
		{32, 1, SearchLimited},
	} {
		limits := DefaultWorkLimits()
		limits.SpanAttempts = tc.limit
		cfg.BeamWidth, cfg.Limits = tc.beam, &limits
		run := structuredRun(t, cfg)
		initial := run.InitialState()
		report, err := run.PaginationSearch(t.Context(), initial)
		if report.Outcome() != tc.want || report.Selected() != nil || report.HeuristicTruncated() != (tc.beam == 1) ||
			(tc.want == SearchLimited && !errors.Is(err, ErrLimit)) || (tc.want != SearchLimited && err != nil) || initial.Info().NextPage != 1 {
			t.Fatal(tc, report, err)
		}
	}
}

func TestStructuredForcedBreak(t *testing.T) {
	for _, tc := range []struct{ name, markup string }{
		{"section", `<section style="break-before:page"></section>`},
		{"div", `<div style="break-before:page"><section></section></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := structuredPageConfig(t, `<body style="margin:0"><p style="margin:0">A</p>`+tc.markup,
				channelCatalog(t, []channelFrame{{"main", 100, 200}}), &pageBackend{})
			boundaries := cfg.Plan.Boundaries()
			if len(cfg.Plan.Spans()) != 2 || len(boundaries) != 2 || !boundaries[1].Terminal || len(boundaries[0].Sources) != 1 {
				t.Fatal("expected one forced break", boundaries)
			}
			pos := boundaries[0].Position
			box, _ := pos.Info().Box.Info()
			src, ok := cfg.Prepared.Document().NodeSource(box.Source.NodeID)
			if !ok || src.Name != tc.name || box.Kind != layout.BoxBlock || box.Generated.Valid() ||
				pos.IsText() || pos.Info().Edge != layout.BoundaryBefore || boundaries[0].Sources[0] != src.Source {
				t.Fatal("expected ordinary block boundary", pos.Info())
			}
			r := structuredRun(t, cfg)
			result, err := r.Paginate(t.Context(), r.InitialState())
			if err != nil || !result.Complete() || len(result.Spans()) != 2 {
				t.Fatal("forced break failed", err)
			}
			for i, span := range result.Spans() {
				pages := span.Selected().Pages()
				if len(pages) != 1 || pageText(pages[0].Page()) != []string{"A", "H1234abcdefgh"}[i] {
					t.Fatal("wrong forced break", i)
				}
			}
		})
	}
}

func TestStructuredAnchorActivation(t *testing.T) {
	const empty = `<a href="#n" data-flow-anchor></a>`
	const host = `<section></section>`
	for _, tc := range []struct {
		name, markup string
		affinity     content.EventAffinity
		page         int
	}{
		{"enclosing", `<a href="#n" data-flow-anchor style="display:block">` + host + `</a>`, content.AffinityVisible, 1},
		{"before", empty + host, content.AffinityFollowing, 1},
		{"after", host + empty, content.AffinityPreceding, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := structuredPageConfig(t, `<body style="margin:0">`+tc.markup+`<aside id="n" style="flow-into:notes">N</aside>`,
				channelCatalog(t, []channelFrame{{"main", 50, 30}, {"notes", 50, 10}}), &pageBackend{})
			anchors := cfg.Plan.Anchors()
			if len(anchors) != 1 || anchors[0].Affinity != tc.affinity {
				t.Fatal("wrong attachment", anchors)
			}
			anchor := anchors[0]
			switch tc.affinity {
			case content.AffinityVisible:
				if !anchor.Position.IsText() || len(anchor.Coverage) != 4 {
					t.Fatal("expected coverage of all four paragraphs", anchor)
				}
			case content.AffinityFollowing, content.AffinityPreceding:
				edge := layout.BoundaryBefore
				if tc.affinity == content.AffinityPreceding {
					edge = layout.BoundaryAfter
				}
				pos := anchor.Position.Info()
				info, _ := pos.Box.Info()
				src, _ := cfg.Prepared.Document().NodeSource(info.Source.NodeID)
				if anchor.Position.IsText() || pos.Edge != edge || src.Name != "section" {
					t.Fatal("empty anchor missed the host edge", pos)
				}
			}
			r := structuredRun(t, cfg)
			state := r.InitialState()
			for i, want := range []string{"H12", "34a", "bcd", "efg", "h"} {
				c := attempt(t, r, state, "t0")
				state = c.Successor()
				note := ""
				if i+1 == tc.page {
					note = "N"
				}
				if flowText(c.Page(), "main") != want || flowText(c.Page(), "notes") != note ||
					(len(state.Info().Activated) == 1) != (i+1 >= tc.page) {
					t.Fatalf("page %d: main %q, notes %q, state %+v", i+1, flowText(c.Page(), "main"), flowText(c.Page(), "notes"), state.Info())
				}
			}
			if !state.SpanComplete() {
				t.Fatal("unconsumed material", state.Info())
			}
		})
	}
}

func TestStructuredDynamicHeightProfile(t *testing.T) {
	dynamic := fc05Catalog(t, fc06Fixture(t, "newly-reachable"))
	for _, source := range []string{
		`<body style="margin:0"><p style="margin:0"><a href="#n" data-flow-anchor>A</a></p><section></section><aside id="n" style="flow-into:notes">N</aside>`,
		`<body style="margin:0"></body>`,
	} {
		b := new(pageBackend)
		cfg := structuredPageConfig(t, source, dynamic, b)
		r := structuredRun(t, cfg)
		// A body host cannot contain a secondary branch. Also check the
		// material gate independently of that receiver-count rejection.
		m := constrainedEnumeration{ctx: t.Context(), r: r}
		if err := m.validateMaterial(cfg.Prepared.Document(), cfg.Plan.Branches()[0]); !errors.Is(err, ErrUnsupported) {
			t.Fatal("structured descendants treated as flat authored paragraphs", err)
		}
		out, err := r.PageAttempt(t.Context(), r.InitialState(), "dynamic")
		if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || b.calls != 0 {
			t.Fatal("dynamic trial reached the fitter", err)
		}
	}
}
