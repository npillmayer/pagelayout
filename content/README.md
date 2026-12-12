# content

`content` loads styled HTML into immutable, unsized box material. Use
`flow-into` to route block branches into named channels, inspect their source
styles and groups, and derive register banks without changing the document.
Use an explicit backend for preparation, intrinsic measurement, whole-tree
layout or finite-height fitting. For automatic page selection and delivery, use
the [root package](../README.md).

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
| `GroupInfo.Atomics` / `ParentAtomic` | Immediate inline-block boundaries and the nearest containing inline-block. Interior text belongs to its own group. |
| `doc.NodeSource(id)` | Original source ancestry, attributes, classification and resolved source typography. |
| `doc.TextSource(id)` | Raw decoded UTF-8 text, including excluded or omitted source text. |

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

Source text ranges use byte offsets in decoded UTF-8 text, not HTML offsets or
rune indices. Source font sizes use DOM `dimen.DU`; box lengths use CSS pixels
or typed auto/percentage constraints. Do not treat the numeric font size as a
pixel value. Source-font `em`/`rem` lengths are resolved during loading; receiving
widths and line breaks are supplied separately during layout. Absolute font,
border and box values use DOM `DU.CSSPixels()`, narrowing to float32 only at the
typed CSS geometry boundary. Relative lengths still multiply the source DU font
by their magnitude before division into pixels, preserving rounding order.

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
preserved as authored. Floats, image content, constrained heights and unsupported
resource requirements produce errors.
Scripts do not execute and no resources are fetched.

Unordered lists support static block-flow items with `disc`, `circle`
and `square` markers in either position, or `none`. Indentation is authored
padding; layout does not invent a gutter:

```html
<style>ul { padding-left:24px } li { margin-bottom:4px }</style>
<ul><li>First item</li><li>Second item<ul><li>Nested item</li></ul></li></ul>
```

`<ul>` is an ordinary block; `<li>` defaults to list-item display. The item role
follows resolved display, including `display:list-item` on supported ordinary
elements and `display:block` on a `<li>`. Typed `BoxInfo.Constraints.List` is present
only on item principal boxes and is copied on inspection. Markerless items keep
ordinary block geometry, intrinsic sizing, margins and empty-line behavior.

w3c-dom resolves shorthand/longhands, inheritance, overrides and nested HTML
defaults before routing. Ordered lists, custom counters/strings, marker
images, inline/flow-root items and RTL outer layout remain unsupported.
Visible markers require the source item's effective direction to be LTR. Loading
rejects RTL items with `profile.list-marker`, source location, effective
`direction:rtl`, and `layout.ErrUnsupportedList`. This uses the shared resolved
text-style snapshot, including inherited CSS/HTML direction and `dir=auto`.
Markerless RTL items and RTL text/isolates inside LTR items remain supported.

Visible markers are geometric material, not text or a font glyph. The source
item's resolved size `F` and color produce diameter `0.35F`, gap `0.5F`, metric
height/baseline `0.5F`, and ink centered `0.25F` above the baseline. Circle stroke
is `0.06F`, inset to keep the same outer diameter. `MarkerInfo` contains copied
CSS-pixel drawing values; its qualified `Item` plus `ID` identifies the occurrence.
An outside marker ID is not a `Box`. A pure per-tree service supplies metrics to
CSS core, which owns target selection, placement, fitting and consumption.

`InlineLayoutRequest.FirstLine` / `GroupFitRequest.FirstLine` carry the core's
minimum to paragraph backends. Return the actual `FirstLineAnchor` and disable
margin collapse for active requests. `LayoutResult.Markers()` and
`FitFragment.Markers()` copy only successfully selected placements, including
atomic interiors. Continuations never recreate consumed markers; `EmptyRange`
cannot skip a pending marker. No generated source bytes or paint enter text.
The retained records are sufficient for painting after preparation closes.
See [marker regressions](marker_test.go) and the
[typography adapter](../preparation/typography/README.md).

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

`PrepareText(TextRequest, Preparer)` uses the same validated preparation lifecycle
as a loaded document. The request has `Text string`, a resolved `textstyle.Style`
and a named `GeneratedOrigin` with an optional template identity token. No DOM or
HTML source is constructed. `PreparedSnapshot.Document()` returns nil for this
path; inspect `Groups()`/`Input()` and their `Generated` origin instead. Pass the
single group's owner to native layout or extract its paragraph scope.

