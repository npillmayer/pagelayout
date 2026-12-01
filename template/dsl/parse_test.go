package dsl_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/npillmayer/pagelayout/template/dsl"
)

type fixtureSpan struct {
	Bytes        [2]int
	Line, Column int
}

type fixtureTerm struct {
	Op, Kind, Text, Value, Coefficient string
	CoefficientSide                    string `json:"coefficient_side,omitempty"`
	Span                               fixtureSpan
}

type fixtureStatement struct{ Sums [][]fixtureTerm }

type syntaxCase struct {
	ID, Source, Parse string
	Equalities        int
	Statements        []fixtureStatement
	Diagnostics       []struct {
		Phase, Code, Text, Reason string
		Span                      fixtureSpan
	}
}

func syntaxFixtures(t testing.TB) []syntaxCase {
	t.Helper()
	var manifest struct {
		BindingFrames []string `json:"binding_frames"`
		Cases         []syntaxCase
	}
	readFixture(t, "testdata/syntax.json", &manifest)
	return manifest.Cases
}

func readFixture(t testing.TB, path string, out any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		t.Fatal(err)
	}
}

func fixtureLocation(span dsl.Span) fixtureSpan {
	return fixtureSpan{Bytes: [2]int{span.Start, span.End}, Line: span.Line, Column: span.Column}
}

func parsedShape(source string, doc *dsl.Document) []fixtureStatement {
	var out []fixtureStatement
	for _, statement := range doc.Statements {
		s := fixtureStatement{}
		for _, sum := range statement.Sums {
			var terms []fixtureTerm
			for _, term := range sum.Terms {
				entry := fixtureTerm{Op: string(term.Operator), Kind: string(term.Kind),
					Text: source[term.Span.Start:term.Span.End], Span: fixtureLocation(term.Span)}
				if term.Kind == dsl.QuantityTerm {
					entry.Value = term.Quantity.Name + "." + term.Quantity.Property
				} else {
					entry.Value = term.Literal.Number + term.Literal.Unit
				}
				if term.Coefficient != nil {
					entry.Coefficient = term.Coefficient.Number
					entry.CoefficientSide = "right"
					if term.CoefficientFirst {
						entry.CoefficientSide = "left"
					}
				}
				terms = append(terms, entry)
			}
			s.Sums = append(s.Sums, terms)
		}
		out = append(out, s)
	}
	return out
}

func checkedDiagnostics(t testing.TB, source string, doc *dsl.Document, err error) []dsl.Diagnostic {
	t.Helper()
	if doc != nil || err == nil {
		t.Fatalf("failure returned doc=%+v err=%v", doc, err)
	}
	var failure *dsl.Error
	if !errors.As(err, &failure) {
		t.Fatalf("unstructured error: %T", err)
	}
	ds := failure.Diagnostics()
	if len(ds) == 0 || err.Error() == "" {
		t.Fatal("missing diagnostic")
	}
	for _, d := range ds {
		checkSpan(t, source, d.Span)
	}
	return ds
}

func TestContractSyntaxFixtures(t *testing.T) {
	for _, tc := range syntaxFixtures(t) {
		t.Run(tc.ID, func(t *testing.T) {
			doc, err := dsl.Parse(tc.Source, dsl.Options{})
			if tc.Parse == "error" {
				ds := checkedDiagnostics(t, tc.Source, doc, err)
				if !errors.Is(err, dsl.ErrSyntax) || len(ds) != len(tc.Diagnostics) {
					t.Fatalf("diagnostics = %+v, want %+v", ds, tc.Diagnostics)
				}
				for i, d := range ds {
					want := tc.Diagnostics[i]
					if d.Kind != dsl.SyntaxDiagnostic || fixtureLocation(d.Span) != want.Span ||
						tc.Source[d.Span.Start:d.Span.End] != want.Text {
						t.Fatalf("diagnostic %d = %+v, want %+v", i, d, want)
					}
				}
				return
			}
			if err != nil || doc == nil {
				t.Fatalf("Parse: %v", err)
			}
			checkDocument(t, tc.Source, doc)
			if got := parsedShape(tc.Source, doc); !reflect.DeepEqual(got, tc.Statements) {
				t.Fatalf("flat shape = %+v, want %+v", got, tc.Statements)
			}
			count := 0
			for _, s := range doc.Statements {
				count += len(s.Equals)
			}
			if count != tc.Equalities {
				t.Fatal("equality-chain count", count, tc.Equalities)
			}
			// Binding diagnostics in the manifest must not leak into Parse.
		})
	}
}

