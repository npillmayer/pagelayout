# content

Use `content` to load styled HTML, route blocks into channels, and measure or
fit paragraphs with an explicit backend. For a caption or label, you can
[prepare supplied text](#prepare-supplied-text) without loading a document.
Use [pagelayout](../README.md) to select and deliver pages.
For an extension that returns the original paragraph blocks of a section,
[bind the authored interior](#bind-an-authored-interior) after preparation.
To prepend a heading, [declare it with the document](#prepare-a-paragraph-for-an-authored-section)
before preparing those blocks. For an indivisible row or stack,
[arrange the original child blocks](#arrange-the-original-child-blocks)
at each trial width.

```go
import "github.com/npillmayer/pagelayout/content"
```

## Load and route HTML

This complete program loads a default `main` tree and takes it from a derived
bank:

```go
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/npillmayer/pagelayout/content"
)

func main() {
	const source = `<body style="font-size:16px;hyphens:none">
      <p>Introductory content <a href="#note" data-flow-anchor>1</a>.</p>
      <section style="flow-into:main"><p>First article.</p></section>
      <aside id="note" style="flow-into:notes">A note.</aside>
      <section style="flow-into:main"><p>Second article.</p></section>
    </body>`
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{
		SourceName: "article.html",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("channels:", doc.Channels())
	fmt.Println("main branches:", len(doc.Branches("main")))

	initial := doc.Bank()
	first, remaining, ok := initial.Take("main")
	if !ok {
		log.Fatal("main is empty")
	}
	originalFirst, _ := initial.First("main")
	_, hasMore := remaining.First("main")
	fmt.Println("original bank unchanged:", originalFirst == first)
	fmt.Println("derived bank advanced:", !hasMore)
	fmt.Println("residual available:", doc.Residual().Root.Valid())
}
```

Output:

```text
channels: [main notes]
main branches: 1
original bank unchanged: true
derived bank advanced: true
residual available: true
```

`Load` reads a complete UTF-8 HTML document. The caller owns and closes the
reader. To load a file, open it with `os.Open`, defer its `Close`, and pass the
file to `Load`; the package does not search for files or fetch resources.
An error returns a nil `Document`, even if earlier branches were valid.

Content is styled in its original HTML context. Selectors and inheritance use
that document, including ancestors outside a routed branch. Receiving frames
and template styles have no effect on these source styles.

## Insert a fixed box between paragraphs

Use [`LoadOptions.ResolveBox`](load.go) when a chart or panel should travel
with the surrounding text. Give it an empty block where it belongs.

```html
<p>Quarterly sales</p>
<div data-tyse-box="sales-chart" style="padding:4px"></div>
<p>December was the busiest month.</p>
```

The [runnable example](resolve_box_example_test.go) matches the attribute
and calls `content.NewImageBox` with the monthly totals. The attribute
is an application convention. An ordinary load leaves the `div` empty.
Run the example from the `pagelayout` module root.

```sh
go test ./content -run '^ExampleLoadOptions_resolveBox$' -count=1 -v
```

`Load` calls the resolver synchronously after routing, before normalization.
It offers a copy of `SourceInfo` for each participating main-tree element
in source order, including `body`. The callback receives no frame width.

| Return | Effect |
| --- | --- |
| `layout.Box{}, false, nil` | Try `ResolveContainer`, then `ResolveStructure`, skipping absent hooks. If all decline, keep ordinary HTML processing. |
| `box, true, nil` | Bind the finished box. The element retains its source identity, CSS edges and paint. |
| Any non-nil error | Stop loading. The returned document is nil and the error retains the cause. |

Choose a static block in normal block flow. Leave **no children**, even
whitespace or hidden elements. A list item cannot host the box. Inline,
inline-block, table and visibly marked list ancestors exclude a binding.
Use a finished box without declared cuts, and keep source claims disjoint
across bindings. See [admission and diagnostics](../doc/CONTENT-LOADING.md#fixed-box-bindings)
for the checks.

Prepare and [paginate the document](../README.md#paginate-and-deliver-a-document)
as usual. The box can move intact to a later frame. Its size stays fixed.
To inspect it, use [`SelectedBox.Interior`](#inspect-selected-box-subtrees).
To draw it, call [`WalkPage`](../paint/README.md#order-and-placement) and
supply `Decorations.Image` for any image attachments. Keep borrowed fonts
and images available through painting.

## Declare a responsive host

Use this binding for generated paragraphs in an empty host that must
reflow during page search. For existing HTML children,
[bind the original blocks](#arrange-the-original-child-blocks) after preparation.
For a chart with a known allocation, [return the finished box](#insert-a-fixed-box-between-paragraphs)
instead. The [runnable binding example](../../tyse-api/compose/document_example_test.go)
uses a single empty `div` and fits it twice. Run it from `tyse-api`.

```sh
go test ./compose -run '^ExampleContainer_DocumentBlock$' -count=1 -v
```

`LoadOptions.ResolveContainer` receives a fresh copy of the same source
facts when `ResolveBox` is absent or declines. Return a declaration from
`NewContainerDeclaration` or `compose.Container.DocumentBlock()` and `true`
to bind it. Use a distinct capability for each host. A fixed binding or
an error stops dispatch for that element.

Supply one or more complete, independently prepared generated paragraphs.
Each host reserves its paragraphs and their owners for this load. A fixed
box cannot claim any part of a reserved paragraph, regardless of host order.
The formatter may add source-less spacing around the paragraphs. Each
successful trial must place every declared paragraph whole and exactly once.

Pass a `layout.ContainerExecutor` such as `*compose.Execution` in
`FitRequest.Containers` on each call to `Fit`, including retries and
resumptions. For `Fitter.MeasureIntrinsic`, supply it separately in
`IntrinsicRequest.Containers`. Measurement receives the containing width.
Composition receives the CSS content width and must return that exact
allocation width without declared cuts. The fitter borrows the executor
only for the call. A failed callback invalidates the entire candidate set.

For ordinary page search, set [`PaginationConfig.Containers`](../README.md#configure-selection-and-work-limits)
to the same executor. Keep its bindings and the separate text service live
through the final trial. Content-height templates retain their restricted
paragraph profile.

With `compose.Execution`, register the generated text service and leave
out services borrowing the document session. Each invocation checks all
registered services while the fitter holds that session. An unused
document service can therefore trigger `ErrSessionBusy` before the callback.
Use the [document entry points](../../tyse-api/compose/README.md#reflow-a-warning-in-a-document)
above for a responsive host inside a native scope.

A resolver failure returns a located `*LoadError`. Missing execution,
unsupported measurement, invalid output or missing children fail the
trial. Use `errors.As` to inspect `*layout.ExtensionError`. A valid box
that lacks space may be tried again in a later frame. After the last
trial close the execution and its borrowed services separately. Keep
fonts live for `WalkPage`. See the [two-width proof](../../tyse-api/compose/testdata/proof/responsive-document.svg)
and [admission rules](../doc/CONTENT-LOADING.md#responsive-box-bindings).

### Rules for fixed and responsive interiors

Place native results intact as children of a composition. The allocation,
overflow permissions and paint data belong to the same immutable box.
Reattaching the payload to a new box returns `ErrUnsupportedBox` during
loading for a fixed box or during fitting for a responsive one.

Put a forced break on an ordinary enclosing block. A break on the host
itself passes loading but fails `pagelayout.Plan` with
`unsupported-break-location`. For example, the following section starts
a new span after the paragraph.

```html
<p>Before the warning.</p>
<section style="break-before:page">
  <div data-tyse-box="backup"></div>
</section>
```

## Supply structured paragraphs

Use [`LoadOptions.ResolveStructure`](load.go) when a warning or other
generated text can span frames. The loader tries this hook last, after
`ResolveBox` and `ResolveContainer`. The same empty static block rules apply.
The host retains its CSS edges and paint. A forced break can go directly
on this host.

The [runnable example](resolve_structure_example_test.go) uses the section's
`TextStyle`, makes the heading bold and keeps it with the first paragraph.
The last paragraph can break between lines. Run it from the module root.

```sh
go test ./content -run '^ExampleLoadOptions_resolveStructure$' -count=1 -v
```

Return a [`NewStructure`](structure.go) result, `true` and the construction
error. Give each `StructuredParagraph` one `TextRequest` with a resolved
style, named origin and text that survives whitespace processing. Its
`SpaceBefore` becomes a nonnegative top margin in CSS pixels. A
`ParagraphGroup` with `KeepTogether` set must fit in one frame, including
every line of every paragraph. Separate keeps permit a break between them.

Each match adds fresh paragraph groups to the main flow. Call
`pagelayout.Plan` and `content.Prepare` as usual. These groups use the
document session and need no `Containers` executor. Close the session
after the last trial. Keep borrowed fonts available for replay.
The [three-frame example](../../tyse-api/compose/structure_example_test.go)
shows both grouping choices and replays the selected pages twice.

An invalid group or paragraph returns a [`StructureError`](structure.go).
If your resolver returns it, use `errors.As` on the load failure to get
both the HTML location and the one-based group and paragraph numbers.
See [structured paragraph bindings](../doc/CONTENT-LOADING.md#structured-paragraph-bindings)
for source ranges and diagnostics.

## Work with channels and residual content

`Channels()` returns `main` first, then secondary names in first-occurrence order.
`Branches(name)` returns that channel's branches in source order. Names are case-sensitive; branches
with the same secondary name remain separate items. Main has `BranchInfo.Order` 1;
secondary branches follow in global source order.

`Bank()` returns a persistent `RegisterBank[content.Box]` containing whole
branch roots. `First` inspects an item; `Take` returns the item, a derived bank,
and a success flag. `Prepend` can restore an unchanged whole item:

```go
restored := remaining.Prepend("main", first)
```

These operations do not change the original bank or `Document.Channels()`.
Taking a branch does not lay it out, prove that it fits or represent a partial
remainder. A `Box` is a comparable handle: compare complete handles, not bare
numeric IDs. It retains its source material independently of the public
`Document` handle.

`Residual()` aliases the single default `main` tree. Valid `flow-into:main`
directives are redundant: their content stays in source order in that tree.
Routing validation rejects nested directives even when both name `main`. An
empty body is valid and has a residual root and an empty group. A completely `display:none` body has a residual tree identity but
no root or groups; check `Root.Valid()` before using it. Its channel inventory
still contains `main`, but its bank and main branch list are empty.

Named flow roots must be non-nested block branches under block ancestry.
Routing html/body, inline elements, inline-blocks or descendants inside an
inline-block fails. `flow-into:none` leaves a descendant with its enclosing
branch; it does not extract another branch.

## Inspect boxes, groups and source text

| Accessor | Returned information |
| --- | --- |
| `box.Info()` | Copied constraints, paint, source context and text reference; false for an invalid handle. Widths can still be auto or percentages. |
| `doc.Groups(tree)` | Groups in normalized preorder, including empty groups and inline-block interiors. |
| `GroupInfo.Owner` / `TextStyle` | The paragraph owner's box and source typography, also for empty groups. |
| `GroupInfo.Generated` / `Source` | For supplied document text, the declared origin and the hosting HTML element. The generated owner, group and leaf each report that host in `BoxInfo.Context` and an empty `BoxInfo.Source`. |
| `GroupInfo.Atomics` / `ParentAtomic` | Immediate inline-block boundaries and the nearest containing inline-block. Interior text belongs to its own group. |
| `doc.NodeSource(id)` | Original source ancestry, attributes, classification and resolved source typography. |
| `doc.TextSource(id)` | Raw decoded HTML text or the original supplied string. Use the leaf's `BoxInfo.Text.Source` as the lookup key. |

For example, after loading `doc`:

```go
for _, branch := range doc.Branches("main") {
	fmt.Printf("branch %d: %s\n", branch.Order, branch.Source.Path)
	for _, group := range doc.Groups(branch.Tree) {
		fmt.Printf("  owner=%s atomics=%d\n", group.Source.Path, len(group.Atomics))
	}
}
```

Inspection returns copies and is safe concurrently. `SourceInfo.Children`
describes original DOM ancestry, including routed and excluded descendants;
it is not a paragraph's text sequence. No mutable box tree is exposed.

Source ranges count UTF-8 bytes in the decoded text. Use
`info.TextStyle.FontSize.CSSPixels()` to convert a source font size to CSS
pixels. Box constraints can still contain percentages or auto sizes. Supply
the containing width when you measure or lay out a box.

## Supply additional CSS

Read any extra stylesheet yourself and pass its text in `LoadOptions`:

```go
doc, err := content.Load(reader, content.LoadOptions{
	SourceName: "article.html",
	Stylesheets: []content.Stylesheet{
		{SourceName: "reader.css", CSS: cssText},
	},
})
if err != nil {
	return err
}
```

Sheets follow head CSS in the supplied order, with normal specificity, inline
and `!important` precedence. Extra CSS can change source styles and routing.
Loading again gives a separate document; retained boxes and banks keep their
original styles. Content CSS is never applied to a template collection implicitly.

The accepted profile includes static block/inline flow, inline-block interiors,
content-box sizing, positive font sizes, normal/pre whitespace and normal
line-height and the bounded native table profile below. Hyphenation metadata is
preserved as authored. Floats, HTML `img` elements, constrained heights and
unsupported resource requirements produce errors. A [supplied image box](#insert-a-fixed-box-between-paragraphs)
gets its data and dimensions from the caller.
Scripts do not execute and no resources are fetched.

For unordered lists, choose `disc`, `circle`, `square` or `none` and set the
indentation explicitly. For example, to leave room for outside markers, use

```html
<style>ul { padding-left:24px } li { margin-bottom:4px }</style>
<ul><li>First item</li><li>Second item<ul><li>Nested item</li></ul></li></ul>
```

Visible markers require LTR list items. Use `list-style-type:none` for RTL
items. An LTR item can contain RTL text. To inspect a marker, read
`BoxInfo.Constraints.List` on the item and `LayoutResult.Markers()` or
`FitFragment.Markers()` on the result. Draw the selected placements with
[paint.Decorations.Marker](../paint/README.md#retained-geometric-markers).

Losing and nonmatching active CSS declarations are checked too. `display:none`
removes material but does not exempt its declarations from validation. Inert
`template` contents and metadata retain source records without becoming active
material. See the [content examples](testdata/README.md) for routing, suppression,
source coordinates, stylesheet overrides and expected errors.

## Report errors

Use `errors.As` with `*content.LoadError` to inspect individual diagnostics
(import `errors` and `fmt`):

```go
var loadErr *content.LoadError
if errors.As(err, &loadErr) {
	for _, diagnostic := range loadErr.Diagnostics() {
		fmt.Println(diagnostic.Error())
	}
}
```

Each diagnostic includes `Stage`, `Code`, `Message`, `Source` and `CSS`.
`Related` identifies a conflicting route root when applicable. Source paths
refer to the parsed HTML tree; CSS locations refer to stylesheet text.
Additional CSS uses its own source label. `errors.Is` and `errors.As` preserve
access to original reader, parser and other underlying causes.

## Prepare supplied text

Choose the entry point that matches your input.

| Starting point | Call |
| --- | --- |
| A string in one style | `content.PrepareText(request, backend)` |
| A string with resolved runs | [`content.NewGeneratedGroup`](#author-a-paragraph-with-multiple-styles), then `content.PrepareGroup` |
| A `styled.Text` value | [`prep.GroupFromStyledText`](../preparation/typography/README.md#author-a-paragraph-with-styledtext), then `content.PrepareGroup` |
| A paragraph from a prepared snapshot | [`content.PrepareGroup`](#prepare-one-supplied-paragraph) on a copy from `prepared.Input(group)` |
| Paragraphs for an empty HTML block | [`content.NewStructure` and `ResolveStructure`](#supply-structured-paragraphs), then `content.Prepare` on the loaded document |
| An entire loaded document | [`content.Prepare`](#prepare-material) |

For a single label, import `github.com/npillmayer/w3c-dom/style/textstyle`.
The initial style requests manual hyphenation. Set `Hyphens` to `"none"` if
your typography backend has no hyphenator.

```go
style := textstyle.Initial()
style.Hyphens = "none"
prepared, session, err := content.PrepareText(content.TextRequest{
    Text: "Page 7", Style: style,
    Origin: content.GeneratedOrigin{Name: "folio"},
}, backend)
if err != nil {
    return err
}
defer session.Close()
group := prepared.Groups()[0]
fmt.Println(group.Generated.Name) // folio
```

Pass `group.Owner` to layout or extract its paragraph. Supply literal UTF-8
and a nonblank origin name. Resolve placeholders yourself. With `"pre"`,
the initial newline is preserved and each tab expands to four spaces.
`prepared.Document()` returns nil. Inspect `group.Generated` or
`PreparationError.Generated` for the origin and use the original string
for source ranges. To let a service manage sessions, see
[compose.NewTextService](../../tyse-api/compose/README.md#prepare-supplied-text).

## Author a paragraph with multiple styles

Use `NewGeneratedGroup` to construct a `GroupInput` before choosing a backend.
The request supplies the paragraph defaults. Each `GeneratedRun` carries a
complete `w3c-dom/style/textstyle.Style` value.

```go
regular := textstyle.Initial()
regular.Hyphens = "none"
bold := regular
bold.Weight = 700

const first, second = "Café ", " noir"
input, err := content.NewGeneratedGroup(content.TextRequest{
    Text: first + second, Style: regular,
    Origin: content.GeneratedOrigin{Name: "menu"},
}, []content.GeneratedRun{
    {Start: 0, End: uint64(len(first)), Style: regular},
    {Start: uint64(len(first)), End: uint64(len(first + second)), Style: bold},
})
if err != nil {
    return err
}
for _, span := range input.Styles {
    fmt.Printf("%q weight %d\n", input.Text[span.Start:span.End], span.Style.Weight)
}
```

The two spaces collapse into a single regular space. The bold span starts
at byte 6 of `input.Text`. Both original spaces remain in `input.TextSources`.
The [executable example](generated_group_example_test.go) prints their ranges.

```text
"Café " weight 400
"noir" weight 700
```

Use half-open UTF-8 byte ranges in the original string. Explicit runs must
be nonempty, ordered, contiguous and cover the whole string. Pass `nil` for
the owner style throughout. Direction, bidi policy, whitespace mode and
hyphenation must agree with the owner. For a color change, set both `Color`
and its resolved `Foreground`. The constructor copies the run data. To edit
the paragraph, construct a new input with its own source identity.

## Check one supplied paragraph

Use `AdmitGroup` to validate and retain a complete `GroupInput` independently
of a backend. An input obtained through `PreparedSnapshot.Input` remains usable
after the associated session closes.

```go
input, ok := prepared.Input(group)
if !ok {
    return content.ErrInvalidPreparation
}
admitted, err := content.AdmitGroup(input)
if err != nil {
    return err
}
view := admitted.Input() // independent inspection copy
fmt.Println(view.Text, len(view.Styles))
```

Admission checks the original group and owner, processed UTF-8 bytes, resolved
style and paint spans, whitespace, hyphenation, bidi isolates and source ranges.
Empty paragraphs and mixed styles are supported. Editing an inspection copy
cannot change what an existing source identity represents. Generated text keeps
its origin and supplied byte ranges. The result retains the original source
snapshot through immutable Box handles. It owns no session or backend.

Single-group admission excludes inline objects and their interiors, list markers
and owning events, including empty anchors. Use document preparation for those
cases. Failure returns an invalid `AdmittedGroup` and a `PreparationError`.
Admission alone performs no font selection, shaping or layout.

## Prepare one supplied paragraph

Pass the complete, unchanged `GroupInput` to `PrepareGroup`. It checks
admission and requires the group to be its owner's only child. For a
normal-flow paragraph, use the original handles to fit at the receiving
width without the owner's decoration.

```go
paragraph, session, err := content.PrepareGroup(input, backend)
if err != nil {
    return err
}
defer session.Close()
start, err := paragraph.ParagraphChild(input.Owner, content.FitContinuation{}, input.Group)
if err != nil {
    return err
}
fitter, err := content.NewFitterFrom(paragraph, session, start)
if err != nil {
    return err
}
widths, err := fitter.MeasureIntrinsic(ctx, paragraph, session,
    content.IntrinsicRequest{Width: 240, Continuation: start}, measurer)
if err != nil {
    return err
}
fmt.Println(widths.MinContent, widths.MaxContent)
```

Keep the session with its snapshot and reuse them for measurement and fitting.
`PrepareGroup` covers only the group and owner, even for a one-paragraph
document. Each call creates an independent session. Closing the original
session leaves the [copied input and its source handles usable](generated_group_example_test.go).

## Prepare material

Pass the loaded document and an explicit `Preparer` to `Prepare`:

```go
prepared, session, err := content.Prepare(doc, backend)
if err != nil {
	return err
}
defer session.Close()
```

The [typography package guide](../preparation/typography/README.md) supplies a
complete example of font selection, backend setup, measurement and layout.
Document preparation covers all groups, residual first and then branches in
global source order, including empty groups and inline-block interiors. It takes
no receiving width and consumes no register items. Keep using the same source
`Box` handles.

`prepared.Groups()` lists covered groups; `prepared.Input(group)` returns copied
processed text, source maps, style and paint spans, policies and atomic occurrences.
Ranges in processed text are UTF-8 byte ranges. Whitespace can collapse, be omitted or expand, while source maps retain its
provenance. Public loading admits normal/pre, including mixed scopes. A structural atomic marker
has an occurrence record; an authored U+FFFC remains text. Atomic interiors
are separate groups.

Keep each `PreparedSnapshot` with its matching `PreparationSession`.
`content.MeasureIntrinsic(prepared, session, root, context, measurer)` returns
border-box width bounds in CSS pixels, excluding the root's own margins.
Custom measurers must preserve conservative atomic bounds across unit conversions
and include each atomic's signed margins once. Width measurement alone does not
certify physical enclosure or height in a finite frame.
`content.Layout(prepared, session, root, width, layouter)` returns copied geometry
for a complete subtree. Pass a fresh per-invocation callback object to each
operation. The typography backend provides convenience functions that also
return frozen paragraphs. Neither operation advances banks or fits a subtree
to a finite frame height.

Serialize session operations and any use of shared font/shaping services,
including `Close`. Closing is idempotent and releases owned execution handles;
it does not close borrowed services. Prepared metadata remains inspectable
and frozen results remain usable after closure, provided their font resources
remain valid. Execution failures leave a successful preparation usable for
another request. Preparation failure returns neither snapshot nor session.

### Prepare a paragraph for an authored section

When a title is known before preparation, [`PrepareWithPrefixes`](prepare.go)
can prepare it in the document session. Keep the section's `SourceInfo`
from loading and qualify its `Source` with that document's `SourceID()`.
For example, given the loaded `doc`, the section `src` and a decoded
`title`, use the section's resolved text style with a heavier weight.

```go
style := src.TextStyle
style.Weight = 700
heading := content.ParagraphPrefix{
    Document: doc.SourceID(), Host: src.Source,
    Text: content.TextRequest{
        Text: title, Style: style,
        Origin: content.GeneratedOrigin{Name: "admonition.title"},
    },
}
prepared, session, err := content.PrepareWithPrefixes(doc, backend, heading)
if err != nil { return err }
defer session.Close()
```

Declare at most one prefix per host. The section must contain one or
more [authored paragraph blocks](#bind-an-authored-interior).
Supply one resolved style with normal whitespace and text that survives
whitespace processing. The engine fills an omitted `Origin.Template` with
the section's source identity. A conflicting template fails validation.

The two parent fields answer different questions. `SourceInfo.Parent`
identifies the immediate parent in the repaired HTML. A
`ParagraphPrefix.Parent` identifies the panel that owns the section's
slot, if any. Leave it zero for a standalone section, even inside `main` or
`article`. For a section in a panel, set `heading.Parent = panel.Source`
using the panel's `SourceInfo` from this document. The section remains
the heading's host. Every heading under that panel must name it and
occupy a direct slot. A panel cannot have its own heading.

Preparation accepts ordinary static block ancestors in the residual
main flow. Each block on the path from the root to the section must
occupy one direct slot under the same parent in both the repaired HTML
and the normalized tree. The root itself cannot be a host or panel.

All document groups come first, followed by headings in normalized host
order regardless of request order or depth. All groups share one preflight
and one session.

For a section between paragraphs A and B, the three orders serve
different purposes.

| Inspection | Order | Use |
| --- | --- | --- |
| `doc.Groups(doc.Residual().Tree)` | A, P1, P2, P3, B | Original main-flow paragraphs and source events |
| `prepared.Groups()` | A, P1, P2, P3, B, H | Preparation inventory. Prefixes follow all document groups in host order. |
| Bound section at its opening | H, P1, P2, P3 | Keep ranges and available breaks |

Preparation alone leaves the section's children and page breaks unchanged.
For a standalone section,
[bind the heading with the authored paragraphs](#bind-a-prepared-heading)
and install the binding in the fitter. For a section directly inside a
panel, [check the sequence in its original slot](#bind-a-sequence-to-a-child).
See the [preparation tests](prefix_test.go) and [wrapped sections](wrapped_prefix_test.go).

### Inspect a prepared heading

Starting at the residual root, follow `prepared.Children` with a zero
continuation through any wrappers to the section's original `hostBox`.
Match the `Source` field returned by `Box.Info()` to the observed
`src.Source`. The [Go example](../../tyse-api/compose/admonition_example_test.go)
shows the top-level case. The following inspection also works after session closure.

```go
input, ok := prepared.Prefix(hostBox)
if !ok { return errors.New("no heading for this host") }
owner := input.Root()
info, ok := owner.Info()
if !ok || info.Generated.Template != hostBox.SourceIdentity() {
    return errors.New("unexpected heading origin")
}
raw, ok := prepared.GeneratedText(owner)
if !ok { return errors.New("missing supplied text") }
fmt.Println(info.Generated.Name, raw) // admonition.title Warning
```

`Prefix` returns the whole paragraph owner as a [`PreparedInput`](extension.go).
It has its own source scope. For a selected paragraph, use
`prepared.Input(paragraph.Group)` to read the processed text and its
`TextSources`. For each generated span, `span.Range` addresses the original
string returned by `prepared.GeneratedText(span.Box)`. Its HTML `Source`
is empty. A local text ID can coincide with an unrelated HTML text ID.
Use `doc.TextSource` for the authored text, including the bold filename.

### Bind a prepared heading

Given a standalone section's original `hostBox` and the preparation above, collect
the whole heading and each original paragraph block in order. The initial
call to `Children` still returns just the authored blocks.

```go
host, err := content.NewPreparedInput(prepared, hostBox, content.FitContinuation{})
if err != nil { return err }
prefix, ok := prepared.Prefix(hostBox)
if !ok { return errors.New("missing prepared heading") }
body, err := prepared.Children(hostBox, content.FitContinuation{})
if err != nil { return err }
items := []content.PreparedInput{prefix}
for _, child := range body {
    item, err := content.NewPreparedInput(prepared, child.Box, content.FitContinuation{})
    if err != nil { return err }
    items = append(items, item)
}
keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
interior, err := content.BindSequenceWithKeeps(host, keeps, items...)
if err != nil { return err }
root := prepared.Document().Residual().Root
fitter, err := content.NewFitterWithInteriors(prepared, session, root, interior)
if err != nil { return err }
```

For a section with a prepared heading, binding requires that exact owner
once at index 0. The first keep must cover it and at least the first
authored paragraph, even if that paragraph is empty. The range above
keeps H and P1 together and lets P2 split. Child errors use the combined
indices. A fresh paragraph with the same text has a different identity.

Resume with the [exact continuation](#fit-a-finite-receiver-and-resume).
Projecting that continuation onto the section preserves the combined
indices. Inside P2, `Children` reports P2 as continued at index 2.
An ordinary `NewFitter` over the same preparation still sees the original
document. For automatic pagination, supply `interior` in
[`PaginationConfig.Interiors`](../doc/API.md#authored-paragraphs-in-document-flow).
The [Go producer](../../tyse-api/compose/README.md#keep-a-prepared-heading-with-the-first-paragraph)
builds the same binding with `Prefix`, `Keep` and `Sequence`. See the
[binding tests](interior_prefix_binding_test.go) and [fitting tests](interior_prefix_test.go).

## Bind an authored interior

Use [`BindSequence`](interior.go) for a section without a prepared prefix
when a caller returns its paragraph blocks in their original order. Load, plan and
prepare the ordinary document first. The application supplies the host
separately. A [Go producer](../../tyse-api/compose/README.md#return-the-authored-paragraphs)
can perform the binding through `Execution.ProduceInterior`.

For a native caller, `hostBox` identifies the whole section and `returned`
contains the submitted `[]content.PreparedInput`. Construct each input
with the same preparation, its source block and a zero continuation.

```go
host, err := content.NewPreparedInput(prepared, hostBox, content.FitContinuation{})
if err != nil { return err }
interior, err := content.BindSequence(host, returned...)
if err != nil { return err }
```

- The host must be an authored block below the residual main root.
  Ordinary wrappers such as `main` and `article` can intervene. Each
  block from the root's child through the host must be static, in normal
  flow and occupy one direct slot under the same parent in both the
  repaired HTML and the normalized tree. A split inline ancestor, an
  anonymous wrapper on the path or a routed host cannot qualify.
  The root itself, inline atomics, replaced or custom boxes, positioned
  blocks, tables and blocks with visible list markers cannot serve as
  steps. An unrelated anonymous sibling still counts in the normalized
  ordinals. Follow the [checked path](host_path.go) by exact source
  and box identity. A path string in a diagnostic is for the reader.
- Supply a nonempty list covering the host's participating direct children once,
  in order. Each must be an authored block with its own single inline group.
  Empty paragraph blocks count. Mixed inline styles inside a paragraph
  survive. Suppressed and routed children have no slot in this list.
- Mixed text alongside blocks, anonymous wrappers, nested block containers,
  generated owners, custom leaves and visible list markers fall outside
  this profile. A detached paragraph group or a continued block cannot
  stand in for the whole source block.
- Binding checks the submitted list against `prepared.Children` without
  fitting or borrowing a session. Failure returns an invalid binding and
  a `*content.PreparationError`. Check for `content.ErrInvalidPreparation`
  or `layout.ErrUnsupportedCapability` with `errors.Is`.

To keep the first two paragraphs together, replace the `BindSequence`
call with [`BindSequenceWithKeeps`](interior.go). The half-open range
`[0,2)` counts participating blocks from zero within this host. Each
paragraph still wraps at the receiving width.

```go
keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
interior, err := content.BindSequenceWithKeeps(host, keeps, returned...)
if err != nil { return err }
```

The binding copies the ranges. Supply nonempty, ordered, disjoint ranges
within the child list. An empty list gives the same result as `BindSequence`.
Invalid ranges return a `*content.PreparationError` at the host wrapping
`content.ErrInvalidPreparation` and the [range validation error](../../css-box-layout/layout/generated.go).

- A singleton such as `[0,1)` keeps every line of that paragraph together.
- Adjacent ranges `[0,1)` and `[1,2)` allow a break between their paragraphs.
  To forbid that break, supply only the enclosing range `[0,2)`. A Go
  producer's scoped `Keep` does this reduction before binding.
- For an empty host, [`ResolveStructure`](#supply-structured-paragraphs)
  accepts generated paragraphs with `ParagraphGroup.KeepTogether` during
  loading. Those paragraphs receive fresh identities.

For [page selection](../doc/API.md#authored-paragraphs-in-document-flow),
pass the checked bindings in `PaginationConfig.Interiors`. For manual fitting
use the original main root and at least one binding.

```go
root := prepared.Document().Residual().Root
fitter, err := content.NewFitterWithInteriors(prepared, session, root, interior)
if err != nil { return err }
```

For several bindings, pass them together to `NewFitterWithInteriors`.
Each owns a disjoint subtree. Two warnings can share an article and a
panel can sit beside them. A panel and a separate binding anywhere
inside it conflict, even with an ordinary block between them. For a
warning in a panel, [bind the child sequence](#bind-a-sequence-to-a-child)
and install only the panel. Either order of conflicting declarations
fails at the later binding before any layout trial. See the
[batch and panel tests](wrapped_binding_test.go).

The fitter installs each binding in a private tree. It copies each affected
ancestor and its child slice once per batch, shares the prepared
paragraphs and leaves the document unchanged. The
[shared path test](wrapped_interior_test.go) checks the private tree
for 64 panels under the same 48 blocks. Bindings must name distinct
hosts in this preparation.
Keep the matching session live for construction and fitting. Resume with
the same fitter or `NewFitterFrom` and the exact continuation. An ordinary
fitter over the same source has an independent program.

With the keep above, a trial may end before the section or after the
second paragraph. If the opening cannot fit, both paragraphs and the
opening edges remain pending. A later paragraph may still split.
Project the pending section with `prepared.BlockChild` and the parent
continuation to retain its keeps. See the [native fitting tests](interior_keep_test.go).

If a forced break must occur before the second paragraph,
`fitter.BoundaryAt(position)` returns an error matching
`layout.ErrUnsupportedFit` via `errors.Is`.
[`NewPagination`](../doc/API.md#authored-paragraphs-in-document-flow)
checks the planned breaks before search. For a receiver too short to
hold the pending pair, a successful exhaustive fit can instead return
no progressing choice. Retry the same continuation in another receiver.

## Bind a sequence to a child

When a warning section is a direct child of a panel, use
[`BindSequenceChild`](sequence_child.go). Obtain the whole section and
its paragraph owners from the same preparation as the panel. For a
[prepared heading](#bind-a-prepared-heading), collect `host`, `items`
and `keeps` as above, using the section for `hostBox`. Bind them at
the panel's original child slot.

```go
panel, err := content.NewPreparedInput(prepared, panelBox, content.FitContinuation{})
if err != nil { return err }
warning, err := content.BindSequenceChild(panel, host, keeps, items...)
if err != nil { return err }
```

The panel must qualify as an [arrangement host](#arrange-the-original-child-blocks).
The section's authored subtree must meet the same restrictions as an
arrangement child. Without a prepared heading, supply just the paragraph
owners and any desired keeps. With a heading, the opening keep covers
H and at least P1.

The returned `warning` is a whole `PreparedInput`. Copy it to preserve the
checked sequence. Checking it requires no live session and leaves the
document unchanged. For example, `prepared.Children(warning.Root(), content.FitContinuation{})`
still lists P1–P3. The way you open the section determines its breaks.

| Input | What the fitter can select |
| --- | --- |
| A fresh input from `warning.Root()` with a zero continuation | The original authored paragraphs with their ordinary breaks. |
| `warning` passed to [`NewFitterForInput`](#fit-the-checked-child-independently) | Legal prefixes of the checked sequence. The opening includes H and all of P1. |
| `warning` in its original slot in [`BindArrangement`](#arrange-the-original-child-blocks) | The panel with all its children complete, or a break outside the panel. Install only the panel's binding. |

For a failure, inspect `PreparationError.Owner` before interpreting
`InteriorChildError.Ordinal`. The panel identifies a child slot, when
known. The section identifies a submitted paragraph position, counting H
as position zero. See the [binding tests](sequence_child_test.go) and
[scope checks](sequence_child_scope_test.go).

### Fit the checked child independently

Pass the checked `warning` and its matching idle session to
[`NewFitterForInput`](fit.go). The width applies to the section.
Its own padding and borders reduce the width available for text.
The panel and the neighboring column contribute no geometry.

```go
fitter, err := content.NewFitterForInput(warning, session)
if err != nil { return err }
choices, err := content.Fit(ctx, prepared, session, fitter,
    content.FitRequest{Width: 412, Height: 170}, groupFitter)
if err != nil { return err }
```

Use the [usual selection and resume rules](#fit-a-finite-receiver-and-resume).
If a selected prefix finishes H and P1 and splits P2, its continuation
retains P2's exact checkpoint. A narrower receiver can reflow the suffix.
Only the first fragment gets H and the top edge. Only the last gets the
bottom edge. For a complete layout in one request, set `Complete: true`
and omit `Height`.

Opening a whole input again creates a fresh program. To resume, keep
the original fitter or use `NewFitterFrom` with the selected continuation.
If you already have a `PreparedInput` carrying that continuation,
`NewFitterForInput` also reopens the exact program. In each case pass
the continuation in the fit or measurement request. A zero request
checkpoint starts the program from the beginning.

Use `fitter.EmptyRange` to account for a heading above empty paragraphs.
See the [independent fits](sequence_child_fit_test.go) and
[program and session checks](sequence_child_program_test.go).

## Arrange the original child blocks

Use [`BindArrangement`](arrangement.go) when a formatter needs to choose
the widths and positions of an authored block's children. For example,
two divs can sit side by side in a wide frame and stack in a narrow one.
The host keeps its original source, style, edges and place in main flow.
Leave it intact during loading. After preparation, obtain the whole
`hostBox` from the residual root and use its participating children.

```go
whole := content.FitContinuation{}
host, err := content.NewPreparedInput(prepared, hostBox, whole)
if err != nil { return err }
blocks, err := prepared.Children(hostBox, whole)
if err != nil { return err }
items := make([]content.PreparedInput, len(blocks))
for i, block := range blocks {
    items[i], err = content.NewPreparedInput(prepared, block.Box, whole)
    if err != nil { return err }
}
key, err := layout.NewCapability("columns")
if err != nil { return err }
interior, err := content.BindArrangement(host, key, items...)
if err != nil { return err }
```

Give each occurrence a distinct capability. Keep `key` and the ordered
`items` for dispatch. The [Go adapter](../../tyse-api/compose/README.md#arrange-authored-blocks-during-page-search)
does this through `Container.BindInterior` and `compose.Execution`.
Binding uses immutable data. It requires no session and runs no callback.

- Use a static authored host on the [same supported path](#bind-an-authored-interior)
  as a paragraph sequence.
  Supply a nonempty list of all its whole participating blocks in
  source order from the same preparation. Suppressed and routed
  children have no slot. An empty paragraph still counts.
- Each block may contain an ordinary paragraph with styled runs or
  further authored blocks. A direct child may carry a [checked
  sequence](#bind-a-sequence-to-a-child) with keeps and an optional
  prepared heading. A prepared heading on that child requires its
  checked sequence. Mixed inline and block siblings, inline atomics,
  visible list markers, custom interiors, tables, nested arrangements
  and a prefix on the panel itself are unsupported.
- A binding failure reports a `*content.PreparationError` at the host.
  For a child mismatch inspect `*content.InteriorChildError` for the
  zero-based ordinal. Install one binding per host. A capability already
  used by another arrangement or a load-time container conflicts.

For the [warning example](../../tyse-api/compose/README.md#use-the-whole-warning-in-a-column),
use the `panel` and `warning` from [the child binding](#bind-a-sequence-to-a-child)
and the whole input `right` for the panel's second block. Build the
arrangement as follows, even if you have already tried
[filling the warning independently](#fit-the-checked-child-independently).

```go
key, err := layout.NewCapability("columns")
if err != nil { return err }
columns := []content.PreparedInput{warning, right}
interior, err := content.BindArrangement(panel, key, columns...)
if err != nil { return err }
```

Keep `columns` for `view.Check(key, columns...)` during dispatch.
Copies of `warning` work. A continuation belongs to an independent fit
and cannot replace the whole child in a binding.
Calling `BindSequenceChild` again creates a distinct declaration,
even for the same section and identical keeps. The heading participates
in both measurement and complete layout. The [native row tests](arrangement_sequence_test.go)
show how a narrower track increases the height of the whole panel.

For manual trials install the bindings with `NewFitterWithInteriors`
on the residual root. Pass the executor in `FitRequest.Containers` or
`IntrinsicRequest.Containers`. For [pagination](../README.md#paginate-an-authored-arrangement)
use `PaginationConfig.Interiors` and `Containers`. The same executor
must implement `layout.ContainerExecutor` and [`content.ArrangementExecutor`](arrangement_fit.go).

**Inside a native callback**, match the capability and call
`view.Check(key, items...)` before invoking the formatter. Use the
[borrowed child view](arrangement_access.go) serially with the request
context. The document session stays reserved by the parent.

| Request | Width supplied by the parent | Operations on the view |
| --- | --- | --- |
| `MeasureArrangement` | Containing width | `ChildMeasurements.Measure(ctx, ordinal, width)` |
| `ComposeArrangement` | Resolved host content width | Measurement and `ChildLayouts.Layout(ctx, ordinal, width, maxSteps)` |

You may try several child widths. Return one indivisible box of exactly
the requested content width. Place one intact result issued in this call
for every child. Source-free wrappers and spacers are allowed. Complete
layout retains overflow for the final fit check. A failed operation
fails the trial even if its error is ignored. All copies of the view
expire on return and report `content.ErrExpiredChildAccess` on reuse.

The [native tests](arrangement_fit_test.go) exercise measurement,
fitting and independent unbound use of the same preparation. See the
[API notes](../doc/API.md#authored-arrangements-in-document-flow) for
source coverage, forced breaks and selection.

## Fit a finite receiver and resume

Create one `NewFitter(prepared, session, root)` for a covered normal-flow block.
The fitting backend implements `GroupFitter`; for font-backed paragraphs, use
[`preparation/typography.Fit`](../preparation/typography/README.md#fit-frames-and-resume).
With a custom backend:

```go
fitter, err := content.NewFitter(prepared, session, root)
if err != nil {
    return err
}
choices, err := content.Fit(ctx, prepared, session, fitter,
    content.FitRequest{Width: 240, Height: 320}, groupFitter)
if err != nil {
    return err
}
if len(choices) == 0 {
    return nil // no material fits; choose another receiver
}
selected := choices[0] // apply your selection policy
fragment := selected.Fragment()
if !selected.Complete() {
    choices, err = content.Fit(ctx, prepared, session, fitter, content.FitRequest{
        Width: 180, Height: 320, Continuation: selected.Continuation(),
    }, groupFitter)
    if err != nil {
        return err
    }
}
_ = fragment // retain or render the selected prefix independently of its remainder
```

Width and height are finite, nonnegative CSS pixels. `MaxSteps` sets a local work
cap; zero means no cap. `IncludeEmpty` also requests the unchanged-cursor choice.
Use `Progress`, `Complete` and `StopReached` to distinguish progress, exhaustion
and arrival at an optional `Stop`. Obtain a structural stop with
`fitter.Boundary(box, edge)` or `BoundaryAt(position)`.
A structural edge inside a keep remains inspectable. Using that edge
as a stop returns `layout.ErrUnsupportedFit`.

Resume with the exact `Continuation` and its matching live preparation
and session. Use the same fitter or reopen its program with `NewFitterFrom`.
`End()` and `End().Logical()` are inspection coordinates. Use `Compare` to
order them. A fresh program has different cursor identity even for the same
source.

Failed or interrupted calls return nil, never a partial choice set. An empty
successful set means no fit. `ErrFitInterrupted` identifies voluntary interruption.
Old fragments and checkpoints remain usable after failure. Fitting neither
advances a bank nor selects pages.

`FitFragment` exposes copied `Geometry`, `UsedValues`, `Containers` and `Paragraphs`.
Each paragraph occurrence has its own FragmentID and source group/owner. Paragraph
origins use receiver-relative CSS pixels; box geometry uses the content origin
identified by `RelativeTo`. Use the retained container edges and paint when drawing
split boxes. Consumed inline-block interiors stay fixed across width changes.

## Measure an exact scope

A reusable fitter measures whole or continued block/paragraph material:

```go
widths, err := fitter.MeasureIntrinsic(ctx, prepared, session,
    content.IntrinsicRequest{Width: 200, Continuation: continuation}, groupMeasurer)
```

Zero continuation selects the fitter's whole scope. Blocks return source-resolved
border-box contributions excluding root margins; detached paragraphs exclude the
owner box. This reuses the native intrinsic pass over available structure with
exact paragraph checkpoint evidence. It does not produce layout or consume input.
Unresolved percentages and unsupported backend policies remain errors; failed or
canceled queries return zero widths. Whole-source `content.MeasureIntrinsic`
remains available when no fitter scope is needed.

`GroupMeasurer.MeasureGroup` receives a `context.Context` and an
`InlineMeasureRequest`. `From` is inspection data; `Checkpoint` supplies exact
suffix evidence. `ConsumedAtomics` identifies the accepted source-order prefix,
absent from the intrinsic views. Measure only remaining occurrences, including
the checkpoint's pending discretionary carry. Honor cancellation, keep borrowed
handles/views call-local, and preserve the checkpoint and earlier output.

## Complete an exact scope

Use `content.FitRequest{Width: width, Complete: true, Continuation: cursor}` with
`Fit` to complete a whole or retained block/paragraph scope. Leave `Height`,
`Stop`, `IncludeEmpty` and `DeferVerticalBounds` zero. Width supplies containing
space; source sizing stays authoritative. Only complete alternatives are returned,
including finite overflow. Cancellation, work limits, unsupported inputs and
numeric failures return no result. This operation does not certify physical fit.

The existing neutral `FitFragment` contains the frozen result. Unlike whole-tree
`content.Layout`, this operation can start at an exact retained checkpoint.
For clients that should not handle checkpoints or sessions, use
[`compose.LayoutService.Layout`](../../tyse-api/compose/README.md).

## Inspect remaining prepared children

`prepared.Children(root, continuation)` returns copied `ChildInfo` descriptors
for the immediate normalized layout children still available. A zero continuation
inspects the whole root; a nonzero continuation must belong to this preparation
and have that exact fitted root. Inspection needs no live session or backend.

A block exposes immediate block children, including anonymous wrappers, or its
paragraph group. Paragraph groups are leaves in this view; spans, text and atomic
interiors are not promoted to children. `Box` is the original source identity,
`Ordinal` remains the zero-based index in the inspected list, and `Continued` records
consumption of this child's own material or opening edges. Consumed children are
omitted. An opened ancestor does not make an untouched child continued.

With a zero continuation the list is the original source order. A checkpoint
projected onto a [section with a heading](#bind-a-prepared-heading) uses
the bound order. P1 has ordinal 0 in the source and 1 in the bound list.
After a break inside P2 the remaining blocks have ordinals 2 and 3.

This operation inspects immutable source and exact checkpoint facts, including
within-offset paragraph progress. The [extension API](../../tyse-api/compose/README.md)
exposes the same inspection through `Content.Items()` without a caller-visible
cursor. Checked block extraction is a separate native operation:

```go
childFrom, err := prepared.BlockChild(parentRoot, parentFrom, childBox)
if err != nil {
    return err
}
var childFitter *content.Fitter
if childFrom.Valid() {
    childFitter, err = content.NewFitterFrom(prepared, session, childFrom)
} else {
    childFitter, err = content.NewFitter(prepared, session, childBox)
}
if err != nil {
    return err
}
choices, err := content.Fit(ctx, prepared, session, childFitter, content.FitRequest{
    Width: 180, Height: 240, Continuation: childFrom,
}, fittingBackend)
```

`BlockChild` validates that `childBox` is an available immediate block child.
A zero parent continuation selects whole child material and returns zero; a
nonzero continuation produces a new child-qualified program and exact checkpoint.
Derivation is immutable and needs no session or backend. Binding with
`NewFitterFrom` checks the live pair and borrows no services between calls. Always
pass the intended checkpoint to `Fit`; zero requests that program's beginning.

The child keeps its pending edges, inherited typography, discretionary carry
and accepted atomic interiors. Its program retains the bindings within
that subtree. For example, resuming inside P2 skips the heading and P1.
Starting the same program with a zero continuation includes them again.
Parent and sibling geometry stay outside the child program. Fitting the
child leaves the parent checkpoint unchanged.

For an immediate paragraph group use
`prepared.ParagraphChild(parentRoot, parentFrom, groupBox)`. Pass the
returned checkpoint to `NewFitterFrom` and `Fit` for both whole and continued
paragraphs. The receiver supplies the line measure. The group retains its
owner identity and typography and omits the owner's decoration.

A paragraph fragment's `Root()` names the group. Inspect its selected
occurrence with `fragment.SelectedRoot().Paragraph()`. Atomic roots use
receiver-relative coordinates. An empty group can complete at zero height.
Use the continuation to track progress because a paragraph has no child
items even when text remains.

## Inspect selected box subtrees

Start with `fragment.SelectedRoot()` or look up a source box with
`fragment.Selected(box)`. Check `Valid()` before inspecting an empty
fragment. Even at zero height, selected material can have visible decoration.

```go
root := fragment.SelectedRoot()
if root.Valid() {
    for _, child := range root.Children() {
        if paragraph, ok := child.Paragraph(); ok {
            fmt.Println(paragraph.Group.SourceIdentity(), paragraph.X, paragraph.Y)
        }
    }
}
```

`Children()` lists selected immediate children in structural order. A
section with a bound heading exposes H on its opening fragment only.
Use the [selected children](interior_prefix_selection_test.go) to walk
across source scopes. Paragraph groups expose their selected inline
blocks. Use [paint](../paint/README.md)
for drawing order. For a container, inspect `Container()` for effective edges,
paint, geometry and the `First` and `Last` flags. For a paragraph, pass its
occurrence ID to `bundle.Group(id)` after calling
`prep.InspectFragment(fragment)`.

For a custom wrapper or authored arrangement, `node.Interior()` returns
the finished `layout.Box` selected in this fragment. Check `Valid()`
before inspecting it. Other nodes and invalid handles return a zero
box. The interior starts at the wrapper's `Geometry.Content` origin
and remains available after session
closure. It has its own layout and does not appear in `node.Children()`.

Container geometry uses the content origin named by `Geometry.RelativeTo`.
Resolve that numeric ID within the fragment's geometry. For example, the
coordinate parent of a generated heading is the authored section.
Paragraph `X` and `Y` are already receiver-relative. Add the frame's content
origin once when placing the result on a page. Keep borrowed fonts valid
for as long as you need the selected output.

## Compose branches in one receiver

Pass fragments from distinct branches of the same snapshot in placement
order. Fit them at the receiver width. Check `Fits` before accepting the
arrangement, even if each branch completed.

```go
frame, err := content.ComposeFragments(width, height, fragments)
if err != nil {
    return err
}
if frame.Fits {
    fmt.Println(frame.Extent, len(frame.Fragments))
}
```

Use `frame.Fragments` for positioned output and `frame.Extent` for occupied
space. The original fragments keep their standalone geometry. If a trailing
margin may collapse with a negative margin on the next branch, set
`DeferVerticalBounds: true` for intermediate fits and check the final
composition before placing it.

## Inspect pagination source facts

Use `pagelayout.Plan(doc)` for validated ownership and span membership. For source
inspection, `SourceEvents()` reports authored IDs, owning-link annotations and
normalized forced breaks; `EventPositions()` adds qualified positions, affinity
and group coverage. Both return independent records without layout or font calls.
Ordinary links do not create owning events, and excluded annotations are inactive.

`break-before: page`, left, right, recto and verso normalize to page. Auto creates
no break event. Avoidance, column/region breaks and `page-break-before` are
unsupported. Plan validates whether an active break is at a supported location.

Source decoded-byte ranges, processed group-byte ranges and structural positions
are different coordinates. Use `LogicalPosition.Compare` only within one source
tree; `SourceID()` identifies the exact loaded snapshot. `TreeBounds` gives tree
endpoints; suppressed roots have invalid endpoints. Empty owning links can attach
to a block boundary without paragraph coverage. Source positions never authorize
resumption or establish that an anchor was placed.

`prepared.EmptyRange(root, from, to)` checks the original source for text,
atomics, custom interiors, paint, spacing and nonzero definite width. With
[bound interiors](#bind-a-prepared-heading), use
`fitter.EmptyRange(prepared, from, to)`. A bound heading adds material to
the range that includes the start of its section, even when the first
authored paragraph is empty. A range ending just before the section
excludes that heading. An unbound heading has no effect. Any intersection
with a [bound arrangement](#arrange-the-original-child-blocks) requires a
fit, even when its paragraphs are empty. A formatter can add spacing.

Both checks return false for invalid or unproved ranges. Even when the
result is true, a custom coordinator must advance via the fitter and
account for owning annotations. Root pagination handles empty spans
automatically.

## Supply a custom backend

Implement `Preparer` to provide reusable group execution handles:

| Method | Client contract |
| --- | --- |
| `Preflight([]GroupInput) error` | Validate all policies and required services without font, shaping or layout work. |
| `PrepareGroup(GroupInput) (GroupPreparation, error)` | Return the matching group/owner and an exclusively owned GroupHandle. |
| `GroupHandle.Release() error` | Release owned execution resources without closing borrowed services or invalidating frozen output. |

Calls receive independent input slices. Preparation failure releases acquired
handles in reverse order and returns neither snapshot nor session. The
[recording-backend example](prepare_example_test.go) shows a complete implementation.
For measurement, layout and fitting, implement `GroupMeasurer`, `GroupLayouter`
and `GroupFitter` as needed; see their godoc for callback inputs and outputs.
`GroupFitRequest.Complete` asks for the entire exact suffix without a height cut,
including overflow; its `Height` is zero. The backend must include a complete
choice or fail. Partial choices may also be yielded, but completion ignores them.
Atomic interiors use the same completion protocol, including during finite fills.

`session.WithGroup` borrows a handle for one callback. Do not retain or release
it or reenter the session. `session.Check(prepared)` checks identity and open/idle
state without calling the backend. Serialize these calls with execution and Close.

For use with root pagination, frozen paragraph payloads implement
`ParagraphOutput.LineCount()` and, for groups with annotations,
`ParagraphEvents.PlacedEvents()`. Return copied original events actually covered
by rendered material, including cluster/replacement and empty-anchor affinity.
Consumed byte offsets alone do not establish visible placement. The supplied
[typography adapter](../preparation/typography/README.md) handles these contracts.

Use `errors.As` with `*PreparationError` for stage, group/owner and source/range
details. `errors.Is` also reaches original causes and lifecycle sentinels such as
`ErrInvalidPreparation`, `ErrClosedSession` and `ErrSessionBusy`.

For an inside marker, use the request's pending `Markers` and
`ConsumedMarkers` together with its exact checkpoint. A marker can advance
the paragraph step while the text offset stays at zero. Include the advance
once and remove it from suffix measurements after consumption. For outside
markers, honor `FirstLine` and return the actual first-line anchor.

## Prepared whitespace and retained overflow

Choose `white-space:normal` for collapsing and wrapping or `pre` to preserve
spaces and line feeds. You can mix them in one paragraph.

```html
<pre>total   42
<span style="white-space:normal">This explanation can wrap.</span></pre>
```

Use `input.Whitespace` for processed runs and break permissions. Inspect
`input.TextSources` to trace four expanded spaces back to one tab.
The block owner controls `AllowTextOverflow`. An inline `pre` span inside a
normal block cannot grant that permission. Omit `tab-size` and authored
`overflow` properties. Use normal whitespace for dynamic-height pagination.

Compare `fragment.AllocationBounds()` with `fragment.ContentBounds()` to
check how far text extends beyond the allocated space. Only preformatted
owners allow horizontal text overflow. Atomics, markers and vertical bounds
must still fit. For complete layout use `result.Paragraphs()`.

## Finished Box adaptation

Convert a selected alternative to a finished `layout.Box` for
[composition](../../tyse-api/compose/README.md#compose-finished-results) or
[painting](../paint/README.md#finished-box-assemblies).

```go
box, err := selected.Box()
if err != nil {
    return err
}
frozen, err := content.BoxFragment(box)
if err != nil {
    return err
}
fmt.Println(frozen.Root().SourceIdentity() == selected.Fragment().Root().SourceIdentity())
```

Compare detached and original handles by `SourceIdentity()`. Keep the
original continuation separately to resume. For an image supply a named,
explicitly sized resource with `content.NewImageBox` and keep borrowed
resources available through painting.

## Native extension boundary

When connecting a `ProducerExecutor`, call `NewPreparedInput` with the
matching snapshot, root and exact checkpoint. For a custom formatter, pass
one slice of complete alternatives per required input to `ValidateComposition`.
Include empty inputs. Inspect `*CompositionCoverageError` with `errors.As`
for a missing input or an output that did not come from those trials.
See the [producer and formatter examples](../../tyse-api/compose/README.md#scoped-producers-and-formatters).

## Explicit custom blocks

For a separate region supplied by the caller, wrap a fixed or responsive
interior in `NewBlock`. For a position in HTML, use
[`ResolveBox`](#insert-a-fixed-box-between-paragraphs) or
[`ResolveContainer`](#declare-a-responsive-host). Start an explicit block with
`layout.DefaultComputedStyle()` for auto width and zero edges.
Use `MeasureBlock` for intrinsic widths and `FitBlocks` for a finite receiver.

```go
selected, err := content.FitBlocks(ctx, blocks, content.BlockRequest{
    Width: 240, Height: 160,
}, executor)
if err != nil {
    return err
}
if selected.Progress() {
    fmt.Println("complete entries", selected.Count())
    blocks = selected.Rest()
}
```

Place `selected.Box()` only on progress. A partially consumed entry remains
at the front of `Rest()`. A zero-height entry can also advance. Use
[custom block flow](../../tyse-api/compose/README.md#custom-block-flow) to try a
selection against a persistent queue and
[declare vertical breaks](../../tyse-api/compose/README.md#declare-shallow-vertical-breaks)
to split a vertical stack between children.

## Native tables and repeated headers

Use one header row in `thead` and an optional rectangular `tbody`. Put inline
content in each cell and specify top alignment. For example, to show a report
with separate borders and right-aligned quantities, use

```html
<style>
  table { border-collapse: separate; border-spacing: 3px 4px; }
  th, td { vertical-align: top; }
  .qty { text-align: right; }
</style>
<table>
  <thead><tr><th>Item</th><th class="qty">Qty</th></tr></thead>
  <tbody>
    <tr><td>Paper</td><td class="qty">10</td></tr>
    <tr><td>Ink</td><td class="qty">2</td></tr>
  </tbody>
</table>
```

Keep the table LTR and widths automatic. Use solid borders and backgrounds
on the table or cells. Omit spans, captions, footers, column elements,
nested tables and block content in cells.

To repeat the header, complete the table itself and pass its finished root
box to `content.NewTableBlock`. Inspect the header, body rows and column
allocations with `content.BoxTable`. Ordinary table fitting keeps the table
together. Use at least one body row and keep owning anchors out of the header.

Leave `TableBreakSpec.Groups` empty to allow a break after each row. For
five rows, `[]int{2, 1, 2}` keeps each pair together. Supply a matching
fragmenter in `BlockRequest.Fragments` on every call. The continuation keeps
the original column widths and needs space for the header plus a row group.
See the [repeated header example](../../tyse-api/compose/README.md#repeated-table-headers).
