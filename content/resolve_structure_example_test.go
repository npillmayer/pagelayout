package content_test

import (
	"fmt"
	"strings"

	"github.com/npillmayer/pagelayout/content"
)

// Keep the heading with the first paragraph. The remaining paragraph can
// split across frames. All three use the section's computed text style.
func ExampleLoadOptions_resolveStructure() {
	const html = `<body style="hyphens:none"><p>Before</p><section data-warning></section><p>After</p></body>`
	isWarning := func(src content.SourceInfo) bool {
		for _, attr := range src.Attributes {
			if attr.Key == "data-warning" {
				return true
			}
		}
		return false
	}
	resolve := func(src content.SourceInfo) (content.Structure, bool, error) {
		if src.Name != "section" || !isWarning(src) {
			return content.Structure{}, false, nil
		}
		paragraph := func(name, text string) content.StructuredParagraph {
			return content.StructuredParagraph{Text: content.TextRequest{
				Text: text, Style: src.TextStyle, Origin: content.GeneratedOrigin{Name: name},
			}}
		}
		heading := paragraph("heading", "Warning")
		heading.Text.Style.Weight = 700
		warning, err := content.NewStructure(
			content.ParagraphGroup{KeepTogether: true, Paragraphs: []content.StructuredParagraph{
				heading, paragraph("first", "Back up your files before proceeding."),
			}},
			content.ParagraphGroup{Paragraphs: []content.StructuredParagraph{
				paragraph("details", "Check that you can restore the backup."),
			}},
		)
		return warning, true, err
	}
	doc, err := content.Load(strings.NewReader(html), content.LoadOptions{ResolveStructure: resolve})
	if err != nil {
		panic(err)
	}
	for _, group := range doc.Groups(doc.Residual().Tree) {
		if group.Generated.Valid() {
			fmt.Println(group.Generated.Name)
		}
	}
	// Output:
	// heading
	// first
	// details
}
