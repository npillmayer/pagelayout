package template

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/template/dsl"
)

type ca07Counts struct {
	HTMLBytes, BlockBytes, LongestLineBytes int
	Frames, Tokens, Terms, Statements       int
	Equalities, ReleasedEdges, CSSAnchors   int
	BoxAlignmentEquations                   int
}

type ca07Case struct {
	Name, File, Template string
	Counts               ca07Counts
}

func ca07Cases(tb testing.TB) []ca07Case {
	tb.Helper()
	data, err := os.ReadFile("testdata/constraint-authoring/measurements.json")
	if err != nil {
		tb.Fatal(err)
	}
	var cases []ca07Case
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cases); err != nil {
		tb.Fatal(err)
	}
	if len(cases) != 4 {
		tb.Fatal("expected stack, two-main, transitive and ten-frame measurements")
	}
	return cases
}

type ca07Input struct {
	html        string
	block       string
	source      *templateCollection
	declaration parsedDeclaration
	geometry    templateGeometry
}

// Set up the exact ordinary-loading inputs outside each timed phase. No parser,
// binding, compiler or source-discovery implementation is duplicated here.
func ca07Prepare(tb testing.TB, c ca07Case) ca07Input {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("..", c.File))
	if err != nil {
		tb.Fatal(err)
	}
	input := ca07Input{html: string(data)}
	input.source, err = parseTemplateCollection(strings.NewReader(input.html), c.File)
	if err != nil {
		tb.Fatal(err)
	}
	styled, err := styleTemplateCollection(input.source)
	if err != nil {
		tb.Fatal(err)
	}
	validated, err := validateTemplateCollection(styled)
	if err != nil {
		tb.Fatal(err)
	}
	parsed, err := parseDeclarations(input.source, dsl.Options{})
	if err != nil || len(parsed) != 1 || len(validated.templates) != 1 || parsed[0].source.templateID != c.Template {
		tb.Fatal("expected one associated definition", err)
	}
	definition := validated.templates[0]
	frames, ds := resolvePreferredFrames(definition.frames, Rect{W: definition.page.width, H: definition.page.height})
	if len(ds) != 0 {
		tb.Fatal(ds)
	}
	input.block = input.source.declarations[0].text
	input.declaration = parsed[0]
	input.geometry = templateGeometry{id: c.Template, page: definition.page, frames: frames}
	return input
}

func ca07Measure(t *testing.T, input ca07Input) ca07Counts {
	t.Helper()
	counts := ca07Counts{HTMLBytes: len(input.html), BlockBytes: len(input.block), Frames: len(input.geometry.frames)}
	// HTML raw-text parsing has already normalized line endings. Count syntax
	// from the owned AST; budget-boundary checks below verify the token total
	// against the real tokenizer without introducing a second lexer.
	for _, line := range strings.Split(input.block, "\n") {
		counts.LongestLineBytes = max(counts.LongestLineBytes, len(line))
	}
	counts.Tokens = strings.Count(input.block, "\n")
	for _, statement := range input.declaration.document.Statements {
		counts.Statements++
		counts.Equalities += len(statement.Equals)
		counts.Tokens += len(statement.Equals)
		for _, sum := range statement.Sums {
			counts.Terms += len(sum.Terms)
			counts.Tokens += len(sum.Terms) - 1 // Binary + or - between terms.
			for _, term := range sum.Terms {
				if term.Kind == dsl.QuantityTerm {
					counts.Tokens += 3 // Name, dot, property.
					if term.Coefficient != nil {
						counts.Tokens += 2 // Numeric coefficient and star.
					}
				} else {
					counts.Tokens++ // One dimension (number plus unit), or zero.
				}
			}
		}
	}
	bound, err := bindDeclaration(input.declaration, input.source.byID[input.geometry.id], input.geometry)
	if err != nil {
		t.Fatal(err)
	}
	for _, edges := range bound.released {
		if edges.top {
			counts.ReleasedEdges++
		}
		if edges.bottom {
			counts.ReleasedEdges++
		}
	}
	counts.CSSAnchors = len(declarationAnchors(input.geometry, bound.released))
	// boxeq.NewBox submits four corner-alignment equations for each frame.
	counts.BoxAlignmentEquations = 4 * counts.Frames
	return counts
}

