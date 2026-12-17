package paint_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/warningtest"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

func TestResponsiveWarningReplayAcrossWidths(t *testing.T) {
	for _, tc := range []struct{ first, next warningtest.Page }{
		{warningtest.Page{ID: "narrow", Width: 134, Height: 79}, warningtest.Page{ID: "wide", Width: 214, Height: 60}},
		{warningtest.Page{ID: "wide", Width: 214, Height: 59}, warningtest.Page{ID: "narrow", Width: 134, Height: 80}},
	} {
		t.Run(tc.first.ID, func(t *testing.T) {
			w := warningtest.New(t)
			cfg := w.Config(t, warningtest.Story, tc.first, tc.next)
			cfg.Eligible = func(s pagelayout.State, page *template.Template) (bool, error) {
				if s.Info().NextPage == 1 {
					return page.ID() == tc.first.ID, nil
				}
				return page.ID() == tc.next.ID, nil
			}
			verifyWarningReplay(t, w, cfg, []string{"A", "WB"}, tc.next.Width)
		})
	}
}

func verifyWarningReplay(t *testing.T, w *warningtest.Formatter, cfg pagelayout.PaginationConfig, orders []string, width int) {
	t.Helper()
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 1 {
		t.Fatal(result, err)
	}
	seq := result.Spans()[0].Selected()
	pages := seq.Pages()
	if len(pages) != len(orders) {
		t.Fatal(len(pages), orders)
	}
	var selected content.SelectedBox
	var warningNumber uint64
	for i, page := range pages {
		if page.Page().Number() != uint64(i+1) || warningtest.Order(page.Page()) != orders[i] {
			t.Fatal(i, orders[i])
		}
		for _, frame := range page.Page().Frames() {
			for _, f := range frame.Fragments() {
				for _, c := range f.Containers() {
					info, _ := c.Box.Info()
					if info.Kind != layout.BoxCustom {
						continue
					}
					node, ok := f.Selected(c.Box)
					if !ok || selected.Valid() || !c.First || !c.Last || len(node.Children()) != 0 || !strings.Contains(orders[i], "W") {
						t.Fatal("unexpected warning selection", i, c)
					}
					selected = node
					warningNumber = page.Page().Number()
				}
			}
		}
	}
	box := selected.Interior()
	lines := uint64(2)
	if width == 134 {
		lines = 4
	}
	info, ok := box.Info()
	if !ok || !slices.Contains(w.Outputs, box) || box.Fragmentation().Valid() || info.Width != float32(width-14) || info.Height != float32(16+10*lines) {
		t.Fatal("lost selected formatter output", info)
	}
	for i, page := range pages {
		if strings.Contains(orders[i], "W") {
			continue
		}
		for _, frame := range page.Page().Frames() {
			for _, f := range frame.Fragments() {
				if node, ok := f.Selected(selected.Box()); ok || node.Interior().Valid() {
					t.Fatal("warning exposed outside its selected page", i)
				}
			}
		}
	}
	// Refit the same source at the other width before releasing all sessions.
	trialWidth := float32(134)
	if width == 134 {
		trialWidth = 214
	}
	f, err := content.NewFitter(cfg.Prepared, cfg.Session, cfg.Prepared.Document().Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := content.Fit(t.Context(), cfg.Prepared, cfg.Session, f, content.FitRequest{Width: trialWidth, Complete: true, Containers: w}, cfg.Fitter)
	if err != nil || len(choices) != 1 {
		t.Fatal(choices, err)
	}
	other, ok := choices[0].Fragment().Selected(selected.Box())
	changed, valid := other.Interior().Info()
	if !ok || !valid || changed.Width != trialWidth-14 || other.Interior() == box || selected.Interior() != box {
		t.Fatal("trial replaced winning geometry", changed)
	}
	if err := cfg.Session.Close(); err != nil {
		t.Fatal(err)
	}
	w.Close(t)
	calls, fits, measures := len(w.Calls), w.Fits, w.Measures
	fail := errors.New("body paint failed")
	for _, cause := range []error{nil, fail, nil} {
		report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
			return walkWarningPage(t, page, orders[page.Number()-1], float32(width), lines, cause)
		})
		if cause == nil {
			if err != nil || !report.Complete() || len(report.CompletedPages()) != len(orders) {
				t.Fatal(report, err)
			}
		} else {
			var detail *paint.Error
			if !errors.Is(err, fail) || !errors.Is(err, pagelayout.ErrDelivery) || !errors.As(err, &detail) || detail.Page != warningNumber || !detail.Paragraph.Valid() {
				t.Fatal("missing paint failure context", err)
			}
			if report.FailedPage() != warningNumber || report.Complete() || uint64(len(report.CompletedPages())) != warningNumber-1 {
				t.Fatal(report, err)
			}
		}
		if selected.Interior() != box || len(w.Calls) != calls || w.Fits != fits || w.Measures != measures {
			t.Fatal("replay changed selection or invoked a service")
		}
	}
}
