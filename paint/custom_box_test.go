package paint_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
)

type chartImage string

func (v chartImage) Clone() layout.FitPayload { return v }

// The client chooses which element hosts the image. Its outer style comes
// from the document, while the 40 x 20 interior has its own fixed allocation.
func resolveChart(src content.SourceInfo) (layout.Box, bool, error) {
	for _, attr := range src.Attributes {
		if attr.Key == "id" && attr.Val == "chart" {
			box, err := content.NewImageBox(content.ImageSpec{
				Name: "chart", Width: 40, Height: 20, Output: chartImage("sales"),
			})
			return box, true, err
		}
	}
	return layout.Box{}, false, nil
}

// The wrapper is visited in the decoration phase. Only the image callback
// establishes that the interior reached the page in the right reading order.
type chartPage struct {
	content  string
	wrappers []layout.Rect
	images   []layout.Rect
}

func TestCustomBoxPaginationAndPaint(t *testing.T) {
	const (
		a      = `<p style="margin:0">A</p>`
		b      = `<p style="margin:0">B</p>`
		chart  = `<div id="chart"></div>`
		padded = `<div id="chart" style="padding-left:4px;padding-top:3px"></div>`
		story  = a + chart + b
	)
	// The frame starts at (10,20). Its 1px border and 2px padding put the
	// content origin at (13,23). Each one-letter paragraph consumes 10px.
	withChart := func(text string, y float32) chartPage {
		return chartPage{
			content:  text,
			wrappers: []layout.Rect{{X: 13, Y: y, W: 100, H: 20}},
			images:   []layout.Rect{{X: 13, Y: y, W: 40, H: 20}},
		}
	}
	for _, tc := range []struct {
		name, html string
		height     int
		bind       bool
		want       []chartPage
	}{
		{"unbound", story, 30, false, []chartPage{{content: "A B"}}},
		{"exact_fit", story, 30, true, []chartPage{withChart("A chart", 33), {content: "B"}}},
		{"one_page", story, 40, true, []chartPage{withChart("A chart B", 33)}},
		{"box_only", chart, 30, true, []chartPage{withChart("chart", 23)}},
		{"one_pixel_short", story, 29, true, []chartPage{{content: "A"}, withChart("chart", 23), {content: "B"}}},
		{"padded", a + padded + b, 43, true, []chartPage{{
			content:  "A chart B",
			wrappers: []layout.Rect{{X: 13, Y: 33, W: 100, H: 23}},
			images:   []layout.Rect{{X: 17, Y: 36, W: 40, H: 20}},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var opts content.LoadOptions
			if tc.bind {
				opts.ResolveBox = resolveChart
			}
			source := `<body style="hyphens:none;margin:0">` + tc.html + `</body>`
			_, run, session := preparePages(t, source, frame("main", 10, 20, 100, tc.height), opts)
			result, err := run.Paginate(t.Context(), run.InitialState())
			if err != nil || !result.Complete() {
				t.Fatalf("pagination complete=%v, error=%v", result.Complete(), err)
			}
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			for pass := 1; pass <= 2; pass++ {
				got := paintChartPages(t, result)
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("paint pass %d\n got %+v\nwant %+v", pass, got, tc.want)
				}
			}
		})
	}
}

func paintChartPages(t *testing.T, result pagelayout.DocumentResult) []chartPage {
	t.Helper()
	var pages []chartPage
	for _, span := range result.Spans() {
		report, err := span.Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
			if want := uint64(len(pages) + 1); page.Number() != want {
				return fmt.Errorf("received page %d, want %d", page.Number(), want)
			}
			var got chartPage
			var events []string
			d := quiet()
			d.Box = func(c content.FitContainer, r layout.Rect) error {
				if info, ok := c.Box.Info(); ok && info.Kind == layout.BoxCustom {
					got.wrappers = append(got.wrappers, r)
				}
				return nil
			}
			d.Image = func(image content.ImageInfo, r layout.Rect) error {
				if image.Output != chartImage("sales") {
					return fmt.Errorf("unexpected image payload %v", image.Output)
				}
				got.images = append(got.images, r)
				events = append(events, image.Name)
				return nil
			}
			err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, enter func(content.Box) error) error {
				// The unbound empty div can produce an empty paragraph.
				if text := string(p.Info.Output.(*payload).text); text != "" {
					events = append(events, text)
				}
				return enterAll(p, enter)
			})
			if err != nil {
				return err
			}
			got.content = strings.Join(events, " ")
			pages = append(pages, got)
			return nil
		})
		if err != nil || !report.Complete() {
			t.Fatalf("shipout complete=%v, error=%v", report.Complete(), err)
		}
	}
	return pages
}
