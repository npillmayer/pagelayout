// Package generatedstyle checks resolved style values shared by generated
// paragraph construction and input adapters. It needs no document or fonts.
package generatedstyle

import (
	"errors"
	"fmt"

	"github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/textstyle"
	"golang.org/x/text/language"
)

// Resolve validates a complete generated style and derives Foreground from
// Color. Callers accepting both fields must check the supplied foreground
// against the result. No inherited values or implicit defaults are applied.
func Resolve(s textstyle.Style) (textstyle.Style, error) {
	if s.FontSize <= 0 || s.FontSize >= dimen.Fil {
		return textstyle.Style{}, errors.New("positive finite resolved font size required")
	}
	if style.DeclarationKeyword(s.Family) != "" {
		return textstyle.Style{}, errors.New("font family must be resolved")
	}
	if err := textstyle.ValidateDeclaration("font-family", s.Family); err != nil {
		return textstyle.Style{}, err
	}
	if s.Weight < 1 || s.Weight > 1000 || s.Slant != "normal" && s.Slant != "italic" && s.Slant != "oblique" {
		return textstyle.Style{}, errors.New("invalid resolved font weight/style")
	}
	if s.Language == "" {
		return textstyle.Style{}, errors.New("explicit language required")
	}
	if _, err := language.Parse(s.Language); err != nil {
		return textstyle.Style{}, fmt.Errorf("invalid language: %w", err)
	}
	if s.Direction > textstyle.RightToLeft || s.UnicodeBidi != "normal" && s.UnicodeBidi != "isolate" {
		return textstyle.Style{}, errors.New("unsupported paragraph direction/bidi policy")
	}
	if s.WhiteSpace != "normal" && s.WhiteSpace != "pre" || s.LineHeight != (textstyle.LineHeight{Kind: textstyle.NormalLineHeight}) {
		return textstyle.Style{}, errors.New("text requires normal/pre whitespace and normal line height")
	}
	if s.Hyphens != "none" && s.Hyphens != "manual" {
		return textstyle.Style{}, errors.New("text requires none/manual hyphenation")
	}
	c, err := style.ParseColorValue(s.Color)
	if err != nil {
		return textstyle.Style{}, err
	}
	if c.Current {
		return textstyle.Style{}, errors.New("resolved foreground color required")
	}
	s.Foreground = c.Color
	return s, nil
}
