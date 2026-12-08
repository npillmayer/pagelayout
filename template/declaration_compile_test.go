package template

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
)

// Test composition exercises the private compiler stages independently of loader
// dispatch. It does not interpret equations, select anchors or supply defaults.
func ca03Prepare(t *testing.T, input string, sheets ...Stylesheet) (*templateCollection, []parsedDeclaration, map[string]templateGeometry) {
	t.Helper()
	c := ca02Source(t, input)
	parsed, err := parseDeclarations(c, dsl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	styled, err := styleTemplateCollection(c, sheets...)
	if err != nil {
		t.Fatal(err)
	}
	validated, err := validateTemplateCollection(styled)
	if err != nil {
		t.Fatal(err)
	}
	geometries := make(map[string]templateGeometry)
	for _, definition := range validated.templates {
		frames, ds := resolvePreferredFrames(definition.frames, Rect{W: definition.page.width, H: definition.page.height})
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		geometries[definition.id] = templateGeometry{id: definition.id, page: definition.page, frames: frames}
	}
	return c, parsed, geometries
}

func ca03Default(system *ConstraintSystem, geometry templateGeometry) (*Template, error) {
	base, err := snapshotConstraints(system, geometry.frames, geometry.page.source)
	if err != nil {
		return nil, err
	}
	frames, ds := resolveDefaultGeometry(geometry, base)
	if len(ds) != 0 {
		return nil, orderedSourceError(ds)
	}
	preferred := geometry.frames
	geometry.frames = frames
	catalog := buildCatalog([]catalogInput{{geometry: geometry, preferred: preferred, base: base}})
	page, _ := catalog.Lookup(geometry.id)
	return page, nil
}

func TestCA03GeometryFixtures(t *testing.T) {
	for _, model := range ca00Models(t) {
		t.Run(model.ID, func(t *testing.T) {
			var sheets []Stylesheet
			if model.Sheet != "" {
				sheets = []Stylesheet{{SourceName: model.Sheet, CSS: string(ca00Bytes(t, filepath.Join(ca00Dir, model.Sheet)))}}
			}
			c, declarations, geometries := ca03Prepare(t, string(ca00Bytes(t, filepath.Join(ca00Dir, model.File))), sheets...)
			geometry := geometries[model.Template]
			declaration := declarations[0]
			before := renderHTML(t, c.document)
			bound, err := bindDeclaration(declaration, c.byID[model.Template], geometry)
			if err != nil {
				t.Fatal(err)
			}
			anchors := declarationAnchors(geometry, bound.released)
			if len(anchors) != model.CSSAnchorCount {
				t.Fatalf("CSS anchor count = %d, want %d", len(anchors), model.CSSAnchorCount)
			}
			var wantAnchors []declarationAnchor
			for i, frame := range geometry.frames {
				want := model.Frames[i]
				if ca00Rectangle(frame.borderBox) != want.Preferred || frame.sizing.contentHeight != want.ContentHeight {
					t.Fatal("fixture preferences/marker changed")
				}
				if got := bound.released[frame.id]; got.top != slices.Contains(want.Released, "top") || got.bottom != slices.Contains(want.Released, "bottom") {
					t.Fatalf("frame %s exceptions = %+v, want %v", want.ID, got, want.Released)
				}
				for _, property := range []string{"left", "right", "top", "bottom"} {
					if value, present := want.Anchors[property]; present {
						wantAnchors = append(wantAnchors, declarationAnchor{frame.id, property, value, frame.source})
					}
				}
			}
			if !reflect.DeepEqual(anchors, wantAnchors) {
				t.Fatalf("CSS anchors/order = %+v, want %+v", anchors, wantAnchors)
			}
			system, err := compileDeclaration(declaration, c.byID[model.Template], geometry)
			if err != nil {
				t.Fatal(err)
			}
			page, err := ca03Default(system, geometry)
			// Independently authored Go equations and manually reviewed expected
			// rectangles exercise the same existing snapshot/geometry boundary.
			reference, referenceErr := Load(strings.NewReader(ca00WithoutBlocks(t, model.File)), LoadOptions{
				Stylesheets: sheets, Constraints: ca00ReferenceLoader{t, model},
			})
			if model.Load.Outcome == "error" {
				for _, failure := range []error{err, referenceErr} {
					if !ca00HasCode(failure, model.Load.Code) || model.Load.Cause != "" && !ca00HasCode(failure, model.Load.Cause) {
						t.Fatalf("default error = %v, want %+v", failure, model.Load)
					}
				}
				if page != nil || reference != nil {
					t.Fatal("partial default publication")
				}
				return
			}
			if err != nil || referenceErr != nil {
				t.Fatal(err, referenceErr)
			}
			refPage, _ := reference.Lookup(model.Template)
			if got := ca00Rectangles(page.Frames()); !reflect.DeepEqual(got, model.Load.Rectangles) || !reflect.DeepEqual(got, ca00Rectangles(refPage.Frames())) {
				t.Fatalf("default rectangles = %v, want %v", got, model.Load.Rectangles)
			}
			for _, trial := range model.Runtime {
				var requests []HeightRequirement
				for i, frame := range model.Frames {
					if frame.ContentHeight {
						requests = append(requests, HeightRequirement{Frame: FrameID(i + 1), Occupied: trial.Occupied})
					}
				}
				for _, candidate := range []*Template{page, refPage} {
					result, err := candidate.ResolveHeights(context.Background(), requests)
					if err != nil {
						t.Fatal(err)
					}
					if trial.Outcome == "rejected" {
						if result.Outcome() != GeometryRejected || result.Rejection().Code != trial.Code || len(result.Frames()) != 0 {
							t.Fatalf("runtime rejection = %+v, want %+v", result, trial)
						}
					} else if result.Outcome() != GeometryResolved || !reflect.DeepEqual(ca00Rectangles(result.Frames()), trial.Rectangles) {
						t.Fatalf("runtime rectangles = %v, want %v", ca00Rectangles(result.Frames()), trial.Rectangles)
					}
				}
			}
			if renderHTML(t, c.document) != before || !reflect.DeepEqual(ca00Rectangles(page.Frames()), model.Load.Rectangles) {
				t.Fatal("compilation/runtime changed source or defaults")
			}
		})
	}
}

func ca03Declaration(t *testing.T, source sourceRef, text string) parsedDeclaration {
	t.Helper()
	doc, err := dsl.Parse(text, dsl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return parsedDeclaration{source: source, document: doc}
}

func TestCA03BindingFixtures(t *testing.T) {
	var manifest struct {
		BindingFrames []string `json:"binding_frames"`
		Cases         []struct {
			ID, Source, Parse string
			Equalities        int
			Statements        json.RawMessage
			Diagnostics       []ca00Diagnostic
		}
	}
	ca00Read(t, "dsl/testdata/syntax.json", &manifest)
	var frames strings.Builder
	for _, name := range manifest.BindingFrames {
		fmt.Fprintf(&frames, `<div id="%s"></div>`, name)
	}
	c := ca02Source(t, `<body><template id="binding" data-type="page"><div>`+frames.String()+`</div></template>`)
	source := sourceRef{name: "binding.html", templateID: "binding", nodeID: 1, path: "/html[1]/head[1]/script[1]"}
	geometry := templateGeometry{page: pageInput{width: 300, height: 510}}
	for _, tc := range manifest.Cases {
		if tc.Parse != "success" {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			bound, err := bindDeclaration(ca03Declaration(t, source, tc.Source), c.byID["binding"], geometry)
			if len(tc.Diagnostics) == 0 {
				if err != nil || bound == nil {
					t.Fatal(err)
				}
				return
			}
			if bound != nil || err == nil {
				t.Fatal("invalid binding succeeded")
			}
			d := err.(*LoadError).Diagnostics()[0]
			want := tc.Diagnostics[0]
			if d.Code != want.Code || d.DSL != (DSLLocation{Start: want.Span.Bytes[0], End: want.Span.Bytes[1], Line: want.Span.Line, Column: want.Span.Column}) || d.Source != publicSource(source) || d.CSS != (CSSLocation{}) {
				t.Fatalf("binding diagnostic = %+v, want %+v", d, want)
			}
			if tc.ID == "coefficient-overflow" {
				var cause *strconv.NumError
				if !errors.As(err, &cause) || !errors.Is(err, strconv.ErrRange) {
					t.Fatal("coefficient conversion cause lost", err)
				}
			}
			if tc.ID == "length-range" && d.Unwrap() == nil {
				t.Fatal("checked length conversion cause lost")
			}
		})
	}
}

func ca03Equation(t *testing.T, text string) (parsedDeclaration, *templateSource, templateGeometry) {
	t.Helper()
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "fixed.html")))
	input = strings.Replace(input, "</head>", ca02Block("exceptions", text)+"</head>", 1)
	c, declarations, geometries := ca03Prepare(t, input)
	return declarations[0], c.byID["exceptions"], geometries["exceptions"]
}

