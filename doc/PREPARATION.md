# Preparation, measurement and fitting

Preparation turns normalized inline groups into reusable paragraph material
without fixing widths, atomic interiors or line breaks. `content.Prepare`,
`content.PrepareText` and `content.PrepareGroup` publish an immutable `PreparedSnapshot` and a separate
`PreparationSession`.
The optional `preparation/typography` backend connects this neutral protocol to
font and paragraph services. See its [usage guide](../preparation/typography/README.md).

![Preparation and execution](diagrams/preparation-pipeline.svg)

[Graphviz source](diagrams/preparation-pipeline.dot)

## Choose an operation

| Question | Native operation | Result |
| --- | --- | --- |
| How wide is the available material? | `MeasureIntrinsic` | Border-box width contributions without final placements. |
| What does the whole subtree look like at a width? | `Layout` | Used geometry and frozen paragraphs, including possible overflow. |
| Which prefixes can occupy a finite rectangle? | `Fit` or fitting enumeration | Alternatives with geometry, coverage and exact checkpoints. |
| Which alternative belongs on this page? | [`PageAttempt`](SHIPOUT.md#one-page-attempt) | One page candidate or an explicit outcome. |

For direct execution with the typography adapter, compare the executable
[layout](../preparation/typography/example_test.go) and
[finite fitting](../preparation/typography/fit_example_test.go) examples.

## From normalized trees to groups

Content loading retains original source styles and builds private unsized box
trees. Pure `layout.InlineGroups` enumeration identifies each normalized group,
its block owner and enclosing atomic. Preparation consumes detached group input;
measurement, whole-tree layout and finite-height fitting reuse the same prepared
handles under receiving constraints.

### Paragraphs supplied to a document

[`ResolveStructure`](CONTENT-LOADING.md#structured-paragraph-bindings)
adds a distinct owner, inline group and text leaf for each paragraph
before preparation. The host remains a single block in the main branch.
For A, a four-paragraph warning and B, `content.Prepare` preflights six
groups once and prepares six handles in reading order. Neither a keep
nor the wrapper adds a group. A width trial reuses these handles.

| Coordinate | Embedded paragraph | Standalone `NewGeneratedGroup` |
| --- | --- | --- |
| `GroupInfo.Source` and `BoxInfo.Context` | Original HTML host | Empty |
| `BoxInfo.Source` on generated descendants and `TextSourceSpan.Source` | Empty | Empty |
| `Generated` | Declared origin for this occurrence | Declared origin for this occurrence |
| `TextSourceSpan.Range` | Original supplied string for this paragraph | Original supplied string across all runs |

Use the qualified group and owner for identity. `GeneratedOrigin.Name` can
repeat and its optional `Template` is descriptive. A `PreparationError`
can report both the host path and the supplied origin. If `HasRange` is
true for supplied text, slice the original string before whitespace
processing. The [typography regression](../content/structure_bridge_test.go)
checks a multibyte word after collapsed spaces.

An independently prepared copy of an eligible embedded paragraph keeps
its source identity. The independent session does not convert it to a
standalone source eligible for [responsive declarations](../content/container.go).

The register payload remains `content.Box` throughout. Preparation does not turn
a box into a mutable prepared node or replace a register version. This preserves
the CSS core's functional ownership: each execution owns fresh scratch, used
values and result collectors, while source trees and prepared input remain
reusable.

## Detached group input

Extraction visits the residual tree first, then named branches in global source
order. A `GroupInput` retains qualified group/owner identities, owner defaults,
processed text, style/paint/policy spans, isolate scopes, source maps, atomic
occurrences and source events. Public accessors return independent copies;
backend callbacks never receive mutable source trees.

[Whitespace processing](WHITESPACE.md) uses `text.PrepareInline` for normal
and preformatted text, including four-space tab expansion. All processed
ranges use UTF-8 bytes. A collapsed whitespace byte takes style, paint, policy
and isolate ownership from its first contributing source byte; source maps
retain every contributor. Omitted bytes remain represented in source mappings.
Processed policy spans exclude atomics and omitted bytes.

An inline atomic marker has atomic occurrence provenance, not invented text-node
bytes. Authored U+FFFC remains text. Atomic interiors have their own groups and
are measured/laid out separately. Empty groups retain the block owner's defaults
for their strut. Group ownership never comes from an arbitrary first run.

[`content.NewGeneratedGroup`](../content/README.md#author-a-paragraph-with-multiple-styles)
builds the same input from a named UTF-8 string and resolved runs, without
calling a backend. The paragraph has a fresh source scope and one text box
per run. Each box addresses the original string in absolute byte offsets.
No DOM identity is assigned. All runs share the owner's whitespace scope
and pass together through the same processing and source mapping as HTML.
Admission can therefore reconstruct the original group independently of the
caller's slices.

[`GroupFromStyledText`](../preparation/typography/README.md#author-a-paragraph-with-styledtext)
reads the original UTF-8 bytes and style runs from `styled.Text.StyleRanges`.
It converts the explicit owner and every run before passing the complete
paragraph to `content.NewGeneratedGroup`. Missing or unsupported run styles
produce a `PreparationError` at the original byte range. Empty text uses
the owner alone.

The [style converter](../preparation/typography/generated_style.go)
maps each `typography/style.Style` to a generated text style.
It preserves the exact em size through big points, sets normal line height
and disables hyphenation. Flat runs allow LTR or RTL with normal bidi policy.
The [shared style checks](../internal/generatedstyle/style.go) parse the
foreground from the authored color. Callers supplying a neutral style directly
must provide the matching foreground. On the way to shaping, the
[forward mapping](../preparation/typography/input.go) keeps color in
`GroupInput.Paint` so glyphs can share shaping across a color change.

Source events remain out of band. Source decoded bytes, processed paragraph
bytes, atomic occurrences and structural boundaries are not interchangeable.
Fitting maps cluster coverage and consumed controls back to these records.
A preserved LF can carry an event on a glyphless line. Advancing a logical
byte coordinate alone cannot establish placement.

## Neutral preparation protocol

`content.Prepare` extracts and validates the whole document.
[`content.PrepareGroup`](../content/README.md#prepare-one-supplied-paragraph)
checks one supplied input against its original source with `AdmitGroup`.
The paragraph must be its owner's only child. `content.PrepareText` creates
a single-style generated group and prepares its full source directly.
All three paths use the same driver.

1. Finish validation of the requested scope before invoking the backend.
2. Call `Preflight` once with independent copies. It admits policy and
   services without font, coverage, scale, stream, shaping or layout work.
3. Call `Preparer.PrepareGroup` eagerly with a fresh copy per group. Each
   result must match the qualified group and owner and return an exclusively
   owned `GroupHandle`.
4. Publish both snapshot and session only after every group succeeds.

A failure publishes neither object. Completed handles release in reverse order;
cleanup continues after errors and preserves both original and cleanup causes.
`PreparationError` reports stage, qualified handles and source/range where known.
There is no default backend or fallback that silently changes authored policy.

Each successful pair has a distinct opaque `PreparationID`. Snapshot `Groups` and `Input`
return copied metadata. Whole-document coverage includes every source box.
Single-group coverage is explicit and limited to the exact group and owner.
Only a fully prepared HTML source exposes a `Document()` for pagination.
`PreparationSession.WithGroup` checks the pair, group and owner before borrowing
a backend handle for one callback. The callback must not retain or release it.
Typed execution results stay with the backend or caller.

## Session ownership and lifetime

Serialize execution and shared services, including `Close`. Reentrant access
fails. Copies of a session wrapper share one lifecycle. `Close` is idempotent,
drops owned handles even when cleanup fails and returns the same error on
repetition. The session never closes borrowed fonts, resolvers or other services.

Foreign source/preparation handles and closed/busy sessions fail before backend
execution. No readiness flag or session pointer belongs in `content.Box`.
Retained source handles and immutable results may outlive preparation. Rendering
still requires their borrowed font resources to remain valid.

## Typography services and admitted policy

[`typography.New`](../preparation/typography/bridge.go) requires an explicit
`glyphing.StyleMapper` and a factory returning a fresh shaping stream. Groups
can use uniform `hyphens: none` or `hyphens: manual`. Manual hyphenation
requires an explicit-marker hyphenator even when no marker is present.
Mixed and automatic policies fail preflight with source ranges. Omitted
bytes and atomic placeholders do not create mixed policy.

The bridge resolves owner typography separately, retains paint independently
and passes the styles returned by `ItemizeInline` unchanged to paragraph
preparation. Base encoding and shaping occur once per group. Manual replacement
alternatives can involve lazy discovery or shaping during execution. Multiple
eligible splits inside a single text box can exceed intrinsic measurement's
supported profile.

The bidi callback can represent only one open and one close at a byte offset.
Coincident nested boundaries fail preflight instead of changing text or narrowing
the loader's accepted source profile. Positive fonts, normal/pre whitespace and normal
line height remain required. There is no installed-font discovery or network
access in this backend.

### Unit conversions

The DOM and paragraph engine have different design units (DU).
Source absolute lengths use `DU.CSSPixels()`. At the typography boundary
`khipu/dimen.FromCSSPixels` and `FromPoints` perform checked conversions.

| Quantity | Rounding into paragraph units |
| --- | --- |
| Physical primitives, signed margins and complete-layout width | Nearest |
| Available finite-fit width | Floor |
| Intrinsic and first-line minima and incoming atomic border bounds | Ceil |

The core rounds available widths inward and intrinsic contributions outward.
A pending inside marker's CSS width plus gap is an outward-rounded minimum
for both intrinsic bounds. Its advance is already present in the leading
box. A consumed marker contributes no suffix minimum. Actual sub-unit
overflow remains a failure. [Conversion tests](../preparation/typography/conversion_test.go)
exercise the wrapped causes and source locations.

## Intrinsic measurement

`typography.MeasureIntrinsic` uses the matching snapshot/session pair for a
covered block container's CSS-pixel border-box width bounds, excluding its own
margins. Definite width includes padding and borders; auto width recurses through
the CSS core's intrinsic pass with fresh scratch and no used geometry.

`content.MeasureIntrinsic` reserves the session through traversal and exposes
qualified group handles plus borrowed value views for edges and atomics. Missing
groups never trigger re-preparation. The bridge adds horizontal atomic margins
once to border bounds, checks signed sums and rounding, and calls the retained
paragraph. Widths are not cached solely by group identity: percentage contexts
and changed atomic requests remain inputs. Unknown auto percentage dependencies
and unsupported manual alternatives return errors without poisoning the session
or older results.

## Whole-tree layout

`typography.Layout` produces a complete independent subtree at a requested width.
`content.Layout` validates subtree coverage before core or service work, reserves
the matching session and keeps normalized trees private. ResolveUsedValues and
FlowLayout share prepared measurement/layout handles but use fresh invocation
tracking, used values and collectors.

Atomic interiors are completed before outer paragraph delegation. The core's
RealizedAtomic values contain invocation-specific border sizes; signed margins
and physical dimensions convert exactly once. Paragraph layout uses explicit
`FirstFit`, CSS normal line height and bottom-margin-edge atomics.
Ordinary normal paragraphs have zero side skips. [Preformatted alignment](WHITESPACE.md)
and [cell alignment](CONTENT-LOADING.md#native-tables) use their respective
paragraph policies.

Publication includes CSS geometry, frozen paragraphs and copied source/paint
records only after full success. Failed layout returns nil; previous output,
source and bank versions remain usable. Accessors copy mutable envelopes, maps
and slices. Immutable VLists/FrozenKhipus can share stable borrowed font resources
without retaining session or trial workspace.

## Finite-height fitting

![Core and typography fitting responsibilities](diagrams/preparation-interactions.svg)

[Graphviz source](diagrams/preparation-interactions.dot)

A reusable `content.Fitter` binds a covered root to preparation identity and the
core structural program. Its opaque continuation is the only authority to
resume; logical source positions are for inspection and comparison. Fitter
identity is distinct even for two fitters over the same root.

Embedded groups use the document's normalization boundaries. Only
standalone sources need the fitter's own boundary fallback. A
[keep](../../css-box-layout/doc/Fitting.md#paragraph-keeps) restricts
stops and emitted alternatives without hiding children. An inspection
can identify a kept owner even when `BoundaryAt` rejects its opening as
a stop inside the range. The [position tests](../content/structure_positions_test.go)
also check child projection after resuming inside a later paragraph.

[`content.Fit`](../content/fit.go) returns the complete set of admissible
alternatives or an error. Cancellation or an interrupted backend produces
no partial list. A valid request can yield no progressing choice.
`typography.Fit` requires explicit `paragraph.FirstFit` and exposes typed
paragraph output. The neutral paginator uses `typography.FittingAdapter()`.

| Request or result | Interpretation |
| --- | --- |
| `Continuation` | Zero starts at the fitted root. Resume with the exact returned value on that fitter. |
| `Stop` and `StopReached()` | An optional structural boundary can end a trial before root exhaustion. A text offset alone cannot define a stop. |
| `IncludeEmpty` | Permits an unchanged choice. Check `Progress()` even if height is zero. |
| `Complete()` on the alternative | All material in this scope has been consumed. |
| `Complete` on the request | Complete the available scope at a width, retaining finite overflow. Height, stop, empty-choice and deferred-bound options must be zero. |
| `MaxSteps` | Optional cap on core traversal. Zero removes this cap. |

Already consumed atomic interiors remain frozen. Unconsumed interiors may be realized at a new receiver width.
Manual discretionary carry preserves the exact shaped right side; a processed
byte offset cannot reconstruct that state.

Fragments retain geometry, source coverage, paragraph facts, placed events and
paint edges. Top edges belong to the first fragment, bottom edges to the last,
and side edges to every fragment. Whole children keep their own edges. Closing
edges must fit with the final content. Core composition can defer vertical bounds
for an intermediate fragment, but publication requires a checked fitting result.
[`content.ComposeFragments`](../content/compose.go) places distinct roots from
the same source snapshot in a receiver. It reuses frozen interiors and applies
sibling margin rules once. An intermediate trailing margin can collapse with
the next root. With `DeferVerticalBounds` the caller must check the final
`FrameComposition.Fits` before accepting material. No margins collapse across
receivers. [Pagination](SHIPOUT.md) selects among these arrangements.

## Validation and open extensions

[Preparation fixtures](../content/testdata/preparation/README.md) pin processed
text, source maps, atomic relationships and policy outcomes. Backend tests check
whole-document preflight, service counts, reverse cleanup, identity checks,
reentrancy, failure/retry and independent output. The
[two-width real-font proof](../preparation/typography/testdata/README.md) and
[pagination proofs](../testdata/pagination/README.md#real-font-document-proofs)
use explicitly loaded pinned fonts, never installed fonts or a network source.
Weak-reference checks distinguish retained output/font resources from released
execution handles, factories, streams and rejected alternatives.

The [whitespace reference](WHITESPACE.md) covers mixed scopes, blank-line
events, overflow and composition. Additional text policies and concurrent
execution require explicit backend support. Immutable metadata permits
inspection independently of the serialized session.

```sh
go test ./content ./preparation/typography
```