Whitespace processing belongs to content through core `text.PrepareInline`,
including four-space pre tabs. Input is decoded UTF-8; there is no HTML parser
preprocessing, markup evaluation or substitution. The initial supported style
profile is normal/pre whitespace, normal line height, LTR/RTL, normal/isolate
bidi and none/manual hyphenation, with explicit resolved font/color/language
values and configured backend resources. The backend still validates its own
capabilities, including an explicit-marker hyphenator when needed.

`GroupInfo.Generated`, `BoxInfo.Generated` and `PreparationError.Generated`
distinguish supplied text from HTML source data. SourceRef/NodeID remain absent;
text/error ranges address bytes in the original supplied string. Template
association retains only a qualified identity, not a document or substituted
HTML ranges. Preparation, rollback and Close preserve existing ownership rules;
finished Box output retains detached origin/paint facts and borrowed fonts.
For service-owned sessions and ordinary paragraph Content, see the
[facade text service](../extension/README.md#prepare-supplied-text).

## Author a paragraph with multiple styles

Use `NewGeneratedGroup` to construct a `GroupInput` before choosing a backend.
The request supplies the paragraph defaults. Each `GeneratedRun` carries a
complete `w3c-dom/style/textstyle.Style` value.

```go
regular := textstyle.Initial()
regular.Hyphens = "none"
bold := regular
bold.Weight = 700
input, err := content.NewGeneratedGroup(content.TextRequest{
    Text: "Hello  world", Style: regular,
    Origin: content.GeneratedOrigin{Name: "greeting"},
}, []content.GeneratedRun{
    {Start: 0, End: 6, Style: regular},
    {Start: 6, End: 12, Style: bold},
})
if err != nil {
    return err
}
prepared, session, err := content.PrepareGroup(input, backend)
```

The two spaces in the original string collapse into one regular space.
`input.Text` contains `"Hello world"` and the bold span covers bytes
`[6,11)`. Both original spaces remain in `input.TextSources`. Even when
all text disappears, the owner supplies the paragraph defaults.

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

Pass the complete `GroupInput` to `PrepareGroup`. It calls `AdmitGroup` itself.
For a normal-flow paragraph, use the group's original handles to obtain a
fitter that uses the receiving width and omits the owner's decoration.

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

Each successful `PrepareGroup` call runs one preflight and prepares one group.
Measurement and fitting reuse that preparation. Even if the source document
contains only this paragraph, `Covers` accepts just its group and owner, and
`Document()` returns nil. The original source handles remain valid. Sessions
and checkpoints belong to their own preparation. Closing one session leaves
the other preparations usable.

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

Resume with the exact `Continuation`, the same fitter and its matching live
preparation/session. `End()` and `End().Logical()` are inspection coordinates,
not replacement continuations. Use `Compare` rather than sorting raw offsets.
A different fitter has different cursor identity even for the same source.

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
[`extension.LayoutService.Layout`](../extension/README.md).

## Inspect remaining prepared children

`prepared.Children(root, continuation)` returns copied `ChildInfo` descriptors
for the immediate normalized layout children still available. A zero continuation
inspects the whole root; a nonzero continuation must belong to this preparation
and have that exact fitted root. Inspection needs no live session or backend.

A block exposes immediate block children, including anonymous wrappers, or its
paragraph group. Paragraph groups are leaves in this view; spans, text and atomic
interiors are not promoted to children. `Box` is the original source identity,
`Ordinal` remains the original zero-based child index, and `Continued` records
consumption of this child's own material or opening edges. Consumed children are
omitted. An opened ancestor does not make an untouched child continued.

This operation inspects immutable source and exact checkpoint facts, including
within-offset paragraph progress. The [extension API](../extension/README.md)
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

The child program includes only its subtree. It preserves pending edges, inherited
source-font context, discretionary state and accepted atomics, while excluding
parent/sibling geometry. Completion means the child's own end. The parent stays
unchanged. Existing
independent `NewFitter` calls still have distinct identities; `NewFitterFrom`
explicitly binds the exact retained program rather than recreating it from a root.

For an immediate paragraph group use
`prepared.ParagraphChild(parentRoot, parentFrom, groupBox)`. Both whole and
continued groups return a valid checkpoint for `NewFitterFrom`; pass it to `Fit`.
The original group/owner preparation association is preserved. The receiving
width is the line measure, independent of the source owner's width and decoration.
Exact paragraph carry and accepted atomics remain qualified by the new program.

A paragraph fragment's `Root()` names the group, and `SelectedRoot().Paragraph()`
inspects its selected occurrence. It has no enclosing container paint/geometry;
selected atomic roots are relative to the receiver, with valid interior geometry.
The original paragraph `Owner` is source identity, not a published coordinate
parent. Empty groups can complete at zero height. `Children` returns no items
for paragraph roots, whether whole, continued or complete. `NewFitter` still
requires a block root; paragraph binding uses the checked extracted program.

## Inspect selected box subtrees

Start with `fragment.SelectedRoot()` or look up a source box with
`fragment.Selected(box)`. Both return a read-only `SelectedBox` tied to that
fragment's selection. A nil or material-empty fragment has no selected root;
selected zero-height material and empty decorated boxes are still included.

`Box().Info()` gives the existing source description. `Children()` returns a
copied slice in normalized structural order: containers expose selected block
and paragraph-group children, and groups expose their selected immediate
inline-blocks. Ordinary inline spans and text stay inside paragraph output.
Unselected suffixes and foreign boxes are excluded. This is structural inspection,
not paint order; existing paragraph glyph and atomic traversal stays authoritative.

Use `Container()` for copied geometry, effective edges and paint. It preserves
split `First`/`Last` flags and also covers complete atomic interior containers
absent from `fragment.Containers()`. Use `Paragraph()` for the selected
`FitParagraph`, with cloned payload and unchanged occurrence ID, owner and
`ParentAtomic`. A typography consumer can match that ID through the existing
`preparation/typography.InspectFragment(fragment)` and `bundle.Group(id)`.

Container geometry remains relative to `Geometry.RelativeTo`'s content origin,
which need not be the inspection parent. Paragraph `X/Y` already use receiver
coordinates; do not add the containing box or atomic origin again. For page
placement inspect the composed fragments from `PageFrame.Fragments()` and retain
the matching frame descriptor separately.

Handles retain frozen backing data even if the public fragment wrapper is replaced
or preparation closes. Composition creates new placement without retargeting old
handles. Caller-owned font resources keep their existing lifetime requirements.
Source `Box` identity and paragraph `FragmentID` distinguish the relevant records;
equality of selected handles is not an occurrence identity contract.

## Compose branches in one receiver

Call `ComposeFragments(width, height, fragments)` with fragments fitted at the
receiver's width and ordered as they should appear. It returns positioned fragments,
combined allocated `Extent`, separate `AllocationBounds`/`ContentBounds`, and `Fits`, without needing a session or paragraph backend.
Inputs remain unchanged. Use the composition's extent for occupied receiver space;
individual fragments retain their standalone `Extent`. Their receiver-relative
bounds are rebuilt from translated placements and each fragment's standalone
margin envelope, with outward rounding. The aggregate uses the composed margin
geometry; it does not add each standalone margin envelope again.

Composition checks each paragraph's allocation against its retained owner's
content width, including paragraphs inside completed atomics. Unpermitted text
must also fit that owner and the receiver. Only explicitly permitted horizontal
text may extend beyond either; allocation and vertical bounds remain strict.
This applies to `Complete` results too: completion alone never certifies fit.

For intermediate branches whose trailing margins may collapse with a following
negative leading margin, fit with `DeferVerticalBounds: true`. Such choices have
not passed final vertical bounds checks: compose them and require `Fits` before
accepting the arrangement. Use the default bounds checks for standalone fragments.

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

`prepared.EmptyRange(root, from, to)` can certify a range without text, atomics,
paint, spacing or nonzero definite width. False also covers invalid or unproved
ranges. True is not a continuation: a custom coordinator must still advance via
the fitter and account for owning annotations. Use root pagination to handle
empty spans automatically.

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

### Inside occurrences

`GroupInfo.Markers` copies the immediate inside occurrence, retaining source-item
size/color and its paragraph `Group`. Principal metadata and the nil-style,
zero-NodeID `BoxMarker` leaf register once. Extraction appends no characters,
styles, paint spans or atomic placeholders; normal whitespace and all byte maps
are unchanged. Block-first items keep core's preceding marker-only anonymous
paragraph. Markers have no independent selectable source boundary.

Layout/measurement/fitting requests forward pending `Markers`; suffix requests
also forward `ConsumedMarkers`. Backends must validate the exact checkpoint and
source-order prefix, not infer consumption from text offsets. At 20px font size,
advance is 17px. Empty items retain an owner-strut line; subsequent text lines use
the full width. Actual inline placements and selected drawing records publish
atomically. Detached paragraph scopes retain their inside marker even when the
source item container is not selected. Outside placement and `none` are unchanged.
See [source regressions](inside_marker_test.go) and the bridge's
[numeric and continuation controls](../preparation/typography/inside_numeric_test.go).

## Prepared whitespace and retained overflow

The public source and typography profiles admit **normal/pre**, including the
HTML pre hint, explicit/inherited pre, highlighting spans, inline normal/pre
mixtures and independently styled nested block/atomic owners. A normal override
of the hint removes preservation and the owner's overflow permission. No loader
option or private preparation path is needed. No monospace font is inferred.
The typography adapter selects physical-left alignment for every pre owner,
including RTL; direction still controls glyph order. Pre owners also prohibit
a soft break after generated inside markers, even when the first inline span
overrides whitespace to normal. Normal owners retain the ordinary marker break.

Other whitespace modes and `tab-size` remain unsupported. All authored `overflow`,
`overflow-x` and `overflow-y` declarations (including visible) are rejected with
source locations; the application profile supplies visible horizontal text
overflow for pre owners, without implementing CSS clipping or scrolling.

Extraction uses core `text.PrepareInline` with normalized owner/inline ancestry,
source-identified atomic occurrences and explicit four-space tab expansion.
`GroupInput.Whitespace` carries copied scopes, processed runs and join permissions;
its validation checks coverage and computed normal/pre facts. Style, paint, source
maps and events remain separate. Expanded spans map all four output spaces to one
decoded tab; LF keeps its original source. Processing errors retain a located
source range. Preserved spaces/LF count as event material; collapsed whitespace
keeps its existing affinity rules.

`GroupInput.AllowTextOverflow` and execution requests carry permission from the
exact normalized block owner. Anonymous blocks use their source owner context;
an inline pre span cannot grant its normal owner permission. Nested owners remain
independent. Core Build never infers this policy itself.

Whole layout exposes copied `ParagraphBounds` through `LayoutResult.Paragraphs()`.
Fitted paragraphs retain `Extent`, `TextBounds` and `AllowTextOverflow` with qualified
source identity. `FitFragment.AllocationBounds()` and `ContentBounds()` distinguish
allocation/structural material from actual text bounds, including signed overflow.
`ComposeFragments` returns both aggregate bounds, checks all structural/atomic/
marker geometry, owner-local widths and vertical bounds, and exempts only permitted
horizontal text. Completed nested paragraphs keep their own policy. Individual
fragment bounds are recomputed after translation and enclose the retained
placements without rounding tolerances; repeated composition does not inflate them.
It invokes no paragraph service and leaves earlier fragments unchanged. Extension
Fill and detached paragraph/block scopes carry the same copied facts and exact
continuations. Closing execution leaves selected geometry/paint/source data valid.

Constrained dynamic-height enumeration rejects non-normal effective scopes/runs
or text-overflow permission before exploratory fitting. This implementation does
not broaden that family's ceiling/exhaustive proof or its public admission.

## Finished Box adaptation

`FitAlternative.Box()` adapts a native result to `layout.Box`, preserving its
published extent, geometry, paint, source identity and paragraph owner bounds.
`BoxFragment` inspects a detached native attachment; it contains no source tree or
resumption state. Detached `content.Box` handles have copied `Info` and the same
`SourceIdentity()` as the original source, but different handle equality and no
execution authority. Custom paragraph outputs containing source handles implement
`BoxOutputRetainer`; already detached outputs need only `layout.FitPayload`.

`ValidateBox` checks qualified coverage throughout nested compositions, including
zero-size source obligations. `CoverageError` preserves the qualified source and
placement path. These checks do not advance input or infer repetition authority.
`NewImageBox(ImageSpec)` constructs the same finished Box from a named, explicitly
sized, cloneable image resource; `BoxImage` inspects it. The host owns decoding,
fetching and borrowed-resource lifetime. This does not admit HTML images.
See [composition usage](../extension/README.md#compose-finished-results) and the
[retained proof](../extension/testdata/proof/README.md).

## Native extension boundary

`ProducerExecutor` accepts a core capability identity and returns `PreparedInput`:
an immutable prepared snapshot, source root and exact checkpoint, without a
facade or execution service. `NewPreparedInput` validates their association;
inspection returns copied wrappers. This is the native adapter boundary for a
producer result, not a second public Content abstraction or a live session.

`ValidateComposition` checks a formatter's output against alternative complete
Boxes issued for each required input and any explicitly optional output. Every
required input needs a distinct intact occurrence, including empty input; copying
an attachment is not an issued trial. Source overlap checks remain authoritative.
`CompositionCoverageError` identifies missing input or unissued retained output.
There is no parent Selection, register advancement, placeholder binding or CSS
custom-node admission in these interfaces. Hosts inject implementations without
making engine packages import the extension facade.

## Explicit custom blocks

`NewBlock(BlockSpec)` admits a `layout.CustomBlock`, copied outer ComputedStyle
and Paint. The immutable Block has detached inspection identity, no fabricated
DOM node or execution service. `EnumerateBlocks` exposes all fitting FIFO prefixes
through the core structural fitter, including explicitly declared shallow cuts.
`FitBlocks` selects only after exhaustive success. `BlockSelection.Count` records
completed entries; `Progress` also includes partial and zero-height units, and
`Rest` returns copied exact remaining entries. A rejected trial leaves
all inputs reusable. Complete mode retains overflow and is not a fit certificate.
`MeasureBlock` uses the ordinary intrinsic pass plus an optional ContainerExecutor.

Fixed geometry stays fixed at another receiving width; responsive formatters
receive the CSS-resolved interior width. An annotated finished VBox can break
between immediate non-spacer children; nested groups stay intact. Its fixed
remainder retains width and child geometry, needing no formatter. Opening wrapper
edges occur only on the first fragment, closing edges on the last, and inner
margins stay contained. Detached custom-unit coverage rejects duplicate middle
fragments while permitting disjoint fragments of the same source. Returned Boxes retain detached wrapper paint and existing
child payloads; painting needs no formatter or preparation session. HTML loading,
source ownership and native paragraph continuation remain unchanged. Root
pagelayout's bounded BlockFlow owns persistent-register acceptance; the facade
adapts Content to these engine-owned entries without a reverse import.

## Native tables and repeated headers

The loader admits the initial GFM table shape: a block `table`, one `thead` with
one header row and an optional `tbody` with rectangular data rows. Cells contain
inline content; nested tables, block cells, spans, captions/columns/footers and
inline tables are unsupported. Styles must use auto table/participant widths,
`table-layout:auto`, `border-collapse:separate`, `empty-cells:show`, LTR table
structure and `vertical-align:top` on cells. Border spacing uses nonnegative
absolute lengths. Row/group backgrounds must be transparent and their edges zero.
Table/cell solid borders, backgrounds and padding retain original source paint.
Cell text alignment may be left, right or center (start/end resolve in LTR).
Declare cell alignment explicitly where needed; no extra UA stylesheet is added:

```css
table { border-collapse: separate; border-spacing: 3px 4px; }
th, td { vertical-align: top; }
```

Whole-table layout computes the column vector once. Native finite fitting remains
indivisible unless the caller explicitly constructs `NewTableBlock` from the
finished table-root Box. `BoxTable` exposes its retained header and body-row Boxes,
and `Geometry()` returns copied row/cell identities, column allocations and spacing.
An enclosing block is not implicitly converted; select the table scope before
completing it. No DOM reparenting or recascade occurs.

`TableBreakSpec{Capability: key, Groups: []int{2, 1, 2}}` declares five body rows
with only whole-group cuts. Omit Groups for individual row cuts. `thead`/`tbody`
wrappers do not keep all rows together. Supply a call-local
`BlockRequest.Fragments` executor; the same request works with direct fitting and
`pagelayout.FillBlockFlow`. No executor is retained in the Block or remainder.

Each continuation reuses the same immutable header and completed cell layouts.
Root/path occurrences distinguish presentation from logical consumption. The
adapter authorizes only its exact sequence/header association; undeclared duplicate
coverage and headers with owning events fail. At least one data row is required
for this capability; a header alone cannot advance. Width, spacing and header
height stay fixed across receivers, and CSS opening/closing edges follow first/last
fragments. Preparation may close before splitting; retained painting needs no
execution. See the [client example](../extension/README.md#repeated-table-headers).
This bounded block-flow path does not expand source-document Pagination, span
activation or constrained-template search.
