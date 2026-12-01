package template

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/npillmayer/pagelayout/template/dsl"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func ca02Block(id, text string) string {
	return `<script type="` + constraintMediaType + `" data-template="` + id + `">` + text + `</script>`
}

func ca02Page(id string) string {
	return `<template id="` + id + `" data-type="page"><div class="page"><div id="frameA" class="frame"></div></div></template>`
}

func ca02Source(t *testing.T, input string) *templateCollection {
	t.Helper()
	c, err := discoverTemplateCollection(strings.NewReader(input), "collection.html")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ca02Fixture(t *testing.T, name string) *templateCollection {
	t.Helper()
	c, err := discoverTemplateCollection(strings.NewReader(string(ca00Bytes(t, filepath.Join(ca00Dir, name)))), name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCA02DeclarationOrderAndAssociation(t *testing.T) {
	input := `<head>` + ca02Block("second-page", "frameA.top=0px\n") +
		ca02Block("first-page", "frameA.top=1px\n") + `</head><body>` + ca02Page("first-page") + ca02Page("second-page")
	c := ca02Source(t, input)
	if !slices.Equal(templateIDs(c), []string{"first-page", "second-page"}) || len(c.declarations) != 2 {
		t.Fatal("source inventories")
	}
	before := renderHTML(t, c.document)
	// Each block fits these caps individually; their combined input, token and
	// equality counts do not. Counters belong to a block, not the collection.
	options := dsl.Options{Limits: dsl.Limits{InputBytes: len(c.declarations[0].text), Tokens: 6, Equations: 1}}
	parsed, err := parseDeclarations(c, options)
	if err != nil || len(parsed) != 2 {
		t.Fatal(err)
	}
	for i, id := range []string{"second-page", "first-page"} {
		d := c.declarations[i]
		if d.source.templateID != id || parsed[i].source != d.source || d.source.name != "collection.html" ||
			d.source.path != fmt.Sprintf("/html[1]/head[1]/script[%d]", i+1) || d.source.nodeID == 0 {
			t.Fatal("lost explicit declaration source", d)
		}
		for node, ref := range c.sources {
			if ref.nodeID == d.source.nodeID && (node.Parent != c.head || ref.templateID != "") {
				t.Fatal("association overwrote actual ancestry")
			}
		}
	}
	parsed[0].document.Statements[0].Sums[0].Terms[0].Quantity.Name = "changed"
	again, err := parseDeclarations(c, dsl.Options{})
	if err != nil || again[0].document.Statements[0].Sums[0].Terms[0].Quantity.Name != "frameA" || renderHTML(t, c.document) != before {
		t.Fatal("parsing changed source or shared results")
	}
}

func TestCA02CarrierFixtures(t *testing.T) {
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
		structural := tc.Code == "collection.head-content" || tc.Code == "collection.body-content" ||
			tc.Code == "element.id-invalid" || tc.ID == "unknown-template_err"
		if !structural && tc.Code != "constraints.dsl.syntax" {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			input := string(ca00Bytes(t, filepath.Join(ca00Dir, tc.File)))
			c, err := discoverTemplateCollection(strings.NewReader(input), tc.File)
			if structural {
				if c != nil || err == nil {
					t.Fatal("invalid carrier or ID accepted")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				parsed, parseErr := parseDeclarations(c, dsl.Options{})
				if parsed != nil || parseErr == nil {
					t.Fatal("partial or successful syntax result for bad declaration")
				}
				err = parseErr
			}
			ds := errorDiagnostics(t, err)
			if string(ds[0].code) != tc.Code {
				t.Fatalf("code = %s, want %s: %v", ds[0].code, tc.Code, err)
			}
			if tc.Source.Path != "" {
				got := ds[0].source
				if got.name != tc.Source.Name || got.templateID != tc.Source.Template || got.path != tc.Source.Path {
					t.Fatalf("source = %+v, want %+v", got, tc.Source)
				}
			}
			if len(tc.OrderedSources) != 0 {
				if len(ds) != len(tc.OrderedSources) {
					t.Fatal("diagnostic count", err)
				}
				for i, want := range tc.OrderedSources {
					if ds[i].source.templateID != want.Template || ds[i].source.path != want.Path {
						t.Fatal("block/template order confused", err)
					}
				}
			}
			for i, want := range tc.Diagnostics {
				if ds[i].dsl != (DSLLocation{Start: want.Span.Bytes[0], End: want.Span.Bytes[1], Line: want.Span.Line, Column: want.Span.Column}) {
					t.Fatal("block-relative span", ds[i])
				}
			}
			for _, d := range ds {
				if d.css != (cssLocation{}) {
					t.Fatal("DSL diagnostic used CSS coordinates")
				}
				if structural && d.dsl != (DSLLocation{}) {
					t.Fatal("fabricated DSL location on carrier error")
				}
			}
		})
	}
}

func TestCA02CarrierProfile(t *testing.T) {
	block := ca02Block("page", "frameA.top=0px")
	for _, head := range []string{block, strings.Replace(block, constraintMediaType, " \tAPPLICATION/X-PAGELAYOUT-CONSTRAINTS ", 1),
		strings.Replace(block, `<script `, `<script id="metadata-id" class="metadata" `, 1)} {
		c := ca02Source(t, `<head>`+head+`</head><body>`+ca02Page("page"))
		if len(c.declarations) != 1 {
			t.Fatal("missing data block")
		}
	}
	for _, tc := range []struct{ name, input string }{
		{"empty src", `<head>` + strings.Replace(block, `<script `, `<script src="" `, 1) + `</head><body>` + ca02Page("page")},
		{"MIME parameters", `<head>` + strings.Replace(block, constraintMediaType, constraintMediaType+`;charset=utf-8`, 1) + `</head><body>` + ca02Page("page")},
		{"association case", `<head>` + ca02Block("Page", "frameA.top=0px") + `</head><body>` + ca02Page("page")},
		{"association whitespace", `<head>` + ca02Block(" page", "frameA.top=0px") + `</head><body>` + ca02Page("page")},
		{"empty association", `<head>` + ca02Block("", "frameA.top=0px") + `</head><body>` + ca02Page("page")},
		{"module", `<head>` + strings.Replace(block, constraintMediaType, "module", 1) + `</head><body>` + ca02Page("page")},
		{"ignored storage", `<body><template id="widget">` + block + `</template>` + ca02Page("page")},
		{"nested head template", `<head><template>` + block + `</template></head><body>` + ca02Page("page")},
		{"foreign script", `<body><svg>` + block + `</svg>` + ca02Page("page")},
		{"inside frame", `<body><template id="page" data-type="page"><div><div>` + block + `</div></div></template>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := discoverTemplateCollection(strings.NewReader(tc.input), tc.name)
			if c != nil || err == nil {
				t.Fatal("forbidden carrier accepted")
			}
		})
	}
	// An existing but malformed definition is not an unknown association.
	input := `<head>` + block + `</head><body>` + strings.Replace(ca02Page("page"), `id="frameA"`, `id="frame-a"`, 1)
	_, err := discoverTemplateCollection(strings.NewReader(input), "bad-frame.html")
	for _, d := range errorDiagnostics(t, err) {
		if d.code == codeConstraintsDSLReference {
			t.Fatal("cascading unknown-template error", err)
		}
	}
}

func TestCA02RawTextAndHTMLRepair(t *testing.T) {
	text := "# Höhe &#10; &amp; <template id='bogus' data-type='page'><div></div></template>\r\n\tframeA.top = 0px\rframeA.bottom=100px\n"
	c := ca02Source(t, ca02Block("page", text)+`<body>`+ca02Page("page"))
	want := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if len(c.templates) != 1 || len(c.templates[0].frames) != 1 || c.declarations[0].text != want {
		t.Fatalf("raw text/repair = %q", c.declarations[0].text)
	}
	parsed, err := parseDeclarations(c, dsl.Options{})
	if err != nil || len(parsed[0].document.Statements) != 2 {
		t.Fatal(err)
	}
	if span := parsed[0].document.Statements[0].Span; span.Line != 2 || span.Column != 2 || span.Start != strings.Index(want, "frameA") {
		t.Fatal("locations are not in parsed block text", span)
	}
	// A literal end tag terminates script raw text even inside a DSL comment.
	c = ca02Source(t, ca02Block("page", "frameA.top=0px\n# </script>")+`<body>`+ca02Page("page"))
	if c.declarations[0].text != "frameA.top=0px\n# " {
		t.Fatalf("script end tag ignored: %q", c.declarations[0].text)
	}
	if _, err := parseDeclarations(c, dsl.Options{}); err != nil {
		t.Fatal(err)
	}
	// Character references remain raw. Their error points into &amp;, not &.
	c = ca02Fixture(t, "raw-text_err.html")
	_, err = parseDeclarations(c, dsl.Options{})
	d := errorDiagnostics(t, err)[0]
	if !strings.Contains(c.declarations[0].text, "&amp;") || d.dsl.Start != strings.Index(c.declarations[0].text, "&amp;") {
		t.Fatal("decoded raw text a second time", err)
	}
	// HTML replaces NUL; positions must refer to the replacement text.
	c = ca02Source(t, ca02Block("page", "# \x00\nframeA.top=-1px")+`<body>`+ca02Page("page"))
	if c.declarations[0].text != "# \ufffd\nframeA.top=-1px" {
		t.Fatalf("unexpected HTML NUL repair: %q", c.declarations[0].text)
	}
	_, err = parseDeclarations(c, dsl.Options{})
	d = errorDiagnostics(t, err)[0]
	if d.dsl.Start != strings.Index(c.declarations[0].text, "-") || d.dsl.Line != 2 {
		t.Fatal("location refers to pre-repair input", err)
	}
}

func TestCA02FramesHaveRestrictedOptionalIDs(t *testing.T) {
	for _, id := range []string{"main", "main1", "notes17", "Main2", "ABC000", "z"} {
		c := parseCollectionOK(t, `<body>`+strings.Replace(ca02Page("page-with-hyphens"), `id="frameA"`, `id="`+id+`"`, 1))
		if c.templates[0].frames[0].id != 1 {
			t.Fatal("numeric FrameID changed")
		}
	}
	for _, id := range []string{"", "main-left", "main_1", "main1a", "1main", "é", "章", "a b", "main&#9;1", "main&#160;1"} {
		t.Run(id, func(t *testing.T) {
			c, err := parseTemplateCollection(strings.NewReader(`<body>`+strings.Replace(ca02Page("page"), `id="frameA"`, `id="`+id+`"`, 1)), "frame-id.html")
			if c != nil || err == nil {
				t.Fatal("invalid frame ID accepted")
			}
			ds := errorDiagnostics(t, err)
			if len(ds) != 1 || ds[0].code != codeInvalidElementID || ds[0].source.path != "/html[1]/body[1]/template[1]/div[1]/div[1]" {
				t.Fatal("frame diagnostic", err)
			}
		})
	}
	input := `<html id="html-context"><body id="body_context"><template id="page-with-hyphens" data-type="page"><div id="page-root"><div></div><div id="Main1"></div></div></template>`
	c := parseCollectionOK(t, input)
	if len(c.templates[0].frames) != 2 {
		t.Fatal("optional ID or another identity domain was restricted")
	}
	// Entity decoding precedes the ID check; duplicate IDs remain template-local.
	c = parseCollectionOK(t, `<body>`+strings.Replace(ca02Page("one"), `frameA`, `main&#49;`, 1)+strings.Replace(ca02Page("two"), `frameA`, `main1`, 1))
	if id, _ := attribute(c.templates[0].frames[0].element, "id"); id != "main1" {
		t.Fatal(id)
	}
}

func TestCA02DeclarationsStayOutOfStyling(t *testing.T) {
	css := `<style>.page{width:100px;height:100px}.frame{position:fixed;left:0;top:0;width:10px;height:10px;flow-from:main-flow} body > .page:only-child > .frame:first-child{width:20px} script ~ body .frame{width:99px}</style>`
	block := strings.Replace(ca02Block("page", "# <style>.frame{width:999px}</style>\nframeA.top=0px"), `<script `, `<script style="not: valid CSS ???" `, 1)
	c := ca02Source(t, `<head>`+css+block+`</head><body>`+ca02Page("page"))
	before := renderHTML(t, c.document)
	styled := styleCollectionOK(t, c)
	if len(styled.styles.sheets) != 1 || len(c.declarations) != 1 {
		t.Fatal("block became a stylesheet")
	}
	wantProperty(t, styled.templates[0], styled.templates[0].active.frames[0].element, "width", "20px")
	walkHTML(styled.templates[0].active.document, func(n *html.Node) {
		if n.DataAtom == atom.Script || n.DataAtom == atom.Head || n.DataAtom == atom.Template {
			t.Fatal("declaration/storage node entered selector ancestry")
		}
	})
	if renderHTML(t, c.document) != before {
		t.Fatal("styling changed source")
	}
	// Losing and nonmatching declarations are still checked before publication.
	for _, sheet := range []Stylesheet{{SourceName: "losing.css", CSS: ".absent{width:50%} .absent{width:10px}"}, {SourceName: "invalid.css", CSS: ".absent[ {width:10px}"}} {
		s, err := styleTemplateCollection(c, sheet)
		if err == nil {
			_, err = validateTemplateCollection(s)
		}
		if err == nil {
			t.Fatal("declaration support bypassed CSS audit")
		}
	}
}

func TestCA02DSLLocationsAndErrorOwnership(t *testing.T) {
	c := ca02Source(t, ca02Block("page", "# café\nframeA.top=-1px\nframeA.bottom=(100px)\n")+`<body>`+ca02Page("page"))
	parsed, err := parseDeclarations(c, dsl.Options{})
	if parsed != nil || !errors.Is(err, dsl.ErrSyntax) {
		t.Fatal("missing syntax cause or partial result", err)
	}
	failure := err.(*LoadError)
	ds := failure.Diagnostics()
	if len(ds) != 2 {
		t.Fatal(err)
	}
	for _, d := range ds {
		var cause dsl.Diagnostic
		if !errors.As(d, &cause) || d.DSL != (DSLLocation{Start: cause.Span.Start, End: cause.Span.End, Line: cause.Span.Line, Column: cause.Span.Column}) {
			t.Fatal("lost parser location/cause")
		}
		if d.CSS != (CSSLocation{}) || !strings.Contains(d.Error(), fmt.Sprintf("DSL %d:%d", d.DSL.Line, d.DSL.Column)) {
			t.Fatal("lost formatted DSL location")
		}
	}
	before := err.Error()
	ds[0].DSL.Start = 999
	ds[0].Source.TemplateID = "changed"
	internal := failure.diagnostics()
	internal[0].dsl.Line = 999
	children := failure.Unwrap()
	child := children[0].(Diagnostic)
	child.DSL.Line = 999
	children[0] = child
	c.declarations[0].text = "changed"
	if err.Error() != before || failure.Diagnostics()[0].DSL.Start == 999 || failure.Diagnostics()[0].DSL.Line == 999 {
		t.Fatal("diagnostic storage shared with caller")
	}
	for _, options := range []dsl.Options{{Limits: dsl.Limits{Tokens: 1}}, {Limits: dsl.Limits{InputBytes: 1}}, {Limits: dsl.Limits{Tokens: -1}}} {
		c := ca02Fixture(t, "main-notes.html")
		p, err := parseDeclarations(c, options)
		if p != nil || err == nil || errorDiagnostics(t, err)[0].code != codeConstraintsDSLLimit {
			t.Fatal("limit mapping", err)
		}
		if !errors.Is(err, dsl.ErrLimit) && !errors.Is(err, dsl.ErrOptions) {
			t.Fatal("limit cause", err)
		}
	}
}

func TestCA02DiagnosticOrdering(t *testing.T) {
	first := sourceRef{name: "pages.html", nodeID: 10}
	later := sourceRef{name: "pages.html", nodeID: 20}
	sheet1 := sourceRef{name: "first.css", stylesheet: 1}
	sheet2 := sourceRef{name: "second.css", stylesheet: 2}
	input := []diagnostic{
		{source: sheet2, message: "sheet2"},
		{source: later, dsl: DSLLocation{Start: 0, End: 1, Line: 1, Column: 1}, message: "later-block"},
		{source: first, dsl: DSLLocation{Start: 20, End: 21, Line: 2, Column: 1}, message: "later-span"},
		{source: first, css: cssLocation{line: 7}, message: "css-first"},
		{source: first, dsl: DSLLocation{Start: 0, End: 1, Line: 1, Column: 1}, message: "first-span"},
		{source: first, css: cssLocation{line: 1}, message: "css-second"},
		{source: sheet1, message: "sheet1"},
	}
	err := orderedSourceError(input)
	var got []string
	for _, d := range errorDiagnostics(t, err) {
		got = append(got, d.message)
	}
	want := []string{"css-first", "css-second", "first-span", "later-span", "later-block", "sheet1", "sheet2"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

type ca02FS struct {
	fs.FS
	closeError error
	closes     int
}
type ca02File struct {
	fs.File
	owner *ca02FS
}

func (f *ca02FS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &ca02File{File: file, owner: f}, nil
}
func (f *ca02File) Close() error {
	f.owner.closes++
	err := f.File.Close()
	if f.owner.closeError != nil {
		return f.owner.closeError
	}
	return err
}

func TestCA02DSLDiagnosticFileWrapping(t *testing.T) {
	closeErr := errors.New("close failed")
	c := ca02Source(t, ca02Block("page", "frameA.top=-1px")+`<body>`+ca02Page("page"))
	_, parseErr := parseDeclarations(c, dsl.Options{})
	want := parseErr.(*LoadError).Diagnostics()[0]
	files := &ca02FS{FS: fstest.MapFS{"pages.html": &fstest.MapFile{Data: ca00Bytes(t, filepath.Join(ca00Dir, "fixed.html"))}}, closeError: closeErr}
	// A Go callback exercises the existing wrapping path without enabling HTML
	// admission or introducing a second file loader just for declaration tests.
	loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { return nil, parseErr }}
	catalog, err := LoadFSWithOptions(files, "pages.html", LoadOptions{Constraints: loader})
	if catalog != nil || !errors.Is(err, parseErr) || !errors.Is(err, dsl.ErrSyntax) || !errors.Is(err, closeErr) || files.closes != 1 {
		t.Fatal("lost failure/cause or close", err)
	}
	outer := err.(*LoadError).Diagnostics()
	nested := outer[0].Unwrap().(*LoadError).Diagnostics()[0]
	if !reflect.DeepEqual(nested, want) || outer[len(outer)-1].Code != "input.close" {
		t.Fatal("file wrapping lost detached DSL location", err)
	}
}

func TestCA02PublicAdmissionRemainsClosed(t *testing.T) {
	for _, file := range []string{"main-notes.html", "alignment.html", "mixed.html", "empty-block_err.html"} {
		t.Run(file, func(t *testing.T) {
			called := false
			loader := &fc02Loader{begin: func(ConstraintInput) (ConstraintSession, error) { called = true; return nil, nil }}
			files := &ca02FS{FS: fstest.MapFS{"pages.html": &fstest.MapFile{Data: ca00Bytes(t, filepath.Join(ca00Dir, file))}}}
			catalog, err := LoadFSWithOptions(files, "pages.html", LoadOptions{Constraints: loader})
			if catalog != nil || err == nil || called || files.closes != 1 {
				t.Fatal("uncompiled block reached public loading", err)
			}
			if errorDiagnostics(t, err)[0].source.name != "pages.html" {
				t.Fatal("selected path lost")
			}
		})
	}
}
