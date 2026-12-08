# template

`template` loads HTML/CSS page-template collections into an immutable `Catalog`.
Use the catalog to select a template and inspect its resolved page size, frame
rectangles, paint and named flow chains.

```go
import "github.com/npillmayer/pagelayout/template"
```

## Load and inspect a collection

This complete program loads a page with one receiving frame:

```go
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/npillmayer/pagelayout/template"
)

func main() {
	const source = `<body>
      <template id="note" data-type="page">
        <div style="width:300px;height:200px">
          <div style="position:fixed;left:20px;top:10px;
                      width:260px;height:180px;flow-from:main"></div>
        </div>
      </template>
    </body>`
	catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{
		SourceName: "note.html",
	})
	if err != nil {
		log.Fatal(err)
	}
	page, ok := catalog.Lookup("note")
	if !ok {
		log.Fatal("template note not found")
	}
	size := page.Page()
	fmt.Printf("%s: %g x %g CSS px\n", page.ID(), size.Width, size.Height)
	for _, frame := range page.FramesForFlow("main") {
		r := frame.ContentBox
		fmt.Printf("main: x=%g y=%g width=%g height=%g\n", r.X, r.Y, r.W, r.H)
	}
}
```

Output:

```text
note: 300 x 200 CSS px
main: x=20 y=10 width=260 height=180
```

`Catalog.IDs()` lists template IDs in document order. `Lookup` and
`FramesForFlow` use exact, case-sensitive names. `Frames()` returns all frames;
`FramesForFlow(name)` returns that channel's frames in document order. A
`FrameInfo.ID` is a one-based number within the template, not an HTML element ID.

Page dimensions and frame rectangles use CSS pixels. `BorderBox` includes
padding and borders; `ContentBox` is the receiving area inside them. Both
rectangles are already page-local: do not add the border-box origin to the
content-box origin. `Paint` describes solid backgrounds and borders, while
`Source` identifies the corresponding HTML node.

Absolute source dimensions use w3c-dom's `DU.CSSPixels()`. Template geometry
adapters narrow to float32; constraint literals retain float64 solver precision
until checked geometry publication. Property/profile validation remains here;
the DOM accessor does not impose physical-range or bound-rounding policy.

Accessors return independent descriptions and slices. You can retain a catalog
after closing its input and inspect it concurrently. A failed load returns no
partial catalog, even when some definitions are valid.

## Choose an input source

| Function | Input and file ownership |
| --- | --- |
| `Load(reader, options)` | Reads a caller-owned `io.Reader`. The caller closes it if needed. |
| `LoadFS(fsys, name)` | Loads an exact slash-separated path in an `fs.FS`, such as `embed.FS` or `os.DirFS`. Opens and closes the file. |
| `LoadFile(name, hostIO)` | Finds a collection on the host filesystem. Pass `nil` for normal OS access. Opens and closes the file. |

For an explicit local path, import `os` and use:

```go
catalog, err := template.LoadFS(os.DirFS("."), "examples/03-magazine.html")
if err != nil {
	return err
}
```

`LoadFile("pages.html", nil)` tries the user configuration directory's
`templates` subdirectory, then the working directory. Absolute paths are used
directly. Relative paths that escape through `..` use only the working
directory. Only a missing file permits fallback; an unreadable or invalid
collection stops the search. Include the extension: names are file paths, not
template IDs, and lookup is not recursive.

For file access through your application, pass an `IO` value with methods
`UserConfigDir() (string, error)` and `DirFS(string) fs.FS`.

## Add a stylesheet

Pass CSS text in `LoadOptions.Stylesheets`, or use `LoadFSWithOptions` and
`LoadFileWithOptions` for file input:

```go
catalog, err := template.LoadFSWithOptions(os.DirFS("."), "examples/03-magazine.html",
	template.LoadOptions{
		Stylesheets: []template.Stylesheet{
			{SourceName: "reader.css", CSS: `.page { background: #ffffff; }`},
		},
	})
