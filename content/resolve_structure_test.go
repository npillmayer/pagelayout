package content

import (
	"errors"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestResolveStructurePrecedence(t *testing.T) {
	const source = `<body><section id="warning"></section></body>`
	box, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	container, structure := warningDeclaration(t), structuredWarning(t)
	for _, tc := range []struct {
		// Uppercase matches, lowercase declines, absent letters omit the hook.
		hooks, calls string
	}{
		{"", ""}, {"S", "S"}, {"s", "S"}, {"FS", "F"}, {"fS", "FS"},
		{"CS", "C"}, {"cS", "CS"}, {"FCS", "F"}, {"fCS", "FC"},
		{"fcS", "FCS"}, {"fcs", "FCS"},
	} {
		t.Run(tc.hooks, func(t *testing.T) {
			var opts LoadOptions
			var calls string
			match := func(src SourceInfo, key string) bool {
				if src.Name != "section" {
					return false
				}
				calls += key
				return strings.Contains(tc.hooks, key)
			}
			if strings.ContainsAny(tc.hooks, "Ff") {
				opts.ResolveBox = func(src SourceInfo) (layout.Box, bool, error) { return box, match(src, "F"), nil }
			}
			if strings.ContainsAny(tc.hooks, "Cc") {
				opts.ResolveContainer = func(src SourceInfo) (ContainerDeclaration, bool, error) {
					return container, match(src, "C"), nil
				}
			}
			if strings.ContainsAny(tc.hooks, "Ss") {
				opts.ResolveStructure = func(src SourceInfo) (Structure, bool, error) {
					return structure, match(src, "S"), nil
				}
			}
			doc := loaded(t, source, opts)
			if calls != tc.calls {
				t.Fatal("resolver order", calls)
			}
			host := doc.Residual().Root.node().Children[0]
			groups := doc.Groups(1)
			switch {
			case strings.Contains(tc.hooks, "F"):
				if host.Custom.Fixed() != box || len(groups) != 0 {
					t.Fatal("lost fixed binding")
				}
			case strings.Contains(tc.hooks, "C"):
				if host.Custom != container.block || len(groups) != 0 {
					t.Fatal("lost responsive binding")
				}
			case strings.Contains(tc.hooks, "S"):
				if host.Box != layout.BoxBlock || len(groups) != 4 || !groups[0].Generated.Valid() {
					t.Fatal("lost structured binding")
				}
			default:
				checkGroups(t, doc, 1, "warning")
			}
		})
	}
}

func TestResolveStructureSourceFacts(t *testing.T) {
	const source = `<body style="color:#123456"><p>A</p><aside style="flow-into:notes"><section></section></aside>` +
		`<section style="display:none"></section><section id="warning" style="display:flow-root;padding:3px;background-color:#fff6df"></section><p>B</p>`
	original := loaded(t, source, LoadOptions{})
	var visits []string
	check := func(src SourceInfo) {
		t.Helper()
		expected, ok := original.NodeSource(src.Source.NodeID)
		if !ok || !reflect.DeepEqual(src, expected) {
			t.Fatal("source affected by previous callback", src)
		}
		clear(src.Attributes)
		clear(src.Children)
	}
	opts := LoadOptions{
		ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
			check(src)
			return layout.Box{}, false, nil
		},
		ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
			check(src)
			return ContainerDeclaration{}, false, nil
		},
		ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
			check(src)
			visits = append(visits, src.Name)
			if src.Name != "section" {
				return Structure{}, false, nil
			}
			p := StructuredParagraph{Text: TextRequest{Text: "Warning", Style: src.TextStyle, Origin: GeneratedOrigin{Name: "warning"}}}
			s, err := NewStructure(ParagraphGroup{Paragraphs: []StructuredParagraph{p}})
			return s, true, err
		},
	}
	doc := loaded(t, source, opts)
	host := materialSource(t, doc, "warning")
	if !slices.Equal(visits, []string{"body", "p", "section", "p"}) || !reflect.DeepEqual(host, materialSource(t, original, "warning")) ||
		len(host.Children) != 0 || !reflect.DeepEqual(doc.material.sources, original.material.sources) {
		t.Fatal("wrong visits or modified HTML", visits)
	}
	g := doc.Groups(1)[1]
	root := doc.Residual().Root
	b := Box{root.owner, root.tree, root.node().Children[1].BoxID}
	info, ok := b.Info()
	if !ok || info.Kind != layout.BoxBlock || !info.EstablishesBFC || info.Source != host.Source || info.Generated.Valid() ||
		info.Constraints.Padding.Left.Value != 3 || info.Paint.Background != (color.NRGBA{R: 255, G: 246, B: 223, A: 255}) ||
		g.Source != host.Source || g.TextStyle.Foreground != (color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}) {
		t.Fatal("lost host paint, source or inherited paragraph style", info, g)
	}
}

func TestResolveStructureLateFailure(t *testing.T) {
	good := structuredWarning(t)
	_, bad := NewStructure(ParagraphGroup{Paragraphs: []StructuredParagraph{
		{Text: textRequest("Title", "normal")}, {Text: textRequest("", "normal")},
	}})
	for _, tc := range []struct {
		name, code string
		match      bool
		err        error
	}{
		{"decline", "box.resolve", false, bad},
		{"match", "box.resolve", true, bad},
		{"zero declaration", "box.interior", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var host SourceRef
			doc, err := Load(strings.NewReader(`<div></div><section></section><footer></footer>`), LoadOptions{
				SourceName: "report.html",
				ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
					switch src.Name {
					case "div":
						return good, true, nil
					case "section":
						host = src.Source
						return Structure{}, tc.match, tc.err
					case "footer":
						t.Fatal("visited sibling after failure")
					}
					return Structure{}, false, nil
				},
			})
			checkBoxLoadFailure(t, doc, err, host, tc.code, ErrInvalidPreparation)
			if tc.err != nil {
				var location *StructureError
				var detail *PreparationError
				if !errors.Is(err, bad) || !errors.As(err, &location) || location.Group != 1 || location.Paragraph != 2 ||
					!errors.As(err, &detail) || detail.Generated.Name != "label" {
					t.Fatal("lost declaration diagnostics", err)
				}
			}
		})
	}
}
