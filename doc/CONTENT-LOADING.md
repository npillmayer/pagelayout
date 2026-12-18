# Content loading, routing and source identity

[`content.Load`](../content/load.go) turns a complete HTML document and optional
author stylesheets into an immutable [`Document`](../content/document.go).
It returns either the entire document or an error. The caller owns the reader.
Loading needs no template, font, receiver width or page number. The
[package guide](../content/README.md) shows the Go calls.

## Follow one source document

In [routing.html](../content/testdata/routing.html), a section contains two
articles with a note between them. The cascade matches `.story + .note`
against the original siblings. Its color remains on the note when the note
moves to a separate queue. The second article inherits a 20 px font size.
Its `1em` left margin becomes 20 px, its `0.5rem` padding becomes 8 px and
its 75% width remains relative until layout.

| Channel in `Channels()` order | Root boxes in FIFO order | Paragraph groups |
| --- | --- | --- |
| `main` | Residual body | Intro and ending |
| `article` | `#story-a`, `#story-b` | First paragraph, its inline-block interior, second paragraph |
| `notes` | `#note` | Note |

That gives four roots and six groups. Source order across the secondary
branches is story A, note, story B. Queue order within `article` is A then B.
The [expected inspection values](../content/testdata/README.md#routinghtml)
include a stylesheet override. This example exercises routing. Pagination also
requires explicit [ownership](SHIPOUT.md#ownership-and-pagespans).

## From HTML to unsized boxes

1. [Parse and index](../content/source.go) valid UTF-8. HTML recovery can
   insert or move elements. Each node gets a document-local preorder identity,
   repaired-tree path, original ancestry and attributes. Text records hold
   decoded bytes, including text excluded from layout.
2. [Inspect and cascade](../content/style.go) the original document once with
   a fresh CSSOM. Additional `LoadOptions.Stylesheets` follow head sheets in
   supplied order. Specificity, importance and inline precedence still apply.
   Syntax and inspection failures stop processing. Every retained declaration
   is audited, including losing, nonmatching and suppressed declarations.
3. [Project](../content/project.go) effective styles and participation.
   `w3c-dom/style/textstyle` resolves language, direction, emphasis, inherited
   font and text policies before detachment. Typed `layout.RenderNode` values
   have no DOM or CSSOM pointers. Text ranges still denote unprocessed bytes.
4. [Validate routes and partition](../content/route.go) independent render
   trees. Each active source belongs to exactly one destination. Suppressed,
   inert and metadata nodes retain provenance without entering a queue.
5. Optionally bind [fixed boxes](#fixed-box-bindings), [responsive interiors](#responsive-box-bindings)
   or [structured paragraphs](#structured-paragraph-bindings) in the main tree.
6. [Normalize](../content/normalize.go) each tree through
   `layout.BuildLayoutTreesWithProvenance`. The core creates anonymous boxes,
   splits inline structures around blocks and handles collapsible indentation.
   `layout.InlineGroups` supplies structural preorder. Sorting local box IDs
   cannot recover this order.
7. Publish the initial persistent bank, source records, tree and group indexes
   and [source events](../content/events.go) together. No mutable tree escapes.
   [Preparation](PREPARATION.md) extracts processed group inputs separately.

### Participation and resources

The HTML element supplies context. The body supplies the render root.
Metadata, scripts and inert template subtrees remain inspectable as source.
Scripts never execute. Ordinary links do not fetch destinations. Unsupported
resource-bearing elements, linked stylesheets, misplaced or conditional style
elements and unsupported at-rules produce diagnostics without fetching.
Resource checks outside inert content precede display suppression.

`display:none` removes the effective subtree from projection and routing.
Authored CSS and resource checks still apply. A fully suppressed body retains
a residual tree identity with no root, groups or main register. An empty
participating body can have a valid root and an empty group. An active
`hidden` attribute requires explicit `display:none`.

### Routing and registers

A route starts at a block flow or block flow-root element under block
ancestry. `flow-into` names are case-sensitive. Active html/body roots,
inline or atomic roots, branches inside inline, atomic or table ancestry
and nested routes fail validation. Nesting includes identical and explicitly
inherited names. A valid `flow-into: main` becomes redundant only after
these checks.

Each non-main branch keeps its own root, edges, source typography, paint
and private tree. Removing a branch can bring residual text together. Its
ancestors remain, even if emptied, so their decoration survives.
`Residual()` and the sole main item describe the same tree. There is no
duplicate preparation. `Channels()` lists main first and secondary names in
first-occurrence order, including names with no matching template.

`Bank()` returns a persistent `registers.RegisterBank[content.Box]`.
A queue entry denotes a whole branch root. Deriving a queue or bank leaves
the old value usable. A partial head's exact cursor belongs to pagination
state. Registers hold neither preparation handles nor mutable progress.

## Fixed box bindings

[`LoadOptions.ResolveBox`](../content/load.go) runs after input, CSS profile
and routing checks succeed. The [resolver walk](../content/resolve_box.go)
offers a copied `SourceInfo` for each participating main-tree element in
preorder, starting at `body`. It skips text, suppressed subtrees and branches
routed to other channels. The copy still describes the original source
children and computed text style. The loader supplies no frame width.
The application can prepare labels using its own services and `src.TextStyle`.

The callback can decline any element. Only a positive binding triggers the
host and interior checks. The loader calls `layout.FixedBlock(box)` and
stores its result in `RenderNode.Custom` on the private projection.
Normalization preserves the
element's source identity, outer style and paint on a `BoxCustom` leaf.
Its finished contents add no HTML paragraph group or queue entry. See the
[loader example](../content/resolve_box_example_test.go) and
[document fitting contract](API.md#fixed-boxes-in-document-flow).

| Normalization diagnostic | Cause |
| --- | --- |
| `box.resolve` | The callback returned an error, regardless of its other results. |
| `box.host` | The host has source children, is replaced or is a list item. The host and its ancestors must be static block flow or flow-root boxes without visible list markers. Even collapsible whitespace, suppressed elements and routed children count as children. |
| `box.interior` | The returned box is invalid, declares fragmentation, contains an unsupported attachment or conflicts with another source claim. |

[Coverage checks](../content/finished_box.go) include nested interiors and
span all bindings in one load. Two disjoint ranges of a paragraph can
coexist. Reusing the same image box or overlapping paragraph ranges fails
with `content.ErrOverlappingContent`. A source-less spacer can be reused.
The [first failure](../content/resolve_box_test.go) stops resolution and
returns a nil document. The `*content.LoadError` locates the element and
preserves the cause for `errors.Is` and `errors.As`.

## Responsive box bindings

When `ResolveBox` is absent or declines, the same walk offers a fresh
`SourceInfo` copy to `LoadOptions.ResolveContainer`. A fixed binding or
an error ends dispatch. The same empty static host rules apply. A decline
leaves the element available to `ResolveStructure`.

[`NewContainerDeclaration`](../content/container.go) accepts one or more
whole generated paragraphs at their initial checkpoints. The declaration
stores the formatted CSS block, group and owner identities and processed
byte lengths. It retains no text service or callback. Each host reserves
a unique capability and all claims on those sources for this load.
A fixed prefix and a responsive binding conflict in either order. The
disjoint-range rule still applies between two fixed boxes.

A callback returning a construction error produces `box.resolve`.
An invalid declaration, repeated capability or conflicting reservation
produces `box.interior`. See the [execution contract](API.md#responsive-boxes-in-document-flow)
for checks deferred until the receiving width is known.

For fixed and responsive bindings, the host becomes a `BoxCustom` leaf.
Loading preserves its break declarations. During [span planning](SHIPOUT.md#forced-boundaries)
an active forced break on that leaf produces `unsupported-break-location`.
Place the break on an ordinary enclosing block.

## Structured paragraph bindings

The final hook, `LoadOptions.ResolveStructure`, receives a fresh copy of the
original element after both earlier hooks decline or are skipped. A decline
here leaves ordinary HTML processing intact. A match requires the same
empty static host as a fixed binding. An error from any hook stops loading
even on a decline. A [construction error](../content/structure.go) returned
by the resolver preserves the group, paragraph and underlying cause through
`LoadError`. Inspect the host path on the `box.resolve` diagnostic and
use `errors.As` for `*content.StructureError`. Its group and paragraph
are one-based, with paragraph relative to the group. A zero coordinate
means the error applies to the enclosing scope. A match with a zero
declaration and no resolver error fails with `box.interior`.

The [binding](../content/structure_binding.go) keeps the host as an ordinary
`BoxBlock` with its CSS paint and edges. Normalization gives each supplied
paragraph its own block, inline group and text leaf. Reusing the declaration
creates new occurrences. The original source tree stays unchanged and the
resolver never visits the generated children. Their boxes report the host
as `Context` and the supplied origin as `Generated`. Each text source holds
the caller's string and has an empty HTML `SourceRef`.

The loader reserves all parsed node IDs, including excluded and routed
sources, before assigning a separate text ID to each supplied paragraph.
It joins [builder provenance](../../css-box-layout/doc/Tree-Type.md#generated-paragraphs)
to the host and zero-based ordinal. The [tree index](../content/normalize.go)
checks actual parent-child relationships, group order, style, text and
range before publication. A repeated origin name has no effect on identity.

For anchor placement, the host locates the text in HTML order. Each
`EventCoverage` identifies the paragraph through its position and group.
`Start` and `End` address processed bytes. `Range` addresses the original
supplied string and `Source` is empty. The anchor activates once, even
when the paragraphs occupy several pages.

The document session prepares the paragraphs together with authored text.
The host and enclosing blocks support ordinary forced page breaks. A keep
forbids breaks within and between its paragraphs. Other paragraphs may
continue at a new width using the fitter's continuation. Structured hosts
are outside the [dynamic height profile](FRAME-CONSTRAINTS.md).

## Supported HTML and CSS

The default text context is generic serif, 16 CSS pixels, weight 400, normal
slant, black, normal whitespace and line height, and manual hyphenation.
Language and direction fall back to undetermined and LTR. HTML language,
direction, `bdi` and emphasis semantics apply before author overrides.
There is no browser stylesheet adding heading sizes or paragraph margins.

The following authoring vocabulary is explicit. Properties outside it are errors,
even when they have no visible effect. Supported shorthands are
expanded by `w3c-dom`, including their resets. CSS-wide `initial`, `inherit` and
`unset` retain ordinary cascade semantics; rollback keywords are unsupported.

| Properties | Accepted authored/effective values |
| --- | --- |
| `display` | `none`, or block/inline outer display with flow/flow-root inner display, including `inline-block`. List-item is admitted only with static block flow and the supported list profile. Body must be block flow/flow-root unless suppressed. Native block table/header/body/row/cell roles follow the bounded table profile below. |
| `border-spacing`, `border-collapse`, `table-layout`, `empty-cells` | Nonnegative absolute spacing; separate, auto, show respectively. Table profile restrictions apply. |
| `vertical-align`, `text-align` | Cells require effective top alignment and left/right/center text (start/end resolve in LTR). Ordinary paragraph alignment is unchanged. |
| `list-style`, `list-style-type/position/image` | Shared shorthand expansion; authored none/disc/circle/square, inside/outside, image:none. Active items support disc/circle/square in either position with an LTR source item, and none in either direction. Visible markers on RTL items produce located `profile.list-marker` failures. |
| `position`, `float`, `visibility`, `box-sizing`, `writing-mode` | `static`, `none`, `visible`, `content-box`, `horizontal-tb`, respectively. |
| `flow-into`, `flow-from` | Checked decoded names or none for `flow-into`; only none for `flow-from`. Route validation applies after the cascade. |
| `break-before` | `auto` or `page`, `left`, `right`, `recto`, `verso`. All five forced values normalize to page. [Span rules](SHIPOUT.md#ownership-and-pagespans) restrict active positions. |
| `width` | Auto, absolute lengths, percentages, em/rem. |
| `margin` and four physical sides | Auto or signed absolute/percentage/em/rem lengths. |
| `padding` and four physical sides | Nonnegative absolute/percentage/em/rem lengths. |
| `height`, `min-width`, `min-height`, four physical insets | Auto only. |
| `max-width`, `max-height` | None only. |
| `border`, four side shorthands, `border-width/style/color`, twelve side longhands | Checked absolute/em/rem widths; none/hidden/solid styles; checked colors. None/hidden have zero effective width. |
| `color`, `background`, `background-color` | Checked sRGB colors/currentcolor; background shorthand is solid-color only. Foreground and background resolve in source context. |
| `font-family`, `font-size`, `font-weight`, `font-style` | Shared textstyle grammar, including source-relative sizes and weights. Computed font size must be positive. No font selection occurs. |
| `direction`, `unicode-bidi`, `hyphens` | LTR/RTL; normal/isolate; none/manual/auto, respectively. HTML language/direction/emphasis semantics come from the shared resolver. |
| `white-space` | Normal/pre, including the HTML pre hint and mixed scopes; four-space tab expansion. |
| `line-height`, `word-spacing`, `letter-spacing`, `word-break`, `overflow-wrap` | Normal only. |
| `overflow`, `overflow-x`, `overflow-y`, `tab-size` | Rejected, including authored overflow:visible. Pre owners receive application-profile visible text overflow. |

Background and border-image reset longhands introduced by supported shorthands
must remain at initial values. They are not independently accepted authoring
properties. Ordinary inline flow boxes must have zero effective margins, padding
and borders; blocks and inline-blocks retain their edges. Length conversion checks
finite float32 representation, including overflow and nonzero underflow. Explicit
inheritance copies computed source-parent lengths before detachment; inherited
percentages stay percentages. Absolute DOM units convert through
`DU.CSSPixels()`. Relative lengths use the original element and root fonts.
`GetBorderWithFontContext` uses
the original ancestor's font when an inherited border width is resolved.

Active supported HTML elements are `html`, `body`, `div`, `p`, `address`,
`article`, `section`, `aside`, `main`, `header`, `footer`, `nav`, `blockquote`,
`h1`–`h6`, `hgroup`, `figure`, `figcaption`, `pre`, `a`, `abbr`, `b`, `bdi`,
`cite`, `code`, `data`, `del`, `dfn`, `em`, `i`, `ins`, `kbd`, `mark`, `q`,
`s`, `samp`, `small`, `span`, `strong`, `sub`, `sup`, `time`, `u`, `var`, `ul`, `li`,
and the bounded `table`, `thead`, `tbody`, `tr`, `th`, `td` family.
This list grants container/text participation, not automatic browser decorations,
generated quotes or superscript sizing. Active unknown/custom/foreign elements,
replaced content, ordered lists, forms, `br` and `hr` are unsupported.
`pre` supplies a whitespace hint. See [whitespace and overflow](WHITESPACE.md)
for overrides, tab expansion, source maps and line handling.

### Geometric list markers

Resolved display selects list participation. Actual item principal boxes
carry `ComputedStyle.List` for inside or outside disc, circle, square or none.
Containers can carry inherited declarations. Anonymous wrappers do not inherit
item semantics. The DOM resolves defaults and overrides before partitioning.
Inspection copies the list-style pointer. Margins and padding supply list
spacing. Empty markerless items retain ordinary block margin behavior.

Visible occurrences retain source-item size/color and geometric drawing values
in `MarkerInfo`, qualified by item box and marker ID. Loading requires an LTR
source item, as resolved by `w3c-dom/style/textstyle` from CSS/HTML direction,
inheritance and `dir=auto`. An RTL item with a visible marker produces a
`profile.list-marker` diagnostic identifying the item and effective direction,
wrapping `layout.ErrUnsupportedList`. Markerless RTL items and mixed-direction
text inside LTR items remain supported.

A pure per-tree metric service binds to layout, intrinsic and structural fitting
calls. Outside markers add no inline advance or intrinsic width. The paragraph
backend honors `FirstLineMinimum`, including an empty target, and returns its
real line anchor. Inside occurrences retain their owning paragraph group and
map to one zero-byte generated leading box. Its width plus gap contributes once
to intrinsic sizing and breaking. A marker-only prefix advances the exact step
without source bytes; suffix requests carry consumed marker IDs and cannot repeat
it. Width summaries conservatively contain both frozen DU material and retained
CSS marker metrics, including through auto-width atomic nesting.
The [marker records](../content/marker.go) store local ink relative to the
metric rectangle. A circle carries a stroke centerline and thickness. Other
shapes carry a filled region.

Core retains placement/consumption authority; successful results copy only
selected marker facts, including atomic interiors. Paint visits outside records
at the item and inside records at their selected paragraph, including detached
scopes. No fake source bytes, marker fonts, or renderer dependency enter content.
See [marker traversal](../paint/README.md#retained-geometric-markers) and
[the retained marker test](../paint/typography/inside_marker_test.go).

### Native tables

Table tags keep their native roles through projection, normalization, selection and
paint. The supported structure has one header row, optional rectangular body rows,
inline-only cells, separate borders, auto layout/widths, LTR structure and top cell
alignment. Multi-row or multi-column spans, nested tables, captions, columns, footers,
inline tables and block descendants of cells are excluded. Rows and groups
are transparent with zero edges. Tables and cells retain their decoration. Legacy presentational attributes are rejected. Effective cell
`vertical-align:top` must be supplied by author CSS.

The declaration audit accepts checked `border-spacing`, `border-collapse`,
`table-layout`, `empty-cells`, `vertical-align` and `text-align` grammar only within
the supported values. Border spacing is nonnegative absolute length; collapse,
fixed table layout and hidden empty cells fail. Effective left/right/center
alignment belongs to cell owners; other paragraphs keep their usual alignment.
The typography adapter maps cell alignment to paragraph skips before layout, never
by moving text during painting.

Whole layout and ordinary fitting keep a table indivisible. A finished
table root retains detached header and row subtrees, tracks, spacing and paint.
[Repeated headers](API.md#declared-cuts-and-repeated-headers) require a
separate opt-in on that finished value. The [table example](../content/README.md#native-tables-and-repeated-headers)
and [profile checks](../content/table_profile.go) show the boundary.

## Identity and diagnostics

| Coordinate or handle | Interpretation |
| --- | --- |
| `SourceRef` and `NodeSource` | Original node in this parsed document. A path describes the repaired DOM. |
| `TextSource` | Decoded UTF-8 bytes of one HTML text node or supplied paragraph. The HTML spelling `&amp;` contributes one byte. Supplied text is literal. |
| `content.Box` and `BoxInfo` | Comparable snapshot, tree and box identity. `Source` identifies an actual source node. `Context` identifies the enclosing source for anonymous boxes. |
| `GroupInfo` | One normalized horizontal group. The owner supplies defaults, including for an empty group. For supplied text, `Source` identifies the host and `Generated` carries the declared origin. |
| `GroupInput.TextSources` | Map from processed paragraph bytes back to source ranges after whitespace handling. |
| `LogicalPosition` | Ordered structural or text position for inspection and comparison within its domain. Resumption requires a fitter checkpoint. |

`SourceEvents()` records target IDs, owning-link annotations and effective
page breaks in that order within an element. It retains excluded IDs and
anchors with inactive status. [`EventPositions`](../content/positions.go)
maps source facts to normalized boundaries and group coverage. Actual
activation depends on placement. The loader has no catalog against which to check missing receivers.

Use `errors.As` with [`*content.LoadError`](../content/diagnostic.go).
`Diagnostics()` returns copies ordered by HTML preorder, then additional
sheet order and CSS location within each source. Inspect `Stage`, `Code`,
`Source`, `Related` and `CSS`. A sheet has its own coordinates and may have
no HTML node. A failure can stop later checks.

- `profile.value` includes excluded values such as an active float declaration.
- `route.root`, `route.display`, `route.ancestry` and `route.nested` identify
  the failed routing condition. Related sources locate conflicting ancestors.
- A wrapped `*layout.BuildError` has an input `RootID` and may have a more
  specific `NodeID` when `HasNode` is true. Use the original cause and
  structured location. Message text can vary.

[Routing cases](../content/route_test.go), [source events](../content/ship_source_test.go)
and [normalized positions](../content/positions_test.go) isolate these layers.