func checkSpan(t testing.TB, source string, span dsl.Span) {
	t.Helper()
	if span.Start < 0 || span.End < span.Start || span.End > len(source) {
		t.Fatalf("out-of-range span %+v", span)
	}
	prefix := strings.ReplaceAll(strings.ReplaceAll(source[:span.Start], "\r\n", "\n"), "\r", "\n")
	line := strings.Count(prefix, "\n") + 1
	column := len(prefix) - strings.LastIndex(prefix, "\n")
	if span.Line != line || span.Column != column {
		t.Fatalf("span %+v: want line %d column %d", span, line, column)
	}
}

func checkDocument(t testing.TB, source string, doc *dsl.Document) {
	t.Helper()
	if !utf8.ValidString(source) {
		t.Fatal("accepted invalid UTF-8")
	}
	if doc == nil || len(doc.Statements) == 0 {
		t.Fatal("empty success")
	}
	checkText := func(span dsl.Span, text string) {
		checkSpan(t, source, span)
		if source[span.Start:span.End] != text {
			t.Fatalf("span %+v: expected %q", span, text)
		}
	}
	checkLiteral := func(value dsl.Literal) {
		checkSpan(t, source, value.Span)
		checkText(value.NumberSpan, value.Number)
		if value.Unit != "" {
			checkText(value.UnitSpan, value.Unit)
		} else if value.UnitSpan != (dsl.Span{}) {
			t.Fatal("absent unit span")
		}
		if source[value.Span.Start:value.Span.End] != value.Number+value.Unit {
			t.Fatal("literal spelling")
		}
	}
	previous := 0
	for _, statement := range doc.Statements {
		checkSpan(t, source, statement.Span)
		if statement.Span.Start < previous || len(statement.Sums) < 2 || len(statement.Equals) != len(statement.Sums)-1 {
			t.Fatal("statement order/shape")
		}
		previous = statement.Span.End
		for i, sum := range statement.Sums {
			checkSpan(t, source, sum.Span)
			if len(sum.Terms) == 0 {
				t.Fatal("empty sum")
			}
			if i > 0 {
				checkText(statement.Equals[i-1], "=")
				if statement.Equals[i-1].Start < statement.Sums[i-1].Span.End || statement.Equals[i-1].End > sum.Span.Start {
					t.Fatal("equality placement")
				}
			}
			for j, term := range sum.Terms {
				checkSpan(t, source, term.Span)
				if j == 0 {
					if term.Operator != dsl.Add || term.OperatorSpan != (dsl.Span{}) {
						t.Fatal("unexpected unary operator")
					}
				} else {
					checkText(term.OperatorSpan, string(term.Operator))
					if term.OperatorSpan.Start < sum.Terms[j-1].Span.End || term.OperatorSpan.End > term.Span.Start {
						t.Fatal("term order")
					}
				}
				if term.Kind == dsl.QuantityTerm {
					q := term.Quantity
					checkText(q.NameSpan, q.Name)
					checkText(q.DotSpan, ".")
					checkText(q.PropertySpan, q.Property)
					checkSpan(t, source, q.Span)
					if term.Coefficient != nil {
						checkLiteral(*term.Coefficient)
						if term.Coefficient.Unit != "" {
							t.Fatal("dimensioned coefficient")
						}
						checkText(term.ScaleSpan, "*")
						if term.CoefficientFirst != (term.Coefficient.Span.End <= term.ScaleSpan.Start) {
							t.Fatal("coefficient order")
						}
					} else if term.ScaleSpan != (dsl.Span{}) {
						t.Fatal("unexpected scale span")
					}
				} else {
					if term.Kind != dsl.LengthTerm && term.Kind != dsl.ZeroTerm {
						t.Fatal("unknown term kind")
					}
					checkLiteral(term.Literal)
				}
			}
			if sum.Span.Start != sum.Terms[0].Span.Start || sum.Span.End != sum.Terms[len(sum.Terms)-1].Span.End {
				t.Fatal("sum extent")
			}
		}
		if statement.Span.Start != statement.Sums[0].Span.Start || statement.Span.End != statement.Sums[len(statement.Sums)-1].Span.End {
			t.Fatal("statement extent")
		}
	}
}

