package typography_test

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
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

func ExampleWalkPage() {
	ctx := context.Background()
	// The caller selects an explicit backend and local font. Neither preparation
	// nor painting performs system or network font discovery.
	fonts := glyphot.Services{}
	face, err := fonts.Load(ctx, "../../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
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
	source, err := content.Load(strings.NewReader(`<body style="margin:0;font-size:20px;hyphens:none">A<span style="display:inline-block;width:30px"><p style="margin:0">B</p></span>C</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	catalog, err := template.Load(strings.NewReader(`
<style>
.page { width:400px; height:240px; }
.frame { position:fixed; left:10px; top:20px; width:360px; height:200px; flow-from:main; }
</style>
<body><template id="sheet" data-type="page">
<div class="page"><div class="frame"></div></div>
</template></body>`), template.LoadOptions{})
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

	// Trace ranges around the atomic interior. Decoration and glyph drawing can
	// be replaced by a backend without changing this traversal or the page layout.
	decorations := paint.Decorations{
		Page:  func(template.PageInfo) error { return nil },
		Frame: func(template.FrameInfo) error { return nil },
		Box: func(box content.FitContainer, _ layout.Rect) error {
			if info, ok := box.Box.Info(); ok && info.Kind == layout.BoxInlineBlock {
				fmt.Println("inline-block decoration")
			}
			return nil
		},
	}
	count := 0
	glyphs := func(result *render.FragmentResult, span render.IndexRange, xBP, yBP float64) error {
		fmt.Printf("glyph range [%d,%d)\n", span.Start, span.End)
		for i := span.Start; i < span.End; i++ {
			glyph, _ := result.Glyph(i)
			// A drawing consumer uses xBP+glyph.X, yBP+glyph.Y and the sized
			// font at result.Font(glyph.Font). Here we print page-local origins.
			fmt.Printf("origin: %.2f, %.2f bp\n", xBP+glyph.X, yBP+glyph.Y)
			count++
		}
		return nil
	}
	for _, span := range selected.Spans() {
		_, err := span.Selected().Shipout(ctx, func(page *pagelayout.Page) error {
			return paintty.WalkPage(ctx, page, renderot.New(), decorations, glyphs)
		})
		if err != nil {
			panic(err)
		}
	}
	fmt.Println("painted glyphs:", count)
	// Output:
	// glyph range [0,1)
	// origin: 7.50, 36.97 bp
	// inline-block decoration
	// glyph range [0,1)
	// origin: 16.43, 31.48 bp
	// glyph range [1,2)
	// origin: 38.93, 36.97 bp
	// painted glyphs: 3
}
