# Typography paint bridge

`paint/typography.WalkPage` connects the neutral box traversal to frozen output
from `preparation/typography`. It builds a slim `render.FragmentResult` for each
selected paragraph, submits glyph ranges, and enters atomic interiors at the
result's existing anchors. It requires no live preparation session or outline
service.

## Use with selected pages

Import this package as `paintty`, alongside the neutral `paint` package. Supply
your chosen `render.GlyphOrderer`, all three decoration callbacks, and a glyph
consumer:

```go
decorations := paint.Decorations{
    Page:  drawPage,
    Frame: drawFrame,
    Box:   drawBox,
}

consume := func(page *pagelayout.Page) error {
    return paintty.WalkPage(ctx, page, orderer, decorations, drawGlyphs)
}
_, err := sequence.Shipout(ctx, consume)
```

The glyph callback has this signature:

```go
func drawGlyphs(result *render.FragmentResult, span render.IndexRange,
    xBP, yBP float64) error
```

`span` is a nonempty half-open range in `result`'s glyph table. For each glyph,
add `xBP/yBP` to its existing local `X/Y`. Both are big points with Y increasing
downwards. The translation is exactly `0.75 × paint.Paragraph.PageX/PageY`;
baseline, shaping and atomic placement are already accounted for. Decoration
arguments retain the neutral API's CSS-pixel units. Output-axis conversion and
drawing primitives belong to the consumer.

## Paragraph playback

The bridge locates the typed paragraph by `content.FragmentID` and checks its
group, owner, atomic parent and composed origin. It supplies the group's existing
resolved foreground/default paint to `render.BuildFragmentResult`. Construction
uses the supplied orderer; the bridge adds no new glyph or cluster ordering rule.
The shared render paint mapping continues to handle ligatures and explicit
soft-hyphen replacements.

For each atomic anchor, it submits the preceding glyph range, joins the anchor's
paragraph-local ID through the full `Input.Occurrences` table, and calls the neutral
walker's scoped entry point. Then it resumes that same paragraph result. Suffix
fragments retain their original occurrence IDs. Equal-boundary anchors and
line-end anchors keep their existing order. Glyph-free paragraphs still enter
their atomics; empty ranges produce no glyph callback. Transparent glyph colors
are preserved for the consumer.

The neutral walker owns frame/box phases, continuation edges and validation of
immediate selected atomic children. It reenters this bridge for each inner
paragraph. There is no additional flat pass over the fragment's paragraph
inventory and no sorting by X, source BoxID or structural child order.

## Ownership and failures

Callbacks and the orderer are borrowed synchronously. Each glyph callback gets
an independent wrapper over immutable result records. It may retain that result
while keeping borrowed font resources valid; replacing its wrapper does not
change subsequent submissions. Pointer identity is not paragraph identity.
The result retains no source text, paragraph fragment or construction service.
Existing source/paint metadata is temporary bridge input.

Missing services fail before decoration output with `paint.ErrInvalidRequest`.
Construction, typed-association, atomic-entry, cancellation and consumer errors
stop the walk. `*paint.Error` supplies the page/frame and applicable paragraph/box
context while preserving underlying causes. Cancellation is checked around
ordering and glyph callbacks as well as by the neutral traversal. Earlier output
is not rolled back; page lifecycle and retry/discard decisions remain with the
caller.

Production imports contain no concrete font adapter or PDF backend. The PDF
decoration adapter, semantic text and display-list design remain separate work.

Run `go test ./paint/...` for neutral traversal and bridge coverage. Bridge tests
use sibling font fixtures, close preparation and seal shaping/coverage services
before walking. They cover nested/empty interiors, equal and line-end anchors,
continued occurrence IDs, coordinate conversion, existing text/paint behavior,
result ownership, cancellation and failure propagation.
