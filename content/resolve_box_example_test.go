package content_test

import (
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// The application's image callback interprets the retained monthly totals.
type salesChart [3]int

func (s salesChart) Clone() layout.FitPayload { return s }

// The application chooses the attribute. Both paragraphs and the chart
// stay in one branch, so the paginator can break before or after the chart.
func ExampleLoadOptions_resolveBox() {
	const html = `<body><p>Quarterly sales</p>
<div data-tyse-box="sales-chart" style="padding:4px"></div>
<p>December was the busiest month.</p></body>`
	resolve := func(src content.SourceInfo) (layout.Box, bool, error) {
		for _, attr := range src.Attributes {
			if attr.Key == "data-tyse-box" && attr.Val == "sales-chart" {
				box, err := content.NewImageBox(content.ImageSpec{
					Name: "books sold", Width: 240, Height: 80,
					Output: salesChart{120, 140, 220},
				})
				return box, true, err
			}
		}
		return layout.Box{}, false, nil
	}
	doc, err := content.Load(strings.NewReader(html), content.LoadOptions{ResolveBox: resolve})
	if err != nil {
		panic(err)
	}
	fmt.Println("main branches:", len(doc.Branches("main")))
	fmt.Println("paragraphs:", len(doc.Groups(doc.Residual().Tree)))
	// Output:
	// main branches: 1
	// paragraphs: 2
}
