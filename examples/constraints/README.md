# Frame relationships in HTML

Use the embedded equations in these collections with ordinary `template.LoadFS`,
`template.LoadFile`, or `pgtmpl`. No Go constraint loader is needed:

```sh
go run ./pgtmpl load examples/constraints/stacked.html
go run ./pgtmpl serve examples/constraints/main-notes.html
go run ./pgtmpl find examples/constraints/main-notes.html
```

Run from the module root. Open the URL printed by `serve`, and use the selector
or previous/next links to switch templates. The preview shows compiled default
rectangles without flowing any content. It does not choose occupied heights or
paginate; restart it after editing the HTML or CSS.

## Main above notes

[stacked.html](stacked.html) starts with complete CSS rectangles on a 300 × 500px
page: main is 380px high and notes is 120px high. This direct child of `<head>`
releases their common border edge and makes it move as one:

```html
<script type="application/x-pagelayout-constraints" data-template="stacked">
main.bottom = notes.top
</script>
```

`data-template` names the page template, while `main` and `notes` refer to exact
frame HTML IDs. Unmentioned top/bottom edges and all horizontal edges retain
their resolved CSS positions. Only notes carries
`data-frame-sizing="content-height"`; its CSS height supplies the startup
default. When pagination selects an occupied notes height of 80px, the shared
edge moves to 420px. The main frame does not opt in to content-height sizing;
its height follows the equation.

## Main beside and below notes

[main-notes.html](main-notes.html) has two templates. Each has two main receivers
in source order: an upper frame beside notes, then a lower frame spanning the
page width. The first template uses:

```text
main1.bottom = notes.bottom = main2.top
```

The continuation template uses its own frame IDs and the same relationship with
a wider, shorter notes default. Each template has its own head data block. The
shared edge is at `10px + notes height`; the lower main frame ends at 500px.
Frames have no padding or border, so content and border rectangles coincide.

| Template | Upper main width | Notes width | Default notes height | Shared edge | Lower main height |
| --- | ---: | ---: | ---: | ---: | ---: |
| `article` | 200px | 100px | 190px | 200px | 300px |
| `article-continuation` | 180px | 120px | 130px | 140px | 360px |

Frame IDs contain ASCII letters followed by optional digits. Write one equation
or equality chain per line; `#` introduces a comment. The block is inert data,
not JavaScript or an HTML comment. Use ordinary `<`, `>` and `&` characters as
needed in comments, not HTML entities; script blocks contain raw text. Do not
put a script end tag inside a DSL comment. The
[authoring guide](../../doc/CONSTRAINT-AUTHORING.md) covers flat sums, scalar
multiplication, absolute lengths, page constants and diagnostics.

## Override the default arrangement

[notes-override.css](notes-override.css) changes only the notes heights and paint
in `main-notes.html`, leaving the equations unchanged:

```sh
go run ./pgtmpl load examples/constraints/main-notes.html --css examples/constraints/notes-override.css
go run ./pgtmpl serve examples/constraints/main-notes.html --css examples/constraints/notes-override.css
```

The override gives `article` a 210px notes default, moving the shared edge to
220px and leaving 280px for lower main. The continuation gets 170px notes, a
180px edge and 320px lower main. These are solved defaults: changing notes' CSS
height also changes main geometry, even though no main CSS rule is overridden.

