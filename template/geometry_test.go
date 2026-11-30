package template

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func fc04Template(t *testing.T, file string, gap float64, css string, edit func(*ConstraintSystem)) *Template {
	t.Helper()
	c, err := Load(strings.NewReader(fc02Source(t, file)), LoadOptions{SourceName: file,
		Constraints: fc03Loader(t, gap, nil, edit), Stylesheets: []Stylesheet{{CSS: css}}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := c.Lookup(c.IDs()[0])
	return p
}

func fc04Error(t *testing.T, result GeometryResult, err error, code string) *GeometryDiagnostic {
	t.Helper()
	var d *GeometryDiagnostic
	if result.Outcome() != 0 || result.Frames() != nil || result.Rejection() != nil || !errors.As(err, &d) || d.Code != code {
		t.Fatalf("expected empty result and %s, got %v / %v", code, result, err)
	}
	return d
}

func TestFC04GeometryFixtures(t *testing.T) {
	var table struct {
		Units  string
		Models []fc00Model
	}
	fc00Read(t, "geometry.json", &table)
	for _, model := range table.Models {
		for _, tc := range model.Cases {
			if tc.Default {
				continue
			}
			t.Run(model.ID+"/"+tc.ID, func(t *testing.T) {
				css := ""
				if tc.MainMinimum > 0 {
					css += fmt.Sprintf("#main {min-height:%gpx}", tc.MainMinimum)
				}
				if tc.Maximum != nil {
					css += fmt.Sprintf("#notes {max-height:%gpx}", *tc.Maximum)
				}
				page := fc04Template(t, model.File, model.Gap, css, nil)
				before, sizing := page.Frames(), page.Sizing()
				request := []HeightRequirement{{Frame: 2, Occupied: tc.Occupied}}
				result, err := page.ResolveHeights(t.Context(), request)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(page.Frames(), before) || !reflect.DeepEqual(page.Sizing(), sizing) {
					t.Fatal("defaults changed")
				}
				if tc.Outcome == "rejected" {
					if result.Outcome() != GeometryRejected || result.Frames() != nil || result.Rejection().Code != tc.Code {
						t.Fatal(result)
					}
					d := result.Rejection()
					if len(d.Frames) != 1 || len(d.Sources) != 1 || d.Sources[0] != before[int(d.Frames[0])-1].Source {
						t.Fatal("lost source", d)
					}
					d.Frames[0] = 99
					d.Sources[0].Name = "changed"
					d.Code = "changed"
					if result.Rejection().Code != tc.Code || result.Rejection().Frames[0] == 99 {
						t.Fatal("aliased rejection")
					}
					return
				}
				if result.Outcome() != GeometryResolved || result.Rejection() != nil {
					t.Fatal(result)
				}
				frames := result.Frames()
				for i, f := range frames {
					b, c := f.BorderBox, f.ContentBox
					if [4]float64{float64(b.X), float64(b.Y), float64(b.W), float64(b.H)} != tc.Border[i] ||
						[4]float64{float64(c.X), float64(c.Y), float64(c.W), float64(c.H)} != tc.Content[i] {
						t.Fatal("geometry differs from manifest", f)
					}
					f.BorderBox, f.ContentBox = before[i].BorderBox, before[i].ContentBox
					if f != before[i] {
						t.Fatal("identity, edges or paint changed", f)
					}
				}
				frames[0].ContentBox.H = 999
				request[0].Occupied = 999
				if result.Frames()[0].ContentBox.H == 999 {
					t.Fatal("aliased result")
				}
			})
		}
	}
}

func TestFC04ProtocolFixtures(t *testing.T) {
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
	for _, tc := range table.Cases {
		if tc.Gate != "FC-04" {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			var edit func(*ConstraintSystem)
			if tc.ID == "runtime-hard-height-conflict" {
				edit = func(s *ConstraintSystem) { fc00Chain(t, s.Boxes[2].Constrain().Height(55)) }
			}
			page := fc04Template(t, tc.File, 0, "", edit)
			before := page.Frames()
			switch tc.ID {
			case "runtime-hard-height-conflict":
				r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, 40}})
				if err != nil || r.Outcome() != GeometryRejected || r.Rejection().Code != tc.Code || r.Rejection().Frames[0] != FrameID(tc.SourceFrame) || !errors.Is(r.Rejection(), polyn.ErrInconsistentEquation) {
					t.Fatal(r, err)
				}
				r, err = page.ResolveHeights(t.Context(), []HeightRequirement{{2, 55}})
				if err != nil || r.Outcome() != GeometryResolved || r.Frames()[1].ContentBox.H != 55 {
					t.Fatal(r, err)
				}
			case "invalid-height-request":
				for _, req := range [][]HeightRequirement{nil, {{2, -1}}, {{2, float32(math.NaN())}}, {{2, float32(math.Inf(1))}}, {{2, float32(math.Inf(-1))}}, {{2, 40}, {2, 50}}, {{99, 40}}, {{1, 40}}, {{0, 40}}, {{2, 40}, {99, 10}}} {
					r, err := page.ResolveHeights(t.Context(), req)
					fc04Error(t, r, err, tc.Code)
				}
			case "failed-trial-then-success":
				var retained GeometryResult
				for _, h := range []float32{55, 100, 45, 110, 60} {
					r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, h}})
					if err != nil {
						t.Fatal(err)
					}
					if h >= 100 {
						if r.Outcome() != GeometryRejected || r.Frames() != nil {
							t.Fatal("bad arrangement published")
						}
					} else if r.Outcome() != GeometryResolved || r.Frames()[0].ContentBox.H != 100-h {
						t.Fatal("trial contaminated", r)
					}
					if h == 55 {
						retained = r
					}
				}
				if retained.Frames()[0].ContentBox.H != 45 {
					t.Fatal("retained result changed")
				}
			default:
				t.Fatal("unhandled runtime fixture", tc.ID)
			}
			if !reflect.DeepEqual(before, page.Frames()) {
				t.Fatal("defaults changed")
			}
		})
	}
}

