# Painting frozen output

[Shipout](SHIPOUT.md#delivery) delivers selected pages. Painting interprets
their geometry and paragraph payloads. The application opens the destination,
draws each submitted operation, converts output units and axes, and finalizes
or discards the result. No text is reflowed at this boundary.

| Input | Neutral traversal | With paragraphs from `preparation/typography` |
| --- | --- | --- |
| Frozen `*pagelayout.Page` | [`paint.WalkPage`](../paint/paint.go) | [`paint/typography.WalkPage`](../paint/typography/paint.go) |
| Finished `layout.Box` at an explicit origin | [`paint.WalkBox`](../paint/box.go) | [`paint/typography.WalkBox`](../paint/typography/box.go) |

A page and a finished box can outlive preparation. Keep the borrowed fonts,
images and other rendering resources available. The [neutral example](../paint/example_test.go)
and [glyph example](../paint/typography/example_test.go) exercise the two
callback interfaces.

## Traversal order

1. Draw the page decoration. Visit frames in catalog order, including unused
   frames. Use the actual `Page.Frames()` geometry. For a content-sized frame
   the catalog's defaults can differ from the selected rectangles.
2. Within each frame draw its decoration, then block decorations in structural
   preorder across **all** selected roots, including custom wrappers. Draw
   each background before its borders. A routed root, flow-root or anonymous
   block does not introduce an extra pass.
3. Visit the contents in order. Outside list markers precede their item's
   contents. Inside markers precede their selected paragraph, even in a
   detached paragraph scope. Use the selected occurrence's rectangle and
   local ink. A consumed marker has no second occurrence on continuation.
4. On reaching a [fixed](API.md#fixed-boxes-in-document-flow) or
   [responsive](API.md#responsive-boxes-in-document-flow) custom wrapper,
   visit its finished interior at the resolved content origin, then continue
   with the next sibling. `SelectedBox.Interior()` gives inspection access.
   Painting it separately from `WalkPage` would duplicate the output.
5. When a paragraph reaches an inline-block anchor, enter that atomic
   interior. Apply the same decoration and content phases inside it, then
   continue the outer paragraph. Empty selected paragraphs and objects
   still participate even when there are no glyphs.

`content.SelectedBox` describes the frozen structural occurrence. Inline
text and spans are already represented by paragraph output. Sorting children
by X coordinate or traversing every paragraph a second time would break
bidi order and replay inline objects.

The neutral paragraph callback receives a synchronous entry function for
immediate selected atomic children. Each must be entered exactly once at its
existing anchor. The function expires when the callback returns. Unknown,
omitted, duplicate, non-immediate and reentrant calls fail with
`paint.ErrAtomicEntry`. Nested callbacks have their own entry functions.
The typography bridge performs this join for the client.

For [finished assemblies](API.md#finished-geometry-and-logical-coverage),
manual children follow declaration order. Spacers paint nothing. Native
attachments reuse the same block and paragraph traversal. A path from the
assembly root identifies a placement independently of source identity.
`WalkBox` omits page and frame callbacks. Both walkers check the required
callbacks for finished assemblies before drawing. For example, a missing
`Decorations.Image` inside a [nested custom box](../paint/custom_box_test.go)
fails before the first page callback. Image decoding and drawing belong to
the host.

## Coordinate systems

| Record | Origin and units |
| --- | --- |
| Frame border and `ContentBox` | Page-local CSS pixels. Content origin already includes the frame position and edges. |
| Frozen fragment and composed paragraph | Relative to the frame's content origin, with sibling placement included. |
| `Decorations.Box` rectangle | Page-local CSS pixels after resolving the `RelativeTo` chain through parent content origins. Effective split edges are already selected. |
| `Decorations.Image` rectangle | Page-local CSS pixels, including wrapper padding and all manual placements. |
| `Paragraph.PageX` and `PageY` | Page-local CSS pixels, including frame attachment and any enclosing finished-box placements. |
| Typed glyph callback | Translation and local glyph coordinates in big points (bp), Y increasing downwards. |

For a frame content origin of (20, 40) px and a composed paragraph origin
of (4, 8) px, the paragraph starts at (24, 48) px. The glyph callback
receives (18, 36) bp because one CSS pixel is 0.75 bp. Add the glyph's
local X and Y once. The result already accounts for baseline and shaping.
Adding a frame, ancestor or atomic offset again would shift the output.

[Typed playback](../paint/typography/README.md#paragraph-playback) submits
nonempty half-open ranges of a `render.FragmentResult`. One parent paragraph
can yield several ranges separated by atomic interiors. Draw only the given
range, in the supplied order. A glyph ID is meaningful with its exact sized
font, available from `result.Font(glyph.Font)`. Decoration dimensions remain
in CSS pixels.

## Failures and lifetime

Callbacks can retain copied inspection records and frozen output while
borrowed resources remain valid. They cannot retain live entry functions.
Session closure does not invalidate the frozen data. See the
[frame geometry tests](../paint/constraints_test.go) and
[table traversal tests](../../tyse-api/internal/integration/paint_table_test.go).

Missing inputs, cancellation, incompatible payloads and callback errors stop
the walk. Some errors occur after earlier output. Use `errors.As` to find
`*paint.Error`, including through a `*pagelayout.DeliveryError`. The available
page, frame, box, paragraph, operation and occurrence identify the failed
submission. If the consumer fails, keep the delivery report. Calling
`Shipout` again starts at the beginning of that sequence.
