package pagelayout_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/warningtest"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func warningRun(t *testing.T, cfg pagelayout.PaginationConfig) *pagelayout.Pagination {
	t.Helper()
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func TestStructuredAlongsideFixedAndResponsive(t *testing.T) {
	w := warningtest.New(t)
	panel, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	paragraph := func(s string) content.StructuredParagraph {
		return content.StructuredParagraph{Text: content.TextRequest{
			Text: s, Style: textstyle.Initial(), Origin: content.GeneratedOrigin{Name: "warning"},
		}}
	}
	structure, err := content.NewStructure(
		content.ParagraphGroup{Paragraphs: []content.StructuredParagraph{paragraph("H"), paragraph("1")}, KeepTogether: true},
		content.ParagraphGroup{Paragraphs: []content.StructuredParagraph{paragraph("2")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	opts := w.Options()
	opts.ResolveBox = func(src content.SourceInfo) (layout.Box, bool, error) {
		return panel, src.Name == "aside", nil
	}
	opts.ResolveStructure = func(src content.SourceInfo) (content.Structure, bool, error) {
		return structure, src.Name == "section", nil
	}
	const source = `<body style="margin:0"><aside></aside>` + warningtest.Host + `<section></section></body>`
	doc, err := content.Load(strings.NewReader(source), opts)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, &w.Backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	// 10px fixed panel + 50px responsive warning + 20px kept pair.
	catalog, err := template.Load(strings.NewReader(`<body><template data-type="page" id="mixed"><div style="width:300px;height:300px">
		<div style="position:fixed;flow-from:main;left:0;top:0;width:214px;height:80px"></div></div></template></body>`), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r := warningRun(t, pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: session,
		Fitter: &w.Backend, Containers: w, Policy: &pagelayout.LossPolicy{Page: 1}})
	out, err := r.Paginate(t.Context(), r.InitialState())
	if err != nil || !out.Complete() || len(out.Spans()) != 1 {
		t.Fatal(out, err)
	}
	pages := out.Spans()[0].Selected().Pages()
	if len(pages) != 2 || warningtest.Order(pages[0].Page()) != "WWH1" || warningtest.Order(pages[1].Page()) != "2" {
		t.Fatal("wrong selection", pages)
	}
	children := pages[0].Page().Frames()[0].Fragments()[0].SelectedRoot().Children()
	if len(children) != 3 || children[0].Interior() != panel || !slices.Contains(w.Outputs, children[1].Interior()) ||
		children[2].Interior().Valid() || len(children[2].Children()) != 2 {
		t.Fatal("fixed or responsive interior changed, or ordinary paragraph owners missing")
	}
}

func TestResponsiveWarningCompetition(t *testing.T) {
	for _, tc := range []struct{ first, next warningtest.Page }{
		{warningtest.Page{ID: "narrow", Width: 134, Height: 79}, warningtest.Page{ID: "wide", Width: 214, Height: 70}},
		{warningtest.Page{ID: "wide", Width: 214, Height: 59}, warningtest.Page{ID: "narrow", Width: 134, Height: 90}},
	} {
		t.Run(tc.first.ID, func(t *testing.T) {
			w := warningtest.New(t)
			run := warningRun(t, w.Config(t, warningtest.Story, tc.first, tc.next))
			input := run.InitialState()
			attempt := func(s pagelayout.State, id, want string) *pagelayout.Candidate {
				t.Helper()
				a, err := run.PageAttempt(t.Context(), s, id)
				if err != nil || a.Outcome() != pagelayout.Constructed || warningtest.Order(a.Candidate().Page()) != want {
					t.Fatal(id, a, err)
				}
				return a.Candidate()
			}
			for _, reverse := range []bool{false, true} {
				if reverse {
					attempt(input, tc.next.ID, "AWB")
				}
				afterA := attempt(input, tc.first.ID, "A").Successor()
				heads := afterA.Info().Heads
				if len(heads) != 1 || !heads[0].HasContinuation || !heads[0].Position.Valid() || afterA.SpanComplete() {
					t.Fatal(heads)
				}
				if !reverse {
					attempt(input, tc.next.ID, "AWB")
				}
				resumed := attempt(afterA, tc.next.ID, "WB")
				if !resumed.Successor().SpanComplete() {
					t.Fatal("incomplete continuation")
				}
				result, err := run.Paginate(t.Context(), input)
				if err != nil || !result.Complete() || len(result.Spans()) != 1 {
					t.Fatal(result, err)
				}
				pages := result.Spans()[0].Selected().Pages()
				if len(pages) != 1 || pages[0].Template() != tc.next.ID {
					t.Fatal(pages)
				}
				if warningtest.Order(pages[0].Page()) != "AWB" {
					t.Fatal("unexpected winning page")
				}
			}
		})
	}
}

// Keep both real paragraph payloads but conceal their extents. A 16 px frame
// could hold the two claimed pixels and the wrapper edges, but painting the
// detached paragraphs would overrun it.
func TestResponsiveWarningDetachedGeometry(t *testing.T) {
	w := warningtest.New(t)
	corrupt := true
	cfg := w.Config(t, warningtest.Host,
		warningtest.Page{ID: "short", Width: 214, Height: 16},
		warningtest.Page{ID: "exact", Width: 214, Height: 50})
	cfg.Containers = w.Alter(func(b layout.Box) (layout.Box, error) {
		if !corrupt {
			return b, nil
		}
		return warningtest.StripGeometry(b)
	})
	run := warningRun(t, cfg)
	input := run.InitialState()
	a, err := run.PageAttempt(t.Context(), input, "short")
	var detail *layout.ExtensionError
	if !errors.Is(err, content.ErrUnsupportedBox) || !errors.As(err, &detail) || detail.Capability != w.Block.Capability() || a.Candidate() != nil {
		t.Fatalf("malformed trial published a candidate or lost its cause: %v, %v", a, err)
	}
	corrupt = false
	a, err = run.PageAttempt(t.Context(), input, "short")
	if err != nil || a.Outcome() != pagelayout.NoFit || a.Candidate() != nil {
		t.Fatal(a, err)
	}
	a, err = run.PageAttempt(t.Context(), input, "exact")
	if err != nil || a.Candidate() == nil || warningtest.Order(a.Candidate().Page()) != "W" {
		t.Fatal(a, err)
	}
}

func TestResponsiveWarningEmptySpans(t *testing.T) {
	w := warningtest.New(t)
	const story = `<body><section></section><section style="break-before:page"><div></div></section><section style="break-before:page"></section></body>`
	run := warningRun(t, w.Config(t, story, warningtest.Page{ID: "wide", Width: 200, Height: 36}))
	report, err := run.PaginationSearch(t.Context(), run.InitialState())
	if err != nil || report.Outcome() != pagelayout.SearchComplete || len(report.Selected().Pages()) != 0 || len(w.Calls) != 0 {
		t.Fatal(report, err, w.Calls)
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 3 {
		t.Fatal(result, err)
	}
	for i, span := range result.Spans() {
		pages := span.Selected().Pages()
		if i == 1 {
			if len(pages) != 1 || warningtest.Order(pages[0].Page()) != "W" || pages[0].Page().Number() != 1 {
				t.Fatal(pages)
			}
		} else if len(pages) != 0 {
			t.Fatal("blank page", pages)
		}
	}
}

func TestResponsiveWarningChangedWidthExact(t *testing.T) {
	for _, tc := range []struct{ first, next warningtest.Page }{
		{warningtest.Page{ID: "narrow", Width: 134, Height: 79}, warningtest.Page{ID: "wide", Width: 214, Height: 60}},
		{warningtest.Page{ID: "wide", Width: 214, Height: 59}, warningtest.Page{ID: "narrow", Width: 134, Height: 80}},
	} {
		w := warningtest.New(t)
		run := warningRun(t, w.Config(t, warningtest.Story, tc.first, tc.next))
		a, err := run.PageAttempt(t.Context(), run.InitialState(), tc.first.ID)
		if err != nil || a.Candidate() == nil || warningtest.Order(a.Candidate().Page()) != "A" {
			t.Fatal(a, err)
		}
		afterA := a.Candidate().Successor()
		head := afterA.Info().Heads[0]
		pos := head.Position.Info()
		if info, ok := pos.Box.Info(); !ok || info.Kind != layout.BoxCustom || pos.Edge != layout.BoundaryBefore || !head.HasContinuation {
			t.Fatal(pos, info.Kind)
		}
		w.Calls = nil
		b, err := run.PageAttempt(t.Context(), afterA, tc.next.ID)
		if err != nil || b.Candidate() == nil || warningtest.Order(b.Candidate().Page()) != "WB" || !b.Candidate().Successor().DocumentComplete() {
			t.Fatal(b, err)
		}
		if !slices.Contains(w.Calls, warningtest.Call{Key: w.Block.Capability(), Op: "compose", Width: float32(tc.next.Width - 14)}) {
			t.Fatal(w.Calls)
		}
	}
}

func TestResponsiveWarningImpossible(t *testing.T) {
	w := warningtest.New(t)
	run := warningRun(t, w.Config(t, warningtest.Host, warningtest.Page{ID: "test", Width: 134, Height: 69}))
	input := run.InitialState()
	a, err := run.PageAttempt(t.Context(), input, "test")
	if err != nil || a.Outcome() != pagelayout.NoFit || a.Candidate() != nil {
		t.Fatal(a, err)
	}
	result, err := run.Paginate(t.Context(), input)
	if err != nil || result.Complete() || len(result.Spans()) != 0 || result.LastSearch().Outcome() != pagelayout.SearchInfeasible || result.State().Info().NextPage != 1 {
		t.Fatal(result, err)
	}
}