func TestFC04FixedAndInvalidRequests(t *testing.T) {
	c, err := Load(strings.NewReader(fc02Source(t, "fixed.html")), LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fixed, _ := c.Lookup("fixed")
	r, err := fixed.ResolveHeights(t.Context(), nil)
	if err != nil || r.Outcome() != GeometryResolved || !reflect.DeepEqual(r.Frames(), fixed.Frames()) {
		t.Fatal(r, err)
	}
	r, err = fixed.ResolveHeights(t.Context(), []HeightRequirement{{2, 40}})
	fc04Error(t, r, err, "geometry.request")
	// Equation-authored but entirely static geometry also needs no solver work.
	static := fc04Template(t, "fixed.html", 0, "", func(s *ConstraintSystem) {
		fc00Chain(t, s.Boxes[2].Constrain().Height(40))
	})
	static.data.base = &constraintBase{} // Would fail if touched.
	r, err = static.ResolveHeights(t.Context(), nil)
	if err != nil || !reflect.DeepEqual(r.Frames(), static.Frames()) {
		t.Fatal("static equations were unnecessarily resolved", r, err)
	}
	for _, page := range []*Template{nil, {}, fixed} {
		r, err := page.ResolveHeights(nil, nil)
		fc04Error(t, r, err, "geometry.request")
	}
	for _, page := range []*Template{nil, {}} {
		r, err := page.ResolveHeights(t.Context(), nil)
		fc04Error(t, r, err, "geometry.request")
	}
	// A complete validation failure must precede even clone/rebind access.
	page := fc04Template(t, "stacked.html", 0, "", nil)
	page.data.base = &constraintBase{}
	r, err = page.ResolveHeights(t.Context(), []HeightRequirement{{2, 40}, {999, 1}})
	d := fc04Error(t, r, err, "geometry.request")
	if d.Frames[0] != 999 || d.Sources[0].NodeID != 0 || d.Sources[0].Path != "" {
		t.Fatal("fabricated request source", d)
	}
	r, err = page.ResolveHeights(t.Context(), []HeightRequirement{{2, 40}})
	fc04Error(t, r, err, "geometry.system")
	if !errors.Is(err, polyn.ErrNilSolver) {
		t.Fatal("lost clone failure", err)
	}
}

func TestFC04CoupledRequestsAndOverlap(t *testing.T) {
	source := strings.ReplaceAll(fc02Source(t, "unresolved_err.html"), "flow-from:main", "flow-from:notes")
	source = strings.Replace(source, `<div id="main-b" class="frame">`, `<div id="main-b" class="frame" data-frame-sizing="content-height">`, 1)
	c, err := Load(strings.NewReader(source), LoadOptions{Constraints: fc03Loader(t, 0, nil, func(s *ConstraintSystem) { fc00Chain(t, s.Boxes[1].Constrain().Height(40)) })})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := c.Lookup("unresolved")
	for _, req := range [][]HeightRequirement{{{2, 20}, {3, 40}}, {{3, 40}, {2, 20}}} {
		r, err := page.ResolveHeights(t.Context(), req)
		if err != nil || r.Outcome() != GeometryResolved || r.Frames()[1].ContentBox.H != 20 || r.Frames()[2].ContentBox.H != 40 {
			t.Fatal(r, err)
		}
	}
	r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{3, 40}, {2, 30}})
	if err != nil || r.Outcome() != GeometryRejected || r.Rejection().Frames[0] != 3 || !errors.Is(r.Rejection(), polyn.ErrInconsistentEquation) {
		t.Fatal("runtime skipped implied height", r, err)
	}

	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		s := fc02System(t, in)
		fc00Chain(t, s.Boxes[1].Constrain().At(0, 0).Width(100).Equal(s.Boxes[1].Height(), s.Boxes[2].Height()))
		fc00Chain(t, s.Boxes[2].Constrain().At(0, 60).Width(100))
		return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
	}}
	c, err = Load(strings.NewReader(fc02Source(t, "stacked.html")), LoadOptions{Constraints: loader, Stylesheets: []Stylesheet{{CSS: ".page {height:200px}"}}})
	if err != nil {
		t.Fatal(err)
	}
	page, _ = c.Lookup("stacked")
	r, err = page.ResolveHeights(t.Context(), []HeightRequirement{{2, 70}})
	if err != nil || r.Outcome() != GeometryRejected || r.Rejection().Code != "geometry.overlap" || !slices.Equal(r.Rejection().Frames, []FrameID{2, 1}) {
		t.Fatal(r, err)
	}
	for i, id := range r.Rejection().Frames {
		if r.Rejection().Sources[i] != page.Frames()[int(id)-1].Source {
			t.Fatal("overlap source")
		}
	}
}

