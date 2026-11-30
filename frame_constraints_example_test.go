package pagelayout_test

import (
	"context"
	"fmt"
	"os"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	page "github.com/npillmayer/pagelayout"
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

// Main receivers start at the page top and end at notes. Notes end at the page
// bottom, or above an optional figures receiver. CSS fixes horizontal geometry;
// content-height declarations supply the secondary targets at load and per page.
type constraintExampleLoader struct{}
type constraintExampleSession struct{ system *template.ConstraintSystem }

func (constraintExampleLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	system := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	secondary := map[string]*boxeq.Box{}
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(system.Solver)
		if err != nil {
			return nil, err
		}
		system.Boxes[f.ID] = b
		if f.Flow != "main" {
			if (f.Flow != "notes" && f.Flow != "figures") || secondary[f.Flow] != nil {
				return nil, fmt.Errorf("expected one notes and optional figures receiver")
			}
			secondary[f.Flow] = b
		}
	}
	notes := secondary["notes"]
	if notes == nil {
		return nil, fmt.Errorf("notes receiver required")
	}
	for _, f := range in.Frames() {
		c := system.Boxes[f.ID].Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
		switch f.Flow {
		case "main":
			c.Top(boxeq.Const(0)).Bottom(notes.Top())
		case "notes":
			if figures := secondary["figures"]; figures != nil {
				c.Bottom(figures.Top())
			} else {
				c.Bottom(boxeq.Const(float64(in.Page().Height)))
			}
		case "figures":
			c.Bottom(boxeq.Const(float64(in.Page().Height)))
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &constraintExampleSession{system}, nil
}
func (*constraintExampleSession) LoadFrame(template.FrameID) error              { return nil }
func (s *constraintExampleSession) Finish() (*template.ConstraintSystem, error) { return s.system, nil }

func ExampleNewPagination_constrainedFrames() {
	ctx := context.Background()
	catalog, err := template.LoadFSWithOptions(os.DirFS("examples/constraints"), "collection.html", template.LoadOptions{Constraints: constraintExampleLoader{}})
	if err != nil {
		panic(err)
	}
	source, err := os.Open("examples/constraints/content.html")
	if err != nil {
		panic(err)
	}
	doc, loadErr := content.Load(source, content.LoadOptions{SourceName: "content.html"})
	closeErr := source.Close()
	if loadErr != nil {
		panic(loadErr)
	}
	if closeErr != nil {
		panic(closeErr)
	}
	plan, err := page.Plan(doc)
	if err != nil {
		panic(err)
	}

	// Font selection and shaping services belong to the caller. This example uses
	// an explicit local fixture; applications supply their own font resources.
	fonts := glyphot.Services{}
	face, err := fonts.Load(ctx, "../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if err != nil {
		panic(err)
	}
	if face.Resource.SHA256() != "fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8" {
		panic("font fixture changed")
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{Default: face.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{face}}, fonts)
	if err != nil {
		panic(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) { return glyphot.NewStream(32) }})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	run, err := page.NewPagination(page.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: prep.FittingAdapter()})
	if err != nil {
		panic(err)
	}
	result, err := run.Paginate(ctx, run.InitialState())
	if err != nil {
		panic(err)
	}
	if !result.Complete() {
		panic("pagination incomplete")
	}
	if err := session.Close(); err != nil {
		panic(err)
	}
	defaults, _ := catalog.Lookup("article")
	fmt.Printf("default notes height: %.2fpx\n", defaults.Frames()[1].ContentBox.H)
	glyphs := 0
	for _, span := range result.Spans() {
		report, err := span.Selected().Shipout(ctx, func(p *page.Page) error {
			fmt.Println("page:", p.Number())
			return paintty.WalkPage(ctx, p, renderot.New(), paint.Decorations{
				Page: func(template.PageInfo) error { return nil },
				Frame: func(f template.FrameInfo) error {
					fmt.Printf("%s: y=%.2fpx height=%.2fpx\n", f.Flow, f.ContentBox.Y, f.ContentBox.H)
					return nil
				},
				Box: func(content.FitContainer, layout.Rect) error { return nil },
			}, func(_ *render.FragmentResult, r render.IndexRange, _, _ float64) error {
				glyphs += r.End - r.Start
				return nil
			})
		})
		if err != nil {
			panic(err)
		}
		if !report.Complete() {
			panic("delivery incomplete")
		}
	}
	fmt.Println("painted glyphs:", glyphs > 0)
	fmt.Printf("default remains: %.2fpx\n", defaults.Frames()[1].ContentBox.H)
	// Output:
	// default notes height: 54.00px
	// page: 1
	// main: y=0.00px height=148.70px
	// notes: y=150.70px height=29.30px
	// painted glyphs: true
	// default remains: 54.00px
}
