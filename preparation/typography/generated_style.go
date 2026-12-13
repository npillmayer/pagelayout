package typography

import (
	"fmt"
	"math"

	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/internal/generatedstyle"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/uax/bidi"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// generatedTextStyle converts a complete authored owner or run before
// whitespace processing. The caller supplies origin and byte coordinates.
//
// The typestyle.Style -> textstyle.Style -> typestyle.Style round trip is
// intentional. Using textstyle.Style in content.GroupInput lets generated
// and HTML paragraphs share whitespace processing and source mapping while
// keeping content independent of the typography backend. During preparation,
// mapStyle converts the processed runs back for shaping. Foreground color
// stays in GroupInput.Paint so a color change alone need not split shaping.
func generatedTextStyle(s typestyle.Style) (textstyle.Style, error) {
	// Convert through physical big points. Both scales are powers of two,
	// so even a single fractional point unit survives the float64 product.
	scaled := s.EmSize.Points() * float64(domdimen.BP)
	if s.EmSize <= 0 || s.EmSize >= dimen.Fil || scaled >= float64(domdimen.Fil) || scaled != math.Trunc(scaled) {
		return textstyle.Style{}, fmt.Errorf("%w: positive, exactly representable em size required: %w", content.ErrInvalidPreparation, dimen.ErrConversion)
	}
	var direction textstyle.Direction
	switch s.Direction {
	case bidi.LeftToRight:
		direction = textstyle.LeftToRight
	case bidi.RightToLeft:
		direction = textstyle.RightToLeft
	default:
		return textstyle.Style{}, fmt.Errorf("%w: unknown text direction", content.ErrInvalidPreparation)
	}
	// Flat style runs carry no structural boundaries for bidi isolates.
	if s.UnicodeBidi != "normal" {
		return textstyle.Style{}, fmt.Errorf("%w: generated style runs require normal unicode-bidi", content.ErrInvalidPreparation)
	}
	resolved, err := generatedstyle.Resolve(textstyle.Style{
		Family: s.Family, FontSize: domdimen.DU(scaled), Weight: s.Weight, Slant: s.Slant,
		Color: s.Color, Language: s.Language, Direction: direction,
		WhiteSpace: s.WhiteSpace, UnicodeBidi: s.UnicodeBidi,
		LineHeight: textstyle.LineHeight{Kind: textstyle.NormalLineHeight}, Hyphens: "none",
	})
	if err != nil {
		return textstyle.Style{}, fmt.Errorf("%w: %w", content.ErrInvalidPreparation, err)
	}
	return resolved, nil
}
