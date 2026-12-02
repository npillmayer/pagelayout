package template_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/pagelayout/template"
)

// A declaration releases the shared vertical edges of two main receivers and
// one content-height notes receiver. CSS fixes every other edge.
func ExampleLoad_declaration() {
	const source = `<!doctype html>
<html>
<head>
  <meta charset="utf-8">
  <style>
    .page { width: 300px; height: 510px; }
    .frame { position: fixed; }
    #main1 {
      flow-from: main;
      left: 0; top: 10px; width: 200px; height: 190px;
    }
    #main2 {
      flow-from: main;
      left: 0; top: 200px; width: 300px; height: 300px;
    }
    #notes {
      flow-from: notes;
      left: 200px; top: 10px; width: 100px; height: 190px;
    }
  </style>
  <script type="application/x-pagelayout-constraints" data-template="article">
    main1.bottom = notes.bottom = main2.top
  </script>
</head>
<body>
  <template id="article" data-type="page">
    <div class="page">
      <div id="main1" class="frame"></div>
      <div id="main2" class="frame"></div>
      <div id="notes" class="frame" data-frame-sizing="content-height"></div>
    </div>
  </template>
</body>
</html>`
	catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{
		SourceName: "article.html",
	})
	if err != nil {
		panic(err)
	}
	page, _ := catalog.Lookup("article")
	fmt.Printf("default shared boundary: %g\n", page.Frames()[1].BorderBox.Y)
	// Frame IDs are template-local. Select the marked receiver's ID from Sizing.
	var notes template.FrameID
	for _, sizing := range page.Sizing() {
		if sizing.ContentHeight {
			notes = sizing.ID
		}
	}
	for _, height := range []float32{100, 190, 250} {
		result, err := page.ResolveHeights(context.Background(), []template.HeightRequirement{
			{Frame: notes, Occupied: height},
		})
		if err != nil {
			panic(err)
		}
		if result.Outcome() == template.GeometryRejected {
			fmt.Println("rejected:", result.Rejection().Code)
			continue
		}
		frames := result.Frames() // Source order: main1, main2, notes.
		fmt.Printf("notes %g: boundary %g, main1 %g, main2 %g\n",
			height, frames[1].BorderBox.Y, frames[0].ContentBox.H, frames[1].ContentBox.H)
	}
	// Resolving selected heights leaves the catalog defaults unchanged.
	fmt.Printf("default shared boundary: %g\n", page.Frames()[1].BorderBox.Y)
	// Output:
	// default shared boundary: 200
	// notes 100: boundary 110, main1 100, main2 390
	// notes 190: boundary 200, main1 190, main2 300
	// notes 250: boundary 260, main1 250, main2 240
	// default shared boundary: 200
}
