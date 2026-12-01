package template

import (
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
)

// Build equations through the public lifecycle. Frame 1's hook refers forward
// to the next frame, whose box already exists. The manifest supplies expectations.
func fc03Loader(t *testing.T, gap float64, calls *[]string, edit func(*ConstraintSystem)) *fc02Loader {
	t.Helper()
	record := func(s string) {
		if calls != nil {
			*calls = append(*calls, s)
		}
	}
	return &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		record("begin")
		system := fc02System(t, in)
		frames := in.Frames()
		return &fc02Session{
			frame: func(id FrameID) error {
				record(fmt.Sprintf("frame:%d", id))
				f := frames[int(id)-1]
				c := system.Boxes[id].Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
				if id == frames[0].ID {
					c.Top(boxeq.Const(float64(f.BorderBox.Y)))
				}
				if int(id) < len(frames) {
					c.Bottom(system.Boxes[id+1].Top().Minus(gap))
				} else {
					c.Bottom(boxeq.Const(float64(f.BorderBox.Y) + float64(f.BorderBox.H)))
				}
				return c.Err()
			},
			finish: func() (*ConstraintSystem, error) {
				record("finish")
				if edit != nil {
					edit(system)
				}
				return system, nil
			},
		}, nil
	}}
}

func TestFC03DefaultFixtures(t *testing.T) {
	var table struct {
		Units  string
		Models []fc00Model
	}
	fc00Read(t, "geometry.json", &table)
	for _, model := range table.Models {
		t.Run(model.ID, func(t *testing.T) {
			var calls []string
			catalog, err := Load(strings.NewReader(fc02Source(t, model.File)), LoadOptions{SourceName: model.File, Constraints: fc03Loader(t, model.Gap, &calls, nil)})
			if err != nil {
				t.Fatal(err)
			}
			page, ok := catalog.Lookup(model.ID)
			if !ok {
				t.Fatal("missing template")
			}
			frames, sizing := page.Frames(), page.Sizing()
			for _, tc := range model.Cases {
				if !tc.Default {
					continue
				}
				for i, f := range frames {
					border, content := f.BorderBox, f.ContentBox
					if ([4]float64{float64(border.X), float64(border.Y), float64(border.W), float64(border.H)}) != tc.Border[i] || ([4]float64{float64(content.X), float64(content.Y), float64(content.W), float64(content.H)}) != tc.Content[i] {
						t.Fatalf("frame %d: %+v; want %v / %v", i, f, tc.Border[i], tc.Content[i])
					}
					pref := sizing[i].PreferredBorderBox
					if ([4]float64{float64(pref.X), float64(pref.Y), float64(pref.W), float64(pref.H)}) != model.Preferred[i] || sizing[i].ID != f.ID || sizing[i].ContentHeight != (i == len(frames)-1) || f.Source.Name != model.File {
						t.Fatalf("sizing/source: %+v / %+v", sizing[i], f.Source)
					}
				}
			}
			if !slices.Equal(calls, []string{"begin", "frame:1", "frame:2", "finish"}) {
				t.Fatal(calls)
			}
			if _, known, err := page.data.base.boxes[2].Height().Evaluate(); err != nil || known {
				t.Fatal("default leaked into base", known, err)
			}
			// Inspection and mutation of returned slices never reinvoke callbacks.
			for range 3 {
				copy := page.Sizing()
				copy[0].MinWidth = SizeBound{999, true}
				copy[0].PreferredBorderBox.W = 999
				if !reflect.DeepEqual(page.Sizing(), sizing) || !reflect.DeepEqual(page.Frames(), frames) || len(calls) != 4 {
					t.Fatal("inspection mutated catalog or invoked loader")
				}
			}
		})
	}
}

