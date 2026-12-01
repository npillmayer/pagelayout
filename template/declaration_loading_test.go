package template

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
)

func ca04Loader(t *testing.T, mode string, calls *[]string, sentinel error) ConstraintLoader {
	t.Helper()
	if mode == "none" {
		return nil
	}
	return &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		name := in.TemplateID()
		*calls = append(*calls, "begin:"+name)
		if mode == "begin-error" {
			return nil, sentinel
		}
		if mode == "nil-session" || mode == "selective" && name != "programmatic-page" {
			return nil, nil
		}
		var system *ConstraintSystem
		if mode == "complete" || mode == "selective" {
			system = fc02System(t, in)
		}
		session := &fc02Session{
			frame: func(id FrameID) error {
				*calls = append(*calls, fmt.Sprintf("frame:%s:%d", name, id))
				if mode == "frame-error" {
					return sentinel
				}
				if system != nil {
					f, _ := in.Frame(id)
					r := f.BorderBox
					if id == 1 {
						r.Y, r.H = 20, 50
					}
					return system.Boxes[id].Constrain().At(float64(r.X), float64(r.Y)).Size(float64(r.W), float64(r.H)).Err()
				}
				return nil
			},
			finish: func() (*ConstraintSystem, error) {
				*calls = append(*calls, "finish:"+name)
				if mode == "finish-error" {
					return nil, sentinel
				}
				if mode == "result-and-error" {
					return &ConstraintSystem{}, sentinel // Error precedes validation/conflict.
				}
				return system, nil
			},
		}
		if mode == "session-and-error" {
			return session, sentinel
		}
		return session, nil
	}}
}

func ca04RetainedCatalog(t *testing.T) (*Catalog, map[string]func() bool, *int) {
	t.Helper()
	checks := map[string]func() bool{}
	calls := new(int)
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "main-notes.html")))
	opts := LoadOptions{Stylesheets: []Stylesheet{{CSS: "#notes{height:210px}"}}}
	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		*calls++
		fc09Watch(checks, "source", in.data.source)
		fc09Watch(checks, "document", in.data.source.document)
		fc09Watch(checks, "view", in.data)
		// Loading options and CSS have already been consumed. Callback mutation
		// must not affect publication or subsequent geometry resolution.
		opts.ConstraintLimits.Tokens = -1
		opts.Stylesheets[0].CSS = "invalid css"
		return nil, nil
	}}
	fc09Watch(checks, "loader", loader)
	opts.Constraints = loader
	catalog, err := Load(strings.NewReader(input), opts)
	if err != nil {
		t.Fatal(err)
	}
	return catalog, checks, calls
}

func TestCA04ImmutablePublication(t *testing.T) {
	catalog, checks, calls := ca04RetainedCatalog(t)
	for range 5 {
		runtime.GC()
	}
	for name, collected := range checks {
		if !collected() {
			t.Errorf("catalog retained %s", name)
		}
	}
	page, _ := catalog.Lookup("article")
	before := page.Frames()
	if before[0].ContentBox.H != 210 {
		t.Fatal("callback changed preflight geometry")
	}
	if _, known, err := page.data.base.boxes[3].Height().Evaluate(); err != nil || known {
		t.Fatal("default height leaked into the immutable base", known, err)
	}
	for _, h := range []float32{100, 490, 250, 100} {
		result, err := page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: h}})
		if err != nil {
			t.Fatal(err)
		}
		if h == 490 {
			if result.Outcome() != GeometryRejected {
				t.Fatal("invalid height accepted")
			}
		} else if result.Outcome() != GeometryResolved || result.Frames()[0].ContentBox.H != h {
			t.Fatal("mutable base/reparse", result.Frames())
		}
	}
	// Accessor mutations and a failed reload cannot disturb a retained catalog.
	copy := page.Frames()
	copy[0].ContentBox.H = 999
	sizing := page.Sizing()
	sizing[0].PreferredBorderBox.H = 999
	if failed, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, "height-position_err.html")))), LoadOptions{}); failed != nil || err == nil {
		t.Fatal("bad reload succeeded")
	}
	if !reflect.DeepEqual(before, page.Frames()) || *calls != 1 {
		t.Fatal("inspection/runtime invoked callbacks or mutated defaults")
	}
	runtime.KeepAlive(catalog)
}

