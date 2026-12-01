package template

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"golang.org/x/net/html"
)

const ca00Dir = "testdata/constraint-authoring"

// These manifests describe the authoring contract independently of a parser or
// compiler. These checks verify fixture integrity; dsl tests execute parsing,
// while declaration binding and loading have separate integration assertions.
func ca00Read(t *testing.T, name string, out any) {
	t.Helper()
	data := ca00Bytes(t, name)
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		t.Fatalf("%s: trailing JSON: %v", name, err)
	}
}

func ca00Bytes(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type ca00Span struct {
	Bytes        [2]int
	Line, Column int
}

type ca00Diagnostic struct {
	Phase, Code, Text, Reason string
	Span                      ca00Span
}

func ca00CheckSpan(t *testing.T, source, text string, span ca00Span) {
	t.Helper()
	start, end := span.Bytes[0], span.Bytes[1]
	if start < 0 || start > end || end > len(source) || source[start:end] != text {
		t.Fatalf("span %+v does not select %q in %q", span, text, source)
	}
	line, column := 1, 1
	for i := 0; i < start; i++ {
		switch source[i] {
		case '\r':
			if i+1 < start && source[i+1] == '\n' {
				i++
			}
			line, column = line+1, 1
		case '\n':
			line, column = line+1, 1
		default:
			column++ // Columns count bytes, including UTF-8 comment bytes.
		}
	}
	if span.Line != line || span.Column != column {
		t.Fatalf("span %+v: want line %d, column %d", span, line, column)
	}
}

func TestCA00SyntaxFixtureIntegrity(t *testing.T) {
	var manifest struct {
		BindingFrames []string `json:"binding_frames"`
		Cases         []struct {
			ID, Source, Parse string
			Equalities        int
			Statements        []struct {
				Sums [][]struct {
					Op, Kind, Text, Value, Coefficient string
					CoefficientSide                    string `json:"coefficient_side"`
					Span                               ca00Span
				}
			}
			Diagnostics []ca00Diagnostic
		}
	}
	ca00Read(t, "dsl/testdata/syntax.json", &manifest)
	seen := make(map[string]bool)
	for _, tc := range manifest.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			if tc.ID == "" || seen[tc.ID] || !utf8.ValidString(tc.Source) {
				t.Fatal("missing/duplicate identity or invalid source encoding")
			}
			seen[tc.ID] = true
			if tc.Parse != "success" && tc.Parse != "error" {
				t.Fatal("missing parse outcome")
			}
			if tc.Parse == "error" && (len(tc.Statements) != 0 || tc.Equalities != 0 || len(tc.Diagnostics) == 0) {
				t.Fatal("parse failure must suppress the entire result")
			}
			if tc.Parse == "success" && len(tc.Statements) == 0 {
				t.Fatal("successful parse needs a statement")
			}
			count, end := 0, 0
			for _, statement := range tc.Statements {
				if len(statement.Sums) < 2 {
					t.Fatal("each statement needs an equality")
				}
				count += len(statement.Sums) - 1
				for _, sum := range statement.Sums {
					if len(sum) == 0 || sum[0].Op != "+" {
						t.Fatal("missing first term or unary operator")
					}
					for _, term := range sum {
						ca00CheckSpan(t, tc.Source, term.Text, term.Span)
						if term.Span.Bytes[0] < end || term.Op != "+" && term.Op != "-" {
							t.Fatal("terms must retain source order and binary operation")
						}
						end = term.Span.Bytes[1]
						if !slices.Contains([]string{"quantity", "length", "zero"}, term.Kind) || term.Value == "" {
							t.Fatal("invalid flat term")
						}
						if term.Coefficient != "" {
							if term.Kind != "quantity" || term.CoefficientSide != "left" && term.CoefficientSide != "right" {
								t.Fatal("invalid coefficient term")
							}
							want := term.Coefficient + " * " + term.Value
							if term.CoefficientSide == "right" {
								want = term.Value + " * " + term.Coefficient
							}
							if term.Text != want {
								t.Fatal("coefficient spelling/order disagrees with source")
							}
						} else if term.Value != term.Text {
							t.Fatal("literal/reference spelling was lost")
						}
					}
				}
			}
			if count != tc.Equalities {
				t.Fatal("adjacent equality count")
			}
			lastLine := 0
			for _, d := range tc.Diagnostics {
				ca00CheckSpan(t, tc.Source, d.Text, d.Span)
				wantPhase := "binding"
				if tc.Parse == "error" {
					wantPhase = "parsing"
				}
				if d.Phase != wantPhase || d.Code == "" || d.Reason == "" || d.Span.Line <= lastLine {
					t.Fatal("diagnostic phase, identity or line recovery")
				}
				lastLine = d.Span.Line
			}
		})
	}
}