func TestFC03ProtocolFixtures(t *testing.T) {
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
		if tc.Gate != "FC-03" {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			var calls []string
			var original *ConstraintSystem
			opts := LoadOptions{SourceName: tc.File, Constraints: fc03Loader(t, 0, &calls, func(s *ConstraintSystem) { original = s })}
			switch tc.ID {
			case "nil-loader", "directive-without-system":
				opts.Constraints = nil
			case "nil-session":
				opts.Constraints = &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { calls = append(calls, "begin"); return nil, nil }}
			case "nil-result":
				opts.Constraints = &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) {
					calls = append(calls, "begin")
					return &fc02Session{frame: func(id FrameID) error { calls = append(calls, fmt.Sprintf("frame:%d", id)); return nil }, finish: func() (*ConstraintSystem, error) { calls = append(calls, "finish"); return nil, nil }}, nil
				}}
			case "alignment-is-not-absence", "cross-axis-width":
				opts.Constraints = &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
					s := fc02System(t, in)
					if tc.ID == "cross-axis-width" {
						fc00Chain(t, s.Boxes[1].Constrain().At(0, 0).Width(100))
						fc00Chain(t, s.Boxes[2].Constrain().Left(boxeq.Const(0)).Equal(s.Boxes[2].Width(), s.Boxes[2].Height().Times(2)))
					}
					return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
				}}
			case "hard-height-wins":
				opts.Constraints = fc03Loader(t, 0, &calls, func(s *ConstraintSystem) { fc00Chain(t, s.Boxes[2].Constrain().Height(55)) })
			case "default-outside-bound":
				opts.Stylesheets = []Stylesheet{{CSS: "#main {min-height:70px}"}}
			case "losing-nonmatching-bound":
				opts.Stylesheets = []Stylesheet{{SourceName: tc.Sheet, CSS: fc02Source(t, tc.Sheet)}}
			case "forward-reference", "missing-main-distribution", "directive-on-main", "bounds-conflict", "loader-mutation":
			default:
				t.Fatalf("unhandled FC-03 fixture %q", tc.ID)
			}
			catalog, err := Load(strings.NewReader(fc02Source(t, tc.File)), opts)
			if tc.Calls != nil && !slices.Equal(tc.Calls, calls) {
				t.Fatal("callback order", calls, tc.Calls)
			}
			if tc.Code != "" {
				if catalog != nil || err == nil {
					t.Fatal("invalid collection published", err)
				}
				ds := errorDiagnostics(t, err)
				for _, d := range ds {
					if string(d.code) != tc.Code {
						t.Fatal(err)
					}
				}
				if tc.SourceFrame != 0 && (len(ds) != 1 || !strings.HasSuffix(ds[0].source.path, fmt.Sprintf("/div[%d]", tc.SourceFrame))) {
					t.Fatal("lost frame source", err)
				}
				if tc.Sheet != "" && (ds[0].source.name != tc.Sheet || ds[0].source.nodeID != 0 || ds[0].css.line == 0) {
					t.Fatal("lost sheet source", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			page, _ := catalog.Lookup(catalog.IDs()[0])
			if tc.Outcome == "fixed" {
				if page.data.base != nil || page.Frames()[0].ContentBox.H != 60 || page.Frames()[1].ContentBox.H != 40 {
					t.Fatal("absence changed fixed geometry")
				}
			}
			if tc.ID == "hard-height-wins" && (page.Frames()[1].ContentBox.H != 55 || page.Sizing()[1].PreferredContentBox.H != 40) {
				t.Fatal("preference overrode hard height")
			}
			if tc.ID == "loader-mutation" {
				before := page.Frames()
				fc00Chain(t, original.Boxes[2].Constrain().Height(55))
				clear(original.Boxes)
				original.Solver = nil
				if !reflect.DeepEqual(before, page.Frames()) {
					t.Fatal("loader mutation affected defaults")
				}
				trial, err := page.data.base.clone(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				fc00Chain(t, trial.Boxes[2].Constrain().Height(30))
				if fc00Rect(t, trial.Boxes[1])[3] != 70 {
					t.Fatal("base acquired loader/default heights")
				}
			}
		})
	}
}