func TestCA04IndependentLoads(t *testing.T) {
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "main-notes.html")))
	opts := LoadOptions{ConstraintLimits: dsl.Limits{Equations: 2}, Stylesheets: []Stylesheet{{CSS: "#notes{height:210px}"}}}
	for i := 0; i < 4; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			catalog, err := Load(strings.NewReader(input), opts)
			if err != nil {
				t.Fatal(err)
			}
			page, _ := catalog.Lookup("article")
			h := float32(100 + 10*i)
			result, err := page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: h}})
			if err != nil || result.Outcome() != GeometryResolved || result.Frames()[0].ContentBox.H != h || page.Frames()[0].ContentBox.H != 210 {
				t.Fatal("independent load/resolution", err)
			}
		})
	}
}

func TestCA04EdgesAndHardHeights(t *testing.T) {
	input := `<head><style>.page{width:300px;height:300px}.frame{position:fixed;flow-from:main;left:5px;top:10px;width:80px;height:40px;padding:3px;border:2px solid black}</style>` +
		ca02Block("edges", "frameA.bottom=100px") + `</head><body>` + ca02Page("edges")
	catalog, err := Load(strings.NewReader(input), LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := catalog.Lookup("edges")
	frame := page.Frames()[0]
	if ca00Rectangle(frame.BorderBox) != ([4]float64{5, 10, 90, 90}) || ca00Rectangle(frame.ContentBox) != ([4]float64{10, 15, 80, 80}) {
		t.Fatal("border/content conversion", frame)
	}
	input = string(ca00Bytes(t, filepath.Join(ca00Dir, "stacked.html")))
	input = strings.Replace(input, "main.bottom = notes.top", "main.bottom = notes.top\nnotes.bottom=100px\nnotes.height=55px", 1)
	catalog, err = Load(strings.NewReader(input), LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	page, _ = catalog.Lookup("stacked")
	if page.Frames()[1].ContentBox.H != 55 || page.Sizing()[1].PreferredContentBox.H != 40 {
		t.Fatal("CSS preference overrode implied height")
	}
	result, err := page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 2, Occupied: 30}})
	if err != nil || result.Outcome() != GeometryRejected || result.Rejection().Code != "geometry.constraints" {
		t.Fatal("hard height changed at runtime", err)
	}
	if failed, err := Load(strings.NewReader(input), LoadOptions{Stylesheets: []Stylesheet{{CSS: "#notes{max-height:50px}"}}}); failed != nil || !ca00HasCode(err, "geometry.size-bounds") {
		t.Fatal("default content bound ignored", err)
	}
}

