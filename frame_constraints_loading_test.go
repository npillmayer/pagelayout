package pagelayout

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc03PinnedLoader struct{}
type fc03PinnedSession struct{ system *template.ConstraintSystem }

func (fc03PinnedLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	s := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: make(map[template.FrameID]*boxeq.Box)}
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.Solver)
		if err != nil {
			return nil, err
		}
		r := f.BorderBox
		if err := b.Constrain().At(float64(r.X), float64(r.Y)).Width(float64(r.W)).Height(float64(r.H)).Err(); err != nil {
			return nil, err
		}
		s.Boxes[f.ID] = b
	}
	return &fc03PinnedSession{s}, nil
}
func (*fc03PinnedSession) LoadFrame(template.FrameID) error              { return nil }
func (s *fc03PinnedSession) Finish() (*template.ConstraintSystem, error) { return s.system, nil }

func TestFC03PaginationGuard(t *testing.T) {
	for _, dynamic := range []bool{true, false} {
		b := &pageBackend{}
		d := fc00Source(t, "content/baseline.html")
		plan, err := Plan(d)
		if err != nil {
			t.Fatal(err)
		}
		prepared, session, err := content.Prepare(d, b)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		directive := ""
		if dynamic {
			directive = `data-frame-sizing="content-height"`
		}
		source := `<body><template id="a" data-type="page"><div style="width:100px;height:100px">
		<div style="position:fixed;left:0;top:0;width:100px;height:60px;flow-from:main"></div>
		<div ` + directive + ` style="position:fixed;left:0;top:60px;width:100px;height:40px;flow-from:notes"></div>
		</div></template>`
		catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{Constraints: fc03PinnedLoader{}})
		if err != nil {
			t.Fatal(err)
		}
		r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: b})
		if err != nil {
			t.Fatal(err)
		}
		initial := r.InitialState()
		before := initial.Info()
		if !dynamic {
			attempt(t, r, initial, "a")
			if b.calls == 0 {
				t.Fatal("static constrained template did not fit")
			}
			continue
		}
		for _, op := range []func() error{
			func() error {
				result, err := r.PageAttempt(t.Context(), initial, "a")
				if result.Candidate() != nil {
					t.Fatal("published default page")
				}
				return err
			},
			func() error { _, err := r.PaginationSearch(t.Context(), initial); return err },
			func() error { _, err := r.Paginate(t.Context(), initial); return err },
		} {
			var typed *PaginationError
			if err := op(); !errors.Is(err, ErrUnsupported) || !errors.As(err, &typed) || typed.Location.Template != "a" || typed.Location.Frame != 2 {
				t.Fatal("missing unsupported outcome/location", err)
			}
			if b.calls != 0 || !reflect.DeepEqual(initial.Info(), before) {
				t.Fatal("unsupported template performed fitting or consumed input")
			}
		}
	}
}