func ca03Value(t *testing.T, e polyn.Expr, want float64) {
	t.Helper()
	value, known, err := e.Evaluate()
	if err != nil || !known || math.Abs(value-want) > arithm.Epsilon {
		t.Fatalf("value = %g, known = %v, error = %v; want %g", value, known, err, want)
	}
}

func TestCA03UnitsAndFlatArithmetic(t *testing.T) {
	for _, tc := range []struct {
		literal string
		value   float64
	}{
		{"96px", 96}, {"72PT", 96}, {"6pc", 96}, {"1IN", 96}, {"2.54cm", 96}, {"25.4mM", 96}, {"101.6Q", 96},
		{".1mm", 18577.0 / 49152}, // Independently rounded physical DU / CSS-pixel DU.
		{".1px", 4915.0 / 49152}, {"1pt", 4.0 / 3},
		{"1e-999px", 0}, {"0", 0}, {".0", 0}, {"0e-999", 0},
	} {
		t.Run(tc.literal, func(t *testing.T) {
			d, definition, geometry := ca03Equation(t, "frameA.top="+tc.literal)
			bound, err := bindDeclaration(d, definition, geometry)
			if err != nil || bound.terms[1].value != tc.value {
				t.Fatalf("length conversion lost precision: %+v, %v; want %g", bound, err, tc.value)
			}
			system, err := compileDeclaration(d, definition, geometry)
			if err != nil {
				t.Fatal(err)
			}
			ca03Value(t, system.Boxes[1].Top(), tc.value)
			ca03Value(t, system.Boxes[1].Bottom(), 200) // The CSS bottom stays fixed.
		})
	}
	d, definition, geometry := ca03Equation(t, `frameA.top = @page.left + @page.top + 10px
frameA.height = 2 * frameB.height + @page.width - @page.right - 5px
frameB.top = 10px
frameB.height = @page.height * .1 - @page.bottom * .05`)
	system, err := compileDeclaration(d, definition, geometry)
	if err != nil {
		t.Fatal(err)
	}
	ca03Value(t, system.Boxes[1].Height(), 25)
	ca03Value(t, system.Boxes[2].Height(), 15)
	page, err := ca03Default(system, geometry)
	if err != nil || page == nil {
		t.Fatal(err)
	}
	for _, text := range []string{"frameA.top = 0px - 10px + 30px", "20px = frameA.top = frameB.top", "frameA.top=20px\nframeA.top=20px"} {
		d, definition, geometry = ca03Equation(t, text)
		system, err = compileDeclaration(d, definition, geometry)
		if err != nil {
			t.Fatal(err)
		}
		ca03Value(t, system.Boxes[1].Top(), 20)
	}
	// Nonzero unitless values are rejected by spelling before conversion, even
	// when float64 or physical DU would round them to zero.
	for _, text := range []string{"frameA.top=1e-999", "frameA.top=.000000001"} {
		if doc, err := dsl.Parse(text, dsl.Options{}); doc != nil || !errors.Is(err, dsl.ErrSyntax) {
			t.Fatal("nonzero unitless length accepted", text, err)
		}
	}
}