func TestCA04ProtocolFixtures(t *testing.T) {
	var manifest struct {
		ExecutionGate string `json:"execution_gate"`
		Cases         []struct {
			ID, File, Loader, Outcome, Code, Reason, Cause string
			Calls                                          []string
			Source                                         ca00Source
			OrderedSources                                 []ca00Source `json:"ordered_sources"`
			Rectangles                                     [][4]float64
			Diagnostics                                    []ca00Diagnostic
		}
	}
	ca00Read(t, filepath.Join(ca00Dir, "protocol.json"), &manifest)
	for _, tc := range manifest.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			var calls []string
			sentinel := errors.New("callback failed")
			catalog, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, tc.File)))), LoadOptions{
				SourceName: tc.File, Constraints: ca04Loader(t, tc.Loader, &calls, sentinel),
			})
			if !slices.Equal(calls, tc.Calls) {
				t.Fatalf("callbacks = %v, want %v", calls, tc.Calls)
			}
			if tc.Code == "" {
				if err != nil || catalog == nil {
					t.Fatal(err)
				}
				var rectangles [][4]float64
				for _, id := range catalog.IDs() {
					page, _ := catalog.Lookup(id)
					rectangles = append(rectangles, ca00Rectangles(page.Frames())...)
					if tc.Outcome == "fixed" && page.data.base != nil || tc.Outcome == "declarative" && page.data.base == nil {
						t.Fatal("wrong equation source selected")
					}
					if tc.Outcome == "mixed" && (page.data.base == nil) != (id == "fixed-page") {
						t.Fatal("mixed contributions lost")
					}
				}
				if tc.Rectangles != nil && !reflect.DeepEqual(rectangles, tc.Rectangles) {
					t.Fatalf("rectangles = %v, want %v", rectangles, tc.Rectangles)
				}
				return
			}
			if catalog != nil || err == nil {
				t.Fatal("failed load published a catalog")
			}
			ds := err.(*LoadError).Diagnostics()
			if ds[0].Code != tc.Code {
				t.Fatalf("diagnostic = %v, want %s", err, tc.Code)
			}
			if tc.Source.Name != "" && (ds[0].Source.Name != tc.Source.Name || ds[0].Source.TemplateID != tc.Source.Template || tc.Source.Path != "" && ds[0].Source.Path != tc.Source.Path) {
				t.Fatal("source identity", ds[0].Source, tc.Source)
			}
			if len(tc.OrderedSources) != 0 {
				if len(ds) != len(tc.OrderedSources) {
					t.Fatal("diagnostic count", err)
				}
				for i, source := range tc.OrderedSources {
					if ds[i].Source.Name != source.Name || ds[i].Source.TemplateID != source.Template || ds[i].Source.Path != source.Path {
						t.Fatal("source order", err)
					}
				}
			}
			for i, want := range tc.Diagnostics {
				if ds[i].DSL != (DSLLocation{Start: want.Span.Bytes[0], End: want.Span.Bytes[1], Line: want.Span.Line, Column: want.Span.Column}) {
					t.Fatal("DSL location", ds[i])
				}
			}
			if tc.Cause == "callback-sentinel" && !errors.Is(err, sentinel) || tc.Cause == "polyn.ErrInconsistentEquation" && !errors.Is(err, polyn.ErrInconsistentEquation) {
				t.Fatal("original cause lost", err)
			}
		})
	}
}

func TestCA04GeometryFixtures(t *testing.T) {
	for _, model := range ca00Models(t) {
		t.Run(model.ID, func(t *testing.T) {
			opts := LoadOptions{SourceName: model.File}
			if model.Sheet != "" {
				opts.Stylesheets = []Stylesheet{{SourceName: model.Sheet, CSS: string(ca00Bytes(t, filepath.Join(ca00Dir, model.Sheet)))}}
			}
			catalog, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, model.File)))), opts)
			if model.Load.Outcome == "error" {
				if catalog != nil || !ca00HasCode(err, model.Load.Code) || model.Load.Cause != "" && !ca00HasCode(err, model.Load.Cause) {
					t.Fatal("default failure", err, model.Load)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			page, _ := catalog.Lookup(model.Template)
			if !reflect.DeepEqual(ca00Rectangles(page.Frames()), model.Load.Rectangles) {
				t.Fatal("default rectangles", page.Frames(), model.Load.Rectangles)
			}
			for i, f := range page.Sizing() {
				if ca00Rectangle(f.PreferredBorderBox) != model.Frames[i].Preferred {
					t.Fatal("lost CSS preferences", f)
				}
			}
			// Run twice and in reverse order too, including a rejected selection.
			trials := slices.Clone(model.Runtime)
			slices.Reverse(trials)
			for _, trial := range append(slices.Clone(model.Runtime), trials...) {
				var heights []HeightRequirement
				for i, f := range model.Frames {
					if f.ContentHeight {
						heights = append(heights, HeightRequirement{Frame: FrameID(i + 1), Occupied: trial.Occupied})
					}
				}
				result, err := page.ResolveHeights(context.Background(), heights)
				if err != nil {
					t.Fatal(err)
				}
				if trial.Outcome == "rejected" {
					if result.Outcome() != GeometryRejected || result.Rejection().Code != trial.Code || len(result.Frames()) != 0 {
						t.Fatal("runtime rejection", result, trial)
					}
				} else if result.Outcome() != GeometryResolved || !reflect.DeepEqual(ca00Rectangles(result.Frames()), trial.Rectangles) {
					t.Fatal("runtime rectangles", result.Frames(), trial.Rectangles)
				}
			}
			if !reflect.DeepEqual(ca00Rectangles(page.Frames()), model.Load.Rectangles) {
				t.Fatal("runtime changed default geometry")
			}
		})
	}
}