if err != nil {
	return err
}
```

Additional sheets follow the collection's head stylesheets in the supplied
order. Normal specificity, inline-style and `!important` precedence still apply.
The loader checks losing and nonmatching declarations too. CSS must satisfy
the same profile as the collection; an invalid override rejects the load.
Geometry reflects the combined cascade, including changes to padding or borders.

`SourceName` labels reader input or supplied CSS in diagnostics. File loaders
use the selected file path for HTML diagnostics. CSS text is supplied by the
caller; the loader does not fetch stylesheet URLs or `@import` resources.

## Supply frame relationships

Put one inert data block in the collection's head, associated with a template ID:

```html
<script type="application/x-pagelayout-constraints" data-template="stacked">
main.bottom = notes.top
</script>
```

Start with complete CSS rectangles. For this relationship, main's bottom and
notes' top move together; all other border edges retain their resolved CSS
positions. Mark the secondary notes frame `data-frame-sizing="content-height"`
to let its occupied height determine the shared boundary. Its CSS height supplies
the default. All reader and file loaders compile these blocks automatically:

```go
catalog, err := template.LoadFS(os.DirFS("."), "stacked.html")
if err != nil {
    return err // No catalog is published, even if some definitions are valid.
}
```

Use the complete [stacked and two-main/notes collections](../examples/constraints/README.md)
to try this API or preview defaults with `pgtmpl`. The guide also includes an
override stylesheet: supply its text with `LoadOptions.Stylesheets` to change the
preferred notes height while retaining the same shared-edge equation.

Frame references use exact HTML IDs and `top`, `bottom` or `height`; mentioning
height releases both vertical anchors, so add enough relationships to locate the
frame. `@page` supplies viewport constants. Use one equation per line with
absolute lengths, flat sums and literal scaling. See the
[authoring guide](../doc/CONSTRAINT-AUTHORING.md) for a complete HTML example.
For tools that inspect equation text independently of HTML, use
[`template/dsl`](dsl/README.md); its parser does not resolve frames or CSS geometry.

Set `LoadOptions.ConstraintLimits` with `dsl.Limits` from
`github.com/npillmayer/pagelayout/template/dsl` to bound each block independently.
Zero fields use `dsl.DefaultLimits()`; negative fields fail even without a block.
Limits govern declarations, not Go-authored systems. Every declaration is checked
before any Go callback; errors return no catalog.

For example, set a per-block authored-equality budget while loading normally:

```go
catalog, err := template.LoadFSWithOptions(os.DirFS("."), "pages.html",
    template.LoadOptions{ConstraintLimits: dsl.Limits{Equations: 80}})
if err != nil {
    return err
}
```

The budget counts adjacent equalities, so `main1.bottom = notes.bottom = main2.top`
uses two. Generated CSS anchors and internal box alignment do not count toward
it. Limit exhaustion is a loading error, not evidence that the geometry cannot fit.

Alternatively, pass a `ConstraintLoader` in `LoadOptions.Constraints`, including
with `LoadFSWithOptions` and `LoadFileWithOptions`. The
[executable example](constraints_example_test.go) defines a complete
`stackedLoader` for a main frame above a notes frame:

```go
catalog, err := template.LoadFSWithOptions(os.DirFS("."), "stacked.html",
    template.LoadOptions{Constraints: stackedLoader{}})