func TestCA03NamespacesAndUnnamedFrames(t *testing.T) {
	input := `<head><style>.page{width:220px;height:300px}.frame{position:fixed;left:0;top:10px;width:80px;height:40px;flow-from:main}</style>` +
		ca02Block("first-page", "main.bottom=70px") + ca02Block("second-page", "main.bottom=90px") + `</head><body>` +
		`<template id="first-page" data-type="page"><div class="page"><div id="main" class="frame"></div><div class="frame" style="left:100px"></div></div></template>` +
		`<template id="second-page" data-type="page"><div class="page"><div id="main" class="frame"></div><div id="foreign" class="frame" style="left:100px"></div></div></template>`
	c, declarations, geometries := ca03Prepare(t, input)
	for i, d := range declarations {
		g := geometries[d.source.templateID]
		system, err := compileDeclaration(d, c.byID[g.id], g)
		if err != nil {
			t.Fatal(err)
		}
		ca03Value(t, system.Boxes[1].Bottom(), float64(70+20*i))
		ca03Value(t, system.Boxes[2].Bottom(), 50) // Unnamed/unmentioned stays fixed.
	}
	d := ca03Declaration(t, declarations[0].source, "main.top=foreign.top")
	system, err := compileDeclaration(d, c.byID["first-page"], geometries["first-page"])
	if system != nil || !ca00HasCode(err, "constraints.dsl.reference") {
		t.Fatal("reference escaped its template", err)
	}
	for _, name := range []string{"FrameA", "main", "notes"} {
		d, definition, g := ca03Equation(t, name+".top=0px")
		if system, err := compileDeclaration(d, definition, g); system != nil || !ca00HasCode(err, "constraints.dsl.reference") {
			t.Fatal("name resolved by flow or without case", name, err)
		}
	}
	input = string(ca00Bytes(t, filepath.Join(ca00Dir, "fixed.html")))
	input = strings.ReplaceAll(input, "frameA", "page")
	input = strings.Replace(input, "</head>", ca02Block("exceptions", "page.height=@page.height-200px\npage.top=0px")+"</head>", 1)
	c, declarations, geometries = ca03Prepare(t, input)
	system, err = compileDeclaration(declarations[0], c.byID["exceptions"], geometries["exceptions"])
	if err != nil {
		t.Fatal(err)
	}
	ca03Value(t, system.Boxes[1].Height(), 100)
}