func TestContractLimitRecipes(t *testing.T) {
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
	readFixture(t, "testdata/limits.json", &manifest)
	defaults := dsl.DefaultLimits()
	actual := map[string]int{"input_bytes": defaults.InputBytes, "line_bytes": defaults.LineBytes,
		"tokens": defaults.Tokens, "equalities": defaults.Equations, "diagnostics": defaults.Diagnostics}
	if !reflect.DeepEqual(actual, manifest.Defaults) {
		t.Fatal("default work caps", actual)
	}
	for _, recipe := range manifest.Recipes {
		for i, count := range recipe.Counts {
			t.Run(fmt.Sprintf("%s/%d", recipe.ID, recipe.Measure[i]), func(t *testing.T) {
				opts := dsl.Options{}
				field := ""
				switch recipe.ID {
				case "input-bytes":
					opts.Limits.InputBytes, field = recipe.Limit, "InputBytes"
				case "line-bytes":
					opts.Limits.LineBytes, field = recipe.Limit, "LineBytes"
				case "tokens":
					opts.Limits.Tokens, field = recipe.Limit, "Tokens"
				case "equalities":
					opts.Limits.Equations, field = recipe.Limit, "Equations"
				case "diagnostics":
					opts.Limits.Diagnostics, field = recipe.Limit, "Diagnostics"
				default:
					t.Fatal("unknown recipe")
				}
				source := recipe.Prefix + strings.Repeat(recipe.Repeat, count) + recipe.Suffix
				doc, err := dsl.Parse(source, opts)
				if recipe.Outcomes[i] == "success" {
					if err != nil {
						t.Fatal(err)
					}
					checkDocument(t, source, doc)
					return
				}
				ds := checkedDiagnostics(t, source, doc, err)
				if recipe.Outcomes[i] == "limit-error" {
					if !errors.Is(err, dsl.ErrLimit) || ds[len(ds)-1].Limit != field || ds[len(ds)-1].Maximum != recipe.Limit {
						t.Fatal("limit identity", err)
					}
				} else if !errors.Is(err, dsl.ErrSyntax) || errors.Is(err, dsl.ErrLimit) {
					t.Fatal("syntax identity", err)
				}
				if field == "Diagnostics" && len(ds) > recipe.Limit {
					t.Fatal("diagnostic cap exceeded")
				}
			})
		}
	}
}

func TestOptionsAndBudgetsAreLocal(t *testing.T) {
	for _, limits := range []dsl.Limits{{InputBytes: -1}, {LineBytes: -1}, {Tokens: -1}, {Equations: -1}, {Diagnostics: -1}} {
		doc, err := dsl.Parse("", dsl.Options{Limits: limits})
		ds := checkedDiagnostics(t, "", doc, err)
		if !errors.Is(err, dsl.ErrOptions) || errors.Is(err, dsl.ErrSyntax) || ds[0].Kind != dsl.OptionsDiagnostic {
			t.Fatal("configuration precedes input", err)
		}
	}
	const source = "a.top=0"
	for range 3 {
		if _, err := dsl.Parse(source, dsl.Options{Limits: dsl.Limits{Tokens: 1}}); !errors.Is(err, dsl.ErrLimit) {
			t.Fatal(err)
		}
		doc, err := dsl.Parse(source, dsl.Options{})
		if err != nil {
			t.Fatal(err)
		}
		checkDocument(t, source, doc)
	}
	defaults := dsl.DefaultLimits()
	defaults.Tokens = 1
	if dsl.DefaultLimits().Tokens == 1 {
		t.Fatal("shared defaults")
	}
}

func TestFlatGrammarEdges(t *testing.T) {
	valid := []string{
		"\tA1 \t. bottom= @page . top + 1E+2PX # comment\r\n",
		"0=0", "frameA.height=0 * notes.height", "0e+999=0",
		"a.top=1EM", "a.top=1e2mm", "a.top=0px-5mm", "a.top=2*@page.width",
		"a.top=0 # replacement character: \ufffd",
	}
	for _, source := range valid {
		t.Run(source, func(t *testing.T) {
			doc, err := dsl.Parse(source, dsl.Options{})
			if err != nil {
				t.Fatal(err)
			}
			checkDocument(t, source, doc)
		})
	}
	invalid := []string{
		"a.top=1e-", "a.top=1e+px", "a.top=.", "a.top=1.2.3", "a.top=0 px",
		"a.top=10px*2", "a.top=2px*a.height", "a.top=2*3*a.height", "a.top=2/3*a.height",
		"a.top=0--1px", "a.top=-a.height", "a.top=0; a.top=1px", "1a.top=0", "a-b.top=0",
		"a.top=\n0", "a.top", "a.=0", "a.top=0=", "a.top=Inf", "a.top=@Page.top",
		"a.top=0\u00a0", "\ufeffa.top=0", "a.top=0\f", "a.top=\x00",
		"a.top=0 # invalid: \xff", "a.top=\xff", "# \xc0\xaf\na.top=0",
	}
	for _, source := range invalid {
		t.Run(source, func(t *testing.T) {
			doc, err := dsl.Parse(source, dsl.Options{})
			checkedDiagnostics(t, source, doc, err)
			if !errors.Is(err, dsl.ErrSyntax) {
				t.Fatal(err)
			}
		})
	}
}