func TestCA04PreflightBeforeCallbacks(t *testing.T) {
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "late-reference_err.html")))
	for _, equation := range []string{"absent.top=10px", "main.top=1bp", "main.top=1e999*@page.height", "main.top=10px\nmain.top=20px"} {
		t.Run(equation, func(t *testing.T) {
			source := strings.Replace(input, "absent.top = 10px", equation, 1)
			if source == input && equation != "absent.top=10px" {
				t.Fatal("fixture replacement failed")
			}
			var calls []string
			catalog, err := Load(strings.NewReader(source), LoadOptions{Constraints: ca04Loader(t, "complete", &calls, nil)})
			if catalog != nil || err == nil || len(calls) != 0 {
				t.Fatal("declaration did not preflight before earlier callback", err, calls)
			}
		})
	}
	// Error paths after a successful declaration still stop subsequent callbacks.
	input = string(ca00Bytes(t, filepath.Join(ca00Dir, "mixed.html")))
	for _, mode := range []string{"begin-error", "session-and-error", "frame-error", "finish-error", "result-and-error"} {
		var calls []string
		sentinel := errors.New("stop")
		catalog, err := Load(strings.NewReader(input), LoadOptions{Constraints: ca04Loader(t, mode, &calls, sentinel)})
		if catalog != nil || !errors.Is(err, sentinel) || slices.Contains(calls, "begin:declared-page") {
			t.Fatal("callback error did not stop dispatch", mode, calls, err)
		}
	}
}

func TestCA04Limits(t *testing.T) {
	for _, limits := range []dsl.Limits{{InputBytes: -1}, {LineBytes: -1}, {Tokens: -1}, {Equations: -1}, {Diagnostics: -1}} {
		for _, file := range []string{"fixed.html", "main-notes.html"} {
			var calls []string
			catalog, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, file)))), LoadOptions{
				SourceName: file, ConstraintLimits: limits, Constraints: ca04Loader(t, "complete", &calls, nil),
			})
			if catalog != nil || !errors.Is(err, dsl.ErrOptions) || len(calls) != 0 {
				t.Fatal("invalid limits reached callbacks", err, calls)
			}
			d := err.(*LoadError).Diagnostics()[0]
			if d.Code != "constraints.dsl.limit" || d.Source.Name != file || d.Source.NodeID != 0 || d.DSL != (DSLLocation{}) {
				t.Fatal("fabricated options location", d)
			}
		}
	}
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "mixed.html")))
	input = strings.Replace(input, "</head>", ca02Block("fixed-page", "main.bottom = 70px\n")+"</head>", 1)
	opts := LoadOptions{ConstraintLimits: dsl.Limits{InputBytes: 19, LineBytes: 18, Tokens: 6, Equations: 1, Diagnostics: 1}}
	before := opts.ConstraintLimits
	for range 2 {
		if catalog, err := Load(strings.NewReader(input), opts); err != nil || catalog == nil {
			t.Fatal("per-block/per-load budget shared", err)
		}
	}
	if opts.ConstraintLimits != before {
		t.Fatal("limits mutated")
	}
	for _, limits := range []dsl.Limits{{InputBytes: 1}, {LineBytes: 1}, {Tokens: 1}, {Equations: 1}} {
		var calls []string
		catalog, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, "main-notes.html")))), LoadOptions{
			ConstraintLimits: limits, Constraints: ca04Loader(t, "complete", &calls, nil),
		})
		if catalog != nil || !errors.Is(err, dsl.ErrLimit) || len(calls) != 0 {
			t.Fatal("limit ignored", err, calls)
		}
		var cause dsl.Diagnostic
		if !errors.As(err, &cause) || cause.Limit == "" || err.(*LoadError).Diagnostics()[0].DSL.Line == 0 {
			t.Fatal("limit metadata lost", err)
		}
	}
	// Positive declarative work caps do not limit complete Go contributions.
	var calls []string
	if _, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, "fixed.html")))), LoadOptions{
		ConstraintLimits: dsl.Limits{Tokens: 1, InputBytes: 1}, Constraints: ca04Loader(t, "complete", &calls, nil),
	}); err != nil {
		t.Fatal(err)
	}
}
