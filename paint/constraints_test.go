package paint_test

import (
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

type stackedLoader struct{}
type stackedSession struct{ system *template.ConstraintSystem }

func (stackedLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	s := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	var notes template.FrameID
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.Solver)
		if err != nil {
			return nil, err
		}
		s.Boxes[f.ID] = b
		if f.Flow == "notes" {
			notes = f.ID
		}
		if err := b.Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W)).Err(); err != nil {
			return nil, err
		}
	}
	for _, f := range in.Frames() {
		c := s.Boxes[f.ID].Constrain()
		if f.Flow == "main" {
			c.Top(boxeq.Const(0)).Bottom(s.Boxes[notes].Top())
		} else {
			c.Bottom(boxeq.Const(float64(in.Page().Height)))
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &stackedSession{s}, nil
}
func (*stackedSession) LoadFrame(template.FrameID) error              { return nil }
func (s *stackedSession) Finish() (*template.ConstraintSystem, error) { return s.system, nil }

func TestFC06PaintSelectedResolvedGeometry(t *testing.T) {
	d, err := content.Load(strings.NewReader(`<body style="hyphens:none">ABCDEF<a href="#n" data-flow-anchor>G</a>HI<aside id="n" style="flow-into:notes">a</aside></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(d)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(d, backend{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	catalog, err := template.Load(strings.NewReader(`<body><template id="dynamic" data-type="page"><div style="width:100px;height:100px"><div style="position:fixed;left:0;top:0;width:100px;height:40px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:100px;height:60px;min-height:10px;flow-from:notes"></div></div></template>`), template.LoadOptions{Constraints: stackedLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := catalog.Lookup("dynamic")
	if p.Frames()[1].ContentBox.Y != 40 {
		t.Fatal("fixture defaults changed")
	}
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: backend{}, Policy: &pagelayout.LossPolicy{Page: 1, Underfill: 100, Carry: 10}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !doc.Complete() {
		t.Fatal(doc, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	frames, paragraphs := 0, 0
	out, err := doc.Spans()[0].Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
		return paint.WalkPage(t.Context(), page, paint.Decorations{
			Page: func(template.PageInfo) error { return nil },
			Frame: func(f template.FrameInfo) error {
				frames++
				if f.Flow == "notes" && (f.ContentBox.Y != 90 || f.ContentBox.H != 10) {
					t.Fatal("paint used default frame", f)
				}
				return nil
			},
			Box: func(_ content.FitContainer, _ layout.Rect) error { return nil },
		}, func(p paint.Paragraph, _ func(content.Box) error) error {
			paragraphs++
			if string(p.Info.Output.(*payload).text) == "a" && p.PageY != 90 {
				t.Fatal("paragraph used default attachment", p.PageY)
			}
			return nil
		})
	})
	if err != nil || !out.Complete() || frames != 2 || paragraphs != 2 {
		t.Fatal(out, err, frames, paragraphs)
	}
	if p.Frames()[1].ContentBox.Y != 40 {
		t.Fatal("selection changed catalog defaults")
	}
}

func TestFC07PaintSelectedChainGeometry(t *testing.T) {
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">ABCD<a href="#n" data-flow-anchor>E</a>F<aside id="n" style="flow-into:notes">a</aside></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	catalog, err := template.Load(strings.NewReader(`<body><template id="chain" data-type="page"><div style="width:110px;height:40px"><div style="position:fixed;left:0;top:0;width:50px;height:20px;flow-from:main"></div><div style="position:fixed;left:60px;top:0;width:50px;height:20px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:110px;height:20px;min-height:10px;flow-from:notes"></div></div></template>`), template.LoadOptions{Constraints: stackedLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: backend{}, Policy: &pagelayout.LossPolicy{Page: 1, Underfill: 100, Carry: 10}})
	if err != nil {
		t.Fatal(err)
	}
	selected, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !selected.Complete() {
		t.Fatal(selected, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	var received []string
	frames := 0
	out, err := selected.Spans()[0].Selected().Shipout(t.Context(), func(p *pagelayout.Page) error {
		return paint.WalkPage(t.Context(), p, paint.Decorations{
			Page: func(template.PageInfo) error { return nil },
			Frame: func(f template.FrameInfo) error {
				frames++
				h := float32(30)
				if f.Flow == "notes" {
					h = 10
				}
				if f.ContentBox.H != h {
					t.Fatal("painted defaults", f)
				}
				return nil
			},
			Box: func(content.FitContainer, layout.Rect) error { return nil },
		}, func(p paint.Paragraph, _ func(content.Box) error) error {
			text := string(p.Info.Output.(*payload).text)
			received = append(received, text)
			x, y := float32(0), float32(0)
			switch text {
			case "ABC":
			case "DEF":
				x = 60
			case "a":
				y = 30
			default:
				t.Fatal("wrong source slice", text)
			}
			if p.PageX != x || p.PageY != y {
				t.Fatal("wrong selected attachment", text, p.PageX, p.PageY)
			}
			return nil
		})
	})
	if err != nil || !out.Complete() || frames != 3 || strings.Join(received, "/") != "ABC/DEF/a" {
		t.Fatal(out, err, frames, received)
	}
	defaults, _ := catalog.Lookup("chain")
	if defaults.Frames()[0].ContentBox.H != 20 {
		t.Fatal("mutated catalog")
	}
}
