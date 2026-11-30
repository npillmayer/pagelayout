package template

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/w3c-dom/style"
)

func fc02Source(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/constraints", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fc02Adapt(t *testing.T, input string, sheets ...Stylesheet) (*styledCollection, *validatedCollection, error) {
	t.Helper()
	source, err := parseTemplateCollection(strings.NewReader(input), "constraints.html")
	if err != nil {
		t.Fatal(err)
	}
	styled, err := styleTemplateCollection(source, sheets...)
	if err != nil {
		return nil, nil, err
	}
	validated, err := validateTemplateCollection(styled, constrainedProfile)
	return styled, validated, err
}

func fc02Input(t *testing.T, input string) constraintInput {
	t.Helper()
	styled, validated, err := fc02Adapt(t, input)
	if err != nil {
		t.Fatal(err)
	}
	definition := validated.templates[0]
	frames, ds := resolvePreferredFrames(definition.frames, Rect{W: definition.page.width, H: definition.page.height})
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	return newConstraintInput(styled.source, styled.source.templates[0], templateGeometry{id: definition.id, page: definition.page, frames: frames})
}

func TestFC02BoundGrammar(t *testing.T) {
	for _, key := range []string{"min-width", "max-width", "min-height", "max-height"} {
		for _, value := range []string{"0", "0px", "12px", "1pt", "2.54cm", boundDefault(key), "initial", "inherit", "unset"} {
			if code, err := checkProfileDeclaration(key, style.Property(value), constrainedProfile); err != nil {
				t.Errorf("%s:%s rejected: %s %v", key, value, code, err)
			}
		}
		wrongDefault := "auto"
		if boundDefault(key) == "auto" {
			wrongDefault = "none"
		}
		for _, value := range []string{"-1px", "-0.00000001px", "5%", "2em", "1rem", "1vh", "min-content", "max-content", "fit-content", "stretch", "revert", "revert-layer", wrongDefault} {
			if code, err := checkProfileDeclaration(key, style.Property(value), constrainedProfile); code != codeProfileValue || err == nil {
				t.Errorf("%s:%s accepted: %s %v", key, value, code, err)
			}
		}
		if code, err := checkProfileDeclaration(key, "10px", fixedProfile); code != codeProfileProperty || err == nil {
			t.Errorf("fixed profile admitted %s", key)
		}
	}
}

func TestFC02SizingMetadata(t *testing.T) {
	source := fc02Source(t, "stacked.html")
	styled, v, err := fc02Adapt(t, source, Stylesheet{CSS: `
#main { min-width:80px; max-width:2in; min-height:30px; max-height:none }
#notes { min-height:0; max-height:0; max-width:initial }
.unused { min-height:10px; max-width:unset }
`})
	if err != nil {
		t.Fatal(err)
	}
	frames := v.templates[0].frames
	want := []frameSizing{
		{minWidth: optionalBound{80, true}, maxWidth: optionalBound{192, true}, minHeight: optionalBound{30, true}},
		{contentHeight: true, minHeight: optionalBound{0, true}, maxHeight: optionalBound{0, true}},
	}
	for i, f := range frames {
		if f.sizing != want[i] || f.source != styled.source.sources[styled.source.templates[0].frames[i].element] {
			t.Fatalf("sizing/source %d: %+v", i, f)
		}
	}
	// Independent adaptation owns the values. The constrained input phase does
	// not resize preferences to the bounds or validate their final arrangement.
	input := fc02Input(t, source)
	if input.data.geometry.frames[1].sizing.minHeight != (optionalBound{40, true}) || input.Frames()[0].ContentBox.H != 80 {
		t.Fatal("sizing did not preserve the source preference/minimum")
	}
	frames[1].sizing.minHeight.value = 999
	if input.data.geometry.frames[1].sizing.minHeight.value != 40 {
		t.Fatal("metadata shared across adaptations")
	}
	if c, err := Load(strings.NewReader(source), LoadOptions{}); c != nil || err == nil || errorDiagnostics(t, err)[0].code != codeProfileProperty {
		t.Fatal("public loading enabled the bounds profile", err)
	}
}

