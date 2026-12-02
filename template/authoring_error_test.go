package template

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
)

func authoringLoadFailure(t *testing.T, file string) (*LoadError, *ConstraintAuthoringError) {
	t.Helper()
	catalog, err := LoadFS(os.DirFS("."), filepath.ToSlash(filepath.Join(ca00Dir, file)))
	if catalog != nil || err == nil {
		t.Fatal("expected whole-collection failure", catalog, err)
	}
	var load *LoadError
	var authoring *ConstraintAuthoringError
	if !errors.As(err, &load) || !errors.As(err, &authoring) {
		t.Fatal("missing load/authoring context", err)
	}
	return load, authoring
}

func TestConstraintAuthoringExplanations(t *testing.T) {
	for _, tc := range []struct {
		file, code string
		cause      error
		want       []string
	}{
		{"height-position_err.html", "constraints.incomplete", boxeq.ErrIncompleteBox, []string{
			"frameA.top, frameA.bottom", "border height is already fixed at 100px",
			"frameA.height releases both", "frameA.top = 10px", "later CSS overrides cannot move"}},
		{"zero-mention_err.html", "constraints.incomplete", boxeq.ErrIncompleteBox, []string{
			"Unresolved: frameA.top, frameA.height", "zero coefficients", "top and bottom anchors"}},
		{"cancelled-mention_err.html", "constraints.incomplete", boxeq.ErrIncompleteBox, []string{
			"frameA.height releases both", "cancelling terms", "border height is already fixed at 100px"}},
		{"redundant-mention_err.html", "constraints.incomplete", boxeq.ErrIncompleteBox, []string{
			"Unresolved: frameA.bottom, frameA.height", "CSS bottom anchors", "no separate fixed CSS-height"}},
		{"conflicting-constants_err.html", "constraints.system", polyn.ErrInconsistentEquation, []string{
			"where the contradiction was detected", "need not be its sole cause", "220px", "230px"}},
		{"unknown-frame_err.html", "constraints.dsl.reference", nil, []string{
			"case-sensitive HTML IDs", "not flow-channel names", `"frameA"`, `"frameB"`}},
		{"unknown-unit_err.html", "constraints.dsl.dimension", nil, []string{
			"px, pt, pc, in, cm, mm or q", "absolute length"}},
		{"syntax_err.html", "constraints.dsl.syntax", dsl.ErrSyntax, []string{
			"Constraint block excerpts", "Each noncomment line", "binary subtraction"}},
		{"external-block_err.html", "collection.head-content", nil, []string{
			"directly inside head", "do not use src"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			load, context := authoringLoadFailure(t, tc.file)
			if !ca00HasCode(load, tc.code) || tc.cause != nil && !errors.Is(load, tc.cause) {
				t.Fatal("category or original cause lost", load)
			}
			for _, text := range append([]string{"Constraint authoring failed", "Suggestion:"}, tc.want...) {
				if !strings.Contains(load.Error(), text) {
					t.Fatalf("missing %q:\n%s", text, load)
				}
			}
			if tc.code == "constraints.incomplete" {
				if load.Diagnostics()[0].DSL != (DSLLocation{}) || len(context.Excerpts()) == 0 {
					t.Fatal("combined failure needs related context without fabricated blame", load)
				}
			}
		})
	}
}

func authoringSource(t *testing.T, equations string) string {
	t.Helper()
	source := string(ca00Bytes(t, filepath.Join(ca00Dir, "fixed.html")))
	return strings.Replace(source, "</head>", ca02Block("exceptions", equations)+"</head>", 1)
}

func TestConstraintAuthoringBothSidesAndRepair(t *testing.T) {
	_, err := Load(strings.NewReader(authoringSource(t, "frameA.bottom = frameB.top")), LoadOptions{})
	var load *LoadError
	if !errors.As(err, &load) || len(load.Diagnostics()) != 2 {
		t.Fatal("expected both receivers to remain incomplete", err)
	}
	for i, name := range []string{"frameA", "frameB"} {
		var authoring *ConstraintAuthoringError
		if !errors.As(load.Diagnostics()[i], &authoring) || !strings.Contains(authoring.Explanation(), "References to "+name) || !strings.Contains(authoring.Explanation(), "either side") {
			t.Fatal("missing right/left side consequences", err)
		}
		if strings.Contains(authoring.Suggestion(), "data-frame-sizing") != (name == "frameB") {
			t.Fatal("content-height suggestion must be secondary-only", authoring)
		}
	}
	// The author makes the explicit choice. Error reporting never inserts it.
	catalog, err := Load(strings.NewReader(authoringSource(t, "frameA.bottom = frameB.top\nframeB.top = 120px")), LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := catalog.Lookup("exceptions")
	if page.Frames()[0].BorderBox.H != 110 || page.Frames()[1].BorderBox.Y != 120 {
		t.Fatal("explicit repair has unexpected geometry", page.Frames())
	}
}

func TestConstraintAuthoringCategoriesAndIsolation(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		limits     dsl.Limits
		code       string
		cause      error
		want       string
	}{
		{"budget", "frameA.top=10px", dsl.Limits{Tokens: 1}, "constraints.dsl.limit", dsl.ErrLimit, "does not establish"},
		{"configuration", "frameA.top=10px", dsl.Limits{Tokens: -1}, "constraints.dsl.limit", dsl.ErrOptions, "configuration is invalid"},
		{"numeric", "frameA.top=1e999*frameA.bottom", dsl.Limits{}, "constraints.numeric", nil, "numeric conversion"},
		{"bounds", "frameA.bottom=500px", dsl.Limits{}, "constraints.default", nil, "Affected frames: frameA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog, err := Load(strings.NewReader(authoringSource(t, tc.text)), LoadOptions{ConstraintLimits: tc.limits})
			var authoring *ConstraintAuthoringError
			if catalog != nil || !errors.As(err, &authoring) || !ca00HasCode(err, tc.code) || tc.cause != nil && !errors.Is(err, tc.cause) || !strings.Contains(authoring.Explanation(), tc.want) {
				t.Fatal("lost distinct failure category", err)
			}
			if tc.name == "configuration" && len(authoring.Excerpts()) != 0 {
				t.Fatal("configuration errors cannot claim to have parsed source")
			}
		})
	}
	// An unrelated callback failure is not blamed on a valid declaration.
	sentinel := errors.New("execution unavailable")
	loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { return nil, sentinel }}
	_, err := Load(strings.NewReader(authoringSource(t, "frameA.top=10px")), LoadOptions{Constraints: loader})
	var authoring *ConstraintAuthoringError
	if !errors.Is(err, sentinel) || errors.As(err, &authoring) {
		t.Fatal("callback execution misclassified", err)
	}
	// Runtime height rejection remains a geometry result, not an authoring error.
	catalog, err := LoadFS(os.DirFS("."), filepath.ToSlash(filepath.Join(ca00Dir, "main-notes.html")))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := catalog.Lookup("article")
	result, err := page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 3, Occupied: 490}})
	if err != nil || result.Outcome() != GeometryRejected || errors.As(result.Rejection(), &authoring) {
		t.Fatal("runtime outcome changed", result, err)
	}
}