func TestOwnedResultsAndErrors(t *testing.T) {
	const source = "a.top=2*b.height + 1px = @page.top"
	first, err := dsl.Parse(source, dsl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := dsl.Parse(source, dsl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := parsedShape(source, second)
	first.Statements[0].Sums[1].Terms[0].Coefficient.Number = "99"
	first.Statements[0].Sums[0].Terms[0].Quantity.Name = "changed"
	first.Statements[0].Equals[0].Start = 123
	first.Statements[0].Sums = nil
	if !reflect.DeepEqual(parsedShape(source, second), want) {
		t.Fatal("parses share mutable results")
	}
	_, err = dsl.Parse("(\n+", dsl.Options{})
	var failure *dsl.Error
	if !errors.As(err, &failure) {
		t.Fatal(err)
	}
	before := err.Error()
	ds := failure.Diagnostics()
	ds[0].Message = "changed"
	ds[0].Span.Start = 123
	children := failure.Unwrap()
	children[0] = nil
	if err.Error() != before || !errors.Is(err, dsl.ErrSyntax) {
		t.Fatal("error views share mutation")
	}
}

func TestNewlinesRecoveryAndLimitStops(t *testing.T) {
	for _, newline := range []string{"\n", "\r", "\r\n"} {
		// Newline is one token; EOF and comment contents are not tokens.
		source := "a.top=0 # café" + newline
		if _, err := dsl.Parse(source, dsl.Options{Limits: dsl.Limits{Tokens: 6}}); err != nil {
			t.Fatal(err)
		}
		doc, err := dsl.Parse(source, dsl.Options{Limits: dsl.Limits{Tokens: 5}})
		ds := checkedDiagnostics(t, source, doc, err)
		if !errors.Is(err, dsl.ErrLimit) || source[ds[0].Span.Start:ds[0].Span.End] != newline {
			t.Fatal("newline accounting", err)
		}
	}
	// Recovery skips tokens remaining on the bad line; the newline still counts.
	doc, err := dsl.Parse("( a.top=99px\na.top=0", dsl.Options{Limits: dsl.Limits{Tokens: 7}})
	ds := checkedDiagnostics(t, "( a.top=99px\na.top=0", doc, err)
	if len(ds) != 1 || errors.Is(err, dsl.ErrLimit) {
		t.Fatal("recovery should not tokenize the discarded suffix", err)
	}
	// A real work limit remains identifiable even with a full diagnostic list.
	source := "(\na.top=0"
	doc, err = dsl.Parse(source, dsl.Options{Limits: dsl.Limits{Tokens: 3, Diagnostics: 1}})
	ds = checkedDiagnostics(t, source, doc, err)
	if len(ds) != 1 || ds[0].Limit != "Tokens" {
		t.Fatal("work failure was masked", err)
	}
	// A malformed equality still consumes its work allocation.
	source = "0=(\n0=0"
	doc, err = dsl.Parse(source, dsl.Options{Limits: dsl.Limits{Equations: 1}})
	ds = checkedDiagnostics(t, source, doc, err)
	if len(ds) != 2 || ds[1].Limit != "Equations" {
		t.Fatal("failed-line work was refunded", err)
	}
}

func TestParallelIndependentParses(t *testing.T) {
	for i := 0; i < 12; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for _, source := range []string{"a.top=0", "a.top=-2px", "# café\ra.bottom=2*@page.height"} {
				doc, err := dsl.Parse(source, dsl.Options{})
				if err == nil {
					checkDocument(t, source, doc)
				} else {
					checkedDiagnostics(t, source, doc, err)
				}
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, tc := range syntaxFixtures(f) {
		f.Add(tc.Source)
	}
	f.Add("# invalid UTF-8: \xff\ra.top=0")
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 4096 {
			t.Skip()
		}
		opts := dsl.Options{Limits: dsl.Limits{InputBytes: 512, LineBytes: 128, Tokens: 128, Equations: 32, Diagnostics: 4}}
		doc, err := dsl.Parse(source, opts)
		if err == nil {
			checkDocument(t, source, doc)
		} else {
			ds := checkedDiagnostics(t, source, doc, err)
			if len(ds) > 4 {
				t.Fatal("diagnostic limit")
			}
		}
	})
}
