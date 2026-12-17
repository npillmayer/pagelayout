# Start with pagelayout

Use `pagelayout` to place styled HTML into a separate collection of page
templates. Load the two inputs independently, connect them by channel name
and give the paginator explicit font and shaping services. The result is a
sequence of frozen pages ready for a consumer.

## Run a first example

From the module root, use the Go version and sibling directories in
[go.mod](../go.mod). Its relative `replace` directives expect local checkouts.
The document example uses `../opentype/testdata/fonts/GentiumPlus-R.ttf`.
No installed font search or external font service is needed.

```sh
go run ./pgtmpl load examples/01-minimal.html
go test . -run '^ExamplePagination_Paginate$' -count=1 -v
```

The first command validates [a single frame](../examples/01-minimal.html).
Its page is 300 × 200 CSS pixels. The `main` receiver starts at (20, 20)
and measures 260 × 160. To see the frames, run
`go run ./pgtmpl serve examples/01-minimal.html` and open the local address
printed by the [CLI](../pgtmpl/README.md).

The second command checks the [complete document example](../shipout_example_test.go).
It uses its own template and two paragraphs with a forced page break.
Go checks the example's output and reports a pass. The example verifies
these delivery calls after closing the preparation session.

```text
complete: true spans: 2
deliver: 1 body
deliver: 2 body
```

For the same workflow with multiple channels, follow the
[three-page walkthrough](SHIPOUT.md#worked-example) and run its test.

```sh
go test . -run '^TestPaginateTwoSpansAndExactTransition$' -count=1 -v
```

## Find a topic

| I want to… | Read | Try |
| --- | --- | --- |
| Trace one paragraph across packages | [Architecture and code map](DESIGN.md) | [Root package examples](../README.md) |
| Write a collection or see a two-column layout | [Template authoring](TEMPLATES.md) and [complete HTML](SKETCH.md) | [Sample designs](../examples/README.md) |
| Find a file, check supported CSS or diagnose a rectangle | [Template loading](TEMPLATE-LOADING.md) | [Template API](../template/README.md) |
| Express frame relationships in HTML | [Constraint language](CONSTRAINT-AUTHORING.md) | [Parser API](../template/dsl/README.md) and [collections](../examples/constraints/README.md) |
| Fit notes by content height or supply a Go solver | [Frame geometry and page trials](FRAME-CONSTRAINTS.md) | [Constrained pagination](../frame_constraints_example_test.go) |
| Inspect source styles, routes, lists or tables | [Content loading](CONTENT-LOADING.md) | [Content API](../content/README.md) and [expected queues](../content/testdata/README.md) |
| Reflow an indivisible warning | [Responsive boxes in document flow](API.md#responsive-boxes-in-document-flow) | [Go example](../../tyse-api/compose/document_example_test.go) and [comparison proof](../../tyse-api/compose/testdata/proof/responsive-document.svg) |
| Insert a finished box between paragraphs | [Fixed boxes in document flow](API.md#fixed-boxes-in-document-flow) | [Resolver example](../content/resolve_box_example_test.go) and [rendered page](../../tyse-api/compose/testdata/proof/custom-document.svg) |
| Supply fonts, measure a block or resume a paragraph | [Preparation and fitting](PREPARATION.md) | [Typography setup](../preparation/typography/README.md) and [two widths](../preparation/typography/testdata/README.md) |
| Trace a collapsed space, preserved LF or overflow | [Whitespace](WHITESPACE.md) | [Source and continuation cases](../preparation/typography/pre_admission_test.go) |
| Prepare a label, compose boxes or bind a custom formatter | [Extension API design](API.md) | [Extension examples](../../tyse-api/compose/README.md) and [rendered assemblies](../../tyse-api/compose/testdata/proof/README.md) |
| Understand a page choice, break, retry or partial delivery | [Pagination, loss and shipout](SHIPOUT.md) | [Multi-page examples](../testdata/pagination/README.md) |
| Draw a page or a finished box | [Paint order and coordinates](PAINT.md) | [Neutral callbacks](../paint/README.md) and [glyph callbacks](../paint/typography/README.md) |

## Check a result

| Symptom | First check |
| --- | --- |
| A collection loads but a page attempt rejects its content | Compare the [dynamic receiver limits](FRAME-CONSTRAINTS.md#supported-scope) with the broader loading profile. |
| A routed note never appears | Check the [owning link and queue head](SHIPOUT.md#ownership-and-pagespans). A frame name alone cannot activate a branch. |
| Preparation fails before layout | Inspect the [backend requirements](PREPARATION.md#typography-services-and-admitted-policy). The default manual hyphenation policy needs an explicit marker hyphenator. |
| A suffix repeats a word or marker | Carry the exact [fitting continuation](PREPARATION.md#finite-height-fitting) or [selection rest](API.md#exact-scopes-and-remainders). |
| Pagination returns no error but stops early | Check `Complete()` and [`LastSearch().Outcome()`](SHIPOUT.md#document-completion-and-retry) before delivery. |
| Drawn text is offset | Check [frame origins and glyph units](PAINT.md#coordinate-systems) and use the selected page's rectangles. |

## Run focused checks

```sh
go test ./template/... ./pgtmpl
go test ./content ./preparation/typography
(cd ../tyse-api && go test ./compose ./flow ./internal/integration)
go test . ./paint/...
go test ./...
```

Use the [pagination fixture reference](PAGINATION-FIXTURES.md) to compare
scores and search outcomes, the [frame tests](../testdata/frame-constraints/README.md)
to compare constrained arrangements, and the
[constraint measurements](CONSTRAINT-AUTHORING-MEASUREMENTS.md) to distinguish
deterministic counts from machine-dependent timings.

To render a diagram locally, run
`dot -Tsvg doc/diagrams/design-pipeline.dot -o /tmp/pagelayout-pipeline.svg`.
The [Typst reference](reference/TYPST.md) is optional background on a
different document model.