func TestConstraintAuthoringExcerptsAndCopies(t *testing.T) {
	equation := "# café\r\n" + strings.Repeat(" ", 600) + "frameA.top = (10px) # " + strings.Repeat("é", 500)
	_, err := Load(strings.NewReader(authoringSource(t, equation)), LoadOptions{SourceName: "my-pages.html"})
	var authoring *ConstraintAuthoringError
	if !errors.As(err, &authoring) {
		t.Fatal(err)
	}
	excerpts := authoring.Excerpts()
	if len(excerpts) != 1 || len(excerpts[0].Text) > 240 || !excerpts[0].PrefixOmitted || !excerpts[0].SuffixOmitted || !strings.Contains(excerpts[0].Text, "frameA.top = (10px)") {
		t.Fatal("bounded excerpt lost the offending text", excerpts)
	}
	// HTML normalizes CRLF before assigning block locations.
	parsedText := strings.ReplaceAll(equation, "\r\n", "\n")
	x := excerpts[0]
	if x.Location.Line != 2 || parsedText[x.Location.Start:x.Location.End] != x.Text {
		t.Fatal("excerpt offsets do not address parsed text", x)
	}
	before := err.Error()
	excerpts[0].Text = "changed"
	excerpts[0].Location.Line = 999
	diagnostics := err.(*LoadError).Diagnostics()
	diagnostics[0].Message = "changed"
	if err.Error() != before || authoring.Excerpts()[0].Text == "changed" {
		t.Fatal("returned values mutate retained failure")
	}
	// Excerpts can contain invalid bytes/control characters; terminal formatting
	// must quote them instead of allowing an escape sequence to execute.
	_, err = Load(strings.NewReader(authoringSource(t, "frameA.top=(10px) # \x1b[31m")), LoadOptions{})
	if strings.Contains(err.Error(), "\x1b") {
		t.Fatal("raw terminal escape in diagnostic", err)
	}
}

func retainedAuthoringFailure(t *testing.T) (error, map[string]func() bool) {
	t.Helper()
	source := authoringSource(t, strings.Repeat("# explanation\n", 1024)+"frameA.height=100px")
	c, parsed, geometries := ca03Prepare(t, source)
	d, g := parsed[0], geometries["exceptions"]
	checks := map[string]func() bool{}
	fc09Watch(checks, "source", c)
	fc09Watch(checks, "DOM", c.document)
	fc09Watch(checks, "parsed document", d.document)
	fc09Watch(checks, "raw block", unsafe.StringData(c.declarations[0].text))
	system, err := compileDeclaration(d, c.byID["exceptions"], g)
	if err != nil {
		t.Fatal(err)
	}
	fc09Watch(checks, "construction solver", system.Solver)
	base, err := snapshotConstraints(system, g.frames, g.page.source)
	if err != nil {
		t.Fatal(err)
	}
	fc09Watch(checks, "base solver", base.solver)
	_, failures := resolveDefaultGeometry(g, base)
	if len(failures) == 0 {
		t.Fatal("expected an unresolved position")
	}
	for i, failure := range failures {
		failures[i] = withAuthoringContext(failure, declarationContext(c, d, g))
	}
	return newLoadError(failures), checks
}

func TestConstraintAuthoringFailureLifetime(t *testing.T) {
	err, checks := retainedAuthoringFailure(t)
	for range 5 {
		runtime.GC()
	}
	for name, collected := range checks {
		if !collected() {
			t.Error("failure retains", name)
		}
	}
	if !strings.Contains(err.Error(), "frameA.height=100px") || !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal(err)
	}
	runtime.KeepAlive(err)
}
