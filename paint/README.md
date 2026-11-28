# Paint traversal

`paint.WalkPage` visits a frozen `pagelayout.Page` through synchronous decoration
and paragraph callbacks. It uses `content.SelectedBox` and the existing page,
frame and fragment snapshots. It needs no live preparation session, typography
service or PDF backend.

## Connect output callbacks

Supply all three decoration callbacks and a paragraph consumer:

```go
decorations := paint.Decorations{
    Page:  drawPage,  // func(template.PageInfo) error
    Frame: drawFrame, // func(template.FrameInfo) error
    Box:   drawBox,   // func(content.FitContainer, layout.Rect) error
}

consume := func(page *pagelayout.Page) error {
    return paint.WalkPage(ctx, page, decorations, consumeParagraph)
}
_, err := sequence.Shipout(ctx, consume)
```

Each decoration callback draws the supplied background before its borders and
returns any output error. It does not walk descendants. Use an explicit no-op
for a decoration you do not draw. `Box` receives the selected source paint and
effective fragment edges, plus the resolved page-local border rectangle.

The paragraph callback has this signature:

```go
func consumeParagraph(p paint.Paragraph, enterAtomic func(content.Box) error) error
```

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

Missing inputs fail before output with `ErrInvalidRequest`. Cancellation and
callback failures stop traversal. `*paint.Error` reports the page and applicable
frame, box, paragraph occurrence and operation; `errors.Is`/`errors.As` preserve
underlying causes. Earlier output is not rolled back. Page lifecycle and
retry/discard decisions remain with the consumer.

The current scope is static normal-flow box painting with the pipeline's existing
paragraph rules. General stacking levels, effects, semantic text, drawing
primitives and display-list design remain separate.

Run the structural traversal checks with `go test ./paint`. They construct real
frozen pages through a neutral fixture backend, close preparation, then exercise
frame attachment, shared phases, continued boxes, nested/empty atomic interiors,
coordinate ownership, callback failures and cancellation.
