# How pagelayout works

A page designer supplies **receivers** in a template collection. An author
supplies **material** in a separate content document. The shared channel
names connect the two. A paragraph receives a width from its frame, keeps
the style it inherited in the source document and may break differently in
the next frame. It never becomes a DOM child of the frame.

![Separate sources meet at pagination, with frozen output and retry state](diagrams/design-pipeline.svg)

[Graphviz source](diagrams/design-pipeline.dot)

## Follow a paragraph through the system

Consider a paragraph that points to a note. The page has a main column and a
notes frame. The note can occupy a rectangle above the text that refers to it.

1. **Compile the receivers.** [`template.Load`](TEMPLATE-LOADING.md)
   checks the collection and styles each page definition in isolation.
   The page supplies the viewport. Each empty fixed frame has border and
   receiving rectangles, paint and a `flow-from` channel. Same-channel
   frames form a chain in HTML order.
2. **Load the material.** [`content.Load`](CONTENT-LOADING.md) styles the
   original document. An aside with `flow-into: notes` becomes an independent
   branch. The residual body, including the paragraph, is the main branch.
   Each channel is a persistent first-in, first-out queue of whole roots.
3. **Determine ownership and prepare text.** [`Plan`](SHIPOUT.md#ownership-and-pagespans)
   resolves the paragraph's `data-flow-anchor` link to the note root and
   assigns the note to a main interval. [`content.Prepare`](PREPARATION.md)
   supplies reusable paragraph material. Both consume the same loaded
   document and can be called in either order. Neither selects a page.
4. **Try the page.** [`PageAttempt`](SHIPOUT.md#one-page-attempt) explores
   legal prefixes at each receiving width. A fitting note is eligible only
   when its owning link has actually been placed on this or an earlier page.
   Reserving space for a content-sized note can move the link off this page.
   [Frame constraints](FRAME-CONSTRAINTS.md#page-construction) explain why
   the final main fit must be checked again.
5. **Select the span.** [`PaginationSearch`](SHIPOUT.md#searching-one-pagespan)
   compares template sequences. It can defer the activated note at a cost.
   Before main crosses a forced break, the note and any branches it owns
   must drain. `Paginate` repeats this process for the document.
6. **Deliver and draw.** [`Sequence.Shipout`](SHIPOUT.md#delivery)
   delivers a selected span. [`paint.WalkPage`](PAINT.md) visits its frozen
   decorations and paragraphs. Rendering uses the selected geometry and
   needs no live preparation session.

The [worked example](SHIPOUT.md#worked-example) adds a figure owned by the
note and traces the actual successor states over three pages.

## What changes between trials?

| Value | Stable facts | Lifetime or variation |
| --- | --- | --- |
| `template.Catalog` | Source order, page sizes, paint, default rectangles and optional private equations | Lookup performs no styling or geometry work. Selected heights resolve on independent clones. |
| `content.Document` and `content.Box` | Source identity, styles, decoded ranges, normalized structure, initial queues | A source handle retains its snapshot. Percentages, auto sizes and line breaks await a receiver. |
| `PreparedSnapshot` | Validated group inputs, source coverage and preparation identity | Inspection returns copies. Preparing the same source twice creates different preparation identities. |
| `PreparationSession` | Access to handles matching that snapshot | Mutable, serialized and explicitly closed by its owner. Services and fonts can be borrowed. |
| `State` | A version of the queues, exact cursors, page number, span and activation facts | Derived within one pagination context. Rejected trials leave the entry state untouched. |
| `Candidate` and `Sequence` | Frozen pages, loss and exact successor or final state | Retaining these also retains resumption information. Only a selected sequence can be delivered. |
| `Page` | Page number, selected frames, ordered fragment occurrences and paint | Can outlive loading, solver and execution state. The caller keeps rendering resources valid. |

A frozen value and an executable checkpoint answer different questions.
The *same source* may occur in multiple frames. An *occurrence* identifies
one placement. A *logical position* compares progress. An *exact continuation*
preserves how to resume, including inside a word or at a structural edge.
Copying just a source ID or byte offset loses that information.

Publication is atomic for each collection, document, preparation and page
candidate. Later-span failure preserves earlier selected spans. External
consumer effects can be partial. These are different failure boundaries.

## Package boundaries

Solid arrows show direct production imports between the packages shown.
Dashed arrows show possible application entry points. The two green packages
live in the sibling `tyse-api` module. The command-line tool can validate a
template without setting up a document or fonts.

![Direct package imports and application entry points](diagrams/design-packages.svg)

[Graphviz source](diagrams/design-packages.dot)

| Responsibility | Where to read the code |
| --- | --- |
| Template discovery and compiled geometry | [`template/file.go`](../template/file.go), [`load.go`](../template/load.go), [`compile.go`](../template/compile.go) |
| Embedded equations and optional Go loaders | [`template/dsl`](../template/dsl/), [binding](../template/declaration_compile.go), [solver snapshot](../template/constraints.go), [height resolution](../template/geometry.go) |
| Original styling, partition and provenance | [projection](../content/project.go), [routing](../content/route.go), [normalization](../content/normalize.go), [positions](../content/positions.go) |
| Group extraction, session and fit | [`content/extract.go`](../content/extract.go), [`prepare.go`](../content/prepare.go), [`fit.go`](../content/fit.go), [`compose.go`](../content/compose.go) |
| Font and paragraph adaptation | [`preparation/typography`](../preparation/typography/), [generated style checks](../internal/generatedstyle/) |
| Ownership, state and page construction | [`plan.go`](../plan.go), [`state.go`](../state.go), [fixed arrangements](../page_arrangements.go), [content-height arrangements](../page_constraints.go) |
| Selection and delivery | [`loss.go`](../loss.go), [`search.go`](../search.go), [`document.go`](../document.go), [`shipout.go`](../shipout.go) |
| Drawing order and glyph submission | [`paint`](../paint/), [`paint/typography`](../paint/typography/) |
| Application-defined content and layout | [Extension API](API.md), [`tyse-api/compose`](../../tyse-api/compose/) and [`tyse-api/flow`](../../tyse-api/flow/block_flow.go) |
| Template CLI and preview | [`pgtmpl`](../pgtmpl/README.md) |

Sibling packages own shared algorithms. `w3c-dom` supplies the cascade,
checked CSS values and source text semantics. `css-box-layout` owns
normalization, registers, whitespace transformation, geometry and structural
fitting. `arithm` supplies linear equations and solver cloning. `typography`
and `khipu` own paragraph preparation, shaping interfaces, line breaking and
discretionary carry. The host chooses concrete fonts and shapers. The root,
template, content and neutral paint packages stay independent of typography.

## Picking the right boundary

- For a preview, the catalog is enough. Previewing a valid arrangement cannot
  establish that content drains or that the dynamic pagination profile accepts it.
- For a chart in the main text, [bind a finished box](API.md#fixed-boxes-in-document-flow)
  to an empty block during loading. The element owns the CSS wrapper. The
  paginator selects the entire interior with that wrapper and the page
  walker visits it between the surrounding paragraphs.
- For a warning that wraps to the frame, [declare its generated paragraphs](API.md#responsive-boxes-in-document-flow)
  and supply the formatter through `PaginationConfig.Containers`. The page
  retains the selected interior for the same traversal as the chart.
- For a paragraph or custom panel, the [extension guide](../../tyse-api/compose/README.md)
  covers layout without a template. A custom block queue is separate from the
  source document's channel queues. See [the design](API.md#custom-blocks-and-persistent-flows).
- For complete documents, the [root package guide](../README.md) shows how
  to bind inputs, check selection and handle delivery.
- To diagnose layout, compare like units. Catalog geometry and paragraph
  placements use CSS pixels. [Preparation](PREPARATION.md#unit-conversions)
  converts paragraph units. [Painting](PAINT.md#coordinate-systems) converts
  glyph translations to big points.

## Scope limits and open questions

The module supports bounded native tables and geometric unordered-list
markers. A repeated header requires explicit fragmentation of a finished
table. General table fragmentation, running headings, arbitrary positioned
content, replaced HTML images, rich background effects and inline decoration
fragmentation are outside the source profile.

An illustration or table extending into a wide margin is a motivating use
case for material-specific float receivers. Matching a receiver, anchoring
the source, excluding text, fitting and deferral need separate rules.
Ordinary channels supply none of these semantics.

Shared services require serialized execution. Concurrent execution needs a
sharing contract from each service. Search weights, final-page underfill and
work caps remain provisional. [Search measurements](PAGINATION-FIXTURES.md#beam-width-quality-and-work-counts)
show how beam width affects results. Equal logical positions alone cannot
justify merging search paths. [Extension-specific questions](API.md#open-design-questions)
are separate from the document pagination contract.