if err != nil {
    return err
}
page, _ := catalog.Lookup("stacked")
for i, frame := range page.Frames() {
    fmt.Println(frame.Flow, frame.ContentBox, page.Sizing()[i])
}
```

Its HTML marks notes with `data-frame-sizing="content-height"`. The loader pins
both widths, main's top, notes' bottom and the edge shared by main and notes.
Within a 100px page, a preferred notes height of 40px leaves 60px for main,
even when main's CSS preference is 80px. `Frames()` exposes the validated 60/40
arrangement; `Sizing()` retains the independent 80/40 preferences and bounds.

Implement `BeginTemplate(ConstraintInput)` to create every frame's `boxeq.Box`
in one `polyn.LinEqSolver`, then return a `ConstraintSession`. Its
`LoadFrame(FrameID)` hooks run in frame source order; all boxes already exist for
forward references. `Finish()` returns `ConstraintSystem{Solver, Boxes}`.
Propagate construction errors, including each fluent constraint chain's `Err()`.
The input exposes copied preferred geometry, exact HTML-ID lookup and read-only
original source access. Do not retain input/source handles after loading.

Equations describe border rectangles in CSS pixels. Fix every horizontal
coordinate, and supply enough vertical relationships to resolve all frames after
secondary preferred heights are inserted. Already-implied heights take
precedence. No implicit main-height or position defaults are supplied. A nil
loader/session/system abstains: loading uses a declaration when present, otherwise
fixed CSS geometry. A nonnil Go system conflicts with a declaration for the same
template; they are never merged. Go systems receive no implicit CSS anchors.
A content-height directive requires a system. You may mutate your construction
solver/maps after loading returns.

A frame's `min-width`/`min-height` accepts a nonnegative absolute length or `auto`;
`max-width`/`max-height` accepts a nonnegative absolute length or `none`. These
check the resolved **content** dimensions without resizing or clamping them.
`FrameSizing` exposes `SizeBound{Value, Present}` for each bound, including an
explicit zero maximum. All inspection values are independent copies.

Content-height catalogs support loading, inspection and explicit height resolution.
The [ten-frame editorial collection](../examples/constraints/README.md#preview-a-larger-page)
is an example for these APIs and for `pgtmpl` previews.
The root package also paginates a bounded family with main and secondary receivers; see its
[usage and content restrictions](../README.md). Broader collections can still use
this package's geometry APIs independently of pagination. The `pgtmpl` command
does not supply a Go constraint loader; use the Go API for collections requiring one.

For content-driven sizing, the [constrained-page example](../examples/constraints/README.md)
supplies a collection, separate HTML content and a complete font-to-paint call
sequence. The paginator supplies selected occupied heights automatically. Render
with the resulting `Page.Frames()` rectangles, not this catalog's defaults.

## Resolve selected heights

Use `ResolveHeights` to obtain numeric geometry for a selection without fonts,
content objects or a preparation session. Supply exactly one `HeightRequirement`
for every frame whose `Sizing().ContentHeight` is true. IDs are template-local;
requirements may arrive in any order.

```go
result, err := page.ResolveHeights(ctx, []template.HeightRequirement{
    {Frame: 2, Occupied: 55}, // Receiving-content height in CSS pixels.
})
if err != nil {
    return err // Invalid request, cancellation or an execution/numeric failure.
}
if result.Outcome() == template.GeometryRejected {
    fmt.Println(result.Rejection().Code, result.Rejection().Sources)
    return nil // This height choice is infeasible; no frames are published.
}
for _, frame := range result.Frames() {
    fmt.Println(frame.Flow, frame.ContentBox)
}
```

The [complete example](constraints_example_test.go) resolves main/notes heights
of 45/55 in a 100px page, while `page.Frames()` continues to return its 60/40
default. Positive occupied heights are raised to their content minimum; zero
uses a positive minimum, otherwise the preferred height. Include effective
fragment spacing in `Occupied`, but do not add frame padding or borders: the
resolver adds those once. Maxima reject excess instead of clipping it. A
conflicting implied height also rejects the choice.

`GeometryResult` retains only detached values. `Frames()` and `Rejection()` return
independent copies, safe to retain after discarding the catalog. Independent
calls may run concurrently. Fixed templates, including statically constrained
ones without content-height receivers, accept an empty list and return their
compiled geometry without solving.

Use `errors.As(err, &diagnostic)` with `var diagnostic *template.GeometryDiagnostic`
to inspect execution errors. `Code` distinguishes `geometry.request`,
`geometry.system`, `geometry.incomplete`, `geometry.numeric` and
`geometry.cancelled`. Rejections use `geometry.constraints`, `geometry.size-bounds`,
`geometry.receiving-size`, `geometry.bounds` or `geometry.overlap`. The diagnostic's
parallel `Frames` and `Sources` slices locate the first failure; `errors.Is/As`
reach its original cause. Cancellation returns no geometry and preserves
`context.Canceled` or `context.DeadlineExceeded`.

## Author a collection

Each definition is a direct body child:

```html
<template id="unique-name" data-type="page">
  <div class="page">
    <div class="frame"></div>
  </div>
