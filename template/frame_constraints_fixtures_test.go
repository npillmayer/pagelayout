package template

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/css"
)

// These builders independently exercise the authored equations against
// hand-authored JSON expectations, without invoking the template loader.
type fc00Model struct {
	ID, File  string
	Gap       float64
	Preferred [][4]float64
	Minimum   float64
	Cases     []struct {
		ID               string
		Default          bool
		Occupied         float32
		MaterialProgress bool `json:"material_progress"`
		Target           float64
		MainMinimum      float64 `json:"main_minimum"`
		Maximum          *float64
		Border, Content  [][4]float64
		Outcome, Code    string
	}
}

func fc00Read(t *testing.T, name string, out any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/constraints", name))
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		t.Fatal(err)
	}
}

// Style the fixture to check its preferred dimensions against the manifest.
// Deliberately do not call Load: the new bounds/directive profile is not enabled
// in FC-00. This bypass is confined to fixture verification.
func fc00Preferences(t *testing.T, name string) ([]FrameInfo, []float64) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/constraints", name))
	if err != nil {
		t.Fatal(err)
	}
	source, err := parseTemplateCollection(strings.NewReader(string(b)), name)
	if err != nil {
		t.Fatal(err)
	}
	styled, err := styleTemplateCollection(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(styled.templates) != 1 {
		t.Fatal("fixture needs one template")
	}
	tpl := styled.templates[0]
	v := boxAdapter{template: tpl}
	p, h, _ := v.box(tpl.active.page, false)
	viewport := Rect{W: p.Width.Value, H: h.Value}
	var frames []FrameInfo
	var minima []float64
	for _, f := range tpl.active.frames {
		s, _, paint := v.box(f.element, true)
		g, err := layout.ResolveFixedGeometry(s, viewport, layout.FixedLayoutOptions{})
		if err != nil {
			t.Fatal(err)
		}
		minimum, err := css.GetBoxLength(tpl.nodes[f.element], "min-height")
		if err != nil {
			t.Fatal(err)
		}
		var minHeight float32
		if minimum.Kind == style.AbsoluteLength {
			minHeight, err = cssPixels(minimum.Absolute)
			if err != nil {
				t.Fatal(err)
			}
		}
		minima = append(minima, float64(minHeight))
		frames = append(frames, FrameInfo{ID: FrameID(f.id), Flow: v.flow(f.element, true),
			BorderBox: g.Frame, ContentBox: g.Content, Padding: absoluteEdges(s.Padding),
			Border: absoluteEdges(s.Border), Paint: publicPaint(paint)})
	}
	if len(v.diagnostics) != 0 {
		t.Fatal(v.diagnostics)
	}
	return frames, minima
}

func fc00Box(t *testing.T, solver *polyn.LinEqSolver) *boxeq.Box {
	t.Helper()
	b, err := boxeq.NewBox(solver)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fc00Chain(t *testing.T, c *boxeq.Constraints) {
	t.Helper()
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
}

func fc00Clone(t *testing.T, s *polyn.LinEqSolver, boxes []*boxeq.Box) (*polyn.LinEqSolver, []*boxeq.Box) {
	t.Helper()
	clone, err := s.Clone()
	if err != nil {
		t.Fatal(err)
	}
	bound := make([]*boxeq.Box, len(boxes))
	for i, b := range boxes {
		bound[i], err = b.Rebind(clone)
		if err != nil {
			t.Fatal(err)
		}
	}
	return clone, bound
}

// Every box exists before relationships are submitted, including the forward
// main-to-notes reference. Preferred heights are deliberately not hard equations.
func fc00StackedProgram(t *testing.T, frames []FrameInfo, gap float64) (*polyn.LinEqSolver, []*boxeq.Box) {
	t.Helper()
	s := polyn.NewLinEqSolver()
	boxes := make([]*boxeq.Box, len(frames))
	for i := range boxes {
		boxes[i] = fc00Box(t, s)
	}
	for i, f := range frames {
		fc00Chain(t, boxes[i].Constrain().Left(polyn.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W)))
	}
	fc00Chain(t, boxes[0].Constrain().Top(polyn.Const(float64(frames[0].BorderBox.Y))))
	last := len(boxes) - 1
	f := frames[last].BorderBox
	fc00Chain(t, boxes[last].Constrain().Bottom(polyn.Const(float64(f.Y)+float64(f.H))))
	for i := 1; i < len(boxes); i++ {
		fc00Chain(t, boxes[i].Constrain().Top(boxes[i-1].Bottom().Plus(gap)))
	}
	return s, boxes
}