func TestFC02SizingFailures(t *testing.T) {
	base := fc02Source(t, "stacked.html")
	for _, tc := range []struct {
		name, input string
		code        diagnosticCode
	}{
		{"main directive", fc02Source(t, "directive_err.html"), codeProfileFrameSizing},
		{"conflicting bounds", fc02Source(t, "bounds_err.html"), codeProfileSizeBounds},
		{"empty directive", strings.Replace(base, `data-frame-sizing="content-height"`, `data-frame-sizing`, 1), codeProfileFrameSizing},
		{"unknown directive", strings.Replace(base, `data-frame-sizing="content-height"`, `data-frame-sizing="CONTENT-HEIGHT"`, 1), codeProfileFrameSizing},
		{"html directive", strings.Replace(base, "<html>", `<html data-frame-sizing="content-height">`, 1), codeProfileFrameSizing},
		{"body directive", strings.Replace(base, "<body>", `<body data-frame-sizing="content-height">`, 1), codeProfileFrameSizing},
		{"page directive", strings.Replace(base, `class="page"`, `class="page" data-frame-sizing="content-height"`, 1), codeProfileFrameSizing},
		{"page numeric bound", strings.Replace(base, `class="page"`, `class="page" style="min-width:0"`, 1), codeProfileSizeBounds},
		{"html numeric bound", strings.Replace(base, "<html>", `<html style="max-height:100px">`, 1), codeProfileSizeBounds},
		{"body numeric bound", strings.Replace(base, "<body>", `<body style="min-height:0">`, 1), codeProfileSizeBounds},
		{"width conflict", strings.Replace(base, `id="main" class`, `id="main" style="min-width:101px;max-width:100px" class`, 1), codeProfileSizeBounds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, v, err := fc02Adapt(t, tc.input)
			if v != nil || err == nil {
				t.Fatal("invalid sizing accepted")
			}
			ds := errorDiagnostics(t, err)
			if len(ds) != 1 || ds[0].code != tc.code || ds[0].source.nodeID == 0 || ds[0].source.name != "constraints.html" {
				t.Fatal(err)
			}
		})
	}
	trimmed := strings.Replace(base, `data-frame-sizing="content-height"`, "data-frame-sizing=\" \tcontent-height\n\"", 1)
	if _, _, err := fc02Adapt(t, trimmed); err != nil {
		t.Fatal("trimmed directive rejected", err)
	}
}

func TestFC02BoundsAuditLosingDeclarations(t *testing.T) {
	base := fc02Source(t, "stacked.html")
	_, v, err := fc02Adapt(t, base, Stylesheet{SourceName: "audit.css", CSS: fc02Source(t, "audit_err.css")})
	if v != nil || err == nil {
		t.Fatal("losing/nonmatching additional declaration escaped inspection")
	}
	ds := errorDiagnostics(t, err)
	if len(ds) != 1 || ds[0].code != codeProfileValue || ds[0].source.name != "audit.css" || ds[0].source.nodeID != 0 || ds[0].source.path != "" || ds[0].css.line == 0 || ds[0].css.property != "min-height" {
		t.Fatal(err)
	}
	inline := strings.Replace(base, `id="notes" class`, `id="notes" style="min-height:2em;min-height:40px" class`, 1)
	_, v, err = fc02Adapt(t, inline)
	if v != nil || err == nil {
		t.Fatal("losing inline bound escaped inspection")
	}
	ds = errorDiagnostics(t, err)
	if len(ds) != 1 || !ds[0].css.inline || ds[0].source.nodeID == 0 || ds[0].code != codeProfileValue {
		t.Fatal(err)
	}
	// Head and added-sheet errors retain source/sheet order across repeated runs.
	head := strings.Replace(base, "</style>", ".absent { max-height:1em; max-height:20px }</style>", 1)
	var previous []diagnostic
	for range 3 {
		_, _, err := fc02Adapt(t, head, Stylesheet{SourceName: "a.css", CSS: ".none { min-width:1%; min-width:1px }"}, Stylesheet{SourceName: "b.css", CSS: ".none { max-width:1em }"})
		ds := errorDiagnostics(t, err)
		if len(ds) != 3 || ds[0].source.name != "constraints.html" || ds[1].source.name != "a.css" || ds[2].source.name != "b.css" {
			t.Fatal(err)
		}
		// Causes may be fresh allocations, so compare detached diagnostic values.
		if previous != nil {
			for i := range ds {
				if ds[i].Error() != previous[i].Error() || !reflect.DeepEqual(ds[i].source, previous[i].source) {
					t.Fatal("unstable diagnostic order")
				}
			}
		}
		previous = ds
	}
}
