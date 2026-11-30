package template_test

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template"
)

// stackedLoader anchors main above notes. Their total height is the page height;
// the notes CSS preference supplies the default, leaving the remainder to main.
type stackedLoader struct{}

type stackedSession struct {
	in     template.ConstraintInput
	system *template.ConstraintSystem
	main   template.FrameID
	notes  template.FrameID
}

func ExampleTemplate_ResolveHeights() {
	catalog, err := template.LoadFSWithOptions(os.DirFS("testdata/constraints"), "stacked.html",
		template.LoadOptions{Constraints: stackedLoader{}})
	if err != nil {
		panic(err)
	}
	page, _ := catalog.Lookup("stacked")
	for _, occupied := range []float32{55, 0, 100} {
		result, err := page.ResolveHeights(context.Background(), []template.HeightRequirement{
			{Frame: 2, Occupied: occupied},
		})
		if err != nil {
			panic(err) // Input/execution failures are distinct from rejected choices.
		}
		if result.Outcome() == template.GeometryRejected {
			fmt.Println("rejected:", result.Rejection().Code)
			continue
		}
		frames := result.Frames()
		fmt.Printf("occupied %g: main %g, notes %g\n", occupied, frames[0].ContentBox.H, frames[1].ContentBox.H)
	}
	fmt.Println("default main:", page.Frames()[0].ContentBox.H)
	// Output:
	// occupied 55: main 45, notes 55
	// occupied 0: main 60, notes 40
	// rejected: geometry.receiving-size
	// default main: 60
}

func (stackedLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	main, hasMain := in.FrameByHTMLID("main")
	notes, hasNotes := in.FrameByHTMLID("notes")
	if !hasMain || !hasNotes || len(in.Frames()) != 2 {
		return nil, fmt.Errorf("expected main and notes frames")
	}
	s := &stackedSession{in: in, main: main, notes: notes,
		system: &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: make(map[template.FrameID]*boxeq.Box)}}
	// Create every box first, so LoadFrame can refer to later frames.
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.system.Solver)
		if err != nil {
			return nil, err
		}
		s.system.Boxes[f.ID] = b
	}
	return s, nil
}

func (s *stackedSession) LoadFrame(id template.FrameID) error {
	f, _ := s.in.Frame(id)
	c := s.system.Boxes[id].Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
	if id == s.main {
		c.Top(boxeq.Const(0)).Bottom(s.system.Boxes[s.notes].Top())
	} else {
		c.Bottom(boxeq.Const(float64(s.in.Page().Height)))
	}
	return c.Err()
}

func (s *stackedSession) Finish() (*template.ConstraintSystem, error) {
	return s.system, nil
}

func ExampleConstraintLoader() {
	const source = `<style>
      .page {width:100px;height:100px}
      .frame {position:fixed;left:0;width:100px}
      #main {top:0;height:80px;flow-from:main}
      #notes {top:60px;height:40px;flow-from:notes}
    </style><body><template id="stacked" data-type="page"><div class="page">
      <div id="main" class="frame"></div>
      <div id="notes" class="frame" data-frame-sizing="content-height"></div>
    </div></template>`
	catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{
		SourceName: "stacked.html", Constraints: stackedLoader{},
	})
	if err != nil {
		panic(err)
	}
	page, _ := catalog.Lookup("stacked")
	for i, f := range page.Frames() {
		fmt.Printf("%s: preferred height %g; default y=%g height=%g\n",
			f.Flow, page.Sizing()[i].PreferredContentBox.H, f.ContentBox.Y, f.ContentBox.H)
	}
	// Output:
	// main: preferred height 80; default y=0 height=60
	// notes: preferred height 40; default y=60 height=40
}