func fc00Rect(t *testing.T, b *boxeq.Box) [4]float64 {
	t.Helper()
	g, err := b.Geometry()
	if err != nil {
		t.Fatal(err)
	}
	x, y := real(g.Corners[0]), imag(g.Corners[0])
	return [4]float64{x, y, real(g.Corners[1]) - x, imag(g.Corners[2]) - y}
}

func TestFC00GeometryFixtures(t *testing.T) {
	var table struct {
		Units  string
		Models []fc00Model
	}
	fc00Read(t, "geometry.json", &table)
	if table.Units != "css-px" || len(table.Models) != 3 {
		t.Fatal("unexpected geometry contract table")
	}
	for _, model := range table.Models {
		t.Run(model.ID, func(t *testing.T) {
			frames, minima := fc00Preferences(t, model.File)
			if len(frames) != 2 || len(model.Preferred) != 2 || minima[1] != model.Minimum {
				t.Fatal("fixture input disagreement")
			}
			for i, f := range frames {
				r := f.BorderBox
				if got := [4]float64{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}; got != model.Preferred[i] {
					t.Fatalf("preferred geometry: %v != %v", got, model.Preferred[i])
				}
			}
			loader, loaderBoxes := fc00StackedProgram(t, frames, model.Gap)
			base, boxes := fc00Clone(t, loader, loaderBoxes)
			// Subsequent construction-owner mutation cannot set the private height.
			fc00Chain(t, loaderBoxes[1].Constrain().Height(99))
			for _, tc := range model.Cases {
				t.Run(tc.ID, func(t *testing.T) {
					target := max(float64(tc.Occupied), model.Minimum)
					if tc.Default || tc.Occupied == 0 && model.Minimum == 0 {
						target = float64(frames[1].ContentBox.H)
					}
					if target != tc.Target {
						t.Fatalf("target policy: %g != %g", target, tc.Target)
					}
					_, trial := fc00Clone(t, base, boxes)
					f := frames[1]
					edges := float64(f.Border.Top) + float64(f.Padding.Top) + float64(f.Padding.Bottom) + float64(f.Border.Bottom)
					fc00Chain(t, trial[1].Constrain().Height(tc.Target+edges))
					var border, content [][4]float64
					for i, b := range trial {
						r := fc00Rect(t, b)
						border = append(border, r)
						f := frames[i]
						l, u := float64(f.Border.Left+f.Padding.Left), float64(f.Border.Top+f.Padding.Top)
						right, bottom := float64(f.Border.Right+f.Padding.Right), float64(f.Border.Bottom+f.Padding.Bottom)
						content = append(content, [4]float64{r[0] + l, r[1] + u, r[2] - l - right, r[3] - u - bottom})
					}
					if !reflect.DeepEqual(border, tc.Border) || !reflect.DeepEqual(content, tc.Content) {
						t.Fatalf("equations: border=%v content=%v, want %v %v", border, content, tc.Border, tc.Content)
					}
					rejected := content[0][3] < tc.MainMinimum || tc.Maximum != nil && content[1][3] > *tc.Maximum
					if rejected != (tc.Outcome == "rejected") || rejected && tc.Code != "geometry.size-bounds" {
						t.Fatal("inconsistent bounds expectation")
					}
					if _, err := boxes[1].Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
						t.Fatal("trial or loader mutation fixed the base", err)
					}
				})
			}
		})
	}
}

