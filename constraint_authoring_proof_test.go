package pagelayout_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template"
)

// The reference supplies a complete system. Its anchor list is explicit and
// independent of DSL parsing or the compiler's syntactic exception selection.
type ca06SideLoader struct{}

func (ca06SideLoader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	s := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.Solver)
		if err != nil {
			return nil, err
		}
		s.Boxes[f.ID] = b
	}
	for _, f := range in.Frames() {
		b := s.Boxes[f.ID]
		c := b.Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
		switch f.ID {
		case 1:
			c.Top(boxeq.Const(float64(f.BorderBox.Y))).Bottom(s.Boxes[3].Bottom())
		case 2:
			c.Top(s.Boxes[3].Bottom()).Bottom(boxeq.Const(float64(f.BorderBox.Y + f.BorderBox.H)))
		case 3:
			c.Top(boxeq.Const(float64(f.BorderBox.Y)))
		default:
			return nil, fmt.Errorf("unexpected receiver %d", f.ID)
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &constraintExampleSession{s}, nil
}

func ca06Collection(t *testing.T, name string) (declared, programmatic string) {
	t.Helper()
	data, err := os.ReadFile("testdata/frame-constraints/declarative-" + name + ".html")
	if err != nil {
		t.Fatal(err)
	}
	declared = string(data)
	start := strings.Index(declared, "<script ")
	end := strings.Index(declared, "</script>")
	if start < 0 || end < start {
		t.Fatal("missing fixture declaration")
	}
	return declared, declared[:start] + declared[end+len("</script>"):]
}

// Removing a head block changes source-node ordinals. Keep paths, template IDs,
// geometry, sizing, paint and content-source identities in equivalence checks.
func ca06Frames(frames []template.FrameInfo) []template.FrameInfo {
	for i := range frames {
		frames[i].Source.NodeID = 0
	}
	return frames
}

func TestCA06PublicGeometryEquivalence(t *testing.T) {
	for _, name := range []string{"main-notes", "transitive"} {
		t.Run(name, func(t *testing.T) {
			declared, goSource := ca06Collection(t, name)
			var loader template.ConstraintLoader = ca06SideLoader{}
			requests := [][]template.HeightRequirement{
				{{Frame: 3, Occupied: 20}}, {{Frame: 3, Occupied: 60}},
				{{Frame: 3, Occupied: 0}}, {{Frame: 3, Occupied: 66}},
				{{Frame: 3, Occupied: 20}}, nil, {{Frame: 1, Occupied: 20}}, {{Frame: 3, Occupied: -1}},
			}
			if name == "transitive" {
				loader = constraintExampleLoader{}
				requests = [][]template.HeightRequirement{
					{{Frame: 1, Occupied: 10}, {Frame: 4, Occupied: 25}},
					{{Frame: 4, Occupied: 65}, {Frame: 1, Occupied: 40}},
					{{Frame: 1, Occupied: 0}, {Frame: 4, Occupied: 0}},
					{{Frame: 1, Occupied: 41}, {Frame: 4, Occupied: 20}},
					{{Frame: 1, Occupied: 10}, {Frame: 4, Occupied: 25}},
					nil, {{Frame: 1, Occupied: 20}}, {{Frame: 1, Occupied: -1}, {Frame: 4, Occupied: 20}},
				}
			}
			for _, css := range []string{"", "#notes{height:30px;background:#abcdef}", "#notes{padding-bottom:4px}"} {
				opts := template.LoadOptions{SourceName: "same.html", Stylesheets: []template.Stylesheet{{CSS: css}}}
				a, err := template.Load(strings.NewReader(declared), opts)
				if err != nil {
					t.Fatal(err)
				}
				opts.Constraints = loader
				b, err := template.Load(strings.NewReader(goSource), opts)
				if err != nil {
					t.Fatal(err)
				}
				left, _ := a.Lookup("dynamic")
				right, _ := b.Lookup("dynamic")
				before := left.Frames()
				if !reflect.DeepEqual(ca06Frames(left.Frames()), ca06Frames(right.Frames())) || !reflect.DeepEqual(left.Sizing(), right.Sizing()) {
					t.Fatal("defaults/preferences differ", css)
				}
				resolved, rejected, invalid := 0, 0, 0
				for _, request := range requests {
					lr, le := left.ResolveHeights(t.Context(), request)
					rr, re := right.ResolveHeights(t.Context(), request)
					if lr.Outcome() != rr.Outcome() || !reflect.DeepEqual(ca06Frames(lr.Frames()), ca06Frames(rr.Frames())) {
						t.Fatal("resolution differs", css, request, lr, rr)
					}
					var ld, rd *template.GeometryDiagnostic
					if le != nil || re != nil {
						invalid++
						if !errors.As(le, &ld) || !errors.As(re, &rd) || lr.Outcome() != 0 {
							t.Fatal("execution failure differs", le, re)
						}
					} else if lr.Outcome() == template.GeometryRejected {
						rejected++
						ld, rd = lr.Rejection(), rr.Rejection()
					} else {
						resolved++
					}
					if ld != nil && (ld.Code != rd.Code || !reflect.DeepEqual(ld.Frames, rd.Frames)) {
						t.Fatal("failure category/context differs", ld, rd)
					}
				}
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				for _, tpl := range []*template.Template{left, right} {
					result, err := tpl.ResolveHeights(ctx, requests[0])
					if result.Outcome() != 0 || !errors.Is(err, context.Canceled) {
						t.Fatal("cancellation cause/publication", result, err)
					}
				}
				if resolved == 0 || rejected == 0 || invalid == 0 || !reflect.DeepEqual(before, left.Frames()) {
					t.Fatal("incomplete outcomes or mutated defaults")
				}
			}
		})
	}
}

func TestCA06RealFontPaginationEquivalence(t *testing.T) {
	for _, name := range []string{"main-notes", "transitive"} {
		t.Run(name, func(t *testing.T) {
			declared, goSource := ca06Collection(t, name)
			var loader template.ConstraintLoader = ca06SideLoader{}
			if name == "transitive" {
				loader = constraintExampleLoader{}
			}
			source := fc09Source(name == "transitive")
			reused := constrainedRealProof(t, source, declared, nil, map[string]func() bool{}, true)
			fresh := constrainedRealProof(t, source, declared, nil, map[string]func() bool{}, false)
			reference := constrainedRealProof(t, source, goSource, loader, map[string]func() bool{}, false)
			for _, out := range []*fc09Retained{&reused, &fresh, &reference} {
				for i := range out.geometry {
					out.geometry[i].Frames = ca06Frames(out.geometry[i].Frames)
				}
			}
			for _, other := range []fc09Retained{fresh, reference} {
				if !reflect.DeepEqual(reused.geometry, other.geometry) || !reflect.DeepEqual(reused.proofs, other.proofs) || !reflect.DeepEqual(reused.record, other.record) {
					t.Fatal("declarative/reused/Go pagination differs in geometry, glyphs, loss or activation")
				}
			}
			// Prove the unequal-width main chain is actually used, rather than
			// accepting a run that always skips its first receiver.
			bothMain := false
			seen := map[ca06Visit]bool{}
			for _, p := range reused.pages {
				var widths []float32
				for _, f := range p.Frames() {
					if f.Frame.Flow == "main" && len(f.Fragments()) > 0 {
						widths = append(widths, f.Frame.ContentBox.W)
					}
				}
				bothMain = bothMain || len(widths) == 2 && widths[0] != widths[1]
				ca06NoTemplateOwnership(t, reflect.ValueOf(p), seen)
			}
			if !bothMain || len(reused.pages) < 2 {
				t.Fatal("missing unequal-width continuation or multi-page coverage")
			}
			for range 5 {
				runtime.GC()
			}
			for _, out := range []fc09Retained{reused, fresh, reference} {
				for name, collected := range out.collected {
					if !collected() {
						t.Error("frozen output retained", name)
					}
				}
				for i, p := range out.pages {
					if !reflect.DeepEqual(out.proofs[i], pageProofs(t, p)) {
						t.Fatal("frozen output changed after closure/GC")
					}
					fc09Paint(t, p)
				}
			}
			runtime.KeepAlive(reused)
			runtime.KeepAlive(fresh)
			runtime.KeepAlive(reference)
		})
	}
}

// Inspect private reachability without exposing instrumentation in the API.
// Weak catalog handles alone cannot detect a retained private compiled template.
type ca06Visit struct {
	typ reflect.Type
	ptr uintptr
	len int
}

func ca06NoTemplateOwnership(t *testing.T, v reflect.Value, seen map[ca06Visit]bool) {
	t.Helper()
	if !v.IsValid() {
		return
	}
	typ := v.Type()
	if typ.PkgPath() == "github.com/npillmayer/pagelayout/template" {
		switch typ.Name() {
		case "Catalog", "Template", "compiledTemplate", "constraintBase", "ConstraintSystem", "templateCollection", "templateSource", "declarationBindings", "parsedDeclaration":
			t.Fatalf("frozen page reaches %s", typ)
		}
	}
	if strings.HasPrefix(typ.PkgPath(), "github.com/npillmayer/arithm/") || typ.PkgPath() == "github.com/npillmayer/pagelayout/template/dsl" {
		t.Fatalf("frozen page reaches solver/parser type %s", typ)
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		key := ca06Visit{typ: typ, ptr: v.Pointer()}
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
			ca06NoTemplateOwnership(t, v.Elem(), seen)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			ca06NoTemplateOwnership(t, v.Field(i), seen)
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			ca06NoTemplateOwnership(t, v.Index(i), seen)
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			ca06NoTemplateOwnership(t, it.Key(), seen)
			ca06NoTemplateOwnership(t, it.Value(), seen)
		}
	}
}