Additional styles follow the collection's styles with normal cascade precedence.
CSS supplies retained anchors and preferred sizes; it cannot override an explicit
constant in an equation. Equations operate on border edges, while CSS height and
the occupied height refer to content; include padding and border when adapting
these examples. See the [template API guide](../../template/README.md#supply-frame-relationships)
to supply the same CSS as `LoadOptions.Stylesheets`.

## Preview a larger page

[editorial.html](editorial.html) has ten frames: a banner and deck, three main
receivers, illustration and caption, notes, folio and credits. Eleven statements
connect their vertical geometry. CSS supplies horizontal positions and retained
vertical anchors; the notes height moves the main/illustration boundary.

```sh
go run ./pgtmpl load examples/constraints/editorial.html
go run ./pgtmpl serve examples/constraints/editorial.html
```

The default page is 600 × 800px, with 70px notes and three main frames beginning
at y=140px. The first two end at y=660px; the third ends at y=500px above the
illustration. Use `Template.ResolveHeights` to resolve another notes height
explicitly. This collection is for loading, geometry inspection and preview:
three main receivers and its additional channels exceed the paginator's bounded
content-height family. The ten-frame example does not change that admission rule.

## Diagnose authoring errors

Each error collection explains its correction beside the offending equation.

| Collection | Expected diagnostic | Correction |
| --- | --- | --- |
| [syntax_err.html](syntax_err.html) | `constraints.dsl.syntax`, DSL 3:15 | Remove parentheses; use `main.bottom = 400px`. |
| [reference_err.html](reference_err.html) | `constraints.dsl.reference`, DSL 3:1 | Change `mian` to the exact frame ID `main`. |
| [geometry_err.html](geometry_err.html) | `constraints.default`, caused by `geometry.overlap` | Remove the 10px extension into notes. |

```sh
go run ./pgtmpl load examples/constraints/syntax_err.html
go run ./pgtmpl load examples/constraints/reference_err.html
go run ./pgtmpl load examples/constraints/geometry_err.html
```

Reports go to stdout; loading failures exit with status 1. `go run` also prints
its own exit-status message to stderr. DSL line/column values refer to the block
text, including its initial newline, not the enclosing HTML file. Geometry
diagnostics identify frames and templates, without assigning an equation location
to a failure of the combined system. The geometry example contains a valid first
template: failure of the second rejects both. `serve` starts no listener for any
invalid collection; `find` validates its match and falls back only for a missing
file, never for invalid equations or geometry.

For standalone equation inspection, use the
[template/dsl package](../../template/dsl/README.md). Parsing alone does not bind
frame IDs, resolve CSS anchors or validate a collection; use `template` for HTML.

## Paginate with a Go constraint loader

Use [collection.html](collection.html) with the Go constraint loader in the
[complete example](../../frame_constraints_example_test.go). Load
[content.html](content.html) separately, prepare it with an explicit font backend,
and pass the two inputs to `pagelayout.NewPagination`.

The loader pins the receivers' horizontal geometry and sets three vertical
relationships: main starts at the page top, main ends at notes, and notes ends
at the page bottom. Only notes opts in to `data-frame-sizing="content-height"`.
Its top border is 2px; its content height is bounded between 12px and 100px.
The content's `data-flow-anchor` link activates the note when the link is placed.

Run from the module root, with the sibling font fixture available:

```sh
go test . -run '^ExampleNewPagination_constrainedFrames$' -v
```

The example selects `../opentype/testdata/fonts/GentiumPlus-R.ttf` explicitly and
checks its SHA-256. It does not discover installed fonts or fetch resources.
Applications supply their own font resources and keep them valid through painting.
The selected page has these receiving rectangles, in page-local CSS pixels:

| Receiver | Default y | Default height | Selected y | Selected height |
| --- | ---: | ---: | ---: | ---: |
| main | 0 | 124 | 0 | 148.70 |
| notes | 126 | 54 | 150.70 | 29.30 |

Values are printed to two decimal places. Notes' border occupies the 2px between
main and its content. `Template.Frames()` continues to return the defaults;
`Page.Frames()` and the paint callbacks carry the selected rectangles. The example
closes preparation before delivery and uses `paint/typography.WalkPage` to obtain
glyph ranges and their page origins. Replace its callbacks with your drawing or
export operations.

Supply the loader through `template.LoadOptions.Constraints`. `collection.html`
contains no constraint block; its equations come from the Go loader. `pgtmpl`
cannot instantiate an arbitrary application loader, so use the Go API for this
collection and its content input.

For two main columns, the loader also accepts a second `flow-from:main` receiver;
each ends at notes and consumes main material in source order at its fixed width.
It also accepts an optional marked `figures` receiver below notes. The
[root usage guide](../../README.md) describes the bounded content and receiver
profile, exact continuations, search outcomes and delivery errors.
