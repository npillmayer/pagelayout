package template

import (
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
)

func TestCA06DefaultFailuresMatchGo(t *testing.T) {
	for _, model := range ca00Models(t) {
		if model.Load.Outcome != "error" {
			continue
		}
		t.Run(model.ID, func(t *testing.T) {
			opts := LoadOptions{}
			if model.Sheet != "" {
				opts.Stylesheets = []Stylesheet{{CSS: string(ca00Bytes(t, filepath.Join(ca00Dir, model.Sheet)))}}
			}
			declared, err := Load(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, model.File)))), opts)
			opts.Constraints = ca00ReferenceLoader{t, model}
			reference, refErr := Load(strings.NewReader(ca00WithoutBlocks(t, model.File)), opts)
			if declared != nil || reference != nil {
				t.Fatal("partial catalog on default failure")
			}
			for _, failure := range []error{err, refErr} {
				if !ca00HasCode(failure, model.Load.Code) || model.Load.Cause != "" && !ca00HasCode(failure, model.Load.Cause) {
					t.Fatal("declarative/Go default failure differs", model.Load, failure)
				}
			}
		})
	}
}

func TestCA06LoadingIsolation(t *testing.T) {
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "main-notes.html")))
	type loaded struct {
		page *Template
		name string
		h    float32
	}
	// Retain all independent loads, including two with the same template/frame
	// IDs but different equations. Interleave runtime queries after failed loads.
	var retained []loaded
	for i, h := range []float32{100, 210, 250, 190} {
		name := fmt.Sprintf("source%d.html", i)
		source := input
		if i == 2 {
			source = strings.Replace(source, "main1.bottom = notes.bottom = main2.top", "main1.bottom = notes.bottom\nmain2.top = notes.bottom + 5px", 1)
		}
		opts := LoadOptions{SourceName: name, ConstraintLimits: dsl.Limits{Equations: 2 + i, InputBytes: 4096 + i}, Stylesheets: []Stylesheet{{CSS: fmt.Sprintf("#notes{height:%gpx}", h)}}}
		catalog, err := Load(strings.NewReader(source), opts)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := catalog.Lookup("article")
		retained = append(retained, loaded{p, name, h})
		// Bad limits and an unresolved edited declaration cannot poison any
		// previously loaded system or change another call's budget.
		opts.ConstraintLimits.Equations = 1
		if bad, err := Load(strings.NewReader(source), opts); bad != nil || !ca00HasCode(err, "constraints.dsl.limit") {
			t.Fatal("independent parser limit", err)
		}
		opts.ConstraintLimits.Equations = 10
		badSource := strings.Replace(source, "main1.bottom", "main1.height", 1)
		if bad, err := Load(strings.NewReader(badSource), opts); bad != nil || !ca00HasCode(err, "constraints.incomplete") {
			t.Fatal("unresolved reload", err)
		}
		opts.Stylesheets[0].CSS = "#notes{height:999px}"
	}
	for i, saved := range retained {
		t.Run(saved.name, func(t *testing.T) {
			t.Parallel()
			before := saved.page.Frames()
			gap := float32(0)
			if i == 2 {
				gap = 5
			}
			if before[0].ContentBox.H != saved.h || before[1].ContentBox.Y != 10+saved.h+gap {
				t.Fatal("load shared defaults")
			}
			for _, height := range []float32{30, 200, 490, 60, 30} {
				result, err := saved.page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: height}})
				if err != nil {
					t.Fatal(err)
				}
				if height == 490 {
					if result.Outcome() != GeometryRejected {
						t.Fatal("invalid query succeeded")
					}
					continue
				}
				frames := result.Frames()
				if result.Outcome() != GeometryResolved || frames[0].ContentBox.H != height || frames[1].ContentBox.Y != 10+height+gap {
					t.Fatal("independent equations changed", frames)
				}
				for _, frame := range frames {
					if frame.Source.Name != saved.name {
						t.Fatal("source identities shared")
					}
				}
			}
			if !reflect.DeepEqual(before, saved.page.Frames()) {
				t.Fatal("queries changed defaults")
			}
		})
	}
}

// Observe real loading allocations at the private stage boundaries, with no
// production instrumentation. Watch the string's backing bytes, not a local
// string header that could die while its allocation is still retained.
func ca06CompiledTemplate(t *testing.T) (*Template, map[string]func() bool) {
	t.Helper()
	checks := map[string]func() bool{}
	input := string(ca00Bytes(t, filepath.Join(ca00Dir, "main-notes.html")))
	input = strings.Replace(input, "main1.bottom =", strings.Repeat("# loading text\n", 1024)+"main1.bottom =", 1)
	c, declarations, geometries := ca03Prepare(t, input)
	d := declarations[0]
	g := geometries["article"]
	fc09Watch(checks, "source", c)
	fc09Watch(checks, "DOM", c.document)
	fc09Watch(checks, "definition", c.byID["article"])
	fc09Watch(checks, "block text", unsafe.StringData(c.declarations[0].text))
	fc09Watch(checks, "parsed document", d.document)
	fc09Watch(checks, "statements", &d.document.Statements[0])
	fc09Watch(checks, "sums", &d.document.Statements[0].Sums[0])
	for i, sum := range d.document.Statements[0].Sums {
		fc09Watch(checks, fmt.Sprint("terms", i), &sum.Terms[0])
	}
	fc09Watch(checks, "preferred workspace", &g.frames[0])
	system, err := compileDeclaration(d, c.byID["article"], g)
	if err != nil {
		t.Fatal(err)
	}
	fc09Watch(checks, "construction system", system)
	fc09Watch(checks, "construction solver", system.Solver)
	for id, box := range system.Boxes {
		fc09Watch(checks, fmt.Sprint("construction box", id), box)
	}
	p, err := ca03Default(system, g)
	if err != nil {
		t.Fatal(err)
	}
	// Prove that the snapshot owns equations independently of the compiler and
	// that parsed syntax is never consulted again during selected-height work.
	if err := system.Solver.AddEqualities([2]polyn.Expr{system.Boxes[3].Height(), polyn.Const(5)}); err != nil {
		t.Fatal(err)
	}
	d.document.Statements[0].Sums[0].Terms[0].Quantity.Name = "changed"
	return p, checks
}