func TestFC00ImpliedHeightAndUnresolvedDistribution(t *testing.T) {
	s := polyn.NewLinEqSolver()
	b := fc00Box(t, s)
	fc00Chain(t, b.Constrain().Height(55))
	if height, known, err := b.Height().Evaluate(); err != nil || !known || height != 55 {
		t.Fatal("implied height must be known before its endpoints", height, known, err)
	}
	for _, endpoint := range []polyn.Expr{b.Top(), b.Bottom()} {
		if _, known, err := endpoint.Evaluate(); err != nil || known {
			t.Fatal("fixture needs unresolved endpoints", known, err)
		}
	}
	_, probe := fc00Clone(t, s, []*boxeq.Box{b})
	if err := probe[0].Constrain().Height(40).Err(); !errors.Is(err, polyn.ErrInconsistentEquation) {
		t.Fatal("prospective preference must conflict", err)
	}
	// Discard the failed clone. The original height remains 55 after anchoring.
	fc00Chain(t, b.Constrain().At(0, 0).Width(100))
	if got := fc00Rect(t, b); got != [4]float64{0, 0, 100, 55} {
		t.Fatal(got)
	}
	frames, _ := fc00Preferences(t, "unresolved_err.html")
	_, boxes := fc00StackedProgram(t, frames, 0)
	fc00Chain(t, boxes[2].Constrain().Height(40))
	for _, b := range boxes[:2] {
		if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
			t.Fatal("main distribution must remain unresolved", err)
		}
	}
}

func TestFC00NumericFixtures(t *testing.T) {
	var table struct {
		Units string
		Cases []struct {
			ID, Outcome   string
			Required      float32
			SolverHeight  float64 `json:"solver_height"`
			PublishedBits string  `json:"published_bits"`
		}
	}
	fc00Read(t, "numeric.json", &table)
	for _, tc := range table.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			s := polyn.NewLinEqSolver()
			b := fc00Box(t, s)
			fc00Chain(t, b.Constrain().At(0, 0).Size(1, float64(tc.Required)))
			height := fc00Rect(t, b)[3]
			if math.Abs(height-tc.SolverHeight) > 1e-15 {
				t.Fatal("solver rounding changed", height)
			}
			published := float32(height)
			if got := fmt.Sprintf("%08x", math.Float32bits(published)); got != tc.PublishedBits {
				t.Fatal("published bits", got, tc.PublishedBits)
			}
			bad := published <= 0 || published < tc.Required
			if bad != (tc.Outcome == "numeric-error") {
				t.Fatal("strict receiving-height certificate", published, tc.Required)
			}
		})
	}
}

func TestFC00ProtocolFixtureReferences(t *testing.T) {
	var table struct {
		Status string
		Cases  []struct {
			ID, File, Sheet, Gate, Action, Outcome, Code string
			Calls                                        []string
			SourceFrame                                  int  `json:"source_frame"`
			CausePreserved                               bool `json:"cause_preserved"`
		}
	}
	fc00Read(t, "protocol.json", &table)
	seen := map[string]bool{}
	for _, tc := range table.Cases {
		if seen[tc.ID] || tc.ID == "" || tc.Action == "" || tc.Outcome == "" || tc.Gate == "" {
			t.Fatal("invalid protocol specification", tc.ID)
		}
		seen[tc.ID] = true
		for _, name := range []string{tc.File, tc.Sheet} {
			if name != "" {
				if _, err := os.Stat(filepath.Join("testdata/constraints", name)); err != nil {
					t.Fatal(err)
				}
			}
		}
		// This checks the specification's references and shape. Execution
		// assertions belong to the tests for each named gate.
		if strings.HasSuffix(tc.Outcome, "error") && tc.Code == "" {
			t.Fatal("missing diagnostic contract", tc.ID)
		}
	}
}