func TestFC03FixedBoundsAndUnresolvedPosition(t *testing.T) {
	for _, tc := range []struct {
		css  string
		code diagnosticCode
	}{
		{"min-width:80px;max-width:80px;min-height:auto;max-height:none", ""},
		{"max-height:0", codeGeometrySizeBounds}, {"min-height:31px", codeGeometrySizeBounds}, {"max-width:79px", codeGeometrySizeBounds},
	} {
		c, err := Load(strings.NewReader(profileHTML("", "", tc.css)), LoadOptions{})
		if tc.code == "" {
			if err != nil {
				t.Fatal(err)
			}
			p, _ := c.Lookup("a")
			if p.Frames()[0].ContentBox.W != 80 || p.Sizing()[0].MaxWidth != (SizeBound{80, true}) {
				t.Fatal("fixed bounds resized geometry")
			}
		} else if c != nil || err == nil || errorDiagnostics(t, err)[0].code != tc.code {
			t.Fatal("fixed bound not enforced", tc.css, err)
		}
	}
	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		s := fc02System(t, in)
		for _, b := range s.Boxes {
			fc00Chain(t, b.Constrain().Width(100))
		}
		return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
	}}
	if c, err := Load(strings.NewReader(fc02Source(t, "stacked.html")), LoadOptions{Constraints: loader}); c != nil || err == nil || errorDiagnostics(t, err)[0].code != codeConstraintsHorizontal {
		t.Fatal("unanchored width accepted", err)
	}
}

func TestFC03SourceOrderedCoupledDefaults(t *testing.T) {
	// The first secondary preference determines the second height. Submitting
	// both preferences (30 + 40) would contradict their authored total of 60.
	source := strings.ReplaceAll(fc02Source(t, "unresolved_err.html"), "flow-from:main", "flow-from:notes")
	source = strings.Replace(source, `<div id="main2" class="frame">`, `<div id="main2" class="frame" data-frame-sizing="content-height">`, 1)
	loader := fc03Loader(t, 0, nil, func(s *ConstraintSystem) { fc00Chain(t, s.Boxes[1].Constrain().Height(40)) })
	c, err := Load(strings.NewReader(source), LoadOptions{Constraints: loader})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := c.Lookup("unresolved")
	for i, want := range []float32{40, 30, 30} {
		if p.Frames()[i].ContentBox.H != want {
			t.Fatal("source-order completion lost an implied height", p.Frames())
		}
	}
	if _, known, err := p.data.base.boxes[2].Height().Evaluate(); err != nil || known {
		t.Fatal("completion leaked into base")
	}
}

func TestFC03WholeCollectionFailure(t *testing.T) {
	var source strings.Builder
	source.WriteString(`<style>.page{width:100px;height:100px}.frame{position:fixed;left:0;top:0;width:80px;height:30px;flow-from:main}</style><body>`)
	for _, id := range []string{"one", "two", "three"} {
		fmt.Fprintf(&source, `<template id="%s" data-type="page"><div class="page"><div class="frame"></div></div></template>`, id)
	}
	cause := errors.New("loader failure")
	var calls []string
	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		calls = append(calls, in.TemplateID())
		return &fc02Session{finish: func() (*ConstraintSystem, error) { return nil, nil }, frame: func(FrameID) error {
			if in.TemplateID() == "two" {
				return cause
			}
			return nil
		}}, nil
	}}
	c, err := Load(strings.NewReader(source.String()), LoadOptions{SourceName: "all.html", Constraints: loader})
	if c != nil || !errors.Is(err, cause) || !slices.Equal(calls, []string{"one", "two"}) {
		t.Fatal("failure published a partial catalog or continued callbacks", c, calls, err)
	}
	ds := errorDiagnostics(t, err)
	if len(ds) != 1 || ds[0].source.templateID != "two" || ds[0].source.name != "all.html" || ds[0].code != codeConstraintsLoader {
		t.Fatal("lost callback source", err)
	}
}

