package pagelayout

import (
	"errors"
	"testing"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestPRE4DynamicWhitespaceGuard(t *testing.T) {
	normal := content.GroupInput{Text: "ASCII", TextStyle: textstyle.Style{WhiteSpace: "normal"}}
	if e := validateDynamicWhitespace(normal); e != nil {
		t.Fatal(e)
	}
	cases := []content.GroupInput{normal, normal, normal, normal, normal}
	cases[0].AllowTextOverflow = true
	cases[1].TextStyle.WhiteSpace = "pre"
	cases[2].Styles = []content.TextStyleSpan{{Style: textstyle.Style{WhiteSpace: "pre"}}}
	cases[3].Whitespace.Scopes = []boxtext.InlineScope{{Parent: -1}, {Parent: 0, WhiteSpace: boxtext.WhiteSpacePre}}
	cases[4].Whitespace.Runs = []boxtext.ProcessedRun{{Preserve: true, Wrap: false}}
	for _, g := range cases {
		if !errors.Is(validateDynamicWhitespace(g), ErrUnsupported) {
			t.Fatal("unsupported family admitted", g)
		}
	}
}