func TestCA00LimitRecipes(t *testing.T) {
	var manifest struct {
		Defaults map[string]int
		Options  []struct {
			ID, Outcome string
			Value       int
		}
		Recipes []struct {
			ID, Kind, Prefix, Repeat, Suffix string
			Counts, Measure                  []int
			Limit                            int
			Outcomes                         []string
		}
	}
	ca00Read(t, "dsl/testdata/limits.json", &manifest)
	wantDefaults := map[string]int{"input_bytes": 65536, "line_bytes": 4096, "tokens": 8192, "equalities": 256, "diagnostics": 32}
	if !reflect.DeepEqual(manifest.Defaults, wantDefaults) {
		t.Fatal("provisional default contract changed")
	}
	for _, recipe := range manifest.Recipes {
		t.Run(recipe.ID, func(t *testing.T) {
			if len(recipe.Counts) != 3 || len(recipe.Measure) != 3 || len(recipe.Outcomes) != 3 ||
				recipe.Measure[0] >= recipe.Limit || recipe.Measure[1] != recipe.Limit || recipe.Measure[2] <= recipe.Limit {
				t.Fatal("need below/at/above boundary cases")
			}
			for i, n := range recipe.Counts {
				source := recipe.Prefix + strings.Repeat(recipe.Repeat, n) + recipe.Suffix
				var measure int
				switch recipe.Kind {
				case "comment-padding":
					measure = len(source)
				case "comment-line":
					measure = strings.Index(source, "\r\n")
				case "flat-sum":
					measure = 5 + 2*n // a, dot, top, equal, dimension; plus/dimension pairs.
				case "chain":
					measure = strings.Count(source, "=")
				case "bad-lines":
					measure = strings.Count(source, "(\n")
				default:
					t.Fatal("unknown deterministic recipe")
				}
				if measure != recipe.Measure[i] || (measure > recipe.Limit) != (recipe.Outcomes[i] == "limit-error") {
					t.Fatal("recipe disagrees with its count/outcome")
				}
			}
		})
	}
}

type ca00GeometryModel struct {
	ID, File, Template, Program, Sheet, Declaration string
	Frames                                          []struct {
		ID            string
		Preferred     [4]float64
		ContentHeight bool `json:"content_height"`
		Released      []string
		Anchors       map[string]float64
	}
	AuthoredEqualities int `json:"authored_equalities"`
	CSSAnchorCount     int `json:"css_anchor_count"`
	AlignmentEquations int `json:"alignment_equations"`
	Load               ca00GeometryOutcome
	Runtime            []ca00GeometryOutcome
}

type ca00GeometryOutcome struct {
	Occupied             float32
	Outcome, Code, Cause string
	Rectangles           [][4]float64
}

func ca00Models(t *testing.T) []ca00GeometryModel {
	t.Helper()
	var manifest struct {
		Units, Rectangles string
		Models            []ca00GeometryModel
	}
	ca00Read(t, filepath.Join(ca00Dir, "geometry.json"), &manifest)
	if manifest.Units != "css-px" {
		t.Fatal("geometry fixture units")
	}
	return manifest.Models
}

