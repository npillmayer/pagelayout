# Paint traversal

Use `paint.WalkPage` for a selected page and `paint.WalkBox` for a
[finished assembly](#finished-box-assemblies). Supply synchronous drawing
callbacks and keep borrowed rendering resources available. You can close
the preparation session before painting.

Use this package when you already have a paragraph consumer for your preparation
backend. For paragraphs produced by `preparation/typography`, use
[`paint/typography`](typography/README.md): it supplies glyph traversal and the
atomic join. The [tytui PDF demo](../../tytui/demo/README.md) connects that bridge
to a complete HTML/CSS-to-PDF workflow, including
[separate file inputs](../../tytui/demo/testdata/notebook/README.md).

## Connect output callbacks

This complete helper delivers one selected sequence to your callbacks:

```go
package example

import (
    "context"

    "github.com/npillmayer/pagelayout"
    "github.com/npillmayer/pagelayout/content"
    "github.com/npillmayer/pagelayout/paint"
)

func Deliver(ctx context.Context, sequence *pagelayout.Sequence,
    decorations paint.Decorations,
    paragraph func(paint.Paragraph, func(content.Box) error) error) error {
    _, err := sequence.Shipout(ctx, func(page *pagelayout.Page) error {
        return paint.WalkPage(ctx, page, decorations, paragraph)
    })
    return err
}
```

Supply a nonnil context, a selected sequence and the callbacks listed below.
Obtain sequences from the selected spans of a completed `Pagination.Paginate`
result; check its error and `Complete()` before publishing a complete document.
Call this helper for each span in document order, keeping the output destination
open across calls, then finalize it after delivery succeeds. The
[executable Go example](example_test.go) includes real page selection, preparation
cleanup and a neutral callback trace without requiring a drawing backend.

The required callback arguments are:

| Callback | Arguments and responsibility |
| --- | --- |
| `Decorations.Page` | `template.PageInfo`: dimensions and page background. |
| `Decorations.Frame` | `template.FrameInfo`: page-local border rectangle and effective frame paint/edges, including unused frames. |
| `Decorations.Box` | `content.FitContainer, layout.Rect`: selected decoration/edges and the resolved page-local border rectangle. |
| `Decorations.Marker` | Draw the selected `content.PlacedMarker` at the supplied rectangle. Required for pages with markers. |
| `Decorations.Image` | Draw the supplied `content.ImageInfo` at its page-local allocation. Required for pages with images, including nested custom interiors. |
| `paragraph` | `paint.Paragraph, func(content.Box) error`: replay the matching selected paragraph and enter its immediate selected atomics at existing anchors. |

Each decoration callback draws the supplied background before its borders and
returns any output error. It does not walk descendants. Use an explicit no-op
for a decoration you do not draw. `Box` receives the selected source paint and
effective fragment edges, plus the resolved page-local border rectangle.

For constrained templates these are the selected page's rectangles. Do not look
up default geometry in the catalog while painting. The
[content-sized notes example](../examples/constraints/README.md) shows the frame
callbacks after pagination and preparation closure.

## Consume paragraphs and enter atomic interiors

Use `p.Info.ID` to identify the selected occurrence within `p.Fragment`, then
consume its existing horizontal output. At each existing atomic anchor, call
`enterAtomic` with the corresponding qualified source box. The walker visits
that selected interior synchronously and returns to paragraph playback. It does
not derive horizontal order from structural child order or X coordinates.

Each immediate selected atomic child must be entered exactly once before the
paragraph callback returns success. Unknown, unselected, non-immediate,
duplicate and omitted children return `ErrAtomicEntry`. The entry function is
valid only during its paragraph callback, and cannot be retained, called
concurrently or reentered while its interior is executing. Nested paragraphs
receive their own entry functions. Ignoring an entry failure cannot make the
walk succeed or allow more output callbacks.

[`paint/typography`](typography/README.md) supplies the join from frozen typography
paragraphs and existing glyph anchors to these box entries. This neutral package
does not construct or interpret glyph results.

## Order and placement

The fixed traversal is:

1. Page decoration.
2. Frames in catalog order, including unused frames.
3. Each frame's decoration, followed by block decorations across all its
   selected roots in structural preorder, including custom wrappers.
4. Paragraphs and selected interiors in structural order. Each interior
   uses [finished-box traversal](#finished-box-assemblies) at its wrapper's
   content origin. The wrapper has already received its decoration callback.
5. Atomic root and ordinary interior decorations when the paragraph enters an
   atomic, followed by its interior contents. Nested atomics follow the same rule.

A flow-root, anonymous block or routed branch root does not open an extra paint
scope. Ordinary block phases span all roots in the receiving frame. Paragraph
children are visited only by atomic entry; there is no second flat paragraph pass.
Empty selected paragraphs and atomic boxes still receive their callbacks.

For example, the [padded chart test](custom_box_test.go) places the wrapper
at (13, 33) px. Its 4 px left and 3 px top padding put the image at (17, 36).
Draw the wrapper in `Box` and the chart in `Image` using their supplied
rectangles. Calling `WalkBox` from `Box` would draw the chart twice and too
early. The walker visits it between the two paragraph callbacks.

### Authored rows and stacks

An [authored arrangement](../content/README.md#arrange-the-original-child-blocks)
retains the original block's CSS kind. For inspection, test
`node.Interior().Valid()` on the selected container. During painting
let the walker descend into that interior. Iterating the original
source children or calling `WalkBox` from the decoration callback
would draw the contents twice. The outer fragment's paragraph list
does not include the arranged children.

For a [row between A and B](../../tyse-api/internal/integration/columns_delivery_test.go),
the first page delivers A alone. On the next page the walker decorates
the host and B before entering the row. It visits the left block and
its paragraph, then the right block and its paragraph, then B's text.
The gap has no paint. Use each paragraph's own `Fragment` and `Info.ID`
to inspect its output. `Occurrence` identifies the finished placement
inside the row. Use `SourceIdentity()` to match detached source boxes
to the original group and owner.

The [native regression](arrangement_test.go) walks a page and a detached
enclosing body after session closure. Both apply the enclosing origin,
ancestor offsets and host inset exactly once.

### Coordinates

All supplied coordinates use CSS pixels. Page and frame descriptors are already
page-local. A box's additional `pageBorder` rectangle resolves its `RelativeTo`
chain of parent content origins and adds the receiving frame's content origin
once. The accompanying `FitContainer.Geometry` is unchanged. `Paragraph.PageX`
and `PageY` add that frame origin to the already composed `Info.X/Y`. Do not add
ancestor, baseline or atomic-anchor offsets again. For an embedded finished
box, the supplied positions also include the wrapper's content origin and
any manual child placements. Output-unit and axis conversion belong to the
consumer.

Continued boxes use each fragment's `First`/`Last` flags and effective edges:
opening edges on the first occurrence, closing edges on the last, and side edges
throughout. Complete atomic interiors keep their own full edges. Frame attachment
does not restyle source content, propagate source-root backgrounds to the template
page, or introduce clipping.

## Ownership and failures

The walker snapshots page/frame handles before the first callback. Paragraph
arguments contain copied records, cloned payloads and independent fragment
wrappers. Overwriting a caller's page or callback fragment wrapper cannot change
the active walk. Frozen arguments may be retained while borrowed rendering
resources remain valid. Preparation may already be closed.

Missing inputs fail before output with an error wrapping `ErrInvalidRequest`.
Atomic-entry violations wrap `ErrAtomicEntry`. Cancellation and callback failures
stop traversal. Use `errors.As` to inspect `*paint.Error` for the page and applicable
frame, box, paragraph occurrence and operation, and `errors.Is` to inspect causes.
When called through `Shipout`, delivery errors also preserve this paint error.

Earlier output is not rolled back. If you need delivery progress, retain the
`DeliveryReport` returned by `Shipout` instead of discarding it as the helper does.
Calling `Shipout` again starts delivery from the beginning of that sequence; it
does not resume automatically. Document finalization and retry/discard policy
remain with the consumer.

## Run the example

From the pagelayout module directory, with the module's sibling checkouts:

```sh
go test ./paint -run '^Example' -v
go test ./paint -run '^Test(CustomBoxPaginationAndPaint|NestedCustomBoxPainting)$' -count=1 -v
```

The example uses the sibling Gentium Plus font and reports the origin of
one paragraph without atomic children. For paragraphs with inline objects,
enter each object at its anchor or use the [typography bridge](typography/README.md).

## Retained geometric markers

Supply `Decorations.Marker` whenever the page contains markers. The walker
checks for this callback before any drawing. Use the supplied rectangle in
CSS pixels and offset the marker's local ink within it. Keep the retained
size and color.

Outside markers precede their item's contents. Inside markers precede the
selected paragraph, including a paragraph extracted without its owner.
Let the walker supply the placements. Iterating over the source list as
well would draw consumed markers twice.

## Finished Box assemblies

`WalkBox(ctx, box, x, y, decorations, paragraph)` traverses shared finished Boxes
at a CSS-pixel origin, including nested manual and native placements. It checks
attachment kinds, native logical coverage and required callbacks before drawing.
Manual children retain declaration order; native children reuse WalkPage's
decoration/paragraph/atomic traversal. Spacers paint nothing. No layout or
preparation runs. Page/Frame callbacks are unused; Box and paragraph are required,
with Marker/Image required when those resources occur. Use explicit no-ops to
omit drawing. `Decorations.Image` receives cloned image data and the translated
allocation; decoding/drawing stays with the host.

`Paragraph.Occurrence` and `Error.Occurrence` identify the containing Box placement
by root-qualified path; native source identity remains separate. Errors preserve
causes and output already emitted is not rolled back. Source facts are detached,
while borrowed rendering resources must stay usable. Typography callers use the
[typed WalkBox bridge](typography/README.md#finished-box-assemblies).
