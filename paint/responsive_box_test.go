package paint_test

import (
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/warningtest"
	"github.com/npillmayer/pagelayout/paint"
)

// For the fixed control, bind each finished result through
// ResolveBox. The narrow control deliberately reuses the wide allocation.
func TestFixedWarningPaginationAndPaint(t *testing.T) {
	w := warningtest.New(t)
	finish := func(width float32) layout.Box {
		b, err := w.ComposeContainer(t.Context(), w.Block.Capability(), layout.ContainerRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	wide, narrow := finish(200), finish(120)
	w.Close(t)
	for _, tc := range []struct {
		name          string
		box           layout.Box
		width, height int
		lines         uint64
	}{
		{"wide", wide, 214, 70, 2},
		{"narrow", narrow, 134, 90, 4},
		{"wide_in_narrow_frame", wide, 134, 90, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.Calls = nil
			source := warningtest.Story
			if tc.lines == 0 {
				source = warningtest.Host
			}
			cfg := w.FixedConfig(t, source, tc.box, warningtest.Page{ID: "test", Width: tc.width, Height: tc.height})
			run, err := pagelayout.NewPagination(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if tc.lines == 0 {
				attempt, err := run.PageAttempt(t.Context(), run.InitialState(), "test")
				if err != nil || attempt.Outcome() != pagelayout.NoFit || len(w.Calls) != 0 {
					t.Fatal(attempt.Outcome(), w.Calls, err)
				}
				return
			}
			result, err := run.Paginate(t.Context(), run.InitialState())
			if err != nil || !result.Complete() || len(result.Spans()) != 1 {
				t.Fatal(result, err)
			}
			if err := cfg.Session.Close(); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				report, err := result.Spans()[0].Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
					checkWarningPage(t, page, float32(tc.width), tc.lines)
					return nil
				})
				if err != nil || !report.Complete() || len(result.Spans()[0].Selected().Pages()) != 1 || len(w.Calls) != 0 {
					t.Fatal(report, w.Calls, err)
				}
			}
		})
	}
}

func checkWarningPage(t *testing.T, page *pagelayout.Page, width float32, lines uint64) {
	t.Helper()
	if err := walkWarningPage(t, page, "AWB", width, lines, nil); err != nil {
		t.Fatal(err)
	}
}

func walkWarningPage(t *testing.T, page *pagelayout.Page, order string, width float32, lines uint64, failBody error) error {
	t.Helper()
	type paragraph struct {
		text  string
		lines uint64
		x, y  float32
	}
	var want []paragraph
	var wantWrappers []layout.Rect
	y := float32(23)
	for _, part := range order {
		switch part {
		case 'A', 'B':
			want = append(want, paragraph{string(part), 1, 13, y})
			y += 10
		case 'W':
			height := float32(30 + 10*lines)
			wantWrappers = append(wantWrappers, layout.Rect{X: 13, Y: y, W: width, H: height})
			want = append(want, paragraph{warningtest.Heading, 1, 20, y + 7}, paragraph{warningtest.Body, lines, 20, y + 23})
			y += height
		}
	}
	var got []paragraph
	var wrappers []layout.Rect
	d := quiet()
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		if info, _ := c.Box.Info(); info.Kind == layout.BoxCustom {
			wrappers = append(wrappers, r)
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, enter func(content.Box) error) error {
		out := p.Info.Output.(warningtest.Output)
		if out.Text == warningtest.Body && failBody != nil {
			return failBody
		}
		got = append(got, paragraph{out.Text, out.Lines, p.PageX, p.PageY})
		return enterAll(p, enter)
	})
	if err != nil {
		return err
	}
	if !slices.Equal(got, want) || !slices.Equal(wrappers, wantWrappers) {
		t.Fatalf("paragraphs %+v, want %+v, wrappers %+v, want %+v", got, want, wrappers, wantWrappers)
	}
	return nil
}