func ca00Document(t *testing.T, file string) *html.Node {
	t.Helper()
	doc, err := html.Parse(bytes.NewReader(ca00Bytes(t, filepath.Join(ca00Dir, file))))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func ca00Visit(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for child := n.FirstChild; child != nil; {
		next := child.NextSibling
		ca00Visit(child, visit)
		child = next
	}
}

// A test-only copy without script blocks lets the existing CSS and Go-loader
// APIs check preferred rectangles and hand-written equations. It does not
// implement declaration discovery, parsing, binding or CSS exception selection.
func ca00WithoutBlocks(t *testing.T, file string) string {
	t.Helper()
	doc := ca00Document(t, file)
	ca00Visit(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "script" {
			n.Parent.RemoveChild(n)
		}
	})
	var out bytes.Buffer
	if err := html.Render(&out, doc); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

type ca00ReferenceLoader struct {
	t     *testing.T
	model ca00GeometryModel
}

type ca00ReferenceSession struct {
	system *ConstraintSystem
}

func (s ca00ReferenceSession) LoadFrame(FrameID) error            { return nil }
func (s ca00ReferenceSession) Finish() (*ConstraintSystem, error) { return s.system, nil }

func (l ca00ReferenceLoader) BeginTemplate(in ConstraintInput) (ConstraintSession, error) {
	l.t.Helper()
	model := l.model
	frames := in.Frames()
	if in.TemplateID() != model.Template || len(frames) != len(model.Frames) {
		l.t.Fatal("model/template association")
	}
	system := &ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: make(map[FrameID]*boxeq.Box)}
	for _, f := range frames {
		box, err := boxeq.NewBox(system.Solver)
		if err != nil {
			return nil, err
		}
		system.Boxes[f.ID] = box
	}
	count := 0
	for i, f := range frames {
		want := model.Frames[i]
		id, ok := in.FrameByHTMLID(want.ID)
		if !ok || id != f.ID || ca00Rectangle(f.BorderBox) != want.Preferred || f.BorderBox != f.ContentBox {
			l.t.Fatalf("CSS preference/source order: %+v != %+v", f, want)
		}
		node, _ := in.FrameElement(id)
		marker, _ := node.Attr("data-frame-sizing")
		if (marker == "content-height") != want.ContentHeight {
			l.t.Fatal("sizing marker")
		}
		b := system.Boxes[id]
		p := want.Preferred
		// Anchors are supplied by the reviewed manifest, never extracted from
		// equation text. Check them against independently styled CSS geometry.
		for _, edge := range []struct {
			name       string
			value      float64
			expression polyn.Expr
		}{{"left", p[0], b.Left()}, {"right", p[0] + p[2], b.Right()}, {"top", p[1], b.Top()}, {"bottom", p[1] + p[3], b.Bottom()}} {
			value, anchored := want.Anchors[edge.name]
			if anchored == slices.Contains(want.Released, edge.name) || anchored && value != edge.value {
				l.t.Fatal("fixed/released CSS edge contract")
			}
			if anchored {
				count++
				if err := system.Solver.AddEqualities([2]polyn.Expr{edge.expression, polyn.Const(value)}); err != nil {
					return nil, err
				}
			}
		}
	}
	if count != model.CSSAnchorCount || 4*len(frames) != model.AlignmentEquations {
		l.t.Fatal("generated and internal equation counts")
	}
	a := system.Boxes[frames[0].ID]
	var pairs [][2]polyn.Expr
	switch model.Program {
	case "main-notes":
		b, notes := system.Boxes[frames[1].ID], system.Boxes[frames[2].ID]
		pairs = append(pairs, [2]polyn.Expr{a.Bottom(), notes.Bottom()}, [2]polyn.Expr{notes.Bottom(), b.Top()})
	case "stacked":
		pairs = append(pairs, [2]polyn.Expr{a.Bottom(), system.Boxes[frames[1].ID].Top()})
	case "pinned-notes":
		pairs = append(pairs, [2]polyn.Expr{a.Top(), polyn.Const(0)})
	case "bottom-constant":
		pairs = append(pairs, [2]polyn.Expr{a.Bottom(), polyn.Const(220)})
	case "bottom-reversed":
		pairs = append(pairs, [2]polyn.Expr{polyn.Const(220), a.Bottom()})
	case "top-constant":
		pairs = append(pairs, [2]polyn.Expr{a.Top(), polyn.Const(20)})
	case "two-pass":
		pairs = append(pairs, [2]polyn.Expr{a.Top(), polyn.Const(20)}, [2]polyn.Expr{a.Bottom(), polyn.Const(220)})
	case "marked-height-position_err":
		pairs = append(pairs, [2]polyn.Expr{system.Boxes[frames[1].ID].Height(), polyn.Const(40)})
	case "height-position_err", "height-anchored":
		pairs = append(pairs, [2]polyn.Expr{a.Height(), polyn.Const(100)})
		if model.Program == "height-anchored" {
			pairs = append(pairs, [2]polyn.Expr{a.Top(), polyn.Const(10)})
		}
	case "zero-mention_err":
		pairs = append(pairs, [2]polyn.Expr{a.Bottom(), polyn.Const(220).Add(a.Top().Times(0))})
	case "cancelled-mention_err":
		pairs = append(pairs, [2]polyn.Expr{a.Height(), polyn.Const(100).Add(a.Top()).Subtract(a.Top())})
	case "redundant-mention_err":
		pairs = append(pairs, [2]polyn.Expr{a.Bottom(), a.Bottom()})
	case "alignment":
		b := system.Boxes[frames[1].ID]
		pairs = append(pairs, [2]polyn.Expr{a.Top(), b.Top()}, [2]polyn.Expr{b.Top(), polyn.Const(10)})
	case "inset":
		pairs = append(pairs, [2]polyn.Expr{a.Top(), polyn.Const(230)})
	default:
		l.t.Fatalf("missing explicit reference program %q", model.Program)
	}
	if len(pairs) != model.AuthoredEqualities {
		l.t.Fatal("authored equality count")
	}
	if err := system.Solver.AddEqualities(pairs...); err != nil {
		return nil, err
	}
	return ca00ReferenceSession{system}, nil
}

