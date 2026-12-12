# Paint traversal

`paint.WalkPage` visits a frozen `pagelayout.Page` through synchronous decoration
and paragraph callbacks. It uses `content.SelectedBox` and the existing page,
frame and fragment snapshots. It needs no live preparation session, typography
service or PDF backend.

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

Supply a nonnil context, a successfully selected sequence and all callbacks.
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
3. Each frame's decoration, followed by ordinary block decorations across all
   its selected roots in structural preorder, then their paragraph contents.
4. Atomic root and ordinary interior decorations when the paragraph enters an
   atomic, followed by its interior contents. Nested atomics follow the same rule.

A flow-root, anonymous block or routed branch root does not open an extra paint
scope. Ordinary block phases span all roots in the receiving frame. Paragraph
children are visited only by atomic entry; there is no second flat paragraph pass.
Empty selected paragraphs and atomic boxes still receive their callbacks.

All supplied coordinates use CSS pixels. Page and frame descriptors are already
page-local. A box's additional `pageBorder` rectangle resolves its `RelativeTo`
chain of parent content origins and adds the receiving frame's content origin
once. The accompanying `FitContainer.Geometry` is unchanged. `Paragraph.PageX`
and `PageY` add that frame origin to the already composed `Info.X/Y`. Do not add
ancestor, baseline or atomic-anchor offsets again. Output-unit and axis conversion
belong to the consumer.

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

The current scope is static normal-flow box painting with the pipeline's existing
paragraph rules. General stacking levels, effects, semantic text, drawing
primitives and display-list design remain separate.

## Run the example

From the pagelayout module directory, with the module's sibling checkouts:

```sh
go test ./paint -run '^Example' -v
```

The example explicitly uses the sibling Gentium Plus font to prepare its input;
the traversal itself needs no typography dependency or font service. Its one
ordinary paragraph has no atomic children, so the paragraph callback only reports
the selected origin. For paragraphs with atomics, provide the established anchor
playback or use the typography bridge. There is no system/network font discovery.
Run `go test ./paint` for the full package checks.

## Retained geometric markers

`Decorations.Marker` receives a copied `content.PlacedMarker` and its page-local
metric rectangle. It is required only when the selected page contains markers;
a missing handler fails before any painting callback. Markers are visited once
in structural order during the contents phase, after ordinary block decorations.
Outside markers precede their item's contents. Inside markers precede their
selected paragraph's glyph/atomic playback, keyed by MarkerInfo.Group; a detached
paragraph scope does not need its source item container. Generated leaves do
not create a second visit. Atomic interiors enter at their existing
paragraph anchor. The walker resolves retained `RelativeTo` origins and the frame
origin once; the drawing adapter offsets the retained local ink within that
rectangle. It must not infer consumption from source lists or recompute sizing.
No live preparation, font metric or shaper service is needed. The docrender
pagelayout adapters provide this callback for neutral capture and PDF output.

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
