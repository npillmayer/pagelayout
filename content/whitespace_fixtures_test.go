package content

import (
	"embed"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// WS-00 pins inputs for later whitespace work. Only normal extraction and
// rejection of unsupported modes are executable engine expectations today.
//
//go:embed testdata/whitespace/explicit-lines.html testdata/whitespace/expected.json
var whitespaceFixtures embed.FS

type whitespaceInput struct {
	ID, Decoded, Normal string
	Controls            [][2]int
	Raw                 []struct{ Owner, Text string }
	Spans               []struct {
		Owner             string
		Source, Processed [2]int
		Kind              string
	}
}

func whitespaceInputs(t *testing.T) (string, []whitespaceInput) {
	t.Helper()
	input, err := whitespaceFixtures.ReadFile("testdata/whitespace/explicit-lines.html")
	if err != nil {
		t.Fatal(err)
	}
	data, err := whitespaceFixtures.ReadFile("testdata/whitespace/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []whitespaceInput
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err := d.Decode(&cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 11 {
		t.Fatal("explicit-break fixture inventory changed", len(cases))
	}
	return string(input), cases
}

func TestWhitespaceExplicitBreakInputs(t *testing.T) {
	input, cases := whitespaceInputs(t)
	d := loaded(t, input, LoadOptions{SourceName: "explicit-lines.html"})
	seen := make(map[string]bool)
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			if seen[tc.ID] {
				t.Fatal("duplicate fixture")
			}
			seen[tc.ID] = true
			var decoded strings.Builder
			for _, raw := range tc.Raw {
				owner := materialSource(t, d, raw.Owner)
				var nodes []SourceInfo
				for _, child := range owner.Children {
					n, _ := d.NodeSource(child)
					if n.Kind == html.TextNode {
						nodes = append(nodes, n)
					}
				}
				if len(nodes) != 1 {
					t.Fatalf("#%s text-node inventory: %+v", raw.Owner, nodes)
				}
				found := false
				for _, text := range d.material.texts {
					if text.Source == nodes[0].Source {
						found = true
						if text.Text != raw.Text {
							t.Fatalf("#%s decoded source %q, want %q", raw.Owner, text.Text, raw.Text)
						}
						decoded.WriteString(text.Text)
					}
				}
				if !found {
					t.Fatal("missing decoded source", raw.Owner)
				}
			}
			if decoded.String() != tc.Decoded {
				t.Fatalf("decoded input %q, want %q", decoded.String(), tc.Decoded)
			}
			// Check explicit reviewed control positions, not a split-based line
			// count. EOF is not a source character or an extra control.
			var controls [][2]int
			for at, r := range tc.Decoded {
				if r == '\n' {
					controls = append(controls, [2]int{at, at + 1})
				}
			}
			if !slices.Equal(controls, tc.Controls) {
				t.Fatal("control byte ranges", controls, tc.Controls)
			}
		})
	}
}

func TestWhitespaceNormalSourceMaps(t *testing.T) {
	input, cases := whitespaceInputs(t)
	d := loaded(t, input, LoadOptions{SourceName: "explicit-lines.html"})
	groups := extractAllGroups(t, d)
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			owner := materialSource(t, d, tc.ID)
			var matches []*GroupInput
			for _, g := range groups {
				if g.Source == owner.Source {
					matches = append(matches, g)
				}
			}
			if len(matches) != 1 {
				t.Fatal("expected one explicit paragraph group", len(matches))
			}
			g := matches[0]
			if g.Text != tc.Normal || len(g.TextSources) != len(tc.Spans) {
				t.Fatalf("normal extraction = %q %+v; want %q %+v", g.Text, g.TextSources, tc.Normal, tc.Spans)
			}
			for i, want := range tc.Spans {
				got := g.TextSources[i]
				source := materialSource(t, d, want.Owner)
				if !slices.Contains(source.Children, got.Source.NodeID) {
					t.Fatal("source node lost", i, got)
				}
				kind := got.Kind
				if kind == "" {
					kind = "identity"
				}
				if kind != want.Kind || [2]int{int(got.Range.Start), int(got.Range.End)} != want.Source || [2]int{int(got.Start), int(got.End)} != want.Processed {
					t.Fatalf("span %d = %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

func TestWhitespaceLoaderProfileRemainsClosed(t *testing.T) {
	input, _ := whitespaceInputs(t)
	for _, mode := range []string{"nowrap", "pre", "pre-wrap", "pre-line", "break-spaces"} {
		t.Run(mode, func(t *testing.T) {
			d, err := Load(strings.NewReader(input), LoadOptions{SourceName: "explicit-lines.html", Stylesheets: []Stylesheet{{SourceName: "whitespace.css", CSS: "p { white-space: " + mode + " }"}}})
			var failure *LoadError
			if d != nil || !errors.As(err, &failure) {
				t.Fatalf("unsupported mode published content: %v %v", d, err)
			}
			ds := failure.diagnostics()
			if len(ds) != 1 || ds[0].stage != "profile" || ds[0].code != "profile.value" || ds[0].source.name != "whitespace.css" || ds[0].css.property != "white-space" || ds[0].css.value != mode || ds[0].css.line != 1 || ds[0].css.declaration != 1 {
				t.Fatalf("lost located policy rejection: %+v", ds)
			}
		})
	}
	// The HTML default is still rejected; an explicit normal override follows
	// current collapse semantics, including HTML's initial-LF handling for pre.
	d, err := Load(strings.NewReader("<pre>\nA\n\nB\n</pre>"), LoadOptions{})
	var failure *LoadError
	if d != nil || !errors.As(err, &failure) || failure.diagnostics()[0].css.value != "pre" {
		t.Fatal("pre default admitted", d, err)
	}
	d = loaded(t, "<pre style='white-space:normal'>\nA\n\nB\n</pre>", LoadOptions{})
	var texts []string
	for _, g := range extractAllGroups(t, d) {
		texts = append(texts, g.Text)
	}
	if !reflect.DeepEqual(texts, []string{"A B"}) {
		t.Fatal("pre normal override", texts)
	}
}
