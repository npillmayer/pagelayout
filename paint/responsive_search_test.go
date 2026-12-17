package paint_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/internal/warningtest"
)

func TestResponsiveWarningSearch(t *testing.T) {
	for _, tc := range []struct {
		name, story   string
		width, height int
		want          string
	}{
		{"wide", warningtest.Story, 214, 70, "AWB"},
		{"narrow", warningtest.Story, 134, 90, "AWB"},
		{"exact", warningtest.Story, 214, 60, "AW/B"},
		{"short", warningtest.Story, 214, 59, "A/W/B"},
		{"alone", warningtest.Host, 134, 70, "W"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := warningtest.New(t)
			cfg := w.Config(t, tc.story, warningtest.Page{ID: "test", Width: tc.width, Height: tc.height})
			verifyWarningReplay(t, w, cfg, strings.Split(tc.want, "/"), tc.width)
		})
	}
}

func TestResponsiveWarningAttemptFailure(t *testing.T) {
	w := warningtest.New(t)
	var fail error
	cfg := w.Config(t, warningtest.Story, warningtest.Page{ID: "wide", Width: 214, Height: 70})
	cfg.Containers = w.Alter(func(b layout.Box) (layout.Box, error) { return b, fail })
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	input := run.InitialState()
	ok, err := run.PageAttempt(t.Context(), input, "wide")
	if err != nil || ok.Candidate() == nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, cause error) {
		t.Helper()
		a, err := run.PageAttempt(ctx, input, "wide")
		if !errors.Is(err, cause) || a.Outcome() != 0 || a.Candidate() != nil {
			t.Fatal(a, err)
		}
	}
	fail = errors.New("formatter failed")
	check(t.Context(), fail)
	fail = nil
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check(ctx, context.Canceled)
	check(layout.WithWorkLimit(t.Context(), 1), pagelayout.ErrLimit)
	retry, err := run.PageAttempt(t.Context(), input, "wide")
	if err != nil || retry.Candidate() == nil {
		t.Fatal(err)
	}
	checkWarningPage(t, ok.Candidate().Page(), 214, 2)
	checkWarningPage(t, retry.Candidate().Page(), 214, 2)
}

// Verify that refitting and closing services preserve the winning geometry
// even when the losing template was also tried from the same state.
func TestResponsiveWarningReplayWinner(t *testing.T) {
	for _, tc := range []struct{ first, next warningtest.Page }{
		{warningtest.Page{ID: "narrow", Width: 134, Height: 79}, warningtest.Page{ID: "wide", Width: 214, Height: 70}},
		{warningtest.Page{ID: "wide", Width: 214, Height: 59}, warningtest.Page{ID: "narrow", Width: 134, Height: 90}},
	} {
		t.Run(tc.next.ID, func(t *testing.T) {
			w := warningtest.New(t)
			cfg := w.Config(t, warningtest.Story, tc.first, tc.next)
			verifyWarningReplay(t, w, cfg, []string{"AWB"}, tc.next.Width)
		})
	}
}