func TestFC03NumericAndQueryFailures(t *testing.T) {
	// The typography-facing numeric cases are below the source DU granularity;
	// exercise the same private default operation with detached typed preferences.
	for _, required := range []float32{0.1, 0.10000004, 1e-8} {
		in := fc02Input(t, fc02Source(t, "stacked.html"))
		in.data.geometry.frames[1].contentBox.H = required
		in.data.geometry.frames[1].sizing.minHeight = optionalBound{}
		// Put notes at zero so cancellation at the page bottom does not
		// obscure whether a rounded positive requirement still fits.
		loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
			s := fc02System(t, in)
			fc00Chain(t, s.Boxes[1].Constrain().At(0, 10).Width(100).Height(80))
			fc00Chain(t, s.Boxes[2].Constrain().At(0, 0).Width(100))
			return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
		}}
		base, err := loadConstraints(loader, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, ds := resolveDefaultGeometry(in.data.geometry, base)
		if required == float32(0.1) {
			if len(ds) != 0 || got[1].contentBox.H != required {
				t.Fatal("representable published requirement rejected", ds)
			}
			continue
		}
		if len(ds) == 0 || ds[0].code != codeConstraintsNumeric {
			t.Fatal("undershoot accepted", required, ds)
		}
	}
	in := fc02Input(t, fc02Source(t, "stacked.html"))
	base, err := loadConstraints(fc03Loader(t, 0, nil, nil), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	base.boxes[1] = nil // Fault injection: checked query errors cannot mean freedom.
	if got, ds := resolveDefaultGeometry(in.data.geometry, base); got != nil || len(ds) == 0 || ds[0].code != codeConstraintsSystem || !errors.Is(ds[0].cause, boxeq.ErrInvalidBox) {
		t.Fatal("query error was swallowed", ds)
	}
	for _, tc := range []struct {
		bottom float64
		want   diagnosticCode
	}{{101, codeConstraintsDefault}, {math.MaxFloat64, codeConstraintsNumeric}} {
		loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
			s := fc02System(t, in)
			fc00Chain(t, s.Boxes[1].Constrain().At(0, 0).Width(80).Bottom(boxeq.Const(tc.bottom)))
			return &fc02Session{finish: func() (*ConstraintSystem, error) { return s, nil }}, nil
		}}
		c, err := Load(strings.NewReader(profileHTML("", "height:100px", "")), LoadOptions{Constraints: loader})
		if c != nil || err == nil || errorDiagnostics(t, err)[0].code != tc.want {
			t.Fatal("incorrect default failure", tc.bottom, err)
		}
	}
}

func fc03RetainedCatalog(t *testing.T) (*Catalog, map[string]func() bool) {
	t.Helper()
	var source, view func() bool
	var original *ConstraintSystem
	loader := fc03Loader(t, 0, nil, func(s *ConstraintSystem) { original = s })
	begin := loader.begin
	loader.begin = func(in ConstraintInput) (ConstraintSession, error) {
		w, v := weak.Make(in.data.source.document), weak.Make(in.data)
		source, view = func() bool { return w.Value() == nil }, func() bool { return v.Value() == nil }
		return begin(in)
	}
	catalog, err := Load(strings.NewReader(fc02Source(t, "stacked.html")), LoadOptions{Constraints: loader})
	if err != nil {
		t.Fatal(err)
	}
	l, s := weak.Make(loader), weak.Make(original.Solver)
	return catalog, map[string]func() bool{"source": source, "view": view, "loader": func() bool { return l.Value() == nil }, "construction solver": func() bool { return s.Value() == nil }}
}

func TestFC03CatalogLifetimeAndConcurrentDefaults(t *testing.T) {
	catalog, collected := fc03RetainedCatalog(t)
	for range 5 {
		runtime.GC()
	}
	for name, check := range collected {
		if !check() {
			t.Errorf("catalog retained %s", name)
		}
	}
	page, _ := catalog.Lookup("stacked")
	frames := page.Frames()
	errs := make(chan error, 8)
	for range 8 {
		go func() {
			g := templateGeometry{id: page.ID(), page: pageInput{width: page.Page().Width, height: page.Page().Height}, frames: page.data.preferred}
			resolved, ds := resolveDefaultGeometry(g, page.data.base)
			if len(ds) != 0 {
				errs <- fmt.Errorf("default resolution: %v", ds)
				return
			}
			for i, f := range resolved {
				if f.info() != frames[i] {
					errs <- fmt.Errorf("default changed")
					return
				}
			}
			copy := page.Sizing()
			copy[0].PreferredBorderBox.W = 999
			errs <- nil
		}()
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(frames, page.Frames()) {
		t.Fatal("inspection/default clones changed catalog")
	}
	runtime.KeepAlive(catalog)
}