func TestCA03ConstructionFailures(t *testing.T) {
	for _, tc := range []struct {
		name, text, code string
		cause            error
		line             int
	}{
		{"contradiction", "frameA.bottom=220px\nframeA.bottom=230px", "constraints.system", polyn.ErrInconsistentEquation, 2},
		{"chain contradiction", "frameA.top=20px=30px", "constraints.system", polyn.ErrInconsistentEquation, 1},
		{"scaled page overflow", "frameA.top=1e308*@page.height", "constraints.numeric", polyn.ErrNonFinite, 1},
		{"coefficient sum overflow", "frameA.top=1e308*frameA.bottom+1e308*frameA.bottom", "constraints.numeric", polyn.ErrNonFinite, 1},
		{"constant sum overflow", "frameA.top=" + strings.Repeat("1e305*@page.height+", 5) + "1e305*@page.height", "constraints.numeric", polyn.ErrNonFinite, 1},
		{"solved value overflow", "frameA.top=1e305*@page.height", "constraints.numeric", polyn.ErrNonFinite, 1},
		{"earlier dependency overflow", "frameA.top=1e6*frameB.top\nframeB.top=1e298*@page.height", "constraints.numeric", polyn.ErrNonFinite, 2},
		{"overflow before cancellation", "frameA.top=1e308*frameA.bottom+1e308*frameA.bottom-1e308*frameA.bottom", "constraints.numeric", polyn.ErrNonFinite, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, definition, geometry := ca03Equation(t, tc.text)
			system, err := compileDeclaration(d, definition, geometry)
			if system != nil || !ca00HasCode(err, tc.code) || !errors.Is(err, tc.cause) {
				t.Fatalf("construction = %v, %v; want %s / %v", system, err, tc.code, tc.cause)
			}
			diagnostic := err.(*LoadError).Diagnostics()[0]
			if diagnostic.DSL.Line != tc.line || diagnostic.Source != publicSource(d.source) || diagnostic.CSS != (CSSLocation{}) {
				t.Fatal("lost authored location", diagnostic)
			}
			if tc.code == "constraints.system" {
				span := d.document.Statements[tc.line-1].Span
				if diagnostic.DSL.Start != span.Start || diagnostic.DSL.End != span.End {
					t.Fatal("construction must locate the whole statement")
				}
			}
			// Fresh compilation after failure sees the original inputs, not an
			// accepted prefix of the failed construction.
			good := ca03Declaration(t, d.source, "frameA.bottom=220px")
			system, err = compileDeclaration(good, definition, geometry)
			if err != nil {
				t.Fatal(err)
			}
			ca03Value(t, system.Boxes[1].Bottom(), 220)
		})
	}
	// Generated-anchor failures carry a frame identity and no fabricated DSL
	// location. Normally the geometry adapter prevents such an input.
	d, definition, geometry := ca03Equation(t, "frameA.bottom=220px")
	geometry.frames[0].borderBox.X = float32(math.NaN())
	system, err := compileDeclaration(d, definition, geometry)
	if system != nil || !errors.Is(err, polyn.ErrNonFinite) {
		t.Fatal("invalid generated anchor accepted", err)
	}
	diagnostic := err.(*LoadError).Diagnostics()[0]
	if diagnostic.Code != "constraints.numeric" || diagnostic.Source != publicSource(geometry.frames[0].source) || diagnostic.DSL != (DSLLocation{}) {
		t.Fatal("generated anchor has wrong source", diagnostic)
	}
}