</template>
```

Supply geometry through head styles or inline styles. Select the page and
frames directly, for example `.page > .frame`; the storage `<template>` wrapper
is not part of their selector ancestry. HTML/body attributes remain available
to selectors. Keep flowing content in a separate document.

| Element | Requirements |
| --- | --- |
| Storage template | Unique, nonempty, whitespace-free ID; exactly one page DIV. A collection needs at least one definition. |
| Page DIV | Positive absolute width and height; static block layout; zero margins, padding and effective borders. A page may have no frames. |
| Frame DIV | Direct, empty child of the page; `position:fixed`, block layout and content-box sizing; a `flow-from` name; zero margins. Optional HTML ID matching `^[A-Za-z]+[0-9]*$`. |
| Frame preferences | Enough absolute dimensions/insets to resolve both axes. Auto size requires opposing insets. Fixed templates use these rectangles directly; constrained templates validate the equation-resolved defaults. |
| Final geometry | Positive content width and height; content bounds, page containment and nonoverlap must hold. |
| Edges and paint | Nonnegative padding and border widths; solid/none/hidden borders and solid background colors. |

Lengths accept `px`, `pt`, `in`, `cm`, `mm`, `pc`, `Q` and unitless zero. Percentages and
font-relative lengths are not supported for template geometry. Frame border
boxes must stay within the page and must not overlap; touching edges are allowed.
Nested frames, floats, transforms and external image resources are unsupported.

Frame IDs start with one or more ASCII letters, followed only by optional digits
(for example `main1` or `notes`). Unnamed frames are valid. This spelling rule
does not restrict template IDs, page-root IDs or flow names.

The [example collections](../examples/README.md) show complete inputs, including
auto-sized frames, multiple flow channels and stylesheet overrides. Use
[`pgtmpl serve`](../pgtmpl/README.md) to preview their receiving areas.

## Report errors

Use `errors.As` to inspect a `*template.LoadError`:

```go
var loadErr *template.LoadError
if errors.As(err, &loadErr) {
	for _, diagnostic := range loadErr.Diagnostics() {
		fmt.Println(diagnostic.Error())
	}
}
```

Import `errors` and `fmt` for this error-handling snippet. Each diagnostic
provides `Stage`, `Code`, `Message`, `Source`, `CSS` and `DSL`. `Source.Path` is a path
in the parsed HTML tree; CSS line/column values refer to CSS text, not HTML file
lines. Additional stylesheet diagnostics use their sheet label without an HTML
node identity. `DSL` locations use half-open byte offsets and one-based
line/byte-column coordinates in parsed constraint-block text. An unavailable
location is zero; it is never an invented HTML-file offset. `errors.Is` and
`errors.As` also reach the original I/O or parsing cause through the load error.

Declarative constraint failures print **Constraint authoring failed**, followed
by the precise diagnostic, related equation excerpts and suggested next steps.
For a custom error display, inspect the context on each diagnostic:

```go
var loadErr *template.LoadError
if errors.As(err, &loadErr) {
    for _, diagnostic := range loadErr.Diagnostics() {
        var authoring *template.ConstraintAuthoringError
        if errors.As(diagnostic, &authoring) {
            fmt.Println(authoring.Explanation())
            for _, excerpt := range authoring.Excerpts() {
                fmt.Printf("block %d:%d: %s\n", excerpt.Location.Line,
                    excerpt.Location.Column, excerpt.Text)
            }
            fmt.Println(authoring.Suggestion())
        }
    }
}
```

Unresolved geometry explanations identify missing coordinates, any known border
height and the CSS vertical anchors released or retained. Suggestions are explicit
author choices; loading never inserts a repair. Contradictions can involve
several relationships, so a reported equation identifies the detection point,
not necessarily the sole cause. Combined geometry failures keep `Diagnostic.DSL`
unset while providing related excerpts separately.

Excerpts are independent copies, at most four per diagnostic and 240 bytes each.
Their locations address the copied text within the parsed block; omitted-prefix
and omitted-suffix flags report clipping. The built-in formatter quotes control
characters. A custom UI should escape text for its own output medium.
No DOM, parsed syntax, original block allocation or solver is retained for these hints.
Work-limit and numeric/execution failures keep their own codes and original causes;
they do not imply that the equations are mathematically inconsistent. Runtime
height rejections and unrelated Go callback failures are not authoring errors.