func TestCA06CompilerPublicationLifetime(t *testing.T) {
	p, checks := ca06CompiledTemplate(t)
	for range 5 {
		runtime.GC()
	}
	for name, collected := range checks {
		if !collected() {
			t.Error("published template retains", name)
		}
	}
	// Check the actual published graph, including interfaces in the solver.
	// This covers value/map-only compiler environments that cannot be observed
	// by taking a weak pointer to a wrapper around their backing storage.
	ca06NoWorkspace(t, reflect.ValueOf(p), map[ca06WorkspaceVisit]bool{})
	public, _, _ := ca04RetainedCatalog(t)
	ca06NoWorkspace(t, reflect.ValueOf(public), map[ca06WorkspaceVisit]bool{})
	for _, h := range []float32{100, 490, 250, 100} {
		result, err := p.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: h}})
		if err != nil || h == 490 && result.Outcome() != GeometryRejected || h != 490 && (result.Outcome() != GeometryResolved || result.Frames()[0].ContentBox.H != h) {
			t.Fatal("publication reused loading state", result, err)
		}
	}
	if p.Frames()[0].ContentBox.H != 190 {
		t.Fatal("construction mutation changed published default")
	}
	runtime.KeepAlive(p)
}

func ca06DetachedResults(t *testing.T, public bool) ([]GeometryResult, map[string]func() bool) {
	t.Helper()
	var p *Template
	var checks map[string]func() bool
	if public {
		catalog, observed, _ := ca04RetainedCatalog(t)
		p, _ = catalog.Lookup("article")
		checks = observed
		fc09Watch(checks, "catalog", catalog)
	} else {
		p, checks = ca06CompiledTemplate(t)
	}
	fc09Watch(checks, "template handle", p)
	fc09Watch(checks, "compiled template", p.data)
	fc09Watch(checks, "private base", p.data.base)
	fc09Watch(checks, "base solver", p.data.base.solver)
	for id, box := range p.data.base.boxes {
		fc09Watch(checks, fmt.Sprint("base box", id), box)
	}
	var results []GeometryResult
	for _, h := range []float32{100, 490, 250} {
		result, err := p.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: h}})
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, result)
	}
	return results, checks
}

func TestCA06DetachedGeometryLifetime(t *testing.T) {
	for _, public := range []bool{false, true} {
		t.Run(fmt.Sprint("public=", public), func(t *testing.T) {
			results, checks := ca06DetachedResults(t, public)
			for range 5 {
				runtime.GC()
			}
			for name, collected := range checks {
				if !collected() {
					t.Error("numeric results retain", name)
				}
			}
			if results[0].Frames()[0].ContentBox.H != 100 || results[1].Outcome() != GeometryRejected || results[1].Rejection().Code != "geometry.receiving-size" || results[2].Frames()[0].ContentBox.H != 250 {
				t.Fatal("detached values/diagnostics changed")
			}
			runtime.KeepAlive(results)
		})
	}
}

type ca06WorkspaceVisit struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func ca06NoWorkspace(t *testing.T, v reflect.Value, seen map[ca06WorkspaceVisit]bool) {
	t.Helper()
	if !v.IsValid() {
		return
	}
	typ := v.Type()
	if typ.PkgPath() == reflect.TypeFor[dsl.Document]().PkgPath() {
		t.Fatalf("published graph retains parsed syntax: %s", typ)
	}
	switch typ {
	case reflect.TypeFor[declarationBindings](), reflect.TypeFor[map[frameID]verticalExceptions](), reflect.TypeFor[verticalExceptions](), reflect.TypeFor[[]declarationTerm](), reflect.TypeFor[declarationTerm](), reflect.TypeFor[declarationAnchor](), reflect.TypeFor[templateCollection](), reflect.TypeFor[templateSource](), reflect.TypeFor[constraintInputData]():
		t.Fatalf("published graph retains compiler workspace: %s", typ)
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		key := ca06WorkspaceVisit{typ: typ, ptr: v.Pointer()}
		if v.Kind() == reflect.Slice {
			key.len = v.Len()
		}
		if v.IsNil() || seen[key] {
			return
		}
		seen[key] = true
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			ca06NoWorkspace(t, v.Elem(), seen)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			ca06NoWorkspace(t, v.Field(i), seen)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			ca06NoWorkspace(t, v.Index(i), seen)
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			ca06NoWorkspace(t, it.Key(), seen)
			ca06NoWorkspace(t, it.Value(), seen)
		}
	}
}
