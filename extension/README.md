# extension

Use `extension` to lay out prepared content at a containing width, or fill finite
receivers while retaining exact, reusable remainders. Whole material and remaining material both use
`Content`. A `Selection` couples a finished `Box` with the exact unconsumed
`Content`. Native results and manual assemblies share `layout.Box`.

The [shared Content/Box contract](../doc/EXTENSION_API.md#box-ext-00-contract)
defines ownership and [acceptance evidence](testdata/README.md). The facade
currently lives in this module; that location remains provisional. Production
pagelayout packages and core never import the facade.

```go
import "github.com/npillmayer/pagelayout/extension"
```

## Host setup

Load and prepare source material with [`content`](../content/README.md). The host
constructs the layout service from its matching preparation/session pair and an
explicit `content.GroupFitter` compatible with those preparation handles:

```go
service, err := extension.NewLayoutService(prepared, session, fittingBackend)
if err != nil {
    return err
}
defer service.Close()

article, err := extension.NewContent(prepared, root)
if err != nil {
    return err
}
```

For the [typography adapter](../preparation/typography/README.md), use
`typography.FittingAdapter()` as the fitting backend. Font selection, preparation
and resource ownership remain explicit host responsibilities. `NewContent`
requires a covered normal-flow block root, such as a channel's first `Box` or
`prepared.Document().Residual().Root`. Construction performs no layout and needs
no live session. Empty text can still carry structural or decoration obligations;
newly constructed whole material is never marked exhausted.

The service owns a lazy fitter cache for its preparation and extracted scopes. It borrows the session
and backend, and copies their public preparation/session wrappers. `Close` drops
the cache and borrowed references; it never closes the session or backend. The
host closes the preparation session separately. Copies of `LayoutService` share
closure. Serialize all use, including closure, with other uses of shared services.

## Prepare supplied text

Use `NewTextService` for two kinds of input. `PrepareText` takes a concrete
string and one resolved style. [PrepareGroup](#prepare-an-existing-paragraph)
takes a complete paragraph with its resolved style and paint spans.

```go
textService, err := extension.NewTextService(preparationBackend, fittingBackend)
if err != nil {
    return err
}
defer textService.Close()

style := textstyle.Initial() // github.com/npillmayer/w3c-dom/style/textstyle
style.Hyphens = "none"
label, err := textService.PrepareText(ctx, extension.TextRequest{
    Text: "Page 7",
    Style: style,
    Origin: extension.GeneratedOrigin{Name: "folio"},
})
if err != nil {
    return err
}
selected, err := textService.Layout(ctx, label, extension.LayoutRequest{Width: 120})
if err != nil {
    return err
}
labelBox := selected.Box() // ordinary Box for HBox/VBox/Compose and painting
```

The host supplies a compatible neutral `content.Preparer` and `GroupFitter`; for
the typography adapter use the configured backend and `prep.FittingAdapter()`.
There is no font discovery, extension registration or fabricated DOM. The input
is a Go string, not a Cord or `styled.Text`; the existing preparation pipeline
creates its internal representation. `"Page {pageNumber}"` would remain literal.
Application code resolves placeholders before calling this API.

`PrepareText` takes one resolved style with explicit font family, size, weight,
foreground, language and direction. It supports normal/isolate bidi, normal/pre
whitespace, normal line height and none/manual hyphenation. Manual hyphenation requires the
existing explicit-marker backend. Start from `textstyle.Initial()` and update
resolved values together (including `Color`/`Foreground`). Invalid text/style and
unavailable configured resources fail without publishing Content.

The neutral content adapter validates UTF-8 and processes whitespace with the
same core path as source content; pre tabs expand to four spaces. It does not
perform HTML parser preprocessing such as dropping an initial pre LF.
Generated origin includes a name and optional template `BoxSourceRef`. Ranges
refer to supplied bytes.
Equal names/strings do not identify the same preparation or permit repetition.

`PrepareText` returns reusable paragraph Content, including for an empty string.
`Intrinsic`, `Layout` and `Fill` work as for an extracted source paragraph; widths
can change and exact remainders retain their preparation. The text service owns
its preparations, releases them in reverse creation order on `Close`, and retains
cleanup errors. It borrows the injected engines and fonts; it never closes them.
Content metadata and finished Boxes survive closure, but execution requires the
owning live service. Serialize all shared service use. Context cancellation is
checked before and after the synchronous preparation call; failed/canceled calls
release newly acquired preparation and preserve earlier input/output.

See the [retained supplied-text proof](testdata/proof/README.md#supplied-text-proof).

## Prepare an existing paragraph

Use the same text service when you have a complete `content.GroupInput`.
To author a new paragraph with multiple styles, use
[`GroupFromStyledText`](../preparation/typography/README.md#author-a-paragraph-with-styledtext)
and pass the result to `textService.PrepareGroup(ctx, input)`.
You can also reuse an existing input from a prepared snapshot.
The session that supplied the input may already be closed.

```go
input, ok := prepared.Input(group)
if !ok {
    return content.ErrInvalidPreparation
}
paragraph, err := textService.PrepareGroup(ctx, input)
if err != nil {
    return err
}
prefix, err := textService.Fill(ctx, paragraph, extension.FillRequest{
    Width: 160, Height: 60, Policy: extension.MostProgress,
})
if err != nil {
    return err
}
if !prefix.Rest().Empty() {
    // Measure the exact remainder for a wider receiver.
    widths, err := textService.Intrinsic(ctx, prefix.Rest(), extension.IntrinsicRequest{Width: 240})
    if err != nil {
        return err
    }
    fmt.Println(widths.MinContent, widths.MaxContent)
}
```

[`content.PrepareGroup`](../content/README.md#prepare-one-supplied-paragraph)
checks the unedited input and prepares just that group. The result is a
paragraph leaf with its original source or generated origin, mixed styles
and paint. It uses the receiving width and omits the owner's decoration.
The owner must support normal-flow paragraph extraction. Table cells,
inline objects and their interiors, markers and owning events are outside
this path.

Each call creates a fresh preparation owned by `textService`. Use that
service for `Intrinsic`, `Layout` and `Fill`, including exact remainders.
Preparing the same source again preserves its identity. You can compose disjoint
fragments, while placing two complete copies still fails the overlap check.
Each call to `GroupFromStyledText` creates a fresh generated source identity.

The [side-by-side proof](testdata/proof/README.md#supplied-group-proof)
compares an HTML paragraph, its supplied `GroupInput` and independently authored
`styled.Text` at two widths and on continuation into a wider receiver.

## Scoped producers and formatters

`Producer` and `Container` are immutable declarations with unique capability
identities. `NewExecution` binds their callbacks and borrows configured services
for one application run. There is no global registry. Names are diagnostic:
two declarations named `"columns"` are distinct. Copies retain their identity.

For example, `left` and `right` below are prepared Content values supported by
`service`. The callback receives fresh inspection slices and temporary services:

```go
columns, err := extension.NewContainer("columns", left, right)
if err != nil { return err }
formatter := extension.FormatterFunc(func(r extension.ComposeRequest) (extension.Box, error) {
    a, err := r.Services.Layout(r.Items[0], extension.LayoutRequest{Width: r.ContentWidth / 3})
    if err != nil { return extension.Box{}, err }
    b, err := r.Services.Layout(r.Items[1], extension.LayoutRequest{Width: r.ContentWidth * 2 / 3})
    if err != nil { return extension.Box{}, err }
    return extension.HBox(a, b)
})
execution, err := extension.NewExecution(extension.ExecutionConfig{
    Services: []*extension.LayoutService{service},
    Formatters: []extension.FormatterBinding{{Container: columns, Callback: formatter}},
    MaxWork: 10000,
})
if err != nil { return err }
defer execution.Close()
box, err := execution.Compose(ctx, columns, layout.ContainerRequest{Width: 180})
if err != nil { return err }
// Inspect or paint box; no Content or flow register has advanced.
```

Widths retain ordinary Content semantics: CSS source widths remain authoritative;
extracted/generated paragraphs use the line measure. A complete formatter may
return honest overflow; its Box is not a finite-fit certificate. Every required
input, including an empty paragraph, must occur as an intact complete Box issued
by a scoped Layout call. A discarded trial is harmless, while omission,
substitution, foreign output and undeclared duplication fail. Lower-level Box
assembly cannot bypass the check. Source-less spacers/wrappers remain ordinary
geometry. This does not derive a parent Selection or exact parent remainder.

For intrinsic sizing, implement `IntrinsicFormatter.Intrinsic(MeasureRequest)`
on the formatter object. Call `execution.Intrinsic(ctx, columns, request)` before
using it for auto-width decisions. Without a provider, it returns
`layout.ErrUnsupportedCapability`. Measurement callbacks receive only
`MeasurementServices`, with scoped child `Intrinsic` and nested
`MeasureContainer`; they cannot acquire final-layout services. Bounds must be
finite with `0 <= MinContent <= MaxContent`. `layout.FixedBoxIntrinsic(box)`
returns allocation width at both endpoints, preserving overflow in the Box.

Producers receive explicit copied string parameters and admitted Content:

```go
producer, err := extension.NewProducer("label", nil, map[string]string{"text": "A label"})
if err != nil { return err }
callback := extension.ProducerFunc(func(r extension.ProduceRequest) (extension.Content, error) {
    return r.Services.PrepareText(extension.TextRequest{
        Text: r.Parameters["text"], Style: resolvedStyle,
        Origin: extension.GeneratedOrigin{Name: "label"},
    })
})
execution, err := extension.NewExecution(extension.ExecutionConfig{
    TextService: textService,
    Producers: []extension.ProducerBinding{{Producer: producer, Callback: callback}},
})
if err != nil { return err }
defer execution.Close()
label, err := execution.Produce(ctx, producer)
if err != nil { return err }
// Use label with textService.Intrinsic/Layout/Fill, or declare it as a container child.
```

A producer may return an admitted input or extracted child scope, prepare a
paragraph, or call another bound producer through its scoped service.
With `ExecutionConfig.TextService` configured, a producer holding a complete
`content.GroupInput` can use `return r.Services.PrepareGroup(input)`. Both
preparation methods use the invocation's context, work budget and rollback.
Produced Content records `Producer()` as an immutable capability; ordinary layout
never regenerates it. Different invocations preserve earlier values. Parameters
are application data: there is no placeholder syntax, interpolation or page context.
Production precedes formatting; formatter callbacks receive already prepared
Content. See the [executable example](hook_example_test.go).

Serialize execution and all shared resources. While a callback runs, configured
LayoutServices are reserved; use the scoped services instead of re-entering their
public methods. No preparation-session borrow spans a user callback. Exact input
handles and extracted scopes are admitted; reobtaining a separate whole Content
handle does not grant authority. Services expire when their callback returns,
including after failure. Keeping one does not keep its execution/input references
or permit use from a later callback. Concurrent use is unsupported.

Nested callbacks share cancellation and one MaxWork budget per top-level call.
The budget counts callback/service calls (including `Check()`), structural fitting
steps and intrinsic traversal checkpoints; local LayoutRequest.MaxSteps still
applies. Zero is unlimited. Call Check in long callback loops. Callbacks and
backends must cooperate: this is not CPU-time preemption or a bound on internal
shaping work. Cycles, re-entry and scoped service failures abort publication even
when a callback ignores the error. Original causes and capability identity remain
available through `errors.Is/As` and `layout.ExtensionError`.

Failed/canceled producer trees release only preparations created during that
invocation, in reverse order, preserving cleanup errors. Earlier Content stays
usable. Successful preparation belongs to TextService until it closes.
`Execution.Close` only drops its bindings and borrowed references; it never closes
LayoutServices or their sessions/fonts. Copies share closure. Finished Boxes
remain inspectable/paintable after all execution closes under ordinary borrowed
font/resource lifetimes.

For engine integration, Execution implements `layout.ContainerExecutor` and
`content.ProducerExecutor`. The latter returns engine-owned `content.PreparedInput`
(snapshot/root/exact checkpoint); no engine API imports facade types. The host
injects the executor through these interfaces. Explicit CSS/flow admission is
implemented through the custom block bridge below. Placeholder support remains deferred to the broader future concept.

## Measure whole or remaining content

```go
widths, err := service.Intrinsic(ctx, remaining, extension.IntrinsicRequest{
    Width: 200,
})
if err != nil {
    return err
}
fmt.Println(widths.MinContent, widths.MaxContent)
```

The request has no `MaxSteps`. Width is a finite, nonnegative containing width
for source dimension resolution, not a paragraph line measure; zero is definite.
Results are finite CSS pixels with `0 <= MinContent <= MaxContent`.

For blocks, this reports source-resolved border-box contributions, excluding the
root's margins. Auto widths measure available children; an authored 300px width
contributes 300px at both endpoints plus horizontal padding/borders. Child
margins participate in their contributions. Detached paragraphs report natural
inline widths without their owner's width or decoration. No query certifies
physical fit; use `Layout` to inspect geometry and overflow.

Whole, continued and extracted scopes use the same operation. Measurement excludes
consumed children and atomics, retaining the exact paragraph checkpoint and pending
discretionary carry. It does not consume, extract or service-bind input, create a
selection, or perform a layout trial. An exhausted value returns zero widths after
normal validation; an unconsumed empty paragraph can measure zero without being
exhausted. Empty blocks may still contribute source widths and horizontal edges.

Unresolved percentages inside an auto intrinsic scope remain errors, even when
the request supplies a containing width. A consumed percentage-width atomic is
skipped; an unresolved remaining one still fails. Supported manual hyphenation
uses the backend's bounded intrinsic profile. Failure/cancellation returns zero
widths and leaves input and prior output reusable. Calls require the same live
serialized execution and service qualification as `Layout` and `Fill`.

## Complete layout at a containing width

```go
selection, err := service.Layout(ctx, article, extension.LayoutRequest{
    Width: 180,
    MaxSteps: 10000,
})
if err != nil {
    return err
}
if selection.Progress() {
    info, _ := selection.Box().Info()
    fmt.Println(info.Width, info.Height, selection.Rest().Empty())
}
```

`Layout` completes exactly the material still available in a whole or continued
block or paragraph. Success returns a finished `Box` and exhausted
`Content`; the input and any parent remain unchanged. Already exhausted input
returns a valid nonprogressing selection with an invalid Box and the same rest.
There is no height cut. Errors, cancellation and work limits publish no selection.
`MaxSteps: 0` imposes no structural work cap; numeric representation limits remain.

Both `Layout` and `Fill` interpret `Width` as finite, nonnegative containing space
in CSS pixels. A block with source `width: 300px` retains that content width when
offered 200px; percentages and auto widths follow ordinary source resolution,
including margins, padding and borders. A detached paragraph uses `Width` as its
line measure, excluding the source owner's box decoration and width.

`Layout` retains finite overflow, including negative margin positions and
unbreakable text exceeding its line measure. It does not certify receiver fit.
`Box.Info()` reports allocation and signed allocation/content bounds. For native
inspection, `content.BoxFragment(selection.Box())` exposes copied `Geometry()`,
`UsedValues()` and `Paragraphs()`. Box dimensions preserve the existing native
nonnegative extent from the receiver origin,
including positive occupied bounds and root margin advances. It is not a full
bounding rectangle for material at negative coordinates. There is no authored
width override or special margin policy. When complete output fits, `Fill` and
`Layout` use the same geometry and source-width resolution.

## Compose finished results

After laying out two extracted Content values, pass their results directly to
fixed packing or explicit placement:

```go
gap, err := extension.HSpace(12)
if err != nil { return err }
panel, err := extension.HBox(left.Box(), gap, right.Box())
if err != nil { return err }
info, _ := panel.Info()
fmt.Println(info.Width, info.Height)
```

`HBox` aligns allocation tops; `VBox` aligns left edges. Both are variadic and
preserve nested groups and ordinary zero-size spacers. Native allocation includes
its published root spacing: packing does not reapply margins or collapse them.
`Compose` accepts explicit finite offsets and allocation; complete output may
overflow. These operations do not consume Content or create a parent remainder.

The facade validates native logical coverage, including visually empty content.
Repeated placement of the same source obligation fails with
`content.ErrOverlappingContent`; `*content.CoverageError` reports the qualified
source and placement path. Disjoint exact prefixes/suffixes and independently
loaded documents can compose. Ordinary spacers have no source claim and can be
reused. Core geometry helpers alone do not certify content coverage; downstream
`paint.WalkBox` validates nested coverage too.

Use [neutral or typography WalkBox](../paint/typography/README.md#finished-box-assemblies)
for retained painting after service closure. `content.NewImageBox` accepts an
explicitly sized, already supplied image resource; loading/decoding and borrowed
resource lifetime belong to the host. This adds no HTML image admission. See the
[reproducible text/image proof](testdata/proof/README.md). Custom block flow and
shallow vertical splitting and repeated table headers are described below; append remains deferred.

## Fill and carry exact remainders

Dimensions are finite, nonnegative CSS pixels. Set the policy explicitly:

```go
first, err := service.Fill(ctx, article, extension.FillRequest{
    Width: 240, Height: 300, Policy: extension.MostProgress,
})
if err != nil {
    return err
}
if !first.Progress() {
    return nil // No fit; article is unchanged.
}

remaining := first.Rest()
if !remaining.Empty() {
    second, err := service.Fill(ctx, remaining, extension.FillRequest{
        Width: 180, Height: 300, Policy: extension.MostProgress,
    })
    if err != nil {
        return err
    }
    if second.Progress() {
        remaining = second.Rest()
        // Inspect or retain second.Box().
    }
}
// article and first.Rest() remain reusable for other trials.
```

The [executable example](example_test.go) uses two unequal-width receivers and a
synthetic ASCII backend. `MostProgress` selects the furthest logical endpoint
after complete enumeration. Equal endpoints retain stable enumeration order and
the selected alternative's exact checkpoint; position equality does not permit
checkpoint substitution. `FillRequest.MaxSteps` optionally caps core fitting
work; zero means no core cap. Backend work also follows its context/yield contract.

| Outcome | `Box()` | `Rest()` | `Progress()` |
| --- | --- | --- | --- |
| Prefix fits | Frozen prefix | Exact suffix | true |
| All remaining material fits | Frozen result, possibly zero-height | Valid exhausted content | true |
| No progress fits | Invalid Box | Unchanged input | false |
| Input already exhausted | Invalid Box | Unchanged exhausted input | false |
| Error or interrupted enumeration | Invalid Box | Invalid content | false |

Errors return an invalid `Selection`. Successful selections always have valid
rest; completion is `selection.Rest().Empty()`. Invalid zero `Content` is distinct
from exhausted content and reports `Empty() == false`. Check `Progress()` before
using a selection as placed material. Logical progress at zero height does not
by itself establish a valid page in the root pagination package.

Whole content can be used by any service for the same preparation. A
service-produced remainder, including an exhausted value, belongs to its
originating service. All requests check validity, dimensions, policy, cancellation
and execution availability, even for exhausted input. Closing the service or its
borrowed preparation session prevents further layout and filling. A fresh service cannot
reconstruct an old remainder from its root or logical position.

## Inspection, lifetime and errors

`Content.Items()` inspects the immediate layout items still available in that
particular content value:

```go
items, err := remaining.Items()
if err != nil {
    return err
}
for _, item := range items {
    info, _ := item.Info()
    source, _ := info.Box.Info()
    fmt.Println(info.Ordinal, info.Kind, info.Continued, source.Context.Path)
}
```

`BlockItem` represents a normalized block, including an anonymous wrapper.
`ParagraphItem` represents a complete inline group as an inspection unit; spans,
text nodes and inline atomics are not separate items. The source `Box` remains
the original whole box, even when only a suffix is available.

For children `A`, `B`, and `C`, filling all of `A` and part of `B` leaves items
`B` (ordinal 1, continued) and `C` (ordinal 2, whole). If the cut is between
descendants of `B`, the immediate item remains `B`, with `Continued == true`.
An untouched child is not continued merely because its parent has begun.
Empty-looking children remain present until their structural/edge obligations
are consumed. Exhausted content returns no items; invalid content returns an error.
Use `Content.Empty()` to query exhaustion.

The returned slice and each `ItemInfo` are independent values. An `Item` retains
its exact parent content value; neither later fitting nor changes to a returned
slice retarget it. `Item.Valid()` and `Item.Info()` remain usable after execution
closes. Enumeration requires no live session and invokes no backend. Invalid
zero items return zero information and `false`.

Use `Item.Content()` to extract an exact block view as described below. Calling
`NewContent(prepared, info.Box)` for a block explicitly requests the original whole
subtree and can replay consumed material; it is not a way to resume the inspected
item.

`Content.Info()` returns the original root and opaque preparation identity.
Different suffixes share that source information; it does not describe the shape
of their remaining material. Content values and selections retain no mutable
service, session or backend. Remainders privately retain immutable checkpoints;
selections retain their exact input association as well as output and rest.

`Selection.Box()` returns the shared immutable finished value. Retain the Box
alone when resumption is no longer needed: Selection also retains its exact input
and rest. Box inspection/painting needs no preparation or execution service, while
declared borrowed font/image resources must remain valid. Native attachments
contain copied source/paint facts, never source/layout trees or checkpoints.

`content.BoxFragment(box)` returns an independent wrapper for inspecting a native
attachment; manual parents return nil, so inspect their `Children()` or use
`layout.WalkBox`. Detached `content.Box` handles have source facts but no execution
authority. Join them to original inputs with `SourceIdentity()`, not raw handle
equality. There is no obsolete `Selection.Fragment` alias.

`*extension.Error` supplies `Op`, the source `Root` when available, and the original
cause through `Unwrap`. Use `errors.Is` for extension validation/lifecycle errors,
`context.Canceled`, `layout.ErrFitLimit`, or `content.ErrFitInterrupted`, and
`errors.As` for preparation and backend diagnostics. Failures publish no
provisional best, advance no input and leave earlier selections reusable.

The package uses the existing preparation and fitting profiles. Parent-selection
composition, frame editing, broader source-document hooks and Starlark bindings remain proposals in the
[design discussion](../doc/EXTENSION_API.md).

<a id="custom-block-flow"></a>
## Custom block flow

`NewBoxContent` admits a finished Box at its fixed size. `NewContainerContent`
admits a responsive formatter and preserves its ordered logical input scopes.
Both return the same `Content` type. `BlockOptions` supplies copied outer CSS and
paint; nil Style selects auto width and zero edges. Formatting receives the resolved
interior width and must return that allocation width. Existing inner styles and
margins stay inside the containment boundary. No HTML node is fabricated.

```go
panel, err := extension.NewContainerContent(container, extension.BlockOptions{})
if err != nil { return err }
trial, err := execution.Fill(ctx, panel, extension.FillRequest{
    Width: 240, Height: 120, Policy: extension.MostProgress,
})
if err != nil { return err }
if trial.Progress() {
    // trial.Box() is frozen; trial.Rest() is exact (possibly exhausted).
}
```

A custom entry is indivisible unless its finished interior explicitly declares
shallow cuts. Without a legal fitting prefix, width, height or descendant bounds
return unchanged Content. Completion of a zero-height entry still advances.
`Execution.Layout` retains a complete result even when it overflows; it does not
certify fit. These methods also accept native Content through compatible configured
LayoutServices. Fixed Content can use LayoutService directly; responsive Content
requires an executor with the bound capability. `Content.Info().Block` identifies
custom input; its Root/Preparation fields remain absent. Items preserves the
formatter's logical children; fixed finished Boxes are leaves.

The host can bridge the same entry into the root package without reversing the
module dependencies:

```go
entry, err := panel.FlowBlock()
if err != nil { return err }
queue := registers.Register[content.Block]{}.Append(entry)
flow, err := pagelayout.NewBlockFlow(queue)
if err != nil { return err }
choice, err := pagelayout.FillBlockFlow(ctx, flow, content.BlockRequest{
    Width: 240, Height: 120,
}, execution)
if err != nil { return err }
if choice.Progress() {
    next, err := choice.Accept(flow)
    if err != nil { return err }
    _ = next // retain this version only after the host accepts the trial
}
```

Core fits FIFO prefixes, possibly ending inside a declared vertical assembly,
with prior entries, adjoining outer margins and wrapper edges included.
`Progress()` includes partial and zero-height units; `Count()` counts only fully
consumed entries. Accept keeps an exact partial remainder at the queue head. Rejection changes no register; acceptance checks the
exact input version. Applying a selection to an advanced version fails. Branching
again from the original persistent state remains legal. Keep only the Box when
resumption authority is no longer needed; painting calls no execution service.

This bounded bridge does not change source-document `Pagination`, span activation,
search or dynamic templates. To admit native Content, either give it to a custom
formatter or explicitly finish it and use `NewBoxContent`. Original native
paragraph/block fragmentation remains available through its existing Content path.
New custom blocks exclude inline, positioned, table and list-marker ancestry.
Placeholders and repeated headers remain future work.
See the [acceptance tests](../block_flow_test.go) and
[retained proof](testdata/proof/custom-flow.svg).

## Declare shallow vertical breaks

Ordinary `VBox` remains indivisible. Declare immediate-child cuts explicitly on a
finished, nonempty vertical assembly whose outer Box has no native payload or
baseline:

```go
stack, err := extension.VBox(a, b, c) // completed child Boxes
if err != nil { return err }
stack, err = extension.WithVerticalBreaks(stack)
if err != nil { return err }
input, err := extension.NewBoxContent(stack, extension.BlockOptions{})
if err != nil { return err }
first, err := execution.Fill(ctx, input, extension.FillRequest{
    Width: 200, Height: 55, Policy: extension.MostProgress,
})
if err != nil { return err }
// Carry first.Rest() to the next region. No guessed child index is needed.
```

With content-bearing children of heights 20, 30 and 40, a 55px budget permits
50px and 20px prefixes; Fill selects 50px after exhaustive enumeration. Nesting
`VBox(VBox(a, b), c)` keeps `(a, b)` intact, even if that inner assembly is also
annotated. A formatter can return an annotated assembly of its completed child
inputs. Its fixed remainder resumes without that formatter or preparation service.

Standalone childless empty Boxes are spacers. Neither boundary next to a spacer
is admitted; spacers are never trimmed or discarded. Nesting and retained child
geometry stay intact. All fragments retain the original interior width. A wider
region changes only the outer CSS wrapper; a narrower one can yield no-fit.
Top CSS edges appear only on the first fragment and bottom edges only on the last.

For exhaustive engine-facing alternatives use `content.EnumerateBlocks` or
`pagelayout.EnumerateBlockFlow`; both preserve Exhausted/Stopped/Failed. Low-level
`layout.SplitCuts` returns opaque handles for `SplitAt` and `EnumerateSplits`.
Cuts are exact-input qualified: stale/foreign handles fail. No arbitrary prefix
and remainder pair can be submitted. Complete alternatives have no remainder.
No selecting API publishes a provisional best after interruption or failure.

See the [three-region acceptance tests](../block_split_test.go) and the
[retained split proof](testdata/proof/split-flow.svg). Repeated table headers use
the explicit capability below; penalties and spacer disposal remain deferred.

## Extract and fill a block item

`Item.Content()` returns exactly the available material of a `BlockItem`, including
a continued child. The result is the same `Content` type used for whole material:

```go
child, err := items[0].Content()
if err != nil {
    return err
}
choice, err := service.Fill(ctx, child, extension.FillRequest{
    Width: 180, Height: 240, Policy: extension.MostProgress,
})
if err != nil {
    return err
}
if choice.Progress() {
    childRest := choice.Rest()
    fmt.Println("child exhausted:", childRest.Empty())
}
```

An extracted `B` from the remaining sequence `B continued, C whole` begins at
exactly `B`'s accepted cut. Filling it stops at `B`'s own end, however much room
the receiver offers. A partial result retains an exact remainder bounded to `B`.
The original parent still contains `B`'s suffix and `C`; neither extraction nor
individual filling advances it. Recursive block extraction works through
`child.Items()` and through items of a child's remainder.

Each extraction has an independent execution scope. Copies and successive
remainders keep that scope, so trying a fresh whole subtree or another extraction
with the same source box cannot replace an earlier remainder's fitter. The view
retains its exact parent association for future composition. Checkpoints and
scope boundaries remain private to the extension API.

Geometry is relative to the child's own receiver. Its source styling remains
unchanged, used widths resolve at the new allocation, and ancestor decoration is
excluded. Consumed top margins/padding/borders stay consumed; side edges continue
and bottom edges accompany the child's final material. Margins follow standalone
fitting rules. Exact discretionary carry and accepted atomic interiors survive;
unconsumed atomic interiors can resolve at a new width.

Extraction performs no backend work and remains available after execution closes.
An item from service-independent whole content remains service-independent until
filled. Every extracted child of a service-bound parent inherits its service
qualification, including untouched later siblings. Actual filling requires that
live service and its matching preparation session.

Invalid items return `ErrInvalidContent` and invalid content. Parent composition
is not implemented. See the [executable examples](example_test.go) for independent
child completion and an unchanged parent remainder.

## Extract and fill a paragraph item

The same `Item.Content()` method accepts `ParagraphItem`, including a continued
paragraph. A block with inline material exposes one such item through `Items()`.
Extract it and use `LayoutService.Fill` exactly as for a block. Partial fills retain
the exact paragraph checkpoint; they do not reconstruct it from a text offset.
Completion stops at the paragraph's end and leaves the parent unchanged.

`Content.Info().Root` and the detached native `BoxFragment` root share the original
paragraph group's `SourceIdentity`. Its `SelectedRoot().Paragraph()` exposes the selected
occurrence, retaining the original source `Group` and `Owner`. Paragraph content
is a leaf: `Items()` returns no children even when material remains. Use `Empty()`
to test exhaustion. An empty prepared paragraph is still available until filled;
its completion can make progress at zero height.

The receiving width is the line measure. The owner's width, margins, padding,
borders and paint are excluded from paragraph output. Its source typography and
inline styles remain unchanged. The paragraph starts at the receiver origin;
selected atomic roots use receiver-relative geometry, with their own interiors
and decoration preserved. The fitted extent includes the offered line width and
selected physical bounds. Used values supplied to the backend include a private
undecorated source-owner context, which is absent from published used values and
geometry. No source owner is fabricated or restyled.

Manual discretionary carry and accepted atomic interiors survive extraction and
further partial fills. Unconsumed atomics can resolve at new widths. Extraction
calls no backend, requires no live session, and follows the same scope, service
qualification and lifetime rules as block extraction. `NewContent` remains the
factory for whole block subtrees; obtain paragraph content through its item.

## Repeated table headers

First select and completely lay out the native table scope. The content loader's
[bounded profile](../content/README.md#native-tables-and-repeated-headers) applies.
`content.BoxTable(finishedTable)` inspects its immutable header, rows, columns and
spacing. `NewTableContent` explicitly enables repetition on this finished geometry:

```go
key, err := layout.NewCapability("report table")
if err != nil { return err }
table, err := extension.NewTableContent(finishedTable, extension.TableBreakSpec{
    Capability: key,
    // Groups: []int{2, 1, 2}, // optional whole groups for five body rows
})
if err != nil { return err }
execution, err := extension.NewExecution(extension.ExecutionConfig{
    Fragmenters: []extension.FragmenterBinding{{
        Capability: key,
        Callback: extension.FragmenterFunc(func(ctx context.Context,
            q layout.SplitRequest, yield func(layout.SplitAlternative) bool,
        ) (layout.FitEnumeration, error) {
            return layout.EnumerateSplits(ctx, q, yield)
        }),
    }},
})
if err != nil { return err }
defer execution.Close()
selected, err := execution.Fill(ctx, table, extension.FillRequest{
    Width: 220, Height: 160, Policy: extension.MostProgress,
})
if err != nil { return err }
// Retain selected.Box(); carry selected.Rest() to the next receiver.
```

The callback receives only the exact finished input and usable local budget. It
can inspect `q.Box.Sequence()` (Prefix, Units, GroupSizes and Tracks), then use
`SplitCuts`/`SplitAt` or `EnumerateSplits` to enumerate checked alternatives. Core
requires every declared fitting choice, including shorter prefixes, before accepting
exhaustion. Missing/foreign/duplicate results, errors and interruption cannot
publish a provisional selected result. Grouping is declared when constructing
Content, not reconstructed from offsets during resumption.

For the native flow API, obtain `table.FlowBlock()`, put it in `BlockFlow`, and pass
`content.BlockRequest{Width: w, Height: h, Fragments: execution}` to
`FillBlockFlow` or `EnumerateBlockFlow`. Accept only a result for the exact input
flow version. Direct and flow filling share the same selection and remainder.

A header plus five rows can split into header+3, then header+1, then header+1.
Every fragment counts header height, spacing and decoration. Only data rows advance;
a header alone is not progress. The initial table and all continuations retain the
same column widths and completed cell layouts. Wider receivers do not reflow them;
a narrower receiver can return no-fit. The header Box subtree is shared, with new
presentation occurrences. Sequence-bound permission prevents duplicate logical
consumption, and headers with owning events are rejected. Plain tables remain
indivisible. No header-only table, span, collapsed border or cell splitting is
added by this capability.

Preparation/layout can close before splitting; a fresh execution with the same
capability can resume exact fixed remainders. Boxes retain no callbacks and paint
after all execution closes. Source-document Pagination/activation/search remains
a separate integration. See the [direct/flow tests](table_test.go),
[real-font test](../paint/typography/table_test.go) and
[inspected proof](testdata/proof/table-fragments.svg).
