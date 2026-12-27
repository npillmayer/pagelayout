# pagelayout

Use `pagelayout` to fill page-template frames with styled HTML content, select
page sequences, and deliver the completed pages to your renderer or exporter.
Templates and content are separate HTML/CSS documents. Content keeps its source
styles; template frames supply receiving geometry and their own paint.

```go
import "github.com/npillmayer/pagelayout"
```

## Choose a package

| Package | Use it to |
| --- | --- |
| `pagelayout` | Validate owning links and page spans, paginate prepared content, and deliver selected pages. |
| [`template`](template/README.md) | Load collections and inspect compiled page sizes, frames, paint and flow chains. |
| [`template/dsl`](template/dsl/README.md) | Parse frame equations and report syntax errors with source locations. |
| [`content`](content/README.md) | Load styled HTML, inspect boxes and channels, and prepare or fit material with a supplied backend. |
| [`preparation/typography`](preparation/typography/README.md) | Supply fonts and shapers, adapt `styled.Text`, and fit prepared paragraphs. |
| [`paint`](paint/README.md) | Visit selected pages or finished boxes with your own drawing callbacks. |
| [`paint/typography`](paint/typography/README.md) | Draw glyph ranges and inline objects from frozen typography output. |
| [`pgtmpl`](pgtmpl/README.md) | Check, find and preview template collections from the command line. |

