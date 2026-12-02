# extension

Use `extension` to fill prepared content into finite receivers while retaining
exact, reusable remainders. Whole material and remaining material both use
`Content`. A `Selection` couples a frozen `content.FitFragment` with the exact
unconsumed `Content`.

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

The service owns a lazy fitter cache for its preparation. It borrows the session
and backend, and copies their public preparation/session wrappers. `Close` drops
the cache and borrowed references; it never closes the session or backend. The
host closes the preparation session separately. Copies of `LayoutService` share
closure. Serialize all use, including closure, with other uses of shared services.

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
        // Inspect or retain second.Fragment().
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

| Outcome | `Fragment()` | `Rest()` | `Progress()` |
| --- | --- | --- | --- |
| Prefix fits | Frozen prefix | Exact suffix | true |
| All remaining material fits | Frozen result, possibly zero-height | Valid exhausted content | true |
| No progress fits | nil | Unchanged input | false |
| Input already exhausted | nil | Unchanged exhausted input | false |
| Error or interrupted enumeration | nil | Invalid content | false |

Errors return an invalid `Selection`. Successful selections always have valid
rest; completion is `selection.Rest().Empty()`. Invalid zero `Content` is distinct
from exhausted content and reports `Empty() == false`. Check `Progress()` before
using a selection as placed material. Logical progress at zero height does not
by itself establish a valid page in the root pagination package.

Whole content can be used by any service for the same preparation. A
service-produced remainder, including an exhausted value, belongs to its
originating service. All requests check validity, dimensions, policy, cancellation
and execution availability, even for exhausted input. Closing the service or its
borrowed preparation session prevents further filling. A fresh service cannot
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

Item inspection does not extract executable child content. There is no
`Item.Content()` method yet. Calling `NewContent(prepared, info.Box)` for a block
explicitly requests the original whole subtree and can replay consumed material;
it is not a way to resume the inspected item.

`Content.Info()` returns the original root and opaque preparation identity.
Different suffixes share that source information; it does not describe the shape
of their remaining material. Content values and selections retain no mutable
service, session or backend. Remainders privately retain immutable checkpoints;
selections retain their exact input association as well as output and rest.

`Selection.Fragment()` returns an independent handle. Geometry, used values,
containers and paragraph output are available through the existing copied
`content.FitFragment` accessors. Retain the fragment alone when resumption is no
longer needed. It contains no checkpoints or execution resources and remains
inspectable after both service and preparation closure, while borrowed rendering
resources such as fonts remain valid.

`*extension.Error` supplies `Op`, the source `Root` when available, and the original
cause through `Unwrap`. Use `errors.Is` for extension validation/lifecycle errors,
`context.Canceled`, `layout.ErrFitLimit`, or `content.ErrFitInterrupted`, and
`errors.As` for preparation and backend diagnostics. Failures publish no
provisional best, advance no input and leave earlier selections reusable.

The package uses the existing preparation and fitting profiles. Child extraction
and individual child layout, composition, frame editing, CSS extension hooks and
Starlark bindings remain separate proposals in the
[design discussion](../doc/EXTENSION_API.md).