func ca00Rectangle(r Rect) [4]float64 {
	return [4]float64{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
}

func ca00Rectangles(frames []FrameInfo) [][4]float64 {
	var out [][4]float64
	for _, f := range frames {
		out = append(out, ca00Rectangle(f.BorderBox))
	}
	return out
}

func ca00HasCode(err error, code string) bool {
	var load *LoadError
	if errors.As(err, &load) {
		for _, d := range load.Diagnostics() {
			if d.Code == code || ca00HasCode(d.Unwrap(), code) {
				return true
			}
		}
	}
	var d diagnostic
	return errors.As(err, &d) && string(d.code) == code
}

func TestCA00GeometryReferencePrograms(t *testing.T) {
	for _, model := range ca00Models(t) {
		t.Run(model.ID, func(t *testing.T) {
			blocks := 0
			ca00Visit(ca00Document(t, model.File), func(n *html.Node) {
				if n.Type == html.ElementNode && n.Data == "script" {
					blocks++
					association, _ := attribute(n, "data-template")
					if association != model.Template || n.FirstChild == nil || n.FirstChild.Data != model.Declaration {
						t.Fatal("declaration no longer matches the reference program fixture")
					}
				}
			})
			if blocks != 1 {
				t.Fatal("reference geometry fixture needs exactly one declaration")
			}
			opts := LoadOptions{SourceName: model.File, Constraints: ca00ReferenceLoader{t, model}}
			if model.Sheet != "" {
				opts.Stylesheets = []Stylesheet{{SourceName: model.Sheet, CSS: string(ca00Bytes(t, filepath.Join(ca00Dir, model.Sheet)))}}
			}
			catalog, err := Load(strings.NewReader(ca00WithoutBlocks(t, model.File)), opts)
			if model.Load.Outcome == "error" {
				if catalog != nil || !ca00HasCode(err, model.Load.Code) || model.Load.Cause != "" && !ca00HasCode(err, model.Load.Cause) {
					t.Fatalf("default error = %v, want %+v", err, model.Load)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			page, ok := catalog.Lookup(model.Template)
			if !ok || !reflect.DeepEqual(ca00Rectangles(page.Frames()), model.Load.Rectangles) {
				t.Fatalf("default rectangles = %v, want %v", ca00Rectangles(page.Frames()), model.Load.Rectangles)
			}
			for _, trial := range model.Runtime {
				t.Run(fmt.Sprintf("occupied-%g", trial.Occupied), func(t *testing.T) {
					var requests []HeightRequirement
					for i, f := range model.Frames {
						if f.ContentHeight {
							requests = append(requests, HeightRequirement{Frame: FrameID(i + 1), Occupied: trial.Occupied})
						}
					}
					result, err := page.ResolveHeights(context.Background(), requests)
					if err != nil {
						t.Fatal(err)
					}
					if trial.Outcome == "rejected" {
						if result.Outcome() != GeometryRejected || result.Rejection().Code != trial.Code || len(result.Frames()) != 0 {
							t.Fatalf("rejection = %+v, want %s", result, trial.Code)
						}
					} else if result.Outcome() != GeometryResolved || !reflect.DeepEqual(ca00Rectangles(result.Frames()), trial.Rectangles) {
						t.Fatalf("runtime rectangles = %v, want %v", ca00Rectangles(result.Frames()), trial.Rectangles)
					}
					if !reflect.DeepEqual(ca00Rectangles(page.Frames()), model.Load.Rectangles) {
						t.Fatal("runtime trial changed the default")
					}
				})
			}
		})
	}
}

func TestCA00ConflictingConstants(t *testing.T) {
	solver := polyn.NewLinEqSolver()
	box, err := boxeq.NewBox(solver)
	if err != nil {
		t.Fatal(err)
	}
	err = solver.AddEqualities([2]polyn.Expr{box.Bottom(), polyn.Const(220)}, [2]polyn.Expr{box.Bottom(), polyn.Const(230)})
	if !errors.Is(err, polyn.ErrInconsistentEquation) {
		t.Fatalf("contradictory authored constants: %v", err)
	}
}

type ca00Source struct{ Name, Template, Path string }

func TestCA00LoadingProtocolFixtureIntegrity(t *testing.T) {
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
	files, seen := map[string]bool{}, map[string]bool{}
	for _, tc := range manifest.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			if tc.ID == "" || seen[tc.ID] || tc.Loader == "" || tc.Outcome == "" || tc.Calls == nil {
				t.Fatal("missing protocol identity, outcome or callback trace")
			}
			seen[tc.ID], files[tc.File] = true, true
			if (tc.Outcome == "load-error") != (tc.Code != "") {
				t.Fatal("load failure needs a diagnostic category")
			}
			doc := ca00Document(t, tc.File)
			indexed := &templateCollection{document: doc, sources: make(map[*html.Node]sourceRef)}
			indexed.indexSources(tc.File)
			byPath := make(map[string]*html.Node)
			for n, ref := range indexed.sources {
				byPath[ref.path] = n
			}
			var previous sourceNodeID
			for _, source := range tc.OrderedSources {
				n := byPath[source.Path]
				if n == nil || indexed.sources[n].nodeID <= previous {
					t.Fatal("diagnostic sources must follow block order")
				}
				previous = indexed.sources[n].nodeID
			}
			locations := append([]ca00Source{}, tc.OrderedSources...)
			if tc.Source.Path != "" {
				locations = append(locations, tc.Source)
			}
			for _, source := range locations {
				n := byPath[source.Path]
				if n == nil || source.Name != tc.File {
					t.Fatal("invalid source identity", source)
				}
				if n.Data == "script" {
					association, present := attribute(n, "data-template")
					if present && association != source.Template {
						t.Fatal("wrong explicit block association")
					}
				} else if indexed.sources[n].templateID != source.Template {
					t.Fatal("wrong template ancestry")
				}
			}
			for _, d := range tc.Diagnostics {
				n := byPath[tc.Source.Path]
				if n == nil || n.FirstChild == nil {
					t.Fatal("missing diagnostic block")
				}
				ca00CheckSpan(t, n.FirstChild.Data, d.Text, d.Span)
			}
		})
	}
	for _, model := range ca00Models(t) {
		files[model.File] = true
	}
	entries, err := filepath.Glob(filepath.Join(ca00Dir, "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range entries {
		if !files[filepath.Base(name)] {
			t.Fatal("HTML fixture has no expected result:", name)
		}
	}
}

// Until the declaration compiler is connected, loading must reject the blocks
// rather than publish CSS-only output. Replace this admission guard with public
// declarative assertions when implementing CA-04.
func TestCA00DataBlocksRemainUnadmitted(t *testing.T) {
	for _, file := range []string{"main-notes.html", "stacked.html", "alignment.html", "mixed.html"} {
		t.Run(file, func(t *testing.T) {
			catalog, err := Load(bytes.NewReader(ca00Bytes(t, filepath.Join(ca00Dir, file))), LoadOptions{SourceName: file})
			if catalog != nil || !ca00HasCode(err, "collection.head-content") {
				t.Fatal("data block must not be silently ignored", err)
			}
		})
	}
}