For one paragraph, start with [plain text or resolved style runs](content/README.md#prepare-supplied-text)
or [`styled.Text`](preparation/typography/README.md#author-a-paragraph-with-styledtext).
The sibling module [`tyse-api`](../tyse-api/README.md) offers two optional
packages. Use [`compose`](../tyse-api/compose/README.md#prepare-supplied-text)
to lay out a paragraph without a template and [`flow`](../tyse-api/flow/README.md)
to try a queue of custom blocks in a region you supply.

For a chart between HTML paragraphs, [bind a fixed box](content/README.md#insert-a-fixed-box-between-paragraphs)
with `content.LoadOptions.ResolveBox`. The chart and paragraphs share the
main branch. The paginator chooses their frames and page breaks. See the
[bookshop example](../tyse-api/internal/integration/paint_custom_document_test.go)
and [rendered page](../tyse-api/compose/testdata/proof/custom-document.svg).

For a warning that wraps to the frame width, [declare a responsive host](content/README.md#declare-a-responsive-host)
with `content.LoadOptions.ResolveContainer`. Pass the bound executor to
`PaginationConfig.Containers`. Ordinary page search can try several widths
from the same checkpoint. The warning moves as a whole when space runs out.

For a warning that can span frames, [supply structured paragraphs](content/README.md#supply-structured-paragraphs)
through `content.LoadOptions.ResolveStructure`. The ordinary document
session prepares them. [Compare both break policies](../tyse-api/compose/testdata/proof/structured-document.svg)
or [run the Go example](../tyse-api/compose/README.md#let-a-warning-span-frames).
Content-height templates exclude all three bindings.

## Prepare the inputs

A template frame receives a channel through `flow-from`. Use `flow-from: main`
for ordinary body content. In the content document, `flow-into` routes non-nested
block branches to secondary channels. Each secondary branch needs one owning
link marked with `data-flow-anchor`:

```html
<body style="hyphens:none">
  <p>Chapter one <a href="#note" data-flow-anchor>1</a>.</p>
  <section style="break-before:page"><p>Chapter two.</p></section>
  <aside id="note" style="flow-into:notes">Note text.</aside>
</body>
```

The note becomes eligible when its owning link is placed. Ordinary links do not
activate material. A note can be deferred to another page, but it must finish
before the next chapter's span begins. Queues retain source order, so an earlier
unconsumed item can block a later target.

`break-before: page`, `left`, `right`, `recto` and `verso` all force a page boundary
without parity rules or blank-page insertion. Use them on ordinary main-flow
blocks outside inline-blocks. For a fixed or responsive custom host, put the
break on an [enclosing section](content/README.md#rules-for-fixed-and-responsive-interiors).
Initial and coincident breaks do not create empty pages.

Load templates with `template.Load`, `LoadFS` or `LoadFile`, and content with
`content.Load`. Construct a typography backend using the
[font setup example](preparation/typography/README.md#prepare-once-and-lay-out-at-two-widths).
The backend requires explicitly selected fonts and fresh shaping streams. The
source above uses `hyphens:none`; the default `manual` policy also requires a
manual-marker hyphenator.

The template API accepts embedded HTML declarations or Go-authored frame
constraints and exposes validated default geometry plus sizing metadata.
`Template.ResolveHeights` resolves explicit
occupied heights independently. Dynamic pagination supports one or two unmarked
main receivers and up to two secondary channels, with one receiver per secondary
channel. Mark each receiver that should size to its selected material with
`data-frame-sizing="content-height"`; at least one must be marked. See the
[template guide](template/README.md#supply-frame-relationships) for declarative
relationships and a Go loader that places main above notes.

The [constrained-page example](examples/constraints/README.md) loads a collection
and content with explicit fonts, paginates them, then paints the selected page
after closing preparation. It shows a 54px preferred notes receiver shrinking to
29.30px while main grows; the catalog's defaults stay unchanged.

Secondary branches contain one nonempty flat ASCII paragraph each. Owning links
may appear in main or in another secondary branch, allowing transitive ownership.
For example:

```html
<body style="hyphens:none">
  A passage introducing <a href="#note" data-flow-anchor>this note</a>.
  <aside id="note" style="flow-into:notes">The note text.</aside>
</body>
```

All paragraph text in this dynamic profile must be ASCII. Content blocks must be
static, with auto width and zero horizontal margins, padding
and borders. Main has zero vertical edges; secondary roots may use nonnegative
absolute vertical edges. Main may contain one root paragraph or a sequence of
direct `<p>` children; use `margin:0` on those paragraphs. Forced `break-before`
boundaries between them start pagespans. All transitive targets must drain before
the next span begins.

Supply a receiver for every secondary channel, including channels used only in
later spans. More than two secondary channels, more than two main receivers,
secondary receiver chains, atomics, empty paragraphs and other nested block
structures return `Unsupported` before fitting. These restrictions apply to dynamic
templates; fixed-template pagination retains its broader profile.

Use the same `NewPagination`, `PageAttempt` and `Paginate` calls below. Each marked
secondary receiver supplies its selected prefix's composed occupied height. All
requirements resolve together, main is refitted in the resulting geometry, and
final source placement determines activation. Secondary material stays in author
order and may continue on later pages. A rejected arrangement consumes
nothing. `Page.Frames()` contains the selected geometry; `Template.Frames()` keeps
the collection's default. Paint selected pages using their own frame rectangles.

To inspect a collection before pagination, run from the module directory:

```sh
go run ./pgtmpl serve examples/03-magazine.html
```

The browser preview shows the templates' empty frames. See the
[collection examples](examples/README.md) for more inputs and stylesheet overrides.

For a two-frame main chain, mark both frames `flow-from:main` and specify their
relationships in an embedded constraint block or a Go loader. Their widths stay fixed but may differ.
Frames receive material in HTML source order, even if their visual positions
change. The paginator explores shorter and empty placements as well as full ones,
and resumes each choice in the next receiver using its exact continuation.
Content-height sizing is opt-in per secondary frame. An unmarked secondary frame
follows the authored equations and supplies no selected-content height requirement.
Marked and unmarked receivers may coexist when they serve different channels.
The equations must determine every receiver's geometry without extra defaults.

## Paginate and deliver a document

This helper accepts loaded inputs and a backend created with `prep.New`. It
requires complete pagination before delivering any page. Your consumer renders
or exports each `Page`.

```go
package example

import (
    "context"
    "fmt"

    "github.com/npillmayer/pagelayout"
    "github.com/npillmayer/pagelayout/content"
    prep "github.com/npillmayer/pagelayout/preparation/typography"
    "github.com/npillmayer/pagelayout/template"
)

func Paginate(ctx context.Context, catalog *template.Catalog, source *content.Document,
    backend *prep.Backend, consume pagelayout.PageConsumer) error {
    plan, err := pagelayout.Plan(source)
    if err != nil {
        return err
    }
    prepared, session, err := content.Prepare(source, backend)
    if err != nil {
        return err
    }
    defer session.Close()

    run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{
        Plan: plan, Catalog: catalog,
        Prepared: prepared, Session: session,
        Fitter: prep.FittingAdapter(),
    })
    if err != nil {
        return err
    }
    result, err := run.Paginate(ctx, run.InitialState())
    if err != nil {
        return err
    }
    if !result.Complete() {
        return fmt.Errorf("pagination incomplete at span %d: outcome %v",
            result.State().Info().Span, result.LastSearch().Outcome())
    }
    if err := session.Close(); err != nil {
        return err
    }
    for _, span := range result.Spans() {
        if _, err := span.Selected().Shipout(ctx, consume); err != nil {
            return err
        }
    }
    return nil
}
```

Keep borrowed font resources valid through rendering, even after closing the
preparation session. The [complete font-to-delivery example](shipout_example_test.go)
loads both documents and a local font. Run it from the module directory:

```sh
go test . -run '^ExamplePagination_Paginate$' -v
```

See the [multi-page sample](testdata/pagination/shipout-proof.svg) and
[sample guide](testdata/pagination/README.md#real-font-document-proofs) for changing
frame widths, inline-blocks, manual hyphenation and deferred notes/figures.

### Paginate an authored arrangement

For a host with its own HTML children, plan and prepare the original
document first. Collect the [checked arrangements](content/README.md#arrange-the-original-child-blocks)
in `cfg.Interiors` and pass their executor in `cfg.Containers` before
calling `NewPagination`. A separate sibling may use a paragraph sequence
with keeps. An unbound run over the same plan still uses ordinary HTML.

The [runnable Go example](../tyse-api/compose/README.md#arrange-authored-blocks-during-page-search)
uses two marked blocks and restricts page 1 to 412 × 87 px and page 2
to 272 × 118 px. The first row fits. The second row is too tall for the
remaining space, so page 1 leaves the cursor before the second host.
Page 2 reflows that host at 272 px. In a manual trial pass the exact
`Candidate.Successor()` to the same paginator. A `NoFit` without a
candidate leaves the input state available for another template.

Use static frames. A forced stop at either outer edge of the host is
legal. A planned stop inside it conflicts with indivisibility and fails
construction before search. Only the selected children activate owning
links. The [native API notes](doc/API.md#authored-arrangements-in-document-flow)
describe work limits, failures and the distinction between ordinary
paragraphs and interior content.

Keep the executor and document session live until search finishes.
Retain the selected sequences, close execution and any borrowed-session
services, then close the session. Shipout and painting need the frozen
results and borrowed rendering resources.

## Render selected pages

Use [`paint.WalkPage`](paint/README.md) for the supported box painting order.
Supply page/frame/box decoration callbacks and a paragraph consumer that enters
atomic interiors at its existing playback anchors. The walker handles shared
block phases, frame attachment and continuation edges. It also visits each
selected custom or [authored interior](paint/README.md#authored-rows-and-stacks)
at its wrapper's content origin. Supply `Marker`
and `Image` callbacks whenever those resources occur, including in a chart.
[`paint/typography.WalkPage`](paint/typography/README.md) supplies the paragraph join
for frozen typography output, submitting glyph ranges around existing atomic
anchors. Drawing and page lifecycle remain with the consumer.

`Page.Number()` is one-based. `Template()` identifies the chosen catalog entry;
`Info()` contains its page dimensions, paint and source. `Frames()` includes
unused receivers as well as populated ones.

For raw snapshot inspection, access frames and their placed content directly:

```go
for _, frame := range page.Frames() {
    receiver := frame.Frame.ContentBox
    for _, part := range frame.Fragments() {
        shaped, err := prep.InspectFragment(part)
        if err != nil {
            return err
        }
        // Inspect frozen output; this flat loop is not the paint traversal.
        _, _ = receiver, shaped // supply both to your renderer
    }
}
```

Frame rectangles are page-local CSS pixels. Fragment paragraph origins are
relative to the frame's content origin, also in CSS pixels. Frozen typography
paragraph coordinates use local big points: 1 CSS pixel is 0.75 big points.
Apply each origin once; do not restack positioned lines or inline-block interiors.
`paint.Paragraph.PageX/PageY` already include the frame origin.
The [typography guide](preparation/typography/README.md) describes paragraph,
source-coverage and paint accessors.

`frame.Extent()` reports occupied allocation after placing its branch fragments.
`Containers()` supplies fragment-specific edges and paint. Retained pages and
copied inspection data remain usable after execution closes. Rendering and
export are supplied by your application.

## Configure selection and work limits

Set these fields on `PaginationConfig` before creating a run:

| Option | Usage |
| --- | --- |
| `BeamWidth` | Maximum unfinished sequences retained per search round. Zero selects 32. A positive larger width can explore more alternatives at greater cost. |
| `Policy` | Pointer to adjusted `DefaultLossPolicy()` weights. Nil selects defaults. Keep page cost positive. |
| `Limits` | Pointer to positive `WorkLimits`. Nil selects `DefaultWorkLimits()`. Use context cancellation for deadlines. |
| `Interiors` | [Checked sequences](doc/API.md#authored-paragraphs-in-document-flow) with optional headings and keeps, or [indivisible arrangements](#paginate-an-authored-arrangement). Use distinct main hosts and preserve all planned forced breaks. |
| `Containers` | Borrowed `layout.ContainerExecutor` for responsive hosts. Authored arrangements also require `content.ArrangementExecutor`. Each request costs one local step. Child backend calls and alternatives share that budget. |
| `Eligible` | Deterministic template filter. Nil allows every template. An error aborts search. |

For example, reserve an opening template for the first page:

```go
config.Eligible = func(state pagelayout.State, t *template.Template) (bool, error) {
    if state.Info().NextPage == 1 {
        return t.ID() == "opening", nil
    }
    return t.ID() != "opening", nil
}
```

The filter must not reenter pagination or use its preparation session. Template
order breaks equal-loss ties; put preferred templates earlier in the collection.
Search chooses one locally best page per template and optimizes one span at a
time. It does not reconsider selected spans to improve subsequent ones.

`Score()` exposes page-loss components; `Loss.Info()` provides integer units and
a separate blocked flag. One point is `UnitsPerPoint` (1,000,000 units). Use
`Compare` and checked `Add` when comparing or combining losses. To assess your own
occupancy facts, use `AssessPage`; a score alone does not establish that content
fits. See the [loss reference](doc/SHIPOUT.md#loss-algebra-settled) for component meanings.

## Handle incomplete pagination and errors

Always check both the error and `DocumentResult.Complete()`. A search can finish
normally without finding a complete sequence:

| Search outcome | Client action |
| --- | --- |
| `SearchComplete` | Use `Selected()` and inspect `HeuristicTruncated()` for whether alternatives were discarded. |
| `SearchInfeasible` | Revise templates, content or eligibility; no completion exists under the configured local page and eligibility policies. |
| `SearchHeuristicExhausted` | Feasibility is undetermined after beam cuts. Consider a larger beam or revised inputs. |
| Cancellation, limit or execution error | Inspect the error and exact retry state. Any `Incumbent()` is unselected and cannot be shipped. |

`result.Spans()` retains selections completed before a later failure. Deliver
those explicitly if your application permits partial documents. To retry within
the same live run, pass `result.State()` to `Paginate`; it resumes without
searching earlier spans again. A retry uses the run's existing configuration.
There is no automatic retry or beam widening. `LastSearch()` and `Stats()` provide
the outcome and work counts for diagnosis.

Use `errors.As` with `*PlanError` for source ownership/break diagnostics or
`*PaginationError` for category, location and cause. `errors.Is` reaches category
sentinels and original backend/cancellation causes. Invalid loads and preparations
publish no partial inputs; their subpackage guides describe those errors.

Serialize pagination, preparation-session use and shared font/shaping services.
States belong to one run; an identical reload or new run has different identity.
Use returned successors, never reconstructed source positions, to resume.

## Drive individual pages or spans

Use `PageAttempt(ctx, state, templateID)` to compare templates from the same
unchanged state. `Constructed` returns a candidate with `Page()`, `Score()` and
exact `Successor()`. `NoFit` can report queue `Obstructions()`; try another
template. `SpanComplete` means the input was already drained and produces no page.
An explicit attempt does not apply the `Eligible` filter or select a sequence
for `Shipout`.

Use `PaginationSearch(ctx, state)` to select one complete span. Retain its
`Selected()` sequence, then call `AdvanceSpan(sequence.FinalState())` unless
`DocumentComplete()` is true. Related secondary material must be fully drained
before this transition. Page numbering and exact continuations are preserved.

## Handle delivery failures

`Sequence.Shipout` calls your consumer synchronously in page order and accepts
only selected sequences. On failure, inspect its `DeliveryReport`:

- `CompletedPages()` lists successful consumer calls.
- `FailedPage()` identifies a consumer error, or is zero.
- `NextPage()` is the first page not successfully delivered, or zero.

A failed consumer may already have written output. There is no rollback or
hidden delivery cursor: calling `Shipout` again starts that sequence again.
`DeliveryError` preserves the cause and matches `ErrDelivery`. Cancellation is
checked around calls; cancellation during the final successful call can return
an error together with `Complete() == true`. Empty selections make no calls.