func TestCA03BorderAnchors(t *testing.T) {
	input := `<head><style>.page{width:300px;height:300px}.frame{position:fixed;flow-from:main;left:5px;top:10px;width:80px;height:40px;padding:3px;border:2px solid black}</style>` +
		ca02Block("edges", "frameA.bottom=100px") + `</head><body>` + ca02Page("edges")
	c, declarations, geometries := ca03Prepare(t, input)
	g := geometries["edges"]
	system, err := compileDeclaration(declarations[0], c.byID["edges"], g)
	if err != nil {
		t.Fatal(err)
	}
	ca03Value(t, system.Boxes[1].Left(), 5)
	ca03Value(t, system.Boxes[1].Right(), 95)
	ca03Value(t, system.Boxes[1].Top(), 10)
	ca03Value(t, system.Boxes[1].Bottom(), 100)
	page, err := ca03Default(system, g)
	if err != nil {
		t.Fatal(err)
	}
	frame := page.Frames()[0]
	if ca00Rectangle(frame.BorderBox) != ([4]float64{5, 10, 90, 90}) || ca00Rectangle(frame.ContentBox) != ([4]float64{10, 15, 80, 80}) {
		t.Fatal("equations/anchors used content rather than border edges", frame)
	}
}

func TestCA03CompilerOwnership(t *testing.T) {
	d, definition, geometry := ca03Equation(t, "frameA.bottom=220px")
	first, err := compileDeclaration(d, definition, geometry)
	if err != nil {
		t.Fatal(err)
	}
	second, err := compileDeclaration(d, definition, geometry)
	if err != nil || first.Solver == second.Solver || first.Boxes[1] == second.Boxes[1] {
		t.Fatal("compilations share mutable construction state", err)
	}
	page, err := ca03Default(first, geometry)
	if err != nil {
		t.Fatal(err)
	}
	// Mutations of parser input, preferred geometry and a returned construction
	// system cannot change an independent compilation or the frozen snapshot.
	d.document.Statements[0].Sums[1].Terms[0].Literal.Number = "999"
	geometry.frames[0].borderBox.H = 999
	delete(first.Boxes, 1)
	_ = first.Solver.AddEqualities([2]polyn.Expr{polyn.Const(1), polyn.Const(2)})
	ca03Value(t, second.Boxes[1].Bottom(), 220)
	if page.Frames()[0].BorderBox.H != 210 {
		t.Fatal("catalog retained mutable construction input")
	}
}

func TestCA03ConcurrentCompilations(t *testing.T) {
	d, definition, geometry := ca03Equation(t, "frameA.bottom=220px")
	for i := 0; i < 4; i++ {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			system, err := compileDeclaration(d, definition, geometry)
			if err != nil {
				t.Fatal(err)
			}
			page, err := ca03Default(system, geometry)
			if err != nil || page.Frames()[0].BorderBox.H != 210 {
				t.Fatal("independent compiler/snapshot", err)
			}
			delete(system.Boxes, 1)
		})
	}
}
