package paint_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
)

func ExampleWalkPage() {
	ctx := context.Background()
	// Preparation is application work. Only this example chooses a concrete font
	// backend; paint itself consumes neutral frozen pages and callbacks.
	fonts := glyphot.Services{}
	face, err := fonts.Load(ctx, "../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if err != nil {
		panic(err)
	}
	if face.Resource.SHA256() != "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8" {
		panic("example font fixture changed")
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: face.Resource.ID(), Size: 15 * dimen.BP,
		Faces: []glyphing.FaceEntry{face},
	}, fonts)
	if err != nil {
		panic(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper,
		NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(32) },
	})
	if err != nil {
		panic(err)
	}
	source, err := content.Load(strings.NewReader(`<body style="margin:0;font-size:20px;hyphens:none"><p style="margin:0">Selected paragraph.</p></body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	catalog, err := template.Load(strings.NewReader(`
<style>
.page { width:400px; height:240px; }
.main { position:fixed; left:10px; top:20px; width:360px; height:200px; flow-from:main; }
.unused { position:fixed; left:10px; top:225px; width:360px; height:4px;
          background-color:#245079; flow-from:unused; }
</style>
<body><template id="sheet" data-type="page"><div class="page">
<div class="main"></div><div class="unused"></div>
</div></template></body>`), template.LoadOptions{})
	if err != nil {
		panic(err)
	}
	plan, err := pagelayout.Plan(source)
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(source, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{
		Plan: plan, Catalog: catalog, Prepared: prepared, Session: session,
		Fitter: prep.FittingAdapter(),
	})
	if err != nil {
		panic(err)
	}
	selected, err := run.Paginate(ctx, run.InitialState())
	if err != nil {
		panic(err)
	}
	if !selected.Complete() {
		panic("example pagination is incomplete")
	}
	if err := session.Close(); err != nil {
		panic(err)
	}

	// Trace output without drawing. All decoration callbacks are required, even
	// when a consumer deliberately ignores a category of paint.
	decorations := paint.Decorations{
		Page: func(info template.PageInfo) error {
			fmt.Printf("page: %g x %g CSS px\n", info.Width, info.Height)
			return nil
		},
		Frame: func(info template.FrameInfo) error {
			fmt.Println("frame:", info.Flow)
			return nil
		},
		Box: func(content.FitContainer, layout.Rect) error { return nil },
	}
	paragraphs := 0
	paragraph := func(p paint.Paragraph, _ func(content.Box) error) error {
		// This input has no atomics. A general paragraph consumer must use its
		// existing anchor order to enter them, or use paint/typography instead.
		fmt.Printf("paragraph at (%g, %g) CSS px\n", p.PageX, p.PageY)
		paragraphs++
		return nil
	}
	for _, span := range selected.Spans() {
		_, err := span.Selected().Shipout(ctx, func(page *pagelayout.Page) error {
			return paint.WalkPage(ctx, page, decorations, paragraph)
		})
		if err != nil {
			panic(err)
		}
	}
	fmt.Println("paragraphs:", paragraphs)
	// Output:
	// page: 400 x 240 CSS px
	// frame: main
	// paragraph at (10, 20) CSS px
	// frame: unused
	// paragraphs: 1
}
