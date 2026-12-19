# Typography paint bridge

`paint/typography.WalkPage` connects the neutral box traversal to frozen output
from `preparation/typography`. It builds a slim `render.FragmentResult` for each
selected paragraph, submits glyph ranges, and enters atomic interiors at the
result's existing anchors. It requires no live preparation session or outline
service.

Use this bridge when your selected pages were produced by
[`preparation/typography`](../../preparation/typography/README.md). It supplies
the paragraph consumer required by the [neutral walker](../README.md). Your
application supplies drawing callbacks and owns the output document.

## Use with selected pages

Import this package as `paintty`, alongside the neutral `paint` package. This
complete helper delivers one selected sequence to your drawing callbacks:

```go
package example

import (
    "context"

    "github.com/npillmayer/pagelayout"
    "github.com/npillmayer/pagelayout/paint"
    paintty "github.com/npillmayer/pagelayout/paint/typography"
    "github.com/npillmayer/typography/render"
)

func Deliver(ctx context.Context, sequence *pagelayout.Sequence,
    orderer render.GlyphOrderer, decorations paint.Decorations,
    glyphs func(*render.FragmentResult, render.IndexRange, float64, float64) error) error {
    _, err := sequence.Shipout(ctx, func(page *pagelayout.Page) error {
        return paintty.WalkPage(ctx, page, orderer, decorations, glyphs)
    })
    return err
}
```

Supply a nonnil context, a selected sequence with typography preparation payloads,
a `render.GlyphOrderer`, the `Page`, `Frame` and `Box` decoration callbacks,
and a glyph callback. Add `Marker` for list markers and `Image` for images,
including those inside custom boxes. Use explicit no-ops for decoration you
do not draw. Keep borrowed fonts and images usable after preparation closes.
Check the pagination error and `Complete()` before delivery. Visit selected
spans in document order and finalize your output after all delivery succeeds.

The [executable Go example](example_test.go) prepares and selects a real page,
closes preparation, and walks text around an inline-block with its own paragraph.
It reports glyph and decoration callbacks without requiring a PDF backend.

The [bookshop example](../../../tyse-api/internal/integration/paint_custom_document_test.go)
uses one `WalkPage` call for the [entire page](../../../tyse-api/compose/testdata/proof/custom-document.svg).
The same glyph callback receives the HTML paragraphs and the chart's generated
labels. `Image` receives the bars in between. The supplied positions already
include the frame, wrapper padding and placement within each chart row.

## Consume only the supplied glyph range

This diagnostic callback writes the selected GIDs and final page origins. The
output is for inspection, not semantic text or a replay format:

```go
package example

import (
    "fmt"
    "io"

    "github.com/npillmayer/typography/render"
)

func GlyphPositions(out io.Writer) func(*render.FragmentResult, render.IndexRange, float64, float64) error {
    return func(result *render.FragmentResult, span render.IndexRange, xBP, yBP float64) error {
        for i := span.Start; i < span.End; i++ {
            glyph, _ := result.Glyph(i)
            if _, err := fmt.Fprintf(out, "gid=%d at (%g, %g) bp\n",
                glyph.GlyphID, xBP+glyph.X, yBP+glyph.Y); err != nil {
                return err
            }
        }
        return nil
    }
}
```

`span` is a nonempty half-open range in `result`'s glyph table. For each glyph,
add `xBP/yBP` to its existing local `X/Y`. Both are big points with Y increasing
downwards. The translation is exactly `0.75 × paint.Paragraph.PageX/PageY`;
baseline, shaping and atomic placement are already accounted for. Decoration
arguments retain the neutral API's CSS-pixel units. Output-axis conversion and
drawing primitives belong to the consumer.

One parent result can be submitted in several ranges around atomic interiors.
Do not draw its full glyph table on every callback, rebuild its result, or enter
its atomics yourself. A glyph's `Font` is a result-local index: obtain the exact
sized instance and captured scale through `result.Font(glyph.Font)`. GIDs alone
do not identify shapes across fonts. Transparent colors remain in the submitted
range for the consumer to handle.

