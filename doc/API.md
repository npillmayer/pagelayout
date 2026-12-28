# Extension API design

The extension API lets application code try several placements of the same
prepared material and keep one result. A trial leaves its input reusable. Its
result separates **what to paint** from **where to resume**. A formatter can
arrange children without gaining authority to advance a page register.

For a section that already contains paragraphs, a producer can
[group the authored blocks](#authored-paragraphs-in-document-flow) and
keep a generated heading with the first one. A formatter can instead
[arrange the original blocks](#authored-arrangements-in-document-flow)
as a single unit at each trial width.
For an empty block at a particular place in HTML, choose
[fixed geometry](#fixed-boxes-in-document-flow), a
[responsive interior](#responsive-boxes-in-document-flow) that stays
together or [paragraphs that can span frames](#structured-paragraphs-in-document-flow). The
[composition guide](../../tyse-api/compose/README.md) and
[block flow guide](../../tyse-api/flow/README.md) cover caller-managed regions.
[Open design questions](#open-design-questions) describe capabilities outside
the current Go API.

## Current package dependencies

Both packages in `tyse-api` use `pagelayout/content` and
`css-box-layout/layout`. The `flow` package also uses `css-box-layout/registers`.
Each arrow shows a direct production import among the packages shown. Green
arrows originate in the two extension packages.

![Extension, pagination, painting and typography share content and core geometry](diagrams/api-dependencies.svg)

[Graphviz source](diagrams/api-dependencies.dot)

| Package | Contract at the extension boundary |
| --- | --- |
| `css-box-layout/layout` | Builds generated paragraph descendants and enforces keeps for authored and generated paragraphs. Owns geometry, immutable finished boxes, composition, capabilities, cuts and neutral container and fragmentation interfaces. |
| [`content`](../content/) | Checks empty-host bindings during loading, prepares headings alongside the document and validates sequences and arrangements after preparation. Lends child access during a fit and connects core boxes to source identity, coverage, paint and retained paragraph payloads. |
| [`tyse-api/compose`](../../tyse-api/compose/) | Builds paragraph groups, presents scoped Go services, checks associations and binds application callbacks for a run. |
| [`tyse-api/flow`](../../tyse-api/flow/) | Tries and accepts prefixes of an independent queue of `content.Block` entries. |
| [`preparation/typography`](../preparation/typography/) | Supplies implementations of the paragraph services through `content` interfaces. Concrete typography and khipu stay on this side of the interface. |
| [`pagelayout`](../state.go) | Owns source pagination, registers of `content.Box` entries and frame trials against `template` catalogs. |
| [`paint`](../paint/) and [`paint/typography`](../paint/typography/) | Traverse frozen output. The typography bridge interprets retained paragraphs and submits glyphs. |

**Runtime calls can go in the opposite direction.** The application supplies
[`*compose.Execution`](../../tyse-api/compose/execution.go) through interfaces owned
by the engines. Neither engine imports `tyse-api`. The host chooses
the concrete backends, bindings and lifetime of external resources.

| Engine interface | Entry points on the injected execution | What crosses the boundary |
| --- | --- | --- |
| [`content.ProducerExecutor`](../content/extension.go) | `ProduceContent` | `content.PreparedInput` qualifies a prepared snapshot, root and exact available continuation. |
| `layout.ContainerExecutor` | `MeasureContainer` and `ComposeContainer` | Capability and containing geometry in, intrinsic widths or a finished Box out. |
| [`content.ArrangementExecutor`](../content/arrangement_fit.go) | `MeasureArrangement` and `ComposeArrangement` | Also supplies a temporary view of the authored children under the parent fitter's reservation. |
| `layout.FragmenterExecutor` | [`EnumerateFragments`](../../tyse-api/compose/fragmentation.go) | Capability, finished input, local budget and checked split alternatives. |

`content.NewPreparedInput` checks the native association without advancing it.
Private fitter state, DOM nodes, callback registries and mutable session handles
stay with their owners. Formatting has no dependency on script bindings or a
rendering service.

## Content and boxes

A prepared paragraph already has resolved source styles, font choices and reusable
base shaping. The receiver supplies geometry. Line breaks and page positions
remain undecided. Manual discretionary alternatives can require lazy shaping.
Assembly and painting of a finished result never run shaping or layout.

| Value | Meaning | What a copy preserves |
| --- | --- | --- |
| `content.Box` | A source box in a particular snapshot and normalized tree | Qualified identity. A local numeric box ID alone is insufficient. |
| [`compose.Content`](../../tyse-api/compose/content.go) | Whole prepared material, an available suffix, an exhausted scope, a custom block or a scoped sequence declaration | Source, preparation and scope associations, including any exact checkpoint or ordered leaves. |
| [`content.PreparedInterior`](../content/interior.go) | One checked host with a paragraph sequence or an indivisible arrangement of its original child blocks | Preparation and source identity, plus sequence constraints or the arrangement capability. No callback or session. |
| [`compose.Item`](../../tyse-api/compose/items.go) | One remaining immediate child | Exact parent value, kind and original ordinal. |
| `compose.Selection` | One completed trial | Exact input, progress, output and `Rest()`. |
| `compose.Box` | Finished, immutable geometry with optional retained output | A `layout.Box` with local placements, paint and coverage. It carries no authority to resume. |
| `content.SelectedBox` | A structural occurrence in a selected native fragment | Inspection of the selected structure, including retained paragraph facts. |

`NewContent` admits a covered normal-flow block. Construction needs no live
session and consumes nothing. A zero Content is invalid and reports
`Empty() == false`. A valid whole block with no visible text can still owe
an opening, an event or a closing edge. Only logical exhaustion makes
`Empty()` true. The same distinction applies to a paragraph with no child items.

### Exact scopes and remainders

Suppose a parent has immediate children A, B and C. A frame consumes A and
part of B. The parent's rest exposes B at ordinal 1 with `Continued` set and
C at ordinal 2 with `Continued` clear. A cut between two grandchildren of B
still continues B. Starting the parent alone does not start C.

- `Content.Items` reads the normalized structure without a backend call.
  A `BlockItem` can be an anonymous wrapper. A `ParagraphItem` covers one
  inline group, including its runs and atomic objects. The paragraph is a leaf.
  Returned slices and inspection facts are copies. `ItemInfo.Box` describes
  the original source, even on a suffix.
- `Item.Content` projects exactly the available child. Filling the extracted
  B stops at B's end. It cannot consume C or advance the parent. Constructing
  fresh Content from the source box would instead replay the whole B.
- `PreparedSnapshot.Children`, `BlockChild` and `ParagraphChild` inspect and
  project core traversal state. `NewFitterFrom` binds a retained program to its
  matching preparation. Separate extractions have independent scope identities.
  The service keeps their fitters separate even for identical source roots.
- A continued block keeps pending edges, inherited source font context,
  discretionary carry and already selected atomic interiors. Unconsumed
  interiors can resolve at another width. The child has its own receiver,
  excluding ancestor decoration. Top edges occur on the first fragment, side
  edges throughout and bottom edges on completion. Margins do not collapse
  across receivers.
- An extracted paragraph uses the offered line measure and keeps inline styles
  and selected objects. The owner's width, margins, padding, borders and
  background stay outside it.

A logical endpoint compares progress. Equal positions can hide different
discretionary choices. Consuming a leading marker can advance a step at byte
offset zero. Only the exact returned continuation can resume a trial.

### Supplied paragraphs and identity

[Supplied text](../../tyse-api/compose/text.go) enters the same preparation boundary as
source text. A text service owns its independent preparations. Paragraphs
supplied during loading use the document session.

| Input | Admission and identity |
| --- | --- |
| [`content.NewStructure`](#structured-paragraphs-in-document-flow) | Ordered, unprepared paragraphs with optional keeps. Each resolver match creates distinct document occurrences. |
| [`content.PrepareWithPrefixes`](../content/README.md#prepare-a-paragraph-for-an-authored-section) | One generated paragraph per declared authored host. Each prefix has an independent source scope and shares the document session. |
| `PrepareText` | Literal UTF-8 string, resolved `textstyle.Style` and `GeneratedOrigin` with a nonblank name and optional template association. A fresh generated identity has no invented HTML ranges. Markup, U+FFFC and placeholders are literal text. |
| `content.NewGeneratedGroup` | A fresh paragraph with owner defaults or explicit nonempty, contiguous, UTF-8-aligned byte runs covering the original string. Runs agree with the owner on direction, bidi, whitespace and hyphenation. |
| `preparation/typography.GroupFromStyledText` | Converts concrete typography styles and a supplied owner, including for empty input. Keeps paint separate. The supported mapping uses normal bidi and line height and disabled hyphenation. |
| `PrepareGroup` | Reuses a whole, unmodified `content.GroupInput`. It preserves original source or generated identity, mixed styles and paint while creating a fresh preparation. The original session can be closed. |

The resolved text profile admits matching color and foreground, normal line
height, normal or preformatted whitespace, LTR or RTL, normal or isolate bidi,
and none or manual hyphenation with explicit services. Normalization preserves
the contributors to a collapsed space and the original byte of a four-space
preformatted tab. The first contributor supplies collapsed styling.

`content.AdmitGroup` checks against original extraction. Inline objects and
their interiors, list markers and owning events, including empty links, require
the original context. The supplied group must be the owner's only child
for isolated preparation. Extension extraction requires a normal-flow owner,
excluding table cells. Neutral `PrepareText` and `PrepareGroup` publish a
snapshot/session pair with no document. The generated tree includes its
source leaves, while isolated group preparation keeps just the required
owner and group. [Preparation](PREPARATION.md) defines the shared backend boundary.

## Measurement, layout and filling

Requests use finite nonnegative CSS pixels. Zero is a definite width. Width
supplies containing space. Source sizing still determines the block's used
dimensions. For a 200 px receiver with zero margins and borders, the following
border widths illustrate why a complete result can overflow.

| Authored content width | Horizontal padding | Border width |
| --- | --- | ---: |
| auto | none | 200 |
| 50% | none | 100 |
| 300 px or 150% | none | 300 |
| 100% | 10 px on each side | 220 |

[`Intrinsic`](../../tyse-api/compose/intrinsic.go) reports finite contributions with
`0 ≤ MinContent ≤ MaxContent`. Block bounds include border and padding,
exclude root margins and include child and atomic margins once. Detached
paragraphs contribute natural inline widths. The request width resolves
containing dimensions. A percentage inside an indefinite auto scope can
remain unresolved, including inside a pending atomic. That is an error.
Exact suffix measurement skips consumed children and objects and retains
pending carry. A pending marker's width and gap impose a minimum once.
Exhausted inputs measure zero after validation. Measurement neither binds
the input to a service nor guarantees fit.

[`Layout` and `Fill`](../../tyse-api/compose/layout.go) both honor source sizing.
`Layout` completes the available scope without a height cut and retains finite
overflow. `Fill` takes a finite receiver and an explicit policy. `MostProgress`
requires complete enumeration, chooses the furthest logical endpoint and retains
the first exact checkpoint at a tie. Fit checks allocation and descendant bounds.
Only authorized text can overrun its exact owner's horizontal allocation.
Structural, atomic, marker and vertical checks remain in force.

| Trial outcome | `Progress()` | `Box()` | `Rest()` |
| --- | --- | --- | --- |
| Proper fitting prefix | true | Frozen prefix | Exact suffix |
| Complete, including zero-height consumption | true | Frozen result | Valid exhausted value |
| Exhaustive no-fit | false | Invalid | Original input |
| Already exhausted | false | Invalid | Same exhausted value |
| Invalid request, unavailable execution, cancellation, work limit or backend failure | false | Invalid | Invalid |

The last row returns an error and an invalid Selection. All successful trials
return valid rest. `MaxSteps` on layout and fill limits core work, with zero
for no such cap. Intrinsic measurement has no step parameter. Interrupted
enumeration cannot publish an interim choice. `*compose.Error` records the
operation, available root and wrapped cause. Earlier results remain usable.

## Finished geometry and logical coverage

[`Box` and its geometry types](../../tyse-api/compose/box.go) alias the core values.
`Info` and `Children` return independent inspection results. A present
baseline is finite and lies in `[0, Height]`. An absent baseline has canonical
zero ordinate. A zero-size box can be valid. Invalid children, invalid
dimensions, nonfinite offsets and arithmetic overflow fail construction
with a core `BoxError` and no partial result.

`Compose` keeps the declared allocation and child order. Origins are relative
to the parent. Signed offsets, overlaps in physical space and finite overflow
are representable. `HBox` aligns tops and `VBox` aligns left edges. Packing
advances by each allocation, rounding the running sum outward, and takes the
maximum cross dimension. Neither operation infers a baseline or flattens groups.
`EmptyBox`, `HSpace`, `VSpace` and empty packs are ordinary geometry.

Native width and height come from `FitFragment.Extent`. They include positive
endpoints and root margin advances. `AllocationBounds` and `ContentBounds`
retain signed extents, including negative origins. Authorized text overflow
remains associated with its owner. A small wrapper cannot conceal an oversized
descendant. Packing applies no extra margins or sibling collapse. For example,
stacking allocations 30×26 and 38×27 gives 38×53. A second border at local
(2, 4) starts at (2, 30) in the stack. Native `content.ComposeFragments` has
separate rules for flow siblings and their margins.

### Ownership and repetition

`layout.NewRetainedBox` attaches neutral allocation and paragraph facts and
cloneable payloads. [`content.FitAlternative.Box`](../content/finished_box.go)
adapts a native selection. `BoxOutputRetainer` lets the paragraph backend
detach source associations. Frozen output keeps copied facts or immutable
storage, including consumed atomics, without retaining source trees, callbacks,
fitting checkpoints or sessions.

The adapter binds each native payload to the immutable box that owns its
allocation, child placements, paragraph bounds and text overflow permissions.
`content.ValidateBox` checks this identity even for a custom Go executor.
Moving the entire box into a new composition preserves it. Installing a
copied payload on a new box returns `content.ErrUnsupportedBox`, even if
the declared dimensions match. This keeps the geometry used for frame
containment consistent with the detached material used for painting.

Validation also checks coverage through nested attachments, including
structural edges, paragraph completion, markers and images. A placement path
identifies an occurrence within an assembly. Qualified source identity and
logical ranges determine whether two occurrences claim the same material.

- Disjoint selected prefixes and suffixes can coexist. Equal local IDs in
  independent documents are harmless. Source-less spacers can be reused.
- Preparing one original paragraph twice leaves its source identity intact.
  Two complete copies conflict even at different coordinates or zero height.
  `content.ErrOverlappingContent` and `*content.CoverageError` identify the
  conflict and path. Flow admission checks lower-level assemblies again.
- Repeating a table header requires permission for the exact fragment sequence.
  Repeated presentation confers no extra source consumption or ownership events.

`content.BoxFragment` exposes a detached native attachment. A manual parent has
none. Its children remain inspectable through `layout.WalkBox`. Detached handles
join to source facts by `SourceIdentity()`. `content.NewImageBox` associates
explicit dimensions and a fresh generated identity with a named, cloneable
immutable image resource. `BoxImage` provides inspection. The host supplies
the payload and its drawing callback.

[`paint.WalkBox`](../paint/README.md) and its
[typography counterpart](../paint/typography/README.md) preflight coverage,
attachment kinds and required callbacks. They traverse occurrences in
declaration order, including atomic interiors. Box, marker and image rectangles
use CSS pixels. Typed glyph origins use big points. A callback failure can
leave external effects. [Frozen output examples](../../tyse-api/compose/testdata/proof/README.md)
show what survives closure.

## Scoped execution

[`NewLayoutService`](../../tyse-api/compose/service.go) borrows a matching prepared
snapshot, session and compatible `content.GroupFitter`. It owns a lazy fitter
cache. A whole native scope can use any compatible service for that preparation.
A selected native remainder, even exhausted, belongs to its originating
service. Descendants extracted from a bound parent inherit that qualification,
including untouched siblings. Inspection and extraction remain possible after
closure. New execution validates availability even on exhausted input.

`NewTextService` borrows preparation and fitting backends and owns the sessions
it creates. Close releases those sessions in reverse order and preserves cleanup
errors. A document service drops its cache and references, leaving the borrowed
session with its host. Copies share closure. All use of shared resources,
including idempotent close, is serialized. Keeping just `Selection.Box()`
releases the need for resumption state. Borrowed fonts and images must remain
available through painting.

### Capabilities and callbacks

[`NewProducer` and `NewContainer`](../../tyse-api/compose/hooks.go) capture ordered,
valid, unexhausted values. Empty paragraphs still count. A declaration can
have no inputs. Each declaration owns a unique `layout.Capability`. Copies
preserve identity and names are diagnostic. `NewExecution` binds capabilities
to callbacks for one run and borrows configured services, including the text
service. There is no global registry.

| Callback | Scope and obligations |
| --- | --- |
| `ContentProducer` | Receives copied inputs and string parameters. `Produce` accepts admitted material, an extracted scope, a newly prepared paragraph or another producer's result. `ProduceInterior` requires one sequence of the issued blocks. Layout never regenerates the result. |
| `IntrinsicFormatter` | Optional measurement callback. May measure admitted children and nested containers. Returns ordered finite bounds. Missing measurement support gives `layout.ErrUnsupportedCapability`. `layout.FixedBoxIntrinsic` uses allocation width at both endpoints. |
| `ContainerFormatter` | May measure, lay out complete children and compose nested containers. Receives the available width. Returns finished geometry. No page registers, production or partial child consumption are exposed. |
| `Fragmenter` | Receives an exact finished sequence and local budget. Enumerates checked fitting choices from that input. |

For an [authored arrangement](#authored-arrangements-in-document-flow)
the formatter uses only the exact child handles supplied to that call.
Nested container dispatch and arbitrary descendant extraction for layout
are outside this narrower scope.

`content.ValidateComposition` requires a distinct placed occurrence of an
intact, issued complete trial for every required input, including empty ones.
A formatter can discard alternative trials and add source-less wrappers or
spacers. Copying an attachment, omitting a child or substituting foreign
output fails validation. `content.CompositionCoverageError` locates a missing
input or unissued output. Ordinary overlap checks still apply.

[Callback services](../../tyse-api/compose/hook_run.go) expire on return. Only admitted
inputs and derived scopes are usable. Reentry into reserved services, recursive
capability cycles and foreign values fail. Nested calls share cancellation and
`MaxWork`, with zero meaning unlimited. `Check` lets callback loops cooperate.
Synchronous preparation is checked around the call. A failed service operation
aborts the invocation even if the callback ignores its error. Newly created
preparations roll back on failure, preserving earlier values and cleanup causes.
`*layout.ExtensionError` associates the cause with the capability.

## Authored paragraphs in document flow

An application can recognize a marked section while loading ordinary
HTML, decline replacement and keep the original plan. After preparation
it gives the section's direct paragraph blocks to a [Go producer](../../tyse-api/compose/README.md#return-the-authored-paragraphs).
The callback can use `Sequence` to group the blocks and `Keep` to require
all lines of consecutive paragraphs to fit in one receiver.
The [binding checks](../content/README.md#bind-an-authored-interior)
require every participating block exactly once in source order. The
section retains its margins, padding, borders and background.

For a [warning with a heading](../../tyse-api/compose/admonition_example_test.go),
the application supplies the title and resolved style to
`content.PrepareWithPrefixes` before calling the producer. This preserves
the original source plan. The heading shares the document preparation
and has [its own decoded text](../content/README.md#inspect-a-prepared-heading).
It contributes no authored anchor events. Preparation and binding
also work under [ordinary static blocks](../content/README.md#bind-an-authored-interior).
Leave `ParagraphPrefix.Parent` zero for a standalone section, including
one inside an article.

For a section immediately inside a panel, set
[`ParagraphPrefix.Parent`](../content/README.md#prepare-a-paragraph-for-an-authored-section)
to the panel's source. The application can inspect the heading with
`prepared.Prefix(section)` and
[check the section's sequence](../content/README.md#bind-a-sequence-to-a-child)
with `content.BindSequenceChild`. The resulting prepared input can
[fit independently](../content/README.md#fit-the-checked-child-independently)
using `content.NewFitterForInput` or occupy its original slot in
[`content.BindArrangement`](../content/README.md#arrange-the-original-child-blocks).
The [Go adapter](../../tyse-api/compose/README.md#use-the-whole-warning-in-a-column)
returns this sequence as a reusable `compose.Content` through
`Execution.ProduceSequenceChild`. Supply only the panel binding for
that subtree in `PaginationConfig.Interiors`.

The following table describes a standalone section bound with
`Execution.ProduceInterior`. Inside an [arranged panel](#authored-arrangements-in-document-flow)
the same producer can declare the same keeps, but the paginator can
break only outside the panel.

| Phase | Authored body alone | Prepared heading and authored body |
| --- | --- | --- |
| Producer inputs | P1, P2, P3 | P1, P2, P3 |
| Producer result | `Sequence(Keep(P1, P2), P3)` | `Sequence(Keep(Prefix(), P1), P2, P3)` |
| Native range `[0,2)` | P1 and P2 | H and P1 |
| Planned break before P2 | Conflicts with the keep | Legal |

The scoped `Prefix()` retrieves H. During `ProduceInterior`, text preparation
and nested production are unavailable. Native callers [bind the same opening](../content/README.md#bind-a-prepared-heading)
by passing the whole heading first to `content.BindSequenceWithKeeps`.
Every binding for a prefixed host must keep H with at least P1.

A singleton keep allows wrapping but requires all lines of that paragraph
to fit in one frame. Two adjacent keeps permit a break between them.
A surrounding keep removes that break. These rules restrict which prefixes the
[structural fitter](../../css-box-layout/doc/Fitting.md#paragraph-keeps)
offers. The paginator still scores the available page arrangements.
For an empty host, [`compose.KeepTogether`](#structured-paragraphs-in-document-flow)
groups new, unprepared paragraphs during loading.

Collect a complete set of `content.PreparedInterior` values before
constructing the paginator. Treat a failed invocation as a job error.
Only the application knows which markers required a binding.

```go
cfg.Interiors = interiors
run, err := pagelayout.NewPagination(cfg)
if err != nil { return err }
result, err := run.Paginate(ctx, run.InitialState())
if err != nil { return err }
if !result.Complete() { return errors.New("incomplete pagination") }
```

[`NewPagination`](../state.go) first checks the plan and live preparation.
With a nonempty slice it builds one main fitter from all bindings before
returning. A zero entry, duplicate host or different preparation of the
same document fails with `ErrInvalidRequest` and `content.ErrInvalidPreparation`.
The paginator retains no caller slice. An empty slice leaves main fitting
lazy and preserves ordinary HTML even when headings were prepared.
Named flows always keep their own programs.

With bound interiors, construction checks each forced break in the
original plan against that main fitter. For example, a keep covering
P1 and P2 permits a forced break before the section or before P3.
A forced break before P2 conflicts with the keep. `NewPagination`
returns nil before any page trial. The error matches both
`ErrInvalidRequest` and `layout.ErrUnsupportedFit`. Inspect
`PaginationError.Location` for the main channel, source box and planned
position. The plan and preparation remain reusable.

For a [prepared heading](../content/README.md#bind-a-prepared-heading) kept
with P1, a break before P2 is legal. A break on P1 that propagates to
the section stops before the heading and top edge. A direct cut between
the heading and P1 remains illegal. If P1 is empty, the [bound fitter](../content/empty.go)
still counts the heading when checking whether the span needs a page.
The [page trials](../page_interior_prefix_test.go) cover these cases.

An [oversized opening](../page_interior_keep_test.go) can still be valid.
A frame may end before the section, leaving the opening and its top edge
for another receiver. If the template cannot place any material from
that state, `PageAttempt` returns `NoFit`. Retry the same state on a larger
template in the same paginator. For automatic search, distinguish
`SearchInfeasible` after exhaustive failure from `SearchHeuristicExhausted`
after beam truncation. Cancellation and work limits return errors.
`Paginate` retains earlier selections and the entry to the failed span.

The original main register head identifies the bound program throughout
search. Page trials and empty spans use its exact checkpoints and the
original planned stops. An owning link activates a named flow when its
content is actually placed. The content-height profile still excludes
nested paragraph owners. No `Containers` executor is required for a sequence.

Close the producer execution and its borrowed layout service after
binding. Keep the document session live through the last trial. Each
selected `pagelayout.Sequence` represents pages of a completed span.
It can be delivered repeatedly after session closure while borrowed fonts
remain live. In the [three-frame comparison](../../tyse-api/doc/B1.4-PLAN.md#three-frames-with-real-fonts),
P2 resumes at byte 88. Its remaining text takes three lines in a 272 px
frame and two in a 412 px frame. Both runs match an equivalent authored
heading. See also the [flat page trials](../page_interior_test.go) and
[authored-only keep](../../tyse-api/doc/B1.3-PLAN.md#real-warning).

## Authored arrangements in document flow

The [columns example](../../tyse-api/compose/README.md#arrange-authored-blocks-during-page-search)
keeps an authored div in its original place. Its two direct children
are whole divs, each with a paragraph. A formatter decides their widths
and positions. Page search decides whether the host and its complete
interior fit. The columns, gap and breakpoint belong to the application.

| Phase | Contract |
| --- | --- |
| Extract | Observe the marker during loading and decline replacement. Plan and prepare the ordinary document. Extract the whole host and its ordered participating blocks. |
| Declare | Create a fresh `compose.Container` for each occurrence. [`Container.BindInterior(host)`](../../tyse-api/compose/interior.go) checks the original extraction and delegates to [`content.BindArrangement`](../content/arrangement.go). Both return a `content.PreparedInterior`. |
| Install | Supply the checked batch through `PaginationConfig.Interiors` or `content.NewFitterWithInteriors`. Register the same containers and their callbacks on one `compose.Execution`. Pass it via `Containers` for every trial. |
| Try | The private fitting tree represents the host as an indivisible formatted leaf. The original source tree and its group preparation remain intact. Child layout runs under the parent's session reservation. |
| Select | The outer fragment retains the original host and one `SelectedBox.Interior()`. Its children have their own detached fragments. The host has no ordinary selected child list. |
| Deliver | `Sequence.Shipout` and [`paint.WalkPage`](../paint/README.md#authored-rows-and-stacks) consume the frozen result. The application may close execution and preparation before delivery while keeping borrowed fonts live. |

**Admission and lifetime.** The [supported block shapes](../content/README.md#arrange-the-original-child-blocks)
include nested ordinary blocks and empty paragraphs. Hosts can share
ordinary ancestors below the residual main root. Each document binding
owns its entire subtree. Duplicate and overlapping bindings fail before
layout, in either order. A direct child of a panel can carry one checked
paragraph sequence with keeps and an optional prepared heading.
If the child has a prepared heading, supply its whole checked input
in the original slot. Only the panel gets an entry in `Interiors`.
The panel stays indivisible. Nested arrangements and content-height
templates are unsupported.

**Source parent and panel owner.** In
`main → article → section`, the section's source parent is the article.
In `main → article → panel → section`, the panel is both its source
parent and its prefix parent. The first path installs the section, the
second installs the panel. In both cases each step below the main root
must [match a unique normalized block](../content/README.md#bind-an-authored-interior).
The [batch check](../content/interior.go) validates all claims before
copying the affected branches. A continuation projected into the
article keeps its own bound descendants and omits unrelated branches.
See the [article trials](../../tyse-api/internal/integration/wrapped_article_layout_test.go).

**A warning in a column.** In the [runnable example](../../tyse-api/internal/integration/columns_warning_example_test.go)
the application calls the producer once and closes its execution and
borrowed layout service. It passes the resulting whole warning and the
second block to `compose.NewContainer`, binds the panel and opens a
separate formatter execution for search. The session remains live.

At 412 × 170 px, an [independent fit](../../tyse-api/internal/integration/columns_warning_standalone_test.go)
can place the heading, P1 and two lines of P2. In an 836 × 170 px
frame, the panel offers the same 412 px to each column with a 12 px gap.
The row needs 268.375 px of height. A trial starting at the panel
returns `NoFit` if this is the only receiver. The [retry](../../tyse-api/doc/B1.7-PLAN.md#8-prove-deferral-page-search-and-source-ownership)
starts both children from the beginning. A 556 × 357 px frame takes
the whole row on two 272 px tracks.

**Execution.** The executor implements both `layout.ContainerExecutor` and
`content.ArrangementExecutor`. A forwarding adapter must expose both.
Binding checks the exact parent and ordinals. At dispatch the adapter
matches the capability and ordered native inputs against the borrowed
view, including the identity of each child sequence. The same program
serves measurement and complete layout within a request. Public reentry
into the active document session still returns
`content.ErrSessionBusy`. Register only independent services. The
formatter uses its request's services, which expire on return.

**Acceptance.** Intrinsic sizing receives the containing width.
Composition receives the host content width after CSS resolves its
edges. The result must allocate exactly that width, have no cuts
and contain one complete child result from this request per original
input. Both the Go adapter and the [native relay](../content/arrangement_fit.go)
use `content.ValidateComposition`. The adapter checks the callback's
issued values. The native fitter checks its own child trials even for
an executor supplied directly by an application. Stale, foreign,
duplicated or missing material fails the trial. A correctly composed
row can still be too large for the receiver. Physical acceptance uses
the translated bounds, including descendant overflow.

**Breaks, anchors and work.** Forced stops at the host edges survive.
An effective stop inside the host fails `NewPagination` with
`ErrInvalidRequest` and `layout.ErrUnsupportedFit`. This includes a
[stop before P2](../page_arrangement_stops_test.go) that would be legal
for a standalone warning with H kept with P1. The
[placement checks](../content/arrangement_placement.go) recover text
events and structural edges from the selected children. Each generated
heading must match its own child's prepared owner and group. It has
no authored edges or anchor events. Owning links
activate once at the planned affinity. The outer paragraph list and
split score exclude the children's internal line breaks. Discarded
trials have no effect on the registers or anchor state.

The [page adapter](../page.go) charges each formatter request,
child backend call and yielded alternative to the page's work budget.
Interruption or a formatter failure publishes no partial row.
An unsuccessful later span preserves earlier selections and the exact
retry state. The [search results](../../tyse-api/doc/B1.6-PLAN.md#8-force-the-narrower-retry-in-page-search)
cover a narrower retry, competing templates and failed jobs.

## Fixed boxes in document flow

The application returns a finished `layout.Box` from
[`content.LoadOptions.ResolveBox`](../content/README.md#insert-a-fixed-box-between-paragraphs).
The [loader](CONTENT-LOADING.md#fixed-box-bindings) attaches it to an empty
static block in the main tree. The wrapper's `content.Box` identifies the
source element. The two boxes have different jobs.

1. **Fit the wrapper.** CSS resolves the outer width and edges in each
   candidate frame. The interior retains its allocation. The structural
   fitter accounts for preceding siblings and can break before or after
   the block. [`EmptyRange`](../content/empty.go) cannot skip a custom
   wrapper even when it is the document's only material.
2. **Freeze the choice.** [Fragment construction](../content/fit.go) pairs
   each selected wrapper with its entry from `CustomSelections()`.
   [Frame composition](../content/compose.go) checks the translated bounds.
   The wrapper already accounts for the interior's height.
3. **Deliver the page.** [`SelectedBox.Interior()`](../content/selected.go)
   returns the selected box separately from `Children()`. [`WalkPage`](PAINT.md#traversal-order)
   enters it at the wrapper's content origin. The selection survives session
   closure while the caller keeps borrowed rendering resources available.

The [bookshop example](../../tyse-api/internal/integration/paint_custom_document_test.go)
uses `compose` to build a chart. The engine receives only the finished box.
Use this simpler binding when the allocation is known at load time.

## Responsive boxes in document flow

The [loader](CONTENT-LOADING.md#responsive-box-bindings) accepts a
`content.ContainerDeclaration` through `ResolveContainer`. The application
binds the same capability through `PaginationConfig.Containers`. Ordinary
frame trials borrow a `layout.ContainerExecutor` and charge one local work
unit per measurement or composition. Direct callers supply `Containers`
on each `content.FitRequest` or `content.IntrinsicRequest`. Keep the
executor and its borrowed services live through the last trial.

The fitter holds the document session throughout a callback. For
`compose.Execution`, register the separate generated text service and
omit services borrowing this document session. Execution checks each
registered service before dispatch. Including the busy session causes
`content.ErrSessionBusy` even if the formatter would never use it.

Measurement receives the containing width. Composition receives the
CSS content width. The returned allocation must match it exactly and
declare no cuts. Each result must cover every declared generated paragraph
once from its beginning through completion. Source-less spacing is allowed.
`compose.Execution` additionally verifies that the placed trials were
issued during the callback. These checks repeat independently at each width.

A valid warning may move intact to a later frame. A callback or validation
failure discards the candidate set, preserving the cause and capability.
Only the chosen interior survives on the page. Close execution and
preparation services before replay if desired, keeping rendering resources
live. Use the same `WalkPage` traversal as for a fixed chart. Content-height
templates retain their restricted paragraph profile.

For fixed and responsive hosts, place forced breaks on an
[ordinary enclosing block](SHIPOUT.md#forced-boundaries).

See the [binding example](../../tyse-api/compose/document_example_test.go),
[service lifecycle](../../tyse-api/compose/README.md#reflow-a-warning-in-a-document)
and [comparison proof](../../tyse-api/compose/testdata/proof/responsive-document.svg).

## Structured paragraphs in document flow

The [loader](CONTENT-LOADING.md#structured-paragraph-bindings) tries
`ResolveStructure` after the fixed and responsive hooks. It receives
unprepared data for an empty static main-flow block. Each
`content.StructuredParagraph` has literal text in a single resolved
style, a named origin and a top margin in CSS pixels. A
`content.ParagraphGroup` with `KeepTogether` set forbids breaks throughout
that range. [`compose.Paragraphs` and `compose.KeepTogether`](../../tyse-api/compose/structure.go)
copy their inputs. The immutable declaration can be reused across loads.

The host remains an ordinary block. The [preparation session](PREPARATION.md#paragraphs-supplied-to-a-document)
owns handles for the supplied paragraphs alongside the HTML groups.
The [structural fitter](../../css-box-layout/doc/Fitting.md#paragraph-keeps)
checks legal prefixes. The paginator carries the chosen continuation
inside the original main branch. This path requires no `Containers`
executor or custom queue. Content-height receivers exclude these hosts.

Inspect `SelectedBox.Children()` for the selected paragraph owners.
`SelectedBox.Interior()` is empty. The page walker visits the ordinary
paragraphs once in reading order. Close the document session after the
last trial and keep borrowed fonts live for replay. See the [complete
Go example](../../tyse-api/compose/structure_example_test.go) and
[two-policy comparison](../../tyse-api/compose/testdata/proof/structured-document.svg).

## Custom blocks and persistent flows

[`NewBoxContent`](../../tyse-api/compose/block.go) admits fixed geometry.
`NewContainerContent` preserves a responsive formatter and its logical
children. `BlockOptions` copies outer style and paint, defaulting to auto width
and zero edges. Inner margins stay inside. CSS resolves the responsive
interior width and the returned allocation must match it. These are explicit
custom entries with no fabricated DOM element.

`Execution.Layout` and `Execution.Fill` accept ordinary native scopes through
matching services and explicit custom entries through their capabilities.
Their native path has no container executor. Reaching a responsive host
inside such a scope returns `layout.ErrUnsupportedCapability`. Use the
[document fitter](#responsive-boxes-in-document-flow) for that scope.
A fixed entry needs no formatter. `Content.FlowBlock` exposes an available custom `content.Block`.
An original paragraph can be a formatter input or become a finished box first.

[`flow.NewBlockFlow`](../../tyse-api/flow/block_flow.go) holds a persistent FIFO of uniquely identified
entries. `FillBlockFlow` selects a prefix. `Count()` counts completed entries,
while `Progress()` includes a partial entry or zero-height completion. Accepting
against the exact tried flow returns a new version with any partial suffix at
the front. The original remains reusable. `EnumerateBlockFlow` and the native
[`EnumerateBlocks`](../content/block.go) distinguish exhaustion, caller stop
and failure. `MeasureBlock` and `FitBlocks` operate at the native boundary.
A flow selection has no power to advance a source pagination state.

### Declared cuts and repeated headers

Ordinary finished entries are indivisible. `WithVerticalBreaks` admits a
nonempty vertical assembly without an outer native payload or baseline.
Only immediate boundaries away from spacers are eligible. Nesting preserves
keep-together groups. No spacer is discarded. For heights 20, 30 and 40
in a 55 px budget, both 50 and 20 are legal prefixes. The furthest wins only
after exhaustive enumeration.

A split freezes interior geometry, even for formatter output. The suffix keeps
its width and requires no fresh formatting or preparation. A wider receiver can
change the outer wrapper. A narrower one can fail. The first and last fragments
own the respective opening and closing edges.

[`NewTableContent`](../../tyse-api/compose/fragmentation.go) admits a completely laid-out
native table with a header and body rows. [`content.BoxTable`](../content/table_box.go)
exposes the fixed tracks, spacing and rows. `TableBreakSpec` declares a capability
and optional positive group sizes partitioning the body. A fragment contains
the header and at least one group. Every occurrence pays for header geometry,
spacing and decoration. Only body groups advance. Headers with owning events
are excluded. Cells remain intact, preserving the completed layout and column
widths across receivers.

A matching fragmenter binding is required on each call, including through
`content.BlockRequest.Fragments` in a flow. A fresh execution can resume with
that capability. `layout.SplitCuts` gives exact-input handles for `SplitAt`.
`EnumerateSplits` enumerates the declared alternatives. The engine requires all
fitting choices, including shorter prefixes, and rejects duplicate, stale,
foreign or missing results. An arbitrary box pair cannot describe a split.

## Open design questions

These are design constraints and unresolved choices. They confer no additional
CSS support, page-editing rights or callable methods.

### Semantic content, transformation and context

- **Construction and realization.** Where should semantic wrappers and
  transformation rules run? Prepared values commit to source style and base
  typography. A more general semantic input could admit transformations before
  those choices. The distinction between constructing content and realizing it
  under styles motivates a separate boundary for such rules.
- **Composition of inputs.** Sequencing whole blocks preserves paragraph
  boundaries. Joining text can require fresh whitespace processing, bidi
  resolution and shaping. Repeated insertion needs explicit occurrence
  identities and a rule for anchors and ownership. Which operations warrant
  separate contracts?
- **Placement-dependent text.** Can a page number be shaped independently
  while preserving surrounding shaping and bidi assumptions? Matching direction
  alone is insufficient. A change from 9 to 10 can change line breaks. Reserved
  width needs an overflow policy. Trial-dependent width needs a way to handle
  feedback into pagination.
- **Introspection.** Locations, counters and references may need distinct
  capabilities. Queries and updates would follow document order, isolated
  from speculative evaluation order. What can observe a tentative page, and
  how should cyclic or nonconverging dependencies be bounded and reported?
  [Typst's content model](https://typst.app/docs/reference/foundations/content/)
  and [context](https://typst.app/docs/reference/context/) are useful comparisons.

### Geometry, measurement and selection

- Which checked helpers for translation, inset, containment, intersection,
  coordinate parents and enclosing bounds belong in the core? Local CSS
  coordinates, touching edges and stricter page acceptance must stay explicit.
- How should a natural-size query for an arbitrary styled subtree handle
  fixed widths and cyclic percentages? Existing border-box contributions
  cannot substitute for general flex base sizes or outer contributions.
- Should extensions inspect all legal native fitting alternatives? Exact
  checkpoints, tie order, work limits and stop versus exhaustion must survive
  the boundary. Filling an occupied receiver also needs an origin, a remaining
  area and a rule for interaction with previous margins and exclusions.

### Deriving a parent selection from child selections

Assembling finished child boxes leaves the parent unchanged. A distinct
operation could produce a parent Selection only if the engine can account for
every accepted child and construct an executable parent remainder.

A candidate part consists of an exact remaining Item, its progressing Selection
and a finite origin. The engine needs the parent scope, original ordinal,
preparation, service, child input and checkpoint to agree. Each item contributes
at most once. Logical order determines the suffix, even if supplied coordinates
place the children in another visual order. No implicit trimming, sorting,
completion, relayout or margin collapse is admissible.

| Child choices from A, B, C | Required parent outcome under a prefix rule |
| --- | --- |
| Complete A | B then C |
| Complete A and part of B | Exact B rest then untouched C |
| Complete all three and the parent's obligations | Exhausted |
| Partial A followed by B, or B without A | Reject the gap |

A complete-only rule would require every remaining item, including structural
ones. An empty prefix cannot establish progress. For a continued parent the
same rule starts at its first remaining item. A paragraph leaf still needs
native execution.

The unresolved operation is a checked join of the child's exact state with
open ancestors, siblings, consumed atomics and parent edge and event obligations.
A child checkpoint alone belongs to a different program. The parent must count
closing decoration in the final bounds, apply translations once and publish only
factual events. A logically complete result can still fail physical acceptance.
Several parallel partial children would need a more general remainder than a
single ordered suffix.

### Container formatting and page arrangements

An indivisible row anchored to main text illustrates the boundary between two
independent policies.

**Formatting.** [Authored arrangements](#authored-arrangements-in-document-flow)
already support custom placement within a single block. For three
auto-width, zero-edge text items on one LTR line,
a client could measure the items, distribute the available width after gaps,
lay each out completely, align tops and use the maximum height. The host
supplies measurement and placement primitives. The client owns the arithmetic.
General flex formatting would require checked properties, flex item generation
(including anonymous text), alternate sizing rules and explicit admission before
ordinary block normalization. A channel named `flex` alone selects no formatter.

**Page placement.** A proposed private page draft could expose copied frame
geometry and the exact current-span FIFO head with read-only activation facts.
For example, reserve a row above main with a 12 px gap and reduce main's height.
Any new receiver would need a trial-qualified identity. Attaching material
requires the target's exact selection and remainder. The catalog and registers
stay immutable. Freezing a proposal alone cannot select a page.

The host would have to validate positive in-page nonoverlapping geometry,
permitted constraint edits, complete row coverage, physical fit and source order.
It must refit main at the final geometry. If the reduced main loses the owning
anchor, the row is ineligible unless already activated on entry. The unchanged
template can still defer an eligible row at the normal carry cost. The host
owns scoring, work accounting and successor construction. Declining to propose
an arrangement proves no global infeasibility. Invalid proposals, unsupported
input and interrupted work need separate outcomes. The
[bounded frame solver](FRAME-CONSTRAINTS.md) does not admit this family.

### Language and host boundaries

A possible Starlark binding belongs above native Go services. The host would
convert values, preserve capability and continuation identity, enforce callback
scope and propagate errors. Client scripts could implement policies without
implementing Go interfaces. Print rewriting acts on completed operations and
needs no access to live layout. A shared language namespace need not introduce
a rendering dependency into either engine.

Open choices include which operations merit a common binding
and whether a page-arrangement protocol belongs at the root
or in a lower-level package. In either case, template inspection stays with
`template` and the private page trial and its acceptance stay with `pagelayout`.
