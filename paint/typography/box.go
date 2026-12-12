package typography

import (
	"context"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/typography/render"
)

// WalkBox replays retained paragraphs/images in a shared finished Box, including
// nested manual placements. It uses WalkPage's glyph/atomic playback and unit
// conversion. Borrowed fonts/resources must remain live; no preparation service
// is retained or invoked. x/y are CSS pixels; glyph callback origins are big points.
func WalkBox(ctx context.Context, box layout.Box, x, y float32, orderer render.GlyphOrderer,
	decorations paint.Decorations,
	glyphs func(*render.FragmentResult, render.IndexRange, float64, float64) error,
) error {
	if nilOrderer(orderer) || glyphs == nil {
		return &paint.Error{Operation: "input", Err: paint.ErrInvalidRequest}
	}
	return paint.WalkBox(ctx, box, x, y, decorations, func(p paint.Paragraph, enterAtomic func(content.Box) error) error {
		return paintParagraph(ctx, p, contextOrderer{ctx, orderer}, glyphs, enterAtomic)
	})
}