func fc04SingleReceiver(t *testing.T) *Template {
	t.Helper()
	source := `<body><template id="a" data-type="page"><div style="width:100px;height:100px"><div data-frame-sizing="content-height" style="position:fixed;left:0;top:0;width:80px;height:1px;flow-from:notes"></div></div></template>`
	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		s := fc02System(t, in)
		fc00Chain(t, s.Boxes[1].Constrain().At(0, 0).Width(80))
		return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
	}}
	c, err := Load(strings.NewReader(source), LoadOptions{Constraints: loader})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := c.Lookup("a")
	return p
}

func TestFC04NumericFixtures(t *testing.T) {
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
	page := fc04SingleReceiver(t)
	for _, tc := range table.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{1, tc.Required}})
			if tc.Outcome == "numeric-error" {
				fc04Error(t, r, err, "geometry.numeric")
				return
			}
			if err != nil || r.Outcome() != GeometryResolved || fmt.Sprintf("%08x", math.Float32bits(r.Frames()[0].ContentBox.H)) != tc.PublishedBits {
				t.Fatal(r, err)
			}
		})
	}
	for _, h := range []float32{100, math.MaxFloat32} {
		r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{1, h}})
		if err != nil {
			t.Fatal(err)
		}
		if h == 100 && r.Outcome() != GeometryResolved {
			t.Fatal("exact page fit rejected")
		}
		if h > 100 && (r.Outcome() != GeometryRejected || r.Rejection().Code != "geometry.bounds") {
			t.Fatal("finite excess clipped or misclassified", r)
		}
	}
}

func TestFC04EffectiveEdgesAndWidthCertificate(t *testing.T) {
	page := fc04Template(t, "edges.html", 5, "#notes {width:90px;padding:2px 3px;border-left:2px solid;border-right:2px solid;min-height:25px}", func(s *ConstraintSystem) {
		// Default content height must meet the supplied minimum at load time.
		fc00Chain(t, s.Boxes[2].Constrain().Height(31))
	})
	r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, 20}})
	if err != nil || r.Outcome() != GeometryResolved {
		t.Fatal(r, err)
	}
	f := r.Frames()[1]
	if f.BorderBox != (Rect{Y: 69, W: 100, H: 31}) || f.ContentBox != (Rect{X: 5, Y: 72, W: 90, H: 25}) {
		t.Fatal("edge translation or minimum applied to wrong box", f)
	}
	// Simulate a loss of the loading-time width invariant in a private base.
	// The public operation must report an execution error, never a rejection.
	page = fc04SingleReceiver(t)
	s := polyn.NewLinEqSolver()
	b := fc00Box(t, s)
	fc00Chain(t, b.Constrain().At(0, 0).Width(81))
	page.data.base = &constraintBase{solver: s, boxes: map[FrameID]*boxeq.Box{1: b}, order: []FrameID{1}}
	r, err = page.ResolveHeights(t.Context(), []HeightRequirement{{1, 1}})
	fc04Error(t, r, err, "geometry.numeric")
}