## Connect PDF output

For direct PDF painting, pass [`pagelayoutpdf.Decorations(page)`](../../../docrender/adapter/pagelayoutpdf/README.md)
and `page.PaintFragmentGlyphs` to `WalkPage`. Size the PDF page by multiplying
the template dimensions in CSS pixels by `0.75`. The bridge already supplies
glyph translations in big points.

To inspect or rewrite a page, pass the same `print.Target` to the
[neutral decoration and glyph adapters](../../../docrender/adapter/pagelayout/README.md).
The application selects the callbacks in both cases.

The [runnable tytui demo](../../../tytui/demo/README.md) loads HTML and
templates, configures fonts, paginates the document and uses capture and
replay to write a PDF. Its [notebook example](../../../tytui/demo/testdata/notebook/README.md)
uses separate HTML, page-template, CSS and font-mapping files. The application
chooses fonts, drawing primitives, the backend and how to handle failures.

## Paragraph playback

Consume glyph ranges in the order received. A single paragraph can produce
several calls, interleaved with decorations and glyphs from inline objects.
For example, text before an inline block arrives first, followed by the
block's contents and then the rest of the outer paragraph. An empty glyph
range produces no callback, even when the paragraph contains an object.

Keep the supplied glyph order and colors, including transparent paint.
Avoid a second pass over the paragraph inventory or a sort by position.
Both would disrupt the order of inline objects and surrounding text.

## Ownership and failures

Callbacks and the orderer are borrowed synchronously. Each glyph callback gets
an independent wrapper over immutable result records. It may retain that result
while keeping borrowed font resources valid; replacing its wrapper does not
change subsequent submissions. Pointer identity is not paragraph identity.
The result retains no source text, paragraph fragment or construction service.
Existing source/paint metadata is temporary bridge input.

Missing inputs/services fail before decoration output with an error wrapping
`paint.ErrInvalidRequest`. Wrong payload types or mismatched selected occurrences
can fail after earlier decoration callbacks have run.
Construction, typed-association, atomic-entry, cancellation and consumer errors
stop the walk. `*paint.Error` supplies the page/frame and applicable paragraph/box
context while preserving underlying causes. Cancellation is checked around
ordering and glyph callbacks as well as by the neutral traversal. Earlier output
is not rolled back; page lifecycle and retry/discard decisions remain with the
caller. Inspect `*paint.Error` with `errors.As` and underlying causes with
`errors.Is`, including through the enclosing `Shipout` delivery error. Retain
`Shipout`'s `DeliveryReport` when your caller needs progress information; calling
it again redelivers the sequence rather than automatically resuming.

## Run the example

From the pagelayout module directory, with the required sibling checkouts:

```sh
go test ./paint/typography -run '^Example' -v
```

The example chooses explicit OpenType services and the sibling Gentium Plus font.
Go runs it from the package directory, so adapt the fixture path when copying it
into an application. Supply the font path explicitly.

## Finished Box assemblies

`WalkBox(ctx, box, x, y, orderer, decorations, glyphs)` takes the same finished
`layout.Box` returned by `compose.Selection.Box()` and composition functions.
It uses the neutral WalkBox traversal and the same paragraph/atomic playback as
WalkPage. `x/y` and decoration rectangles are CSS pixels; glyph callback origins
are already converted to big points. Only the supplied glyph range is painted.

Page/Frame callbacks are unused. Box and glyph callbacks plus the orderer are
required; Marker/Image callbacks are required when present. Source coverage and
callback admission happen before drawing. Preparation and layout services may be
closed, but borrowed font/image resources must remain valid. No shaping, fitting
or child layout occurs. Inspect `paint.Error.Occurrence` for the containing manual
placement on failure; native paragraph/source context remains available too.

See the [text and image example](../../../tyse-api/compose/testdata/proof/box-composition.svg)
and the [comparison of three paragraph inputs](../../../tyse-api/compose/testdata/proof/supplied-group.svg).
Both use finished boxes after the preparation sessions close.