func TestCA07RepresentativeCounts(t *testing.T) {
	for _, c := range ca07Cases(t) {
		t.Run(c.Name, func(t *testing.T) {
			input := ca07Prepare(t, c)
			got := ca07Measure(t, input)
			if got != c.Counts {
				t.Fatalf("review representative counts explicitly; got %+v, want %+v", got, c.Counts)
			}
			if got.ReleasedEdges+got.CSSAnchors != 4*got.Frames {
				t.Fatal("missing or additional CSS edge anchor")
			}
			limits := dsl.Limits{InputBytes: got.BlockBytes, LineBytes: got.LongestLineBytes, Tokens: got.Tokens, Equations: got.Equalities}
			if _, err := dsl.Parse(input.block, dsl.Options{Limits: limits}); err != nil {
				t.Fatal("measured parser budget does not suffice", err)
			}
			for _, field := range []string{"InputBytes", "LineBytes", "Tokens", "Equations"} {
				lower := limits
				value := reflect.ValueOf(&lower).Elem().FieldByName(field)
				if value.Int() == 1 {
					continue // Zero means default, not a budget of zero.
				}
				value.SetInt(value.Int() - 1)
				_, err := dsl.Parse(input.block, dsl.Options{Limits: lower})
				var detail *dsl.Error
				if !errors.Is(err, dsl.ErrLimit) || !errors.As(err, &detail) || detail.Diagnostics()[0].Limit != field {
					t.Fatalf("measured %s boundary differs: %v", field, err)
				}
			}
			catalog, err := Load(strings.NewReader(input.html), LoadOptions{})
			if err != nil || catalog == nil {
				t.Fatal("representative collection does not load", err)
			}
			page, _ := catalog.Lookup(c.Template)
			if len(page.Frames()) != got.Frames {
				t.Fatal("missing published frames")
			}
			if c.Name == "editorial" {
				// Independently specified border/content rectangles in HTML order.
				want := []Rect{
					{X: 20, Y: 20, W: 560, H: 60},
					{X: 20, Y: 90, W: 560, H: 40},
					{X: 20, Y: 140, W: 170, H: 520},
					{X: 200, Y: 140, W: 170, H: 520},
					{X: 380, Y: 140, W: 200, H: 360},
					{X: 380, Y: 510, W: 200, H: 150},
					{X: 380, Y: 670, W: 200, H: 40},
					{X: 20, Y: 670, W: 350, H: 70},
					{X: 20, Y: 760, W: 40, H: 20},
					{X: 70, Y: 760, W: 510, H: 20},
				}
				for i, frame := range page.Frames() {
					if frame.BorderBox != want[i] || frame.ContentBox != want[i] {
						t.Fatalf("editorial frame %d: %+v, want %+v", i, frame, want[i])
					}
				}
			}
		})
	}
}

// Each operation consumes immutable setup and owns fresh work/output. Compile
// includes binding; it excludes CSS, snapshot/default completion and publication.
// Load includes every loading stage, but not file I/O or content pagination.
func BenchmarkConstraintAuthoring(b *testing.B) {
	for _, c := range ca07Cases(b) {
		b.Run(c.Name, func(b *testing.B) {
			input := ca07Prepare(b, c)
			b.Run("Parse", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := dsl.Parse(input.block, dsl.Options{}); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("Bind", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := bindDeclaration(input.declaration, input.source.byID[c.Template], input.geometry); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("Compile", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := compileDeclaration(input.declaration, input.source.byID[c.Template], input.geometry); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("Load", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Load(strings.NewReader(input.html), LoadOptions{}); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