// A deterministic context cancels between primitives without timing assumptions.
type fc04CancelContext struct {
	context.Context
	cancel       context.CancelFunc
	after, calls int
}

func (c *fc04CancelContext) Err() error {
	c.calls++
	if c.calls == c.after {
		c.cancel()
	}
	return c.Context.Err()
}

func TestFC04CancellationAndFailures(t *testing.T) {
	page := fc04Template(t, "stacked.html", 0, "", nil)
	before := page.Frames()
	completed := false
	for after := 1; after < 100; after++ {
		ctx, cancel := context.WithCancel(t.Context())
		probe := &fc04CancelContext{Context: ctx, cancel: cancel, after: after}
		r, err := page.ResolveHeights(probe, []HeightRequirement{{2, 55}})
		cancel()
		if err == nil {
			if r.Outcome() != GeometryResolved {
				t.Fatal(r)
			}
			completed = true
			break
		}
		fc04Error(t, r, err, "geometry.cancelled")
		if !errors.Is(err, context.Canceled) {
			t.Fatal("lost cancellation", err)
		}
		if !reflect.DeepEqual(before, page.Frames()) {
			t.Fatal("cancelled trial changed defaults")
		}
	}
	if !completed {
		t.Fatal("cancellation sweep never completed")
	}
	// Only corrupted private state can be incomplete after successful loading.
	// Verify that this cannot be reported as a rejected height choice.
	s := polyn.NewLinEqSolver()
	a, b := fc00Box(t, s), fc00Box(t, s)
	fc00Chain(t, a.Constrain().Left(boxeq.Const(0)).Width(100))
	fc00Chain(t, b.Constrain().At(0, 60).Width(100))
	page.data.base = &constraintBase{solver: s, boxes: map[FrameID]*boxeq.Box{1: a, 2: b}, order: []FrameID{1, 2}}
	r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, 40}})
	fc04Error(t, r, err, "geometry.incomplete")
	if !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal(err)
	}
}

func fc04DetachedResult(t *testing.T, reject bool) (GeometryResult, func() bool) {
	t.Helper()
	var edit func(*ConstraintSystem)
	if reject {
		edit = func(s *ConstraintSystem) { fc00Chain(t, s.Boxes[2].Constrain().Height(40)) }
	}
	page := fc04Template(t, "stacked.html", 0, "", edit)
	solver, compiled := weak.Make(page.data.base.solver), weak.Make(page.data)
	r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, 55}})
	if err != nil {
		t.Fatal(err)
	}
	return r, func() bool { return solver.Value() == nil && compiled.Value() == nil }
}

func TestFC04LifetimeAndConcurrentTrials(t *testing.T) {
	for _, reject := range []bool{false, true} {
		r, collected := fc04DetachedResult(t, reject)
		for range 5 {
			runtime.GC()
		}
		if !collected() {
			t.Fatal("result retained template or solver")
		}
		if reject {
			if r.Outcome() != GeometryRejected || !errors.Is(r.Rejection(), polyn.ErrInconsistentEquation) {
				t.Fatal("detached rejection lost cause")
			}
		} else if r.Frames()[0].ContentBox.H != 45 {
			t.Fatal("detached frames changed")
		}
		runtime.KeepAlive(r)
	}
	page := fc04Template(t, "anchored.html", 5, "", nil)
	before := page.Frames()
	answers := make(chan error, 12)
	for i := range 12 {
		go func() {
			h := float32(20 + i*5)
			r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{2, h}})
			if err == nil && (r.Outcome() != GeometryResolved || r.Frames()[0].ContentBox.H != 595-h) {
				err = fmt.Errorf("unexpected concurrent geometry")
			}
			answers <- err
		}()
	}
	for range 12 {
		if err := <-answers; err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(before, page.Frames()) {
		t.Fatal("concurrent trials changed defaults")
	}
}
