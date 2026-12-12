# Extension API: first-class content

Status: content, remaining-item inspection, exact block/paragraph extraction,
finite filling, complete layout and intrinsic measurement are implemented in
`pagelayout/extension`.
BOX-EXT-00–05 deliver the shared Content/Box contract, manual composition, native
adaptation, supplied-text preparation, retained painting and scoped producer/formatter
execution. Flow embedding and fragmentation remain unimplemented. Placeholder
support is deferred to a broader future concept inspired by Typst.
The [package guide](../extension/README.md) describes the supported API. The broader
API and language examples below remain exploratory sketches, except for the
explicitly frozen [BOX-EXT-00 contract](#box-ext-00-contract). They are not
implemented interfaces.

Width policy: execution honors source sizing rules. Extensions supply containing
space, not a replacement used root content width. The
[width contract](#width-contract-honor-source-sizing) records this decision;
complete layout and finite filling share this contract.

The intended end-user extension language is Starlark. Clients implement their
algorithms in scripts. Our Go packages supply general content, measurement,
layout, and page-arrangement abstractions; a binding makes those services
available to Starlark. Flexbox is a motivating client implementation, not a
Flexbox implementation or Flexbox-specific API supplied by these libraries.

## Implemented foundation

The public Go package is `pagelayout/extension` (package
`extension`). It presents the content/layout abstractions that Starlark will
bind. The fundamental engines remain in their current packages; their private
state is reached through checked public services, not by moving engine code
into the extension package. The detailed type sketches below describe behavior;
their public wrapper declarations belong in `extension`.

`pageapi` is less descriptive because the interface includes content and
measurement before page construction. Use a simple Go package identifier with
no dash. Import-path directories can contain dashes, but there is no benefit to
doing that here.

The basic API consists of opaque `Content`, `Selection`, and a
small `LayoutService` supporting complete layout and finite filling with exact
`Content` remainders. The existing public `PreparedSnapshot.Covers`,
`Box.Info`, `NewFitter`, `Fit`, and alternative/continuation accessors support
whole-block creation and execution. Their session and continuation values remain
private to the wrapper implementation and host configuration.

The factory belongs to the new package:
`extension.NewContent(prepared, root)`. A separate package cannot add the earlier
sketched `Content` method to `content.PreparedSnapshot`.

The implemented boundary is:

1. `NewLayoutService(prepared, session, backend)` checks and borrows the matching
   preparation resources. The service owns a lazy fitter cache. Its idempotent
   `Close` drops that cache and borrowed references without closing host resources;
   copies share lifecycle. All use remains serialized.
2. Whole, exact-remainder, and exhausted `Content` values have copied source
   inspection and invalid-zero behavior. Opaque `Selection` retains the exact
   input/output/rest association. Neither value retains mutable execution services.
3. `Fill` delegates finite fitting to the public content fitter and preserves its
   exact checkpoint. `MostProgress` selects the furthest endpoint after complete
   enumeration, retaining stable order for ties. `FillRequest.MaxSteps` optionally
   caps core fitting work; zero imposes no core cap. No fit returns unchanged input;
   errors publish no selection. Exhausted input still checks execution availability.
4. `Layout(ctx, input, LayoutRequest{Width: width})` completes the exact input
   scope, returning frozen output and exhausted rest. It honors source widths and
   margins, has no height cut, and retains finite overflow for inspection. Whole
   and continued blocks and paragraphs use the same operation.
5. Remainders, including exhausted values, belong to their originating service.
   Whole content requires the same preparation but is not service-bound. Frozen
   fragments remain independent of execution and checkpoints; retain a fragment
   alone when resumption is no longer needed.

External-package tests and an executable example cover unequal-width receivers,
reusable earlier remainders, exact equal-position alternatives, exhaustion,
no fit, failure preservation, immutable inspection and foreign/closed execution.

Remaining-item inspection is also implemented: `Content.Items()`, `Item.Valid()`,
and `Item.Info()` expose normalized block and paragraph items with stable original
ordinals and correct `Continued` facts. The checked native bridge is
`content.PreparedSnapshot.Children(root, continuation)`. It uses the existing
immutable core cursor inspection, including child indices, pending openings and
within-offset paragraph progress; no fitting-core change is required for this step.
Inspection retains the exact parent value and needs no live execution.

`Item.Content()` extracts whole or continued `BlockItem` and `ParagraphItem` material. It preserves
the exact parent association and yields a separate immutable scope whose filling
cannot pass the child's end. Each extraction has its own scope; copies and child
remainders retain it. The service caches by root and scope, so a fresh extraction
or whole-root trial cannot replace an older remainder's fitter.

For continued parents, `content.PreparedSnapshot.BlockChild` delegates exact
projection to `layout.FitContinuation.BlockChild`. The core keeps only the child's
program, rebases its traversal state, and preserves pending edges, inherited source
font context, paragraph carry and accepted atomics. `NewFitterFrom` binds the
retained program to the matching live preparation without rebuilding a checkpoint
from coordinates. Ancestor decoration and later siblings are excluded. Untouched
children of a whole parent can use ordinary child-root fitting.

`content.PreparedSnapshot.ParagraphChild` supports whole and continued paragraph
groups. The core supplies `NewParagraphContinuation` and
`FitContinuation.ParagraphChild`, with the same explicit retained-program binding.
The original group/owner preparation association and exact carry are preserved.
The receiving width becomes the line measure; the owner's layout decoration and
width do not apply. A private undecorated owner supports ordinary geometry replay
and is excluded from output. Paragraph content is a leaf, including when nonempty.
Composition, page drafts, CSS extensions and the Starlark binding remain deferred.

Later extension services may require additional native operations. Those should
be added at their owning boundaries rather than exposing trees or copying core
algorithms. Keep dependency direction from `extension` toward the engines.
If an engine calls user code, its injected callback contract remains below the
facade, with an adapter above it; the engine does not import `extension` back.
The public surface can therefore stay in one package even when its implementation
uses several native services.

<a id="box-ext-00-contract"></a>
## Shared Content/Box contract — BOX-EXT-00–05 implemented

Contract date: 2026-12-11. The cross-module
[decisions](../../css-box-layout/doc/Exec-Roadmap.md#extension-initial-decisions),
[target signatures](../../css-box-layout/doc/Pass-Signatures.md#extension-contract-signatures)
and [execution roadmap](../../css-box-layout/doc/Extension-Exec-Roadmap.md)
own the common plan. This section takes precedence over older composition sketches
below; it changes no current source-loading, preparation or pagination profile.
The [acceptance data](../extension/testdata/README.md) tracks current and future runtime
obligations and independently calculated expectations.

### Values and package boundary

Keep the implemented `extension.Content`, including its whole/extracted scopes,
exact continuations, invalid zero and explicit exhaustion. `Content` is already
prepared input; `content.PreparedSnapshot` remains preparation state behind it.
No parallel Material or prepared.Content type is introduced.

`css-box-layout/layout.Box` is the canonical finished value. The facade exports
`type Box = layout.Box`, with equivalent namespace exports for `BoxInfo`,
`OptionalBaseline`, `Placement` and `CompositionSpec`. These are one representation,
not native-versus-manual result types. `extension.Compose`, `HBox`, `VBox`,
`EmptyBox`, `HSpace` and `VSpace` use the core construction contract and validate
adapter-owned coverage. Native adaptation is internal, without a client import
step. Ordinary client code stays within the extension facade.

Core stores neutral geometry and cloned opaque payload associations. `content`
owns native retention, source/generated origins, paint and logical coverage. Its
attachment follows the existing `layout.FitPayload` clone contract: independent
snapshot or immutable shared storage. Retain copied source facts and opaque
qualification tokens, not source/layout nodes, trial scratch or execution services;
do not retain a source tree indirectly through a source-handle wrapper.
Paragraph output remains distinct from its resumption
checkpoint. Each native leaf retains its own immutable payload, so combining
independent documents needs no global registry or client-managed namespace.
Concrete typography remains in `preparation/typography`; dependency direction
continues from the facade/adapters toward core and injected services.

BOX-EXT-03 preserves the existing `LayoutService.Layout`/`Fill` request and
Selection contracts with `Selection.Box() Box`. `Selection.Valid`, `Rest` and
`Progress` remain unchanged. No obsolete Fragment accessor remains. Native `content.FitFragment` remains behind the adapter where needed
by existing engines. Keeping only the Box releases its exact remainder association;
a frozen coverage witness is not a resumable checkpoint.

### Allocation and native roots

Box exposes `Valid`, copied `Info` and copied ordered `Children`. `BoxInfo` contains
Width/Height, optional baseline, AllocationBounds and ContentBounds. Invalid
inspection returns zero/false. There is no `Box.Empty`: geometric emptiness is not
Content exhaustion. Valid childless Boxes and invalid Boxes both have no children.

Native adaptation takes `FitFragment.Extent()` as Width/Height and preserves its
receiver-relative origins and signed bounds. Extent already includes root margin
advances and positive allocation endpoints. It is not necessarily the root border
size, offered width or signed bounding rectangle. Permitted text overflow remains
in separate bounds/owner facts. Snapshot native output before attachment, including
first/last fragment edges and consumed atomic interiors.

Manual packing adds no CSS edges and performs no margin collapse between children.
For native A with extent `30×26`, root frame `[3,5,20,10]` and right/bottom margins
`7/11`, and B with extent `38×27`, frame `[2,4,30,15]` and margins `6/8`,
`VBox(A,B)` is `38×53`. B's border begins at `(2,30)`, leaving a border gap of 15.
Each child's native root spacing is counted once. Negative native origins are
preserved, so complete output can be valid but fail a finite receiver check.
An extracted paragraph excludes its original owner's outer width and decoration.

Manual Compose dimensions stay as supplied. Packing publishes each next cursor
upward from the float64 sum of the current published cursor and child allocation;
cross-axis allocation is the maximum. All retained bounds and text-owner facts
survive assembly. A small parent declaration cannot make oversized content fit.
Nested children remain nested; the same grouping later expresses keep-together
intent. No append, glue, implicit gaps or baseline packing is added.

### Input, outcome and rejection matrix

| Operation / condition | Result and obligations |
| --- | --- |
| Compose/packing with valid finite inputs | Immutable Box; source input and other assemblies unchanged; finite overflow retained |
| EmptyBox(0,0), HBox(), VBox() | Valid childless 0×0 Box, absent baseline, no source claim |
| Negative/nonfinite dimension, invalid child, nonfinite offset, present baseline outside allocation, arithmetic overflow | Invalid Box plus core BoxError/ErrInvalidBox; no partial assembly |
| Layout of whole/remaining Content | Valid Selection, complete frozen Box, exhausted Rest; source widths apply; no height cut |
| Fill with a progressing legal prefix | Valid Selection, selected Box and exact remaining Content |
| Exhaustive no-fit | Valid Selection, invalid Box, unchanged Rest, Progress=false |
| Already exhausted Content | Valid Selection, invalid Box, same exhausted Rest, Progress=false, after normal request/lifecycle validation |
| Empty sourced/generated paragraph completes with zero height | Valid Box and Progress=true; exhaustion follows logical obligations, not visible ink |
| Invalid Content, foreign scope/checkpoint, closed/busy service, invalid request | Error, invalid Selection, no state change or fallback |
| Failure/cancellation/work limit after a candidate was explored | Error, invalid Selection; no provisional best or consumed register; prior outputs stay valid |
| Overlapping logical coverage without repetition authority | Adapter rejection; equal local numeric BoxIDs alone do not imply overlap |
| Supplied text preparation succeeds | New Content with generated origin and explicit style/resources; no invented DOM/source ranges |
| Invalid text/style, missing configured resource, preparation failure | No Content/partial preparation result; preserve causes and release newly owned handles |
| Unimplemented custom embedding, text mode or split capability | Explicit unsupported admission; ordinary CSS is not an implicit fallback |

Absent baseline Y is ignored and canonicalized to zero. A present baseline is
finite and within `[0,Height]`. Zero width/height is valid; source-less spacers may
be reused. Source/generated zero-height content can still carry one logical unit.

The matrix uses the implemented `Selection.Box`; absent output is an invalid Box.
No-fit is not an invalid Selection. No empty Content factory is added: a prepared
empty paragraph may still require structural consumption. `MostProgress` and
exact tie/checkpoint behavior remain as implemented.

### Origins, resources and repeated use

Source origins retain qualified snapshot/tree/source identities and actual ranges.
Generated input has its own private preparation/origin identity and a copied
diagnostic label; equal strings or labels are not identity. Placeholder output
retains its template association without assigning substituted bytes fake HTML
ranges. Inspection distinguishes generated origin from a missing/invalid source.
`content.GeneratedOrigin{Name, Template}` carries this association in group input,
retained box facts and preparation errors. `content.TextRequest` contains
`Text string`, a resolved `textstyle.Style` and that origin. The neutral
`content.PrepareText` returns the existing snapshot/session pair; its Document is
nil. The facade's `NewTextService(preparer, fitter).PrepareText(ctx, request)`
returns ordinary paragraph Content and owns the resulting sessions. The injected
engines and fonts remain borrowed. `Close` releases text sessions in reverse order
and preserves cleanup causes; the existing document service still borrows its
host-owned session. Neither engine imports the facade.

Shared core whitespace processing precedes existing typography itemization and
preparation. The initial profile admits normal/pre whitespace, normal line height,
LTR/RTL, normal/isolate bidi and none/manual hyphenation through configured fonts
and services. Pre tabs expand to four spaces, without HTML parser preprocessing.
`PrepareText` accepts a string with one resolved style. The service does not
interpret markup, bind placeholders or provide page context.

For an existing paragraph, [`textService.PrepareGroup(ctx, input)`](../extension/README.md#prepare-an-existing-paragraph)
passes a complete `content.GroupInput` through `content.PrepareGroup` and extracts
the exact paragraph. It preserves mixed styles, paint and original source or
generated identity. The normal-flow owner supplies paragraph defaults while
the receiver supplies the line measure. Both preparation methods return leaf
Content and share session ownership and cancellation. Repeated preparations
of one group have distinct sessions and fitter caches. The original source
identity still governs overlap checks during composition.

Coverage witnesses retain selected logical ranges and exact scope associations,
including empty/structural events. They contain no live service and cannot resume
execution. Presentation paths qualify placements within each assembly. Two
independent local BoxID=7 values are distinct; trials do not consume Content.
Inserting the same source coverage twice into one assembly needs explicit
repetition authority. The extension facade validates it; flow admission revalidates
even a Box built through a lower-level core function. Header repetition and its
owning-event rules remain BOX-EXT-08 work; checked split builders remain 07 work.

| Value / resource | Retention and permitted use |
| --- | --- |
| Content, Item, exact remainder | Immutable scope/preparation/continuation association; inspection survives service closure; new execution requires compatible live resources |
| Box | Copied geometry, immutable children, retained paint/payloads and coverage; no service, fitter or resumable remainder; inspect/paint after execution closes |
| Selection | Exact input/output/rest association; keep it when resumption is needed; extracting Box does not retain the Selection itself |
| LayoutService / PreparationSession | Mutable serialized execution state, separate from values; closure prevents execution and releases owned handles/cache |
| Fonts/images/other borrowed rendering resources | Host keeps them valid through painting; service closure neither destroys nor transfers their ownership |
| Future callback request services | Invocation-scoped; not retained by Content, Box or a checkpoint |

Preparation does not promise every later operation is shaping-free: the existing
manual-hyphenation path can lazily shape alternatives. Repacking or painting an
already finished Box must not shape, regenerate or relayout it.

### Shared Box usage examples

These schematic examples combine implemented composition and supplied-text
preparation. Runnable Go usage is in the package guide. Every fallible call is
checked before its output is used:

```text
items = checked(article.items())
left  = checked(items[0].content())
right = checked(items[1].content())
a = checked(service.layout(left, width=120))
b = checked(service.layout(right, width=180))
panel = checked(hbox(a.box, checked(hspace(12)), b.box))
// Render panel from retained output; article and the child scopes are unchanged.

labelContent = checked(textService.prepare("Page 7", explicitStyle, generatedOrigin))
label = checked(textService.layout(labelContent, width=120))
captioned = checked(vbox(panel, checked(vspace(8)), label.box))

before = remaining
selection = checked(layoutService.fill(remaining, tooSmallRegion))
assert selection.valid and not selection.progress
assert not selection.box.valid and selection.rest is exactly before
```

The examples assume the two child scopes progress. Supplied text and an already
bound placeholder share processed UTF-8/resolved style → itemization/configured
fonts → paragraph preparation → Content. The host binds known context before
measurement. Unknown totals/forward references and inline substitution are outside
the first profile. Preparation uses no HTML eval or implicit font discovery.
The retained text/image proof covers BOX-EXT-03 without broadening the HTML
source-loading profile. The BOX-EXT-04 proof adds a supplied label and verifies
two-width reuse, shared preparation behavior and painting after services close.

## Indivisible custom blocks and bounded flow

BOX-EXT-06 adds `NewBoxContent` / `NewContainerContent`, preserving the shared
Content/Box/Selection model. `Execution.Layout` and `Fill` execute through configured
native services or complete formatters. Fixed interiors keep their geometry;
responsive formatters receive the CSS-resolved interior width. CSS wrapper edges
apply once, inner margins stay contained, and finite filling validates retained
descendant bounds with the existing exact-owner text exceptions. New custom
entries consume wholly or return unchanged Content, including zero-height progress.

`Content.FlowBlock` exports `content.Block`, an immutable engine payload. Root
`pagelayout.BlockFlow` wraps a persistent `Register[content.Block]`; FillBlockFlow
trials a whole prefix and Accept checks its exact input version before deriving
the suffix. Rejection consumes nothing. Frozen Boxes retain no callbacks or queue.
The [package guide](../extension/README.md#custom-block-flow) gives host wiring and
links the two-width retained SVG proof. Production engines still do not import
the facade, whose module location remains provisional.

This is a bounded region/flow bridge, separate from source-document Pagination,
span ownership/activation, search and dynamic constraints. Explicit core admission
uses `RenderNode.Custom` / `BoxCustom`, without table/image disguises or fabricated
source nodes. Source HTML admission is unchanged. Fragmentation, repeated headers
and the broader placeholder/interpolation concept remain future work.

## Scoped producer and formatter execution

BOX-EXT-05 implements `Producer`/`Container` declarations and per-run `Execution`
bindings. Descriptors retain immutable identity and copied inputs, without live
callbacks. Producers reuse admitted Content or use the configured text service
through `PreparationServices.PrepareText` and `PreparationServices.PrepareGroup`.
Copied string parameters have no interpolation semantics. Complete
formatters lay out prepared children and return ordinary Boxes. Optional intrinsic
providers have measurement-only services and checked finite min/max results.

Scoped services validate exact input/child admission, expire on return, and reject
cycles or re-entry. Configured layout services are reserved without borrowing a
paragraph session across user callbacks. Complete results place one intact issued
trial per required input, including empty children; native output from another
invocation, omitted input and undeclared duplication fail. This check is distinct
from deriving a parent Selection or advancing a flow register.

Each top-level invocation shares one cooperative work budget across nested
callbacks, service calls, fitting and intrinsic checkpoints. Scoped failures remain
failures even if ignored by the callback. Failed producer trees roll back newly
created preparations and preserve cleanup causes; successful preparation belongs
to the configured text service. Closing an executor never closes host resources.
Returned values retain no executor or temporary services.

The native contracts are `layout.ContainerExecutor` and `content.ProducerExecutor`;
its `PreparedInput` result holds a native snapshot/root/checkpoint association.
Execution implements these contracts, and application code injects it. Engine
packages do not import the facade. See the
[API guide and example](../extension/README.md#scoped-producers-and-formatters).
BOX-EXT-06 implements explicit CSS/flow embedding; placeholder/interpolation support has no
assigned stage and remains on the
[future-tasks list](../../css-box-layout/doc/Extension-Exec-Roadmap.md#future-tasks).

## Native retention and painting

The checked core boundary is `layout.NewRetainedBox(CompositionSpec, BoxAttachment)`.
Attachments retain original allocation rectangles, wide coordinate-parent origins,
paragraph owner widths/permissions, text bounds and cloneable payloads. Inspection
returns copied facts. `layout.WalkBox` provides declaration-order occurrences with
root-qualified paths. It performs no fitting or paint work.

`content.FitAlternative.Box` is the engine-owned native adapter. Its source handles
are detached inspection facts: `SourceIdentity()` preserves their qualification,
but they cannot create Content or resume fitting. `content.BoxOutputRetainer`
lets a paragraph adapter detach its own source associations without retaining the
mapper callback. Typography retains frozen paragraphs and declared borrowed fonts;
it does not retain source trees, preparation handles, sessions or checkpoints.

`content.ValidateBox` checks qualified coverage through all nested attachments.
Paragraph ranges and completion, structural opening/closing, marker and image
obligations survive zero occupied height. Overlap yields a structured
`CoverageError`. Repeated presentation needs future repetition authority; source
identity alone is not that authority. Manually assembled geometry makes no claim
about parent consumption or a parent's exact remainder.

`content.NewImageBox(ImageSpec)` accepts an explicit name, finite dimensions and
cloneable immutable resource. It allocates a generated source identity without
HTML decoding/fetching or implicit intrinsic sizing. `BoxImage` exposes copied
inspection; native HTML image loading remains outside the current profile.

Neutral and typography `paint.WalkBox` reuse retained paragraph/atomic traversal.
They preflight coverage, attachment kinds and required callbacks, then visit manual
children in declaration order. Box/marker/image rectangles use CSS pixels; typed
glyph origins use big points. Font/image resources must remain usable. The
[closed-service proof](../extension/testdata/proof/README.md) combines two extracted
scopes, an inline atomic, ordinary spacers and a supplied image, with sealed service
counters and a checked SVG. Neither core nor production pagelayout packages import
the facade; its module placement stays provisional.

The exploratory sections below also discuss **parent-selection composition** and
page arrangements. Those operations derive a parent remainder and remain proposals;
they are distinct from implemented assembly of finished Boxes.

## Starting point

The extension interface and language discussion takes inspiration from
[Typst's language and extensibility model](typst-language-and-extensibility.md),
particularly first-class content, document introspection, and measurement.
The immediate subject is first-class content; the broader introspection and
measurement interfaces remain open.

The proposed starting point is prepared flow material: structured boxes with
reusable paragraph preparation (khipus in the typography backend), before
receiving widths, line breaks, and page positions are selected. Layout and
measurement connect this value to the services in the `pagelayout` module.
Within that module, `content` provides neutral preparation and layout access,
`preparation/typography` supplies the typography adapter, and the root package
coordinates pagination.

There is a distinction from Typst's content model as described in the reference.
Typst content values exist before typography is prepared and can still undergo
semantic transformations. Our prepared material already commits to source
styling and selected fonts. It is a more specific kind of content value, with
a useful promise: it can be laid out repeatedly at different widths while
reusing its base preparation. This does not promise that later operations make
no shaping calls; manual alternatives can require lazy shaping.

**Remark**: Typst makes a distinction between content and *realized* content. Is
out prepared material the pendent to the latter? We will have an API for raw text
input as well, but for now we are concerned with module `pagelayout` and
therefore with prepared material. (End of Remark)

**Response:** Prepared material is a useful counterpart in purpose, but not an
exact counterpart to Typst's realized content. Typst defines realization as
applying styling and show rules recursively to produce elements that its engine
can process. Realization itself does not mean that paragraph shaping is already
complete. See the [realization subsystem](https://github.com/typst/typst/blob/main/crates/typst-realize/src/lib.rs).
Our preparation also commits to typography services and reusable base shaping.
The correspondence is therefore architectural rather than a matching pipeline
stage. "Prepared material" remains the more precise term for our API.

The scope is prepared material in this module. A future raw-text creation API
can feed that boundary; this discussion does not need to design it first.

## Proposed value semantics

A content value identifies an immutable prepared subtree. It can be stored in a
variable, passed to a function, returned from a function, and inspected. Using
it for layout leaves the value unchanged.

**Remark**: Typst supports context-dependent content, which is instantiated not
at the time of authoring, but at the time of usage/placement. I imagine a simple
piece of content like a page-number. In our content-model we are restricted for
such a "variable": The placeholder is not allowed to be a reason for re-shaping
the paragraph, i.e, not being RTL within an LTR context. This is not relevant
immediately, but please let's take a note for later discussion. (End of Remark)

**Response — deferred topic:** Record placement-dependent placeholders, with a
page number as the first example. Typst's contextual content can produce
different results at different insertion sites; see its
[context documentation](https://typst.app/docs/reference/context/).
For our prepared model, the proposed requirement is that resolving a placeholder
preserves the preparation of the surrounding paragraph. Whether the placeholder
itself can be shaped independently at resolution time remains to be specified.

Matching the surrounding writing direction alone is not a sufficient boundary
contract: replacement must also preserve the surrounding shaping and bidi
assumptions. Geometry is a separate question. A page number changing from 9 to
10 can change width without requiring surrounding text to be reshaped, but can
still affect line breaking and pagination. Later discussion needs to distinguish
reserved geometry from geometry resolved during fitting, including overflow and
evaluation under tentative page placements. No placeholder mechanism is selected
or admitted to the current content profile here.

The existing implementation already supplies most of the underlying concepts:

| Existing object | Role |
| --- | --- |
| `content.Box` | Qualified identity of an immutable source box |
| `content.PreparedSnapshot` | Preparation identity, coverage, and inspectable paragraph inputs |
| `content.PreparationSession` | Owned execution handles needed to measure and lay out |
| `content.FitFragment` and layout results | Frozen output from a particular layout operation |

See the [content guide](../content/README.md) and
[typography preparation guide](../preparation/typography/README.md) for the
implemented APIs and their contracts.

The proposed convenience is a single value that binds a subtree to its
preparation. It retains source identity and prepared metadata, without acquiring
receiving geometry or a consumption cursor.

## Initial Go API sketch

These declarations illustrate an initial handle for whole prepared subtrees in
package `content`; they are not an executable example or an implementation
commitment. They are insufficient as the complete user-facing content API:
the pouring model below also needs to represent a resumable remainder.

```go
// Material identifies an immutable, prepared block subtree.
// It contains no receiving geometry or consumption cursor.
type Material struct {
    prepared *PreparedSnapshot
    root     Box
}

func (p *PreparedSnapshot) Material(root Box) (Material, error)

func (m Material) Root() Box
func (m Material) PreparationID() PreparationID
func (m Material) Groups() []GroupInfo
```

Construction validates that the root is a supported block container covered by
the preparation. `Groups` describes the groups within that subtree, including
atomic interiors, in normalized structural order. Inspection returns copies and
preserves the existing qualified source identities. Box details remain available
through `Root().Info()`.

The sketch does not establish that every material value is eligible for every
pagination mode. Existing fitting and constrained-pagination profile checks
still apply.

## Execution and lifetime

The execution session remains separate from the material value. In the current
implementation, khipus belong to session-owned backend handles;
`PreparedSnapshot` deliberately retains no execution handles or session.
The phrase "boxes with khipus" describes their association for execution,
rather than direct ownership by an immutable content value.

A Starlark binding hides the plumbing behind an explicitly supplied layout
service. This example illustrates the relationship; exact service and unit
syntax remain provisional:

```python
# Illustrative extension-language syntax; widths denote CSS pixels here.
article = prepared.material(article_root)

def compare_widths(material, layout):
    narrow = layout.layout(material, width=180)
    wide = layout.layout(material, width=260)
    return (narrow, wide)
```

`article` remains reusable. Each result owns its particular geometry. The
service supplies the matching live session and explicit backend configuration,
and observes the existing serialization requirements.

Closing the execution session prevents further measurement, layout, and fitting
through that session. Material metadata remains inspectable, and existing frozen
output remains usable while its borrowed font resources remain valid. A material
value does not implicitly reopen or recreate preparation.

## Material and continuations

Internally, whole material and remaining material need distinct representations.
The existing fit operation returns alternatives containing frozen fragments and
exact continuations. It does not advance an invisible cursor inside the original
material value. This internal distinction need not appear as separate types in
the extension language.

A continuation retains its existing fitter and preparation qualifications.
Logical positions are inspection coordinates, not substitutes for continuations.
Keeping this distinction allows speculative layout and alternative selection
without changing the input value.

**Remark**: I understand the distinct internal paradigm and data-structure for 
remaining material. However, from an end-user perspective this is not self-evident.
Users will have a variable or register holding prepared material. Then they
should be able to use the API to fill this into frames (like water into a cup)
as much as will fit, keeping the rest. There is no cursor, but there is a cut-off.
The rest is then ready to be filled someplace else. We should think about 
a content abstraction which makes this possible, hiding the internals of sessions,
khipu, cut-off, etc. from the user. (End of Remark)

**Response:** Agreed. The public abstraction should describe content still
available to fill frames. Both an initial whole subtree and the remainder after
filling belong to that abstraction. A remainder is first-class content for the
next fill, even though internally it carries an exact continuation rather than
just another subtree root.

The proposed usage is:

```python
# Illustrative syntax; fill selects one result under a defined fitting policy.
content = prepared_content
first = fill(frame_a, content)
content = first.rest
second = fill(frame_b, content)
content = second.rest
```

Each result contains the fitted fragment, the remaining content, and an outcome
that distinguishes progress, exhaustion, and no fit. The assignment expresses
the user's consumption of material. The input value itself remains unchanged,
so it can also support trying an alternative frame before selecting a result.
A register operation could provide equivalent convenience; its update semantics
remain open.

The extension runtime hides preparation sessions, backend handles, fitter
identity, and exact cut-off state. It retains the execution resources needed by
live content values under an explicit host-owned lifetime. Frozen fragments keep
their existing independent lifetime. Hiding these details does not remove their
ownership requirements or imply that execution remains possible after the host
closes the session.

The remainder preserves split-box edges, consumed atomic interiors, source
coverage, and event history through the existing exact continuation. It is not
reconstructed from a text offset or reloaded as a new document. A later frame
may have a different width.

"As much as will fit" still needs a selection contract where several legal
prefixes exist. The public operation can select one under an explicit or
documented policy without exposing the internal enumeration. No fit leaves the
content unchanged; an error or interrupted search must not publish a provisional
selection. How a selected fragment becomes attached to a frame, and whether
`fill` itself performs that attachment, remains open. Manual filling also does
not bypass ownership and span rules when used within automatic pagination.

## Allowed operations and composition

First-class values can be passed and returned, but that alone does not define
what concatenation means. For prepared material, these are different operations:

- Sequence two existing block subtrees, preserving their paragraph boundaries.
- Join text into one paragraph, potentially requiring new whitespace processing
  and shaping.
- Insert the same material twice, requiring distinct occurrence identities for
  locations and a defined treatment of owning events.

**Remark**: I am unsure about operations on content. My immediate reaction would
be to just have creation of content and pouring/filling into frames as the
required operations, but that may be too limited for a real extension system.
Not sure what Typst-users do with the content model in practice.
We will have to think about the list of allowed operations on content diligently.
(End of Remark)

**Response:** Creation and filling are a credible initial scope for a pagination
extension interface. They already permit user functions to choose frames, try
alternatives, and pass the remainder onward. Minimal result inspection, such as
whether content remains and whether a fill made progress, is also necessary.
Composition need not be the next feature merely because Typst supports it.

Typst's documented uses include passing content into wrapper functions, joining
or repeating fragments, inspecting element fields, and returning replacement
content from show rules. These support reusable components and transformations;
they do not establish that the same operations belong on our prepared values.
See [content](https://typst.app/docs/reference/foundations/content/) and
[styling](https://typst.app/docs/reference/styling/). This is a set of documented
examples, not a survey of package usage.

The proposed operation inventory for further discussion is:

| Operation | Current design position |
| --- | --- |
| Obtain prepared content | Required starting point; raw-text authoring is separate |
| Store, pass, and return content | Fundamental value behavior |
| Fill a frame and keep the remainder | Central operation to design next |
| Inspect progress, exhaustion, and no fit | Necessary to control repeated filling |
| Measure or inspect structure | Related APIs requiring their own contracts |
| Concatenate, wrap, repeat, or transform content | Open; justify individually with concrete use cases |

Keeping an old value to compare alternative layouts does not by itself authorize
inserting its source material twice into one document. Repeated placement still
needs occurrence and owning-event semantics.

Source styling remains resolved in the original ancestry. Composing prepared
material does not by itself imply DOM reparenting, restyling, or preparation
under a new font selection.

The suggested next discussion is the fill operation and its content remainder:
the input value, selected fragment, remaining value, outcomes, and frame
attachment semantics. Block composition remains open alongside text joining and
repeated insertion. None of those operations is implied by the current sketch.

## Proposed discussion method: one complete filling interaction

The initial approach is to describe observable user behavior before refining Go
types. This is a starting point for discussion, not an agreed API contract.

The first example pours one article into two initially empty frames of different
widths, retaining the remainder after each fill:

```text
article = obtain prepared content

result = fill(article, first_frame)
place(result.fragment, first_frame)

result = fill(result.rest, second_frame)
place(result.fragment, second_frame)
```

This language-neutral sketch describes the successful path. Function names,
outcome handling, and the separation between `fill` and `place` remain open.
In particular, `place` does not yet specify an external rendering or delivery
effect.

The example provides four questions to settle in order:

1. **Meaning of a content value.** The working proposal is an immutable value
   representing material still available for layout. Whole articles and
   remainders support the same filling operations.
2. **Promise of filling.** Define selection among legal prefixes and distinguish
   progress, no fit, and exhaustion. Begin with empty frames; filling an already
   occupied frame needs an additional contract.
3. **Trial versus placement.** Try the same input in two alternative frames and
   keep one result. Determine whether filling produces a candidate or changes a
   frame immediately. Candidate production is the initial suggestion because it
   supports existing speculative layout; it is not yet a settled public model.
4. **Preservation across the cut.** Trace a paragraph split across unequal widths,
   including borders, margins, and source identity. The user sees remaining
   content while the implementation preserves its exact continuation.

After the basic interaction, test the proposed contract against an owning note
and a forced page break. These examples examine how manual filling relates to
the module's ownership, activation, and span rules.

The intended design evidence is a small set of examples with explicit observable
outcomes, followed by the smallest API that supports them. Composition and
contextual placeholders remain recorded topics rather than prerequisites for
this exercise.

The next discussion uses CSS Flexbox as a concrete target for the extension
interface, examining content, receivers, and the relationship between filling
and placement.

## Flexbox as an extension use case

The motivating use case is horizontal Flexbox layout implemented by an extension.
An author routes a container into a `flex` channel. The template has no permanent
receiver for that channel. For a page trial, the extension creates a receiver,
makes room by adjusting the main receiver, measures and arranges the container's
items, then returns control so the page layouter can fill the main area.
The flex sizing algorithm belongs to the extension; paragraph shaping and line
breaking remain native services. This is a proposed capability, not supported
behavior or a commitment to implement the full CSS Flexbox specification.

### Two collaborating extension responsibilities

The example combines two responsibilities that can belong to the same extension
package but need distinct host interfaces:

| Responsibility | Inputs and result |
| --- | --- |
| CSS formatting | Given a container, checked styles, item material, and available geometry, calculate item sizes and placements using native child measurement/layout services. Return the container layout. |
| Page arrangement | Given a page trial and eligible queued material, propose a new receiver and adjusted main geometry, invoke the formatter, and return a candidate arrangement with exact material consumption. |

A CSS formatting callback should not need access to template catalogs or page
registers. This also permits the same formatter to serve an ordinary flex
container inside main content. The page extension decides where the separate
`flex` channel is received. A channel name expresses routing, while formatting
mode determines how the container's children are laid out.

"Copy the template" is a useful user model for an isolated page arrangement.
The proposed implementation boundary is private trial geometry derived from the
immutable catalog. Adding a receiver is a new capability beyond current height
resolution. The host must validate its final geometry and include its frozen
content in the selected page. Rejecting a trial leaves the catalog and register
state unchanged.

### Measurement and child allocation

The Flexbox algorithm distinguishes base-size calculation, flexible-length
resolution, and layout at the resulting item widths to determine cross sizes.
Flex item generation also differs from ordinary block normalization, including
anonymous items for direct text. See the
[W3C Flexbox algorithm](https://www.w3.org/TR/css-flexbox-1/#layout-algorithm)
and [flex item rules](https://www.w3.org/TR/css-flexbox-1/#flex-items).

This suggests several services to examine, rather than one generic measurement
call:

- Enumerate the container's logical items with prepared material handles and
  copied, checked CSS properties.
- Obtain intrinsic contributions under explicitly defined sizing conditions.
- Offer an item a containing width, honor its source sizing, and inspect its
  resulting geometry.
- Retain the successful child layouts and position them in a container result.

The existing intrinsic and whole-tree layout APIs are starting points, not
complete Flexbox services. In particular, passing a containing width to current
`Layout` lets the source CSS determine the root's used width. This is the chosen
contract: a client can select containing space but cannot override a definite
source width. General Flexbox's alternate sizing rules are outside this increment.
Intrinsic contribution rules also need examination before reusing current width
bounds as flex sizing inputs.

Checked flex properties and item boundaries must survive loading and
normalization before preparation. Merely adding a callback after ordinary block
normalization is insufficient. The current content profile rejects flex
formatting and its unsupported properties; admission remains an explicit future
extension, with CSS parsing and cascade owned by `w3c-dom`.

### A first bounded example

For discussion, use a known-width, single-row container with three text items
in horizontal LTR writing. Initially require the complete row to fit on one
page. This bounds the example without deciding the eventual feature profile.

The extension reads item properties and measures as required, calculates their
widths, lays out their contents, and derives the row's height and placements.
The page arrangement reserves that height and adjusts the main receiver. The
page layouter then fits main content and validates the complete candidate.
Retained child output can be reused when the final constraints match; measuring
and filling need not entail two identical layout calls.

A final row that exceeds the available page area requires an explicit no-fit,
deferral, or alternative-selection outcome. Independently taking a prefix from
each item would introduce a separate flex-fragmentation contract. The general
case may require several item continuations within one opaque content remainder;
the initial whole-subtree handle alone cannot describe it.

### Page eligibility and acceptance

For this example, the `flex` material is activated by an owning anchor in main
content, and the complete row must remain on one page. Independent eligibility
is outside this example. Anchoring retains the existing permission to defer an
activated target; keeping the row together does not additionally require it to
share a page with its anchor.

For anchored content, reserving room for the row can move its owner out of the
main area. Placing the row before main is therefore provisional until final
main placement establishes activation. The extension's geometry, material
consumption, and adjusted main result must be accepted together. The existing
bounded constrained enumerator does not automatically cover this new family.

This example makes structured child access, native measurement, source-resolved
layout, composition of child results, and isolated page trials concrete API
requirements to investigate. It does not yet justify arbitrary editing or
concatenation of prepared text.

## API sketch for an anchored, indivisible flex row

The following sketches client Starlark code using proposed host bindings; it is
not executable against current APIs. It separates the client's container layout
function from its page-arrangement function. The host supplies checked styles,
prepared content, serialized execution, and native child layout. The script
supplies flex arithmetic and page geometry policy. The host owns validation,
page selection, and successor-state creation.

For the first worked example, use one main receiver and one proposed row above
it. The row contains three text block items with automatic source widths,
horizontal LTR writing, no wrapping, top alignment, and zero margins, padding,
and borders. Gaps are explicit. These are simplifying assumptions for the sketch,
not an agreed eventual Flexbox profile. Unsupported cases must be identified
before execution rather than silently treated as these simpler cases.
Under the chosen width contract, the script offers each auto-width item a slot
as its containing space. It has no used-width override. This illustrates a
restricted row arrangement, not complete CSS Flexbox sizing semantics.

### Values at the language boundary

| Value | Meaning |
| --- | --- |
| `Content` | Immutable prepared material. A whole container exposes logical items and checked computed styles. Exact remainders remain opaque. |
| `FormatContext` | One invocation's assigned container geometry and native services for intrinsic measurement, complete child layout, and result composition. |
| `CompleteLayout` | Frozen complete content output with sizes, occupied bounds, source coverage, and events. It retains no mutable execution workspace. |
| `AnchoredTarget` | Host-qualified queued channel item with its content and ownership association. Possession allows a trial, not unconditional placement. |
| `PageTrial` | Read-only page/state context plus services for deriving an isolated proposal. |
| `PageProposal` | Proposed receiver geometry and placed output, with consumption claims derived from host-qualified targets. It is not a selected page. |

The script does not receive session pointers, writable core nodes, raw khipus,
or editable source styles. It can retain content values; invocation contexts and
proposal builders cannot be retained beyond their calls. Builders freeze into
immutable proposals for return to the host. Service lifetime remains explicit
at the host boundary.

### Container formatting callback

```python
def format_flex_row(ctx, container):
    items = container.items()
    width = ctx.content_width
    gap = container.style.column_gap.resolve(ctx)

    metrics = [ctx.intrinsic(item) for item in items]

    # Extension code for this auto-width, zero-edge profile: choose slots
    # using the inspected material and available row width.
    widths = row_slot_widths(items, metrics, width, gap)

    children = []
    x = 0 * px
    height = 0 * px
    for item, item_width in zip(items, widths):
        child = ctx.layout_complete(item, containing_width=item_width)
        children.append(at(child, x=x, y=0 * px))
        x += child.size.width + gap
        height = max(height, child.size.height)

    return ctx.compose_complete(
        owner=container,
        content_size=size(width, height),
        children=children,
    )
```

`row_slot_widths` is an extension-defined function, not a native Flexbox
implementation hidden behind a service. The host performs child shaping and
layout; the extension decides receiving slots and positions. The example's
auto-width, zero-edge assumptions make slot, content and border widths equal. A broader
profile needs explicit edge, margin, alignment, and baseline contracts.

`intrinsic` returns defined native width facts. The extension derives the flex
contributions it needs under its supported profile; current intrinsic widths
are not assumed to implement every Flexbox contribution rule. The future service
must make measurement constraints explicit where those rules require them.

`containing_width` supplies the child's containing space for source resolution.
It does not replace the authored width. An auto-width child adapts under this
example's assumptions; a definite-width child would retain its source width.
`layout_complete` lays out all of the child without a finite-height cut. Its
success does not certify physical fit: occupied bounds can exceed offered
geometry and must remain visible for final checks.

`compose_complete` produces a source-associated container result with child
placements. The host checks complete item coverage, rejects foreign or duplicate
child output, and preserves source events and paint traversal. This composition
is a new service; it is not the existing vertical `ComposeFragments` operation.
The retained layouts are the actual output, so unchanged final constraints do
not require another round of identical child layout.

### Page-arrangement callback

The host invokes this callback with the FIFO head of `flex` when it is already
activated or is a possible target of current-span main material. For the initial
contract, conservative consideration of the current-span head is sufficient;
its anchor need not have appeared in a preliminary main layout. Final acceptance
still requires factual activation.

```python
def propose_flex_row(page, target):
    main = page.frame("Main")
    area = main.content_rect

    # Dispatches to the registered formatter for this content's layout mode.
    row = page.layout_complete(target.content, containing_width=area.width)
    gap = 12 * px

    if row.size.height + gap >= area.height:
        return no_proposal()

    row_rect = rect(area.x, area.y, area.width, row.size.height)
    main_rect = rect(area.x, area.y + row.size.height + gap,
                     area.width, area.height - row.size.height - gap)

    proposal = page.propose()
    receiver = proposal.add_frame(channel="flex", rect=row_rect)
    proposal.resize(main, rect=main_rect)
    proposal.attach_complete(receiver, target, row)
    return proposal.freeze()
```

Here both receivers have zero frame edges, and `Main` denotes the existing frame
handle selected for this example. The chosen policy reserves a positive-height
main receiver and proposes at most one row. Other placement policies can use the
same interface. The host checks positive receiver dimensions, occupied bounds,
page containment, overlaps, and any retained template constraints; the script's
height test alone is not acceptance.

`attach_complete` associates the complete result with its exact queued target.
It records a provisional whole-target consumption claim. The extension never
calls `Take` on a live register and never sets an anchor-active flag. The row has
no partial remainder in this example: its target is either left unchanged or
fully consumed in a derived successor state.

Host configuration associates the client's Starlark `format_flex_row` function
with the relevant container layout hook, and `propose_flex_row` with channel
`flex`. The Go integration invokes script functions through a generic callback
boundary; it contains no flex sizing algorithm. The extension is installed
before loading so property handling and item preservation can honor its declared
requirements. Registration syntax and loader integration are separate design
work. This example does not imply a built-in `register_flex` operation.

### Acceptance and outcomes

After the proposal returns, the host fits main content at the proposed final
geometry. Each complete candidate must satisfy all of the following:

- The row fits completely and is represented exactly once.
- The owner has already activated the target on an earlier page, or the final
  main fragments factually cover the owning anchor on this page.
- Source order, current-span restrictions, geometry, and other page contracts
  hold. No other material is consumed by implication.

The host assesses the complete page using its selection policy. A selected
candidate contains the frozen page and exact derived register/continuation state;
merely evaluating a proposal changes neither the input state nor the catalog.
The ordinary unchanged-template alternative remains available where deferral is
legal. If it places the anchor without the row, the target becomes pending under
the existing carry rules. If the owner has not previously activated the target
and the resized main misses the anchor, the row proposal is rejected.

`no_proposal()` means that this placement policy offers no arrangement for these
inputs. It does not prove that the document cannot be paginated. Unsupported
content, invalid geometry, backend failures, cancellation, and work exhaustion
remain distinct failures with causes; none silently becomes no fit. Repeated
invocations consume an explicit shared work budget and publish no provisional
best on interruption.

Formatting callbacks use a dedicated host service for nested child layout, not
reentrant calls through an already-borrowed public preparation session. The
service must preserve existing serialization and resource ownership. This is a
required new execution boundary, not something the current session API already
permits.

The initial validation examples are: a row and owner that fit together; a row
reservation that pushes its owner out; an already-activated row deferred from an
earlier page; an oversized row; and rejection of a trial followed by reuse of the
unchanged inputs. These examples precede decisions about Go interface signatures.

## Proposed package structure

Package placement follows the owner of the processing stage. Starlark can
present a convenient combined API without requiring one Go package to own all
stages. Three things remain distinct: general Go services and their contracts,
the Starlark bindings to those services, and the client's script implementing
the algorithm. The paths below are proposals unless identified as existing.

### Native contracts and implementations

| Module/package | Responsibility |
| --- | --- |
| `w3c-dom/style` and its checked CSS helpers | CSS grammar, declaration validation, cascade, and checked property values exposed to scripts. No flex sizing algorithm. |
| `css-box-layout/layout` | General layout building blocks: item views, intrinsic requests, source sizing in supplied containing space, child layout, geometry composition, and hooks for externally supplied container layout. Private implementations retain access to core trees and used-value machinery. |
| `pagelayout/content` | Prepared material values, source-qualified inspection, neutral frozen content output, and adapters from the CSS-core protocol to preparation services and source metadata. |
| `pagelayout/arrange` (new candidate package) | Page-arrangement callback contracts, target/frame views, and proposal operations. This is a public protocol, not a second pagination engine. |
| Root `pagelayout` | Private implementation of page trials, target qualification, proposal validation, factual activation, scoring, and exact successor-state construction. |
| `pagelayout/template` | Existing immutable catalog, frame descriptors, template geometry, and constraint services. It does not own execution callbacks that inspect content or pagination state. |
| `pagelayout/preparation/typography` | Existing concrete paragraph preparation/execution adapter; supports new neutral operations as needed, without owning Flexbox or page-placement policy. |
| `docrender/print` | Existing immutable print material and rewriting after layout. Flex formatting does not depend on it. |

There is no proposed Go Flexbox package. The client owns a script such as
`flex.star`, containing item sizing, alignment, and placement policy. The library
API must make those calculations possible without implementing them itself.

The existing `w3c-dom/style/display` already recognizes flex and grid as display
modes. Recognition is separate from support in content loading and core layout.
Supporting the algorithm in an extension still requires the host to preserve
the appropriate item structure and checked property values before preparation.

### Correcting the language sketch at the native boundary

The earlier `format_flex_row(ctx, container)` is a client script function. Its
Go-facing dependency is a collection of generic services, not a matching Go
Flexbox implementation. Low-level services in `css-box-layout` must not accept
`pagelayout/content.Material`, because that would make the core depend on its
caller.

The core services use qualified, read-only item handles and typed value
snapshots. Their paragraph requests use injected interfaces. `content`
translates core identities to source/preparation identities and owns the
corresponding execution access. The Starlark binding presents these as
convenient item/content objects while preserving identity and lifetime
qualifications. A generic host callback adapter invokes the client's script
when a container needs its custom layout, then validates the returned result.

The core result describes geometry and child placements. The content-level
result joins that geometry with source coverage, paint, events, and opaque frozen
paragraph payloads. Typography remains the implementation of those payloads,
not an import of the CSS core or root orchestration.

Complete exact-scope execution uses the neutral `content.FitFragment`, including
source coverage, paint, events and opaque frozen paragraph payloads. Typography
inspection recovers rendering data without importing the adapter into orchestration.
The separate whole-tree `content.LayoutResult` and `preparation/typography.Result`
remain native services. A richer allocation/bounds summary still needs design;
the exploratory `CompleteLayout` name is not an implemented result class.

### What can live in its own package?

Starlark bindings can be separate Go packages; client algorithms live in script
files. General native layout services and their callback contract can initially
remain in `layout`, with private adapter and invocation code beside the existing
implementation. Separate source files such as `format.go` and
`format_context.go` organize the services without exporting private machinery.
These names refer to generic formatting support, not a supplied flex formatter.

A package named `layout/extension` does not gain access to `layout`'s unexported
fields. If that package imports `layout` for its types and `layout` imports it to
invoke callbacks, the result is an import cycle. A separate low-level contract
package is possible only if its dependencies also sit below the engine. That
could require extracting shared geometry, identity, and style values. Do this
only when the concrete service contract demonstrates the need; do not copy
`Rect`, `Length`, or tree types into a parallel extension model just to obtain a
new directory.

`pagelayout/arrange` is a more natural separate contract package because its
values can depend on existing lower-level `content`, `template`, and `layout`
APIs without importing root `pagelayout`. It can declare callback and service
interfaces; unexported adapter types in root `pagelayout` implement them while
retaining access to pagination state. Frame and target operations are issued by
the host and validated against the current trial. The hook receives neither a
mutable `State` nor the internal page enumerator.

If the proposed `arrange` signatures turn out to need root `Page`, `State`, or
`Candidate` types, keep the first contract in the root package instead. Do not
duplicate those types or use untyped payloads to force separation. The concrete
trial/proposal signatures decide whether the separate package is worthwhile.

For temporary builders and services, use host-created closures or interfaces
whose private implementations enforce invocation lifetime. Immutable outputs
can have private backing data and copied inspection methods. No exported node
pointer, session internals, `unsafe` access, or global mutable registry is needed
merely to permit an external implementation.

### Import direction and wiring

The proposed package imports are acyclic; arrows below mean imports, not callback
execution order:

```text
pagelayout/content   --> css-box-layout/layout, w3c-dom styling
preparation/typography --> pagelayout/content, typography services
pagelayout/template  --> lower-level styling and geometry services
pagelayout/arrange   --> content, template, layout
root pagelayout     --> arrange, content, template, layout
Starlark bindings  --> the relevant native contracts and Starlark runtime
application host   --> bindings and selected native backends
```

The client's Starlark code calls the bound services; it is not a Go import in
this graph. `content` never imports `arrange` or the root package, and `arrange`
never imports the root package. Native libraries do not import Starlark. The
application assembles explicit per-run configuration. Loading establishes
supported style/item profiles; generic layout and page hooks receive Go adapters
that invoke the client's Starlark functions. These are coordinated registrations
with different owners, not an implicit process-global plugin registry.

Source CSS values are projected into detached layout inputs at the existing
`content` bridge. The precise home for additional typed flex parameters remains
open: common used-layout values may extend core style input, while independently
owned property records may warrant a small lower-level value package. The CSS
core must not reach back into CSSOM or the language runtime to interpret raw CSS.
An arbitrary mutable `map[string]any` is not a substitute for this contract.

### Starlark bindings above the native APIs

Bindings belong in the application host or a separate integration module above
these libraries. An illustrative structure is:

```text
<starlark-host>/
    binding/format/    # generic layout services and script callback adapters
    binding/content/   # prepared material and immutable results
    binding/page/      # anchored targets and arrangement proposals
    binding/print/     # existing docrender/print inspection and rewriting
```

These packages may share one interpreter and expose a coherent script namespace.
The directories do not imply separate runtimes or require four packages from
the outset. The native libraries do not import the binding module. In particular,
a binding that imports `docrender/print` need not introduce a rendering dependency
into `pagelayout` or `css-box-layout`. Clients write scripts, not implementations
of Go interfaces. Those interfaces are the machinery used by the host and its
bindings, while the actual layout algorithm remains in client Starlark code.

The binding performs value conversion, preserves opaque identities, and reports
native errors. It does not conceal flex arithmetic in Go helpers. For example,
`flex_item_widths` in the earlier sketch must be defined by the client script.
Only its inputs and lower-level measurement/layout services come from the host.

### Relationship to the print extension API

The existing [print rewrite implementation](../../docrender/print/rewrite.go)
already separates `Transform` and callback-scoped `Emit` from private
accumulation, validates emitted values, and publishes immutable output only on
success. That pattern applies to formatter child services and page proposal
builders, including expiration and preserved errors.

The difference is the information available at each stage. Print rewriting acts
on completed operations. Formatting needs native child layout while the result
is being constructed; page arrangement additionally depends on anchors and
pagination alternatives. Those dependencies require private host adapters, but
do not require exposing the private data they use.

The current priority is the bottom-up inventory below, restricted to `pagelayout`
and core geometry services. A later client-side Starlark example can test those
building blocks, with no flex algorithm hidden in the host. No new package
scaffolding is required for the discussion.

## Bottom-up API inventory: content, geometry, and page arrangements

This inventory describes useful types and operations, not final signatures.
Names are provisional. It covers the `pagelayout` module and supporting core
geometry; CSS grammar extensions, formatter registration, and Starlark runtime
design remain outside this pass. The native APIs provide general services.

### 1. Numeric geometry

Owner: `css-box-layout/layout`, reused by `pagelayout`.

| Types | Candidate operations |
| --- | --- |
| Existing `Rect`, `Edges`; small `Point` and `Size` values if useful | Construct and validate finite geometry |
| Rectangles in one explicit coordinate space | `Translate`, `Inset`, `Contains`, `Intersects`, enclosing `Bounds` |
| Existing `LayoutGeometry`, with `RelativeTo` | Resolve a box's coordinates relative to the result root |

These are value operations, without content, source identities, fonts, or
sessions. Use CSS pixels consistently and distinguish origins explicitly.
Negative positions and zero dimensions are not inherently invalid geometry;
receivers have their own stricter validation. Enclosing bounds need not describe
the occupied shape exactly. Shared containment/touching-edge tolerances must
remain consistent with page acceptance.

The current geometry structs already exist; the proposed checked helper surface
is new where no equivalent operation exists. A separate geometry package is not
required merely for exposing helpers to a binding.

### 2. First-class content

Public owner: `pagelayout/extension`; native preparation/source support belongs
to `pagelayout/content` and exact structural state to the CSS layout core.

`Content` is the working public name for an immutable value describing prepared
material still available for layout. It refines the earlier whole-subtree
`Material` sketch. Whole material and exact remainders have the same public type
and can both be supplied to filling operations. A content value has no final
receiving geometry and does not advance when inspected or tried.

| Candidate operation | Meaning |
| --- | --- |
| `extension.NewContent(prepared, root)` | Obtain a whole prepared subtree after identity and coverage validation |
| `content.Info()` | Inspect source root, preparation identity, and copied metadata; distinguish source identity from the remaining selection |
| `content.Empty()` | Report material exhaustion, not absence of visible ink or nonzero dimensions |
| `content.Items()` | Inspect remaining immediate layout items; each item can provide a supported scoped `Content` view |

`Items` describes structural child access, not Flexbox item-generation rules.
The implemented API below separates read-only item inspection from obtaining
an independently executable content view. A continued child requires exact
scoped execution support; it must never be reconstructed as a whole subtree.

The private representation retains source/preparation qualification and, for a
remainder, exact fitter/checkpoint state. The execution service borrows live sessions;
the script receives no cursor or khipu. Existing `Box`, `PreparedSnapshot`,
`Fitter`, and `FitContinuation` provide the basis. `Empty` is separate from
invalid-handle detection: the zero value need not mean valid exhausted content.

### 3. Execution services and their results

Public owner: `pagelayout/extension`, using native `content`/core services and
explicit backends supplied by the host. `LayoutService` already hides the matching
session, backend, and cancellation/work accounting from the script. It does not
discover fonts or install an implicit typography backend.

| Operation | Status and purpose |
| --- | --- |
| `service.Intrinsic(ctx, content, request)` | Implemented: source-resolved width contributions of the exact available scope; see the intrinsic-measurement contract below |
| `service.Layout(ctx, content, request)` | Implemented: complete exact-scope layout at a containing width, without a finite-height cut |
| `service.Fit(content, receiverSize, options)` | Proposed facade operation: all prefix choices with frozen output and exact rest; native enumeration exists |
| `service.Fill(ctx, content, request)` | Implemented: one selection under explicit `MostProgress` policy after complete enumeration |

`LayoutRequest.Width` supplies the containing width, with source width and edges
resolved normally. No assigned-root-width capability is planned. The complete
layout may overflow and is not itself a proof of
fit. An absent height limit is a semantic option, not an enormous numeric height.

The useful shared result concept is `Selection`: a host-created association of
frozen output, remaining content, and progress/completion facts. Whole layout
produces an exhausted remainder; each fit choice may leave a suffix. The exact
Go representation can remain separate result types if that is clearer, but the
binding should expose the same `fragment` and `rest` relationship. Users cannot
fabricate a valid association between arbitrary output and an arbitrary rest.

```text
choice = service.fill(content, receiver_size, policy)
fragment = choice.fragment
content = choice.rest
```

No fit leaves nonempty input unchanged. Exhausted input and logical progress
without visible ink are distinct cases. Work interruption and errors return no
partial choice set or provisional selection. Stop-boundary facts remain
available where required by span orchestration. Assigning `choice.rest` updates
the user's variable, not the original value or a pagination register.

`Intrinsic`, `Layout`, and `Fill` execute whole and exact remaining scopes through
one service. Native whole-tree operations remain useful for original roots;
scoped execution instead uses retained structural programs and paragraph
checkpoints. Measurement returns scalar widths, while layout/filling return the
frozen selection and exact rest association. No operation reconstructs a
remainder from the original source root or logical text position.

Execution-service infrastructure is therefore already present: host configuration,
serialized access, qualification, closure, work limits and transactional failures.
The remaining work concerns operations and their sizing semantics. No additional
execution package or public session abstraction is indicated by the current needs.

### 4. Frozen material and placement

Owner: `pagelayout/content`; geometric transforms delegate to core helpers.

`Fragment` is a working common name for frozen output from complete layout or
finite fitting. It has source coverage and paint/paragraph output, but no live
execution service or consumable cursor. Complete versus partial describes
coverage, not a need for unrelated physical output models.

| Candidate operation | Meaning |
| --- | --- |
| `fragment.Metrics()` | Inspect allocated border size and occupied layout bounds as distinct values |
| `fragment.SelectedRoot()` / selected children | Inspect the actually selected structure, effective edges, and source association |
| `Place(fragment, origin)` | Create an immutable placement descriptor without changing the fragment |
| `placement.Bounds()` | Express occupied bounds in the enclosing coordinate space |

Occupied layout bounds are not automatically exact glyph ink bounds. Margins
remain separate from border sizes and require the enclosing composition's rules;
the current `Extent` alone does not answer every sizing question.

A `Placement` consists conceptually of a fragment plus an origin. Translation
does not rerun layout, restyle content, scale glyphs, or change the fit remainder.
Conversion must respect existing `RelativeTo` geometry and receiver-relative
paragraph origins; adding the same offset to every nested rectangle is wrong.

`FitFragment` and `SelectedBox` already supply much of this model. A neutral
complete-layout payload and general placement descriptor are proposed additions.
Retained frozen output remains usable after session closure while borrowed font
resources remain valid.

### 5. Checked composition of frozen material

Owner: `pagelayout/content` for material ownership; the CSS core handles numeric
placement and geometry aggregation without knowing fonts or source documents.

```text
service.Compose(ownerContent, request) -> Selection
```

In its complete mode, this operation certifies a complete layout of a supported
container from its already-laid-out children. The client calculates sizes and
positions. The service preserves the owner's decoration and each child's
geometry, frozen paragraphs, source coverage, and events, and verifies complete
nonduplicated coverage. It does not choose an arrangement algorithm or reshape
the children. Its result has an exhausted remainder for that owner content.
The detailed proposal below adds prefix composition and uses child `Selection`
values, rather than fragments alone, as evidence of exact consumption.

Composition and physical acceptance remain distinct. Occupied bounds outside
the allocation must stay inspectable; placement into a finite receiver requires
an explicit final fit check. Any overlap policy belongs to the enclosing layout
contract, not a universal rectangle helper.

This is neither text concatenation nor creation of new unsized content. The
existing `ComposeFragments` specifically performs vertical flow composition of
independent fitted roots with margin handling; it does not supply arbitrary
child coordinates. The proposed composition is additional capability with its
own source and coordinate contract. Prefix composition is specified below;
arbitrary disjoint residuals, repeated source placement, and combining unrelated
documents remain separate questions.

### 6. Template/frame inspection and page proposals

Owners: existing `pagelayout/template` inspection and root `pagelayout` execution;
a future `arrange` package may expose the proposal protocol.

| Types | Candidate operations |
| --- | --- |
| Existing `Catalog`, `Template`, `FrameInfo` | `Lookup`, `Frames`, `FramesForFlow`, and copied geometry/sizing inspection |
| `PageTrial`, `Target` | Inspect current-page geometry and the exact channel head through `Peek(channel)` |
| `PageDraft`, trial-qualified `FrameRef` | `AddFrame`, `SetFrameRect`, `Attach`, `Freeze` |
| `PageProposal` | Return an immutable arrangement for host completion and assessment |

`Target.Content` is the current head's exact available material, not simply the
whole `Box` returned by a source bank. Its activation/eligibility facts are
read-only. `Peek` does not skip obstructing FIFO heads or authorize placement.

`Attach(frame, target, selection)` uses a result from layout, fitting, or checked
complete composition. It records exact output and remaining material together;
raw painted geometry alone cannot establish source consumption. The host checks
that the result belongs to that trial's target and permitted source range.

The draft is private to one trial. Dynamic frames receive qualified identities;
they do not pretend to have authored template source records. Geometry changes
must be checked against the permitted edit/constraint contract. `Freeze` freezes
a proposal, not a selected page. The host subsequently fits main, verifies
factual activation and physical acceptance, and derives the complete candidate
state. The existing page-selection machinery remains responsible for choosing it.

Template inspection exists. Arbitrary frame insertion/editing and the proposal
surface are new. No mutable template catalog or live register is exposed.

### Priority within this inventory

The smallest useful foundation is geometry values, `Content`, layout/fitting
selections, and frozen fragment inspection. Complete source-resolved layout and
checked composition extend that foundation for client-defined arrangements.
Page drafts then connect those results to the existing pagination engine.
The earlier whole-subtree `Material` sketch is only a starting representation;
it must not displace the agreed content-and-remainder behavior.

### Assessment after complete layout

Whole material, exact remainders, extracted blocks and extracted paragraphs support
both `Layout` and `Fill` through the same service. `Layout` answers “How tall is all
of this available material at this containing width?” and retains the frozen
output for inspection and later placement. Success exhausts exactly that input
scope; extracted children leave their parents unchanged. Already exhausted input
keeps the validated no-work behavior. Errors, cancellation and work limits publish
no partial selection and preserve earlier trials.

Both operations honor source widths and ordinary margins. A block with source
width 200px keeps that content width when offered a 120px target. `Fill` cannot
accept its oversized root. `Layout` exposes the result for inspection, letting
the extension choose a different target or arrangement. A detached paragraph
uses the supplied width as its line measure without its owner's box decoration.

The implementation retains the existing boundaries:

- `extension` owns the operation, service qualification and exact input/output/rest
  association. Both operations return `Selection` and the shared finished `layout.Box` output.
- `content.FitRequest.Complete` requests completion from the exact scoped program
  and checkpoint. The bridge validates preparation and freezes neutral output.
- The CSS core resolves source sizing, traverses the available scope and assembles
  geometry. Completion publishes only complete alternatives and retains finite
  overflow, while finite fitting still requires physical acceptance.
- `GroupFitRequest.Complete` asks typography to complete the exact suffix without
  a height cut. A paragraph trial assembles that suffix; its actual line bounds
  determine completion. Atomic interiors use this explicit protocol as well.

No guessed large height, infinity, repeated larger trials or
`DeferVerticalBounds` represents completion. Numeric representation limits remain
checked. Missing backend completion is a protocol error. The implementation uses
existing paragraph prefix selection after assembly, so accepted discretionary
carry and atomic interiors remain exact without another breaking trial.

Regression coverage includes changed-width remainders, equal-position checkpoint
identity, child boundaries, consumed opening/final closing edges, authored and
percentage widths, negative margins, empty material, text overflow, failure
preservation and frozen rendering after closure. Real-font continuations match
independent native finite resumption for both manual hyphens and inline atomics.

A combined allocation/bounds summary remains open. `Geometry`, `UsedValues` and
`Paragraphs` expose source-resolved allocation and positions; `Extent` gives
nonnegative extent from the receiver origin, including positive occupied bounds
and root margin advances. It is not a full bounding rectangle for material at
negative coordinates, or a glyph ink measurement. Paragraph allocation needs its
own description despite having no enclosing block in published geometry.

**Intrinsic measurement is implemented.** The
[contract](#intrinsic-measurement-of-available-content) keeps source sizing
authoritative for block contributions, uses the exact available paragraph
material and distinguishes those results from physical fit. Whole and continued
scopes share one operation; the request contains only `Width`.

Expose all fit alternatives when a concrete client needs its own prefix choice.
The anchored row that stays on one page needs complete children and does not yet
motivate that surface. Finished children now compose through shared Boxes;
parent-selection composition remains later. Native `ComposeFragments` provides
vertical placement, not checked parent consumption or a checkpoint join.

For that bounded row, today's `Fill` is already useful: try each child at the
available height, require an exhausted rest and inspect its output. Complete
layout supplies required-height and overflow inspection independent of page
acceptance. Frame editing, page proposals and Starlark bindings remain subsequent
work.

## Width contract: honor source sizing

The agreed direction is to honor the author's source width rules. The extension
supplies the containing/target width; the host resolves the content using its
existing style. There is no separate operation for assigning a replacement used
root content width. The earlier override modes and special root-margin policy
are not part of this design.

### Adaptation does not guarantee fit

The authored width is a rule; the target width provides its layout context.
Ignoring margins, borders and padding, a 200px target gives:

| Source rule | Resolved block content width |
| --- | --- |
| `width: auto` | 200px |
| `width: 50%` | 100px |
| `width: 300px` | 300px |
| `width: 150%` | 300px |

A definite length is the clearest example of a width that does not adapt to the
available space. Percentages and `auto` usually respond to that space, but they
do not guarantee physical fit:

- A percentage can exceed 100%.
- Under the current content-box model, `width: 100%` plus 10px left and right
  padding produces a 220px border box in a 200px containing width, with no borders.
- An auto-width block can fit while an indivisible descendant or unbreakable text
  overflows it. Sufficiently large non-content edges can also exceed the target.

These examples follow the [CSS width and normal-flow sizing rules](https://www.w3.org/TR/CSS2/visudet.html#blockwidth)
and the current core resolution. Width overflow remains a layout/acceptance fact;
it is not permission to change source styling. Padding and borders are not
silently removed, percentages are not capped at 100%, and explicit widths are
not shrunk to make a trial succeed.

### A simpler shared service contract

Keep the current finite `FillRequest` and use the same meaning of `Width` for the
complete-layout operation:

```go
// Complete layout in package extension.
type LayoutRequest struct {
    Width    float32 // containing width, CSS pixels
    MaxSteps uint64
}

// Existing request, unchanged.
type FillRequest struct {
    Width, Height float32 // containing/receiving width and finite receiving height
    Policy        FillPolicy
    MaxSteps      uint64
}
```

Both operations resolve source width, percentages, margins, padding and borders
normally. They differ in what happens to the resulting material:

- `Layout` completes the input scope and retains finite overflowing
  output for inspection. It does not certify receiver fit. Invalid or unsupported
  layout, cancellation and work limits remain errors.
- `Fill` accepts only supported prefixes within the finite receiver.
  If an oversized root prevents any progressing fragment, the input is returned
  unchanged with no fit. An overflowing later child need not prevent an earlier
  prefix from fitting.

For example, `width: 300px` remains 300px in a 200px target. The extension may
choose another target or arrangement, or report that this arrangement cannot
fit. It may not ask the host to reinterpret that width as 200px. Offering a new
valid containing width can change percentages and auto widths according to the
source rule; it does not change the rule itself.

Width and height inputs remain finite and nonnegative; zero is a definite zero.
No-height-cut layout is a distinct operation, not a huge-height request to Fill.
Normal root-margin resolution remains in force. There is no independent width
assignment, root auto-margin reset, or new three-width request. A separate
percentage basis and physical receiver can be reconsidered only if a concrete
supported use case requires it.

Detached paragraphs keep their existing contract: the supplied width is their
line measure, and their source owner remains outside the layout scope. Group and
owner identity and typography stay intact. Paragraph extraction does not grant
permission to reconstruct its parent at a width that contradicts source styling;
future composition must validate the parent's source constraints.

Whole content, extracted items and remainders retain the same exact-state rules.
Changing a target re-resolves available geometry without replaying consumed
material or resizing accepted atomic interiors. Child trials do not consume their
parent, and all source styles remain unchanged.

### Consequence for the motivating row

An extension can choose receiving slots for auto-width items. In the earlier
zero-edge example, an auto-width item offered a 150px slot resolves to 150px
without any override. Items with definite source widths keep those widths;
percentage items follow the actual containing context rather than an invented
basis selected solely to force a desired numeric width.

This scope does not promise full CSS Flexbox sizing. In CSS Flexbox, an authored
width can contribute a flex base size, with flex properties permitting growth
or shrinkage. That behavior is part of CSS's formatting rules, rather than a
blanket disregard for authorship; see the [flex shorthand](https://www.w3.org/TR/css-flexbox-1/#flex-property)
and [flex-basis rules](https://www.w3.org/TR/css-flexbox-1/#flex-basis-property).
The current API deliberately does not add that alternate sizing mechanism.
A restricted row example remains useful without making a full Flexbox claim.
Complete layout and finished Box composition are implemented; parent-selection
composition remains later work.

## Intrinsic measurement of available content

`LayoutService.Intrinsic` describes the material available in
its particular `Content`, whether whole, continued, or extracted. It produces
width facts without consuming material, creating a `Selection`, or freezing layout.

### Which width facts?

Natural content sizes and a styled box's sizing contributions are different
questions. CSS also distinguishes [intrinsic sizes](https://www.w3.org/TR/css-sizing-3/#intrinsic-sizes)
from [intrinsic contributions](https://www.w3.org/TR/css-sizing-3/#intrinsic-contribution),
whose full outer-box definitions include margins. Our existing native
[`MeasureIntrinsic`](../../css-box-layout/layout/intrinsic.go) instead reports
source-resolved **border-box** contributions, excluding the root's own margins:
a definite source width supplies both endpoints; auto width measures content.

The extension operation retains that native contract.
For blocks, `MinContent` and `MaxContent` mean the border-box contributions under
our supported source-sizing rules. For detached paragraphs, they mean natural
inline widths, with no owner box. These are not a pair of permitted replacement
widths, a guarantee against overflow, or complete CSS Flexbox contributions.
This naming follows the existing geometry value type; the box convention must
be part of the method's contract rather than inferred from the field names.

Clients measure the block directly when they want its sizing contribution.
They do not need to extract its paragraphs, whether the source width is fixed or
auto. For an auto-width block, the engine measures and aggregates the relevant
children internally. For a fixed-width block, its authored width determines the
contribution even when its text could occupy less space.

Paragraph extraction serves a separate, optional question: what are this
paragraph's natural inline widths independently of its owner's box? That question
can be useful for inspecting or diagnosing content inside either a fixed-width
or an auto-width block; it is not a step required to size the block. Through the
measurement API, `Item.Content()` supplies the paragraph view for that
query. Extraction creates an immutable view: it does not remove the paragraph
from its parent, restyle it, or change the width used when laying out the parent.
Observing text widths never authorizes shrinking an authored fixed-width block.
A general natural-content query for arbitrary styled block trees would need its
own agreed semantics.

Here, "inspect independently" means an optional extension-level measurement
request, not metadata inspection through `Item.Info()`. An extension obtains a
`ParagraphItem` through `Content.Items()`, calls its existing `Item.Content()`
method, and passes that paragraph content to `LayoutService.Intrinsic`. This uses
the same general measurement operation;
there is no additional paragraph-inspection method to introduce. The future
Starlark binding would expose this sequence through the same content abstractions.

Internal block measurement has a different entry path. The CSS core traverses
the available block scope and invokes the native prepared-group measurer through
the content bridge where content-based sizing requires it. It does not call
the public `Content.Items()` method, extract public child handles, or reenter
`LayoutService`.
The internal paragraph-measurement capability is necessary for auto-width block
measurement. Offering that capability on an independently obtained paragraph
`Content` is a client-facing use of the same machinery, not a prerequisite for
measuring a block. For a definite-width block, the contribution query
can determine its width from source sizing and edges without measuring its text.

### Public API

```go
// Package extension.
type IntrinsicRequest struct {
    // Definite containing width in CSS pixels, for source-size resolution.
    // Finite and nonnegative; zero is a definite zero, not "unknown".
    // This is neither an assigned content width nor a line-breaking measure.
    Width float32
}

func (s *LayoutService) Intrinsic(
    ctx context.Context,
    input Content,
    request IntrinsicRequest,
) (layout.IntrinsicWidths, error)

// Existing css-box-layout/layout value type, reused directly:
// type IntrinsicWidths struct { MinContent, MaxContent float32 }
```

The result contains finite CSS-pixel values with `0 <= MinContent <= MaxContent`.
It contains no source handles, geometry, checkpoint or execution ownership, and
remains usable after closure. It certifies no consumption or parent composition.
`Layout` remains the operation for actual height, line placement and overflow at
a supplied containing width. Intrinsic measurement does not find its answer by
trying extremely narrow/wide layouts or searching for a fitting width.

There is no iteration toward a stable width. Measurement traverses the
available tree, scans prepared paragraph material and evaluates supported break
opportunities. Those operations contain ordinary loops and recursion, but do not
repeatedly lay out content until an answer converges.

The intrinsic request has no `MaxSteps`. In `Layout` and `Fill`,
that field bounds counted core work, such as structural traversal and paragraph
alternatives; exceeding it fails the operation rather than publishing an
approximate answer. It is an execution budget, not an iteration count or accuracy
setting. No intrinsic step counter is exposed.
Cancellation through `context.Context` and existing backend limits still apply;
a public intrinsic work budget is a separate design decision. Cancellation is
cooperative and is not a deterministic work bound.

All service/preparation qualification, serialization, cancellation and closed
resource rules apply as for `Layout` and `Fill`. An error returns zero widths
with its original cause and operation/source context; callers must check the
error because a successful zero pair is meaningful. Exhausted input returns
`{0, 0}` without backend work, after the same validation and availability checks.
The query does not service-bind an otherwise independent whole-content value.

### Whole and continued scopes

| Input | Meaning of the result |
| --- | --- |
| Whole block | Source-resolved border-box contributions of the complete subtree, excluding the root's margins. |
| Continued block | The same calculation over the exact remaining subtree and retained container obligations. Consumed siblings and paragraph prefixes are absent. |
| Whole paragraph | Natural inline widths of the complete prepared group, including its available inline atomics, excluding its owner's box styling. |
| Continued paragraph | Natural inline widths of the exact suffix, including committed post-break carry and the remaining atomic occurrences. |

For an auto-width block, the core aggregates the available children's horizontal
contributions using its ordinary normal-flow rules, then adds the root's retained
horizontal padding and borders. Child margins participate in their contributions;
the root's own margins remain excluded. Auto margins have no distributed free
space during intrinsic measurement. Signed advances require checked arithmetic.
A definite source width, including a percentage with a valid definite basis,
contributes that resolved width plus the root's horizontal padding and borders
at both endpoints, even when the remaining text would naturally be wider.

Continuing containers retain their side edges. Consumed top edges remain consumed
and closing edges remain pending, although vertical dimensions do not add to a
width result. Removing a fully consumed wide child can reduce an auto parent's
widths. A fixed-width parent keeps its width while any of its content remains.
An exhausted value contributes zero even though `Info().Root` still identifies
that original fixed-width box.

An unconsumed empty paragraph can measure `{0, 0}` without being exhausted.
An empty block can still contribute its authored width and horizontal edges.
Measurement never changes `Content.Empty()` or substitutes for completing those
structural obligations.

For paragraphs, min-content uses the supported legal break opportunities;
max-content suppresses optional breaks while retaining mandatory boundaries.
Source typography, whitespace rules and hyphenation policy remain authoritative.
Widths describe natural advances, not glyph ink bounds or glue stretch/shrink.
No paragraph line measure is imposed by `request.Width`.

For example, assume prepared character advances of 10px and spaces of 5px for
`AAAA BBB CC`. After accepting `AAAA` and its following break, the exact remaining
material is `BBB CC`. With a 200px containing context:

| Measured scope | Whole `(min, max)` | Remainder `(min, max)` |
| --- | --- | --- |
| Detached paragraph | `(40, 100)` | `(30, 55)` |
| Auto block, 5px padding on each side | `(50, 110)` | `(40, 65)` |
| 300px-wide block, same padding | `(310, 310)` | `(310, 310)` |

The fixed block's contribution remains 310px even in a 200px context. Measuring
that block requires no paragraph extraction. The paragraph row shows an optional
independent observation of its text, not an alternative width for the block.
Neither query changes what subsequent `Layout` does with the fixed block.

### Exact remainder measurement

The logical text position is insufficient. A selected discretionary break can
leave replacement material at the start of the suffix, including empty or
zero-advance carry. That exact carry participates in both width calculations;
the pre-break material on the accepted line does not. Max-content may suppress
future optional breaks, but it cannot undo the already accepted break. The
service must pass its retained checkpoint through to the paragraph engine.
It must not slice source text, reprepare a substring, subtract prefix widths,
or measure `Content.Info().Root` as if it were the available material.

Consumed inline atomics contribute nothing to the suffix. Their accepted
realizations remain immutable evidence and must not be remeasured or resized.
Unconsumed atomics supply their own source-resolved intrinsic border widths;
the paragraph includes their horizontal margins exactly once. Those widths can
change with a legitimately changed resolution context. Measurement does not
need final atomic heights or frozen interior layout. Identity validation can
retain consumed-occurrence facts without including them in the numeric result.

Each extracted child keeps its existing scope and service qualification. Querying
a child or a parent remainder advances neither. Distinct checkpoints at the same
logical position remain distinct; any future cache must include exact scope and
checkpoint identity, preparation and resolution context, not merely a group ID
or text offset.

### Percentage and profile limits

`Width` supplies the definite containing context for resolving the root's source
width and edges. For example, a root with `width: 50%` in a 200px context has a
100px contribution before its horizontal edges. It does not force an auto root
to occupy 200px during intrinsic measurement.

That context does not invent a definite width for every descendant. In an auto
intrinsic calculation, a descendant percentage can depend on the very width
being measured. A detached paragraph likewise has no chosen line measure from
which to resolve a percentage-width inline atomic. Such unresolved dependencies
must produce a checked unsupported-measurement error, preserving source and
cause; do not substitute `request.Width` as the missing basis. Full CSS cyclic
percentage rules are a separate profile extension. This retains the native
measurement restrictions rather than quietly broadening them.

The existing bounded manual-hyphenation measurement profile also remains a
limit: layout success does not imply that every policy is intrinsically
measurable. Unsupported alternatives, unresolved dimensions, numeric failures,
work limits and cancellation return errors without a partial pair. Missing
backend capability never triggers implicit preparation or approximate measurement.

### Execution boundary and evidence

`extension` validates lifecycle, input and width, reuses the exact scope's fitter,
and calls `content.Fitter.MeasureIntrinsic`. The request has no `MaxSteps`.
Measurement does not bind independent input to the service. Zero results for
exhausted content still require valid, available execution.

The content bridge reserves preparation and borrows matching group handles.
The core projects the available structural scope into private per-call scratch,
omitting consumed children/atomics and opening edges. Its existing intrinsic
arithmetic handles source widths and nested contributions. Paragraph requests
carry cloned opaque checkpoint evidence and consumed atomic identities; no
logical offset is used to reconstruct state.

Typography forwards `paragraph.MeasureRequest.Prefix` to khipu's intrinsic
request with its matching immutable checkpoint. Measurement begins at the exact
suffix, using retained post-break material without rediscovering the accepted
split. Atomic ranges must cover exactly the unconsumed occurrences. No binding,
layout trial, final atomic height or vertical metrics are needed. Source
incarnation, occurrence association, signed arithmetic and numeric bounds remain
checked. Whole and continued measurement use the same underlying algorithm.

Regression coverage includes source widths and percentage contexts, nested
remainders, consumed wide siblings, exact checkpoint identity, empty versus
exhausted material, manual carry including empty/silent replacements, consumed
atomic ranges, foreign/closed/reentrant execution, cancellation, failure/retry
and unchanged later layout. Pinned real-font proofs compare manual suffix widths
with independently prepared post-break spelling, preserve frozen rendering, and
verify that consumed percentage atomics are skipped while unresolved remaining
percentages still fail. Composition remains outside this API.

## Concrete Content API

Content starts with whole prepared block subtrees; item extraction supplies
bounded block and paragraph views. All retain exact remainders. There is no
arbitrary text slicing or content editing. These abbreviated declarations belong
to package `extension` and use
source and preparation types from `content`; the package guide supplies current
usage and the complete host-lifetime contract.

### Public value and construction

```go
// Content is an immutable handle to prepared material still available.
// Copies preserve the same value; fitting never advances it in place.
// The zero value is invalid. A valid exhausted value is distinct from zero.
type Content struct {
    data *contentData
}

// ContentInfo identifies the original prepared source subtree.
// Root does not describe the shape of the remaining suffix.
type ContentInfo struct {
    Root        content.Box
    Preparation content.PreparationID
}

// NewContent returns the whole covered subtree. It performs no font or layout
// work and does not require access to a live preparation session.
func NewContent(prepared *content.PreparedSnapshot, root content.Box) (Content, error)

func (c Content) Valid() bool
func (c Content) Info() (ContentInfo, bool)

// Empty reports a valid, exhausted value. It is false for an invalid value.
// It does not infer exhaustion from empty text, zero height, or absent paint.
func (c Content) Empty() bool
```

Construction checks preparation coverage and the supported root category; the
initial fitting case uses a normal-flow block root. More detailed fitting-profile
validation may occur when execution is requested. Foreign, invalid, and
unsupported roots return invalid `Content` with a structured error. Source
metadata remains inspectable after execution closes.

The public value has no `Close`, `Advance`, `Continuation`, or `Session` method.
It also has no public constructor from numeric positions. Whole material and
remainders support the same `Valid`, `Info`, `Empty`, and filling operations.
Source-root equality is not content equality: two different suffixes can have
the same `ContentInfo`. Go handle equality, if available, is not a semantic
comparison of remaining material.

A newly obtained whole subtree is not marked exhausted merely because it has
no text. It may still carry structural, decoration, spacing, or event obligations.
The fitting machinery establishes exhaustion. `Empty` is consequently an
exhaustion query, not an analytical test for visually empty source material.

### Returning remainders without exposing execution internals

The minimal adjacent execution API is shown to make creation of remainders
concrete. The host provides an already configured `LayoutService`, backed by
explicit services and the matching preparation. Its construction/wiring is a
host concern, separate from the content API exposed to extensions.

```go
type LayoutService struct {
    state *layoutServiceState
}

// Host wiring borrows resources; Close releases only service-owned references.
func NewLayoutService(
    prepared *content.PreparedSnapshot, session *content.PreparationSession,
    backend content.GroupFitter,
) (*LayoutService, error)

func (s *LayoutService) Close() error

type FillPolicy uint8

const (
    // MostProgress selects the furthest supported logical endpoint;
    // equal endpoints retain stable enumeration order without merging choices.
    MostProgress FillPolicy = iota + 1
)

type FillRequest struct {
    Width, Height float32 // finite, nonnegative CSS pixels
    Policy        FillPolicy
    MaxSteps      uint64  // zero imposes no core work cap
}

// Selection preserves the association between input, output, and exact rest.
// Its zero value is invalid; callers cannot manufacture a valid selection.
type Selection struct {
    data *selectionData
}

func (s *LayoutService) Fill(
    ctx context.Context, input Content, request FillRequest,
) (Selection, error)

func (s Selection) Valid() bool
func (s Selection) Box() layout.Box
func (s Selection) Rest() Content
func (s Selection) Progress() bool
```

The API returns the shared finished Box for both complete and prefix output.
Native `FitFragment` inspection remains behind `content.BoxFragment`.
`MostProgress` is the explicit local policy for this
increment; page selection retains its existing richer ranking. Choosing a policy
does not make incomplete enumeration an acceptable result.

The private selection retains its exact input association as well as output and
rest, so later page attachment can validate a result against the offered target.
`Rest` returns `Content`, never a different remainder type. Success does not
imply progress, so a client must inspect the result:

| Outcome | `Box()` | `Rest()` | `Progress()` |
| --- | --- | --- | --- |
| A proper prefix fits | Frozen prefix | Valid exact suffix | true |
| All remaining material fits | Frozen complete selection, possibly zero-height | Valid exhausted content | true |
| No progress fits for nonexhausted input | Invalid Box | The unchanged input value | false |
| Input is already exhausted | Invalid Box | The unchanged exhausted input | false |
| Error or interrupted work | Invalid selection | No published remainder | No published progress |

An invalid selection has `Valid() == false`; its convenience accessors return
invalid/invalid/false. Every successful selection has valid `Rest`. Completion is
queried as `selection.Rest().Empty()`, avoiding an independently mutable
completion flag. A zero-height result with logical progress remains distinct
from both no fit and exhausted input. Such progress alone does not establish a
valid page under root pagination's material-progress rules.

All inputs and the service/preparation pairing are checked before backend calls.
An already-exhausted input can then return its no-work result. A closed or
foreign execution service fails explicitly; `Content.Valid` is not a promise
that a particular service is currently available. Invalid dimensions or policy,
backend errors, cancellation, and limits remain errors with original causes.

### Client usage

```go
// prepared, root, and service are supplied by the host.
article, err := extension.NewContent(prepared, root)
if err != nil {
    return err
}

first, err := service.Fill(ctx, article, extension.FillRequest{
    Width: 240, Height: 300, Policy: extension.MostProgress,
})
if err != nil {
    return err
}
if !first.Progress() {
    // No material advanced. The caller chooses another receiver or stops.
    return nil
}

remaining := first.Rest()
if !remaining.Empty() {
    second, err := service.Fill(ctx, remaining, extension.FillRequest{
        Width: 180, Height: 300, Policy: extension.MostProgress,
    })
    if err != nil {
        return err
    }
    remaining = second.Rest()
    // Inspect second.Progress() before treating this as a placed fragment.
}

// article still describes the original whole material.
// first.Box() is independent of remaining's execution requirements.
```

Trying another receiver using `article` is a new alternative, not a rewind.
Trying another receiver using `first.Rest()` starts at exactly the accepted cut
represented by that value. Choosing to use one of these alternatives updates
neither an input value nor a live pagination register automatically.

### Plausible private representation

The following fields explain ownership, rather than prescribing storage:

```go
type contentData struct {
    prepared  *preparedData
    root      Box
    exhausted bool
    resume    *contentResume
}

type contentResume struct {
    execution  *executionIdentity // token only; no service pointer
    checkpoint FitContinuation   // immutable, privately retained
}
```

There are three valid cases:

- Whole material: `exhausted == false`, `resume == nil`.
- Exact suffix: `exhausted == false`, `resume != nil`.
- Exhausted material: `exhausted == true`, `resume == nil`.

The explicit exhausted state is essential: a missing checkpoint cannot mean
both "start at the beginning" and "nothing remains." Exhausted values preserve
source/preparation metadata and their service identity while dropping obsolete
resumption data. An exhausted value still requires its originating live service
for a successful no-work fill.

The service owns the live fitter instances and any mutable relay state. On a
whole-content fill it selects or creates a fitter for the source/preparation.
On a remainder fill it verifies the private execution identity and retrieves
the exact fitter identified by the retained checkpoint. It must not recreate a
fitter from `Root` and hope that equal positions are sufficient.

This fits the current implementation's separation: `FitContinuation` retains
qualified immutable checkpoint data, whereas `Fitter` uses mutable relay fields
during execution. Putting `*Fitter` in `Content` would conceal rather than remove
that execution dependency. The service instead retains fitter mappings
for its lifetime; they cannot be evicted while reusable remainders depend on them
without an explicit rebinding design. Serialization requirements remain intact.

Returned suffixes privately retain the exact discretionary state, open-container
obligations, and consumed atomic realizations already supplied by fitting.
Closing execution leaves `Valid`, `Info`, and `Empty` usable but prevents further
filling. Frozen fragments have their existing independent lifetime, subject to
borrowed font validity. Live remainders intentionally retain more state than
frozen output and are not serializable reconstruction recipes.

The following section describes implemented inspection and bounded block and
paragraph views. One public `Content` type represents
whole material, available child material and exact remainders.

## Items: inspecting and laying out remaining children

`Items()` describes the immediate layout items still represented by this
particular content value. It is not a traversal of every original DOM child.
For a remainder, consumed children disappear and a partially consumed child is
represented only by its remaining part.

### Implemented inspection API

```go
// Item is an immutable view of one immediate layout item within a Content.
// It retains the exact parent selection from which it was obtained.
// Its zero value is invalid.
type Item struct {
    // private parent association and copied item information
}

type ItemKind uint8

const (
    BlockItem ItemKind = iota + 1
    ParagraphItem
)

type ItemInfo struct {
    Box       content.Box // original normalized source box; inspection only
    Ordinal   int         // zero-based child ordinal in its original container
    Kind      ItemKind
    Continued bool        // some of this item's own material has been consumed
}

// Items returns a fresh slice of immutable handles in structural source order.
// Inspection performs no preparation, measurement, or layout.
func (c Content) Items() ([]Item, error)

func (i Item) Valid() bool
func (i Item) Info() (ItemInfo, bool)
```

### Implemented item extraction

The following method supports `BlockItem` and `ParagraphItem`, including
continued items:

```go
// Content returns exactly the material of this item still available.
// It does not consume, detach, restyle, or recreate source content.
func (i Item) Content() (Content, error)
```

The `Item` descriptor separates structural inspection from executable material.
The returned `ItemInfo.Box.Info()` supplies copied source constraints, paint,
and typography.
That source box describes the original node; `Item.Content()` provides exactly
the part of the item remaining. Calling
`extension.NewContent(prepared, info.Box)` instead deliberately requests a whole
subtree and could replay consumed material.

Ordinals remain stable when earlier siblings disappear. They are local to the
original container, not globally unique identities. `Continued` concerns actual
consumed item material or opening obligations, not whether an ancestor has been
opened. A wholly untouched child of a continued parent is still a whole item.

The initial item vocabulary follows the existing normalized layout structure:

- Block containers expose their immediate block children, including anonymous
  block wrappers where normalization creates them.
- A container holding inline material exposes its normalized paragraph group
  as one `ParagraphItem`, rather than one item per span or text node.
- Paragraph-group content is a leaf for this API. Its inline atomics remain part
  of paragraph layout; their interiors are not promoted to sibling items.

This vocabulary is intentionally independent of future CSS layout modes. It
does not claim that normal-flow items already implement CSS flex item generation.
Nested children can be inspected by obtaining a block child's content and calling
its `Items` again. Paragraph content has no child items. Ordinary source
inspection remains available separately.

Invalid content returns an error. Exhausted content returns no items and no
error. A paragraph-content leaf also has no child items while it can
remain nonempty.
Consequently, `len(items) == 0` does not replace `Content.Empty()`.

Zero-height and empty-looking items remain present when they have pending
structural, edge, or event obligations. Enumeration must not use visible text
length or paint bounds to decide whether an item has been consumed.

### Example: an unfinished middle child

Consider a source container with three children, `A`, `B`, and `C`:

```text
whole.Items()       → A whole, B whole, C whole

after filling A and part of B:
remainder.Items()   → B continued, C whole
```

The returned ordinal for `B` remains 1, and that for `C` remains 2. At a cut
before `B` has consumed any of its own material, `B` is whole instead. After `B`
is fully consumed, only `C` remains. If the cut is inside a descendant of `B`,
the top-level item is still `B`; recursive inspection reveals the surviving
descendants without flattening the tree.

```go
items, err := remaining.Items()
if err != nil {
    return err
}
if len(items) == 0 {
    return nil // No child items to inspect; not a claim of exhaustion.
}

info, _ := items[0].Info() // B, ordinal 1, Continued true in this example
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
_ = info
_ = choice // inspect Progress, Fragment, and Rest before placement
```

The child content begins at the exact remaining point inside `B` and ends at
`B`'s boundary. It cannot consume `C`, even if the receiving frame has room.
If all of `B`'s suffix fits, `choice.Rest().Empty()` is true for that child view.
The original parent remainder still describes `B`'s suffix followed by `C`.
If only part fits, the returned rest remains bounded to `B` and can be filled
again through the same public `Content` API.

### Child layout and parent ownership

An independently laid-out item uses its own allocated receiving geometry and
retains its source styling. A continued item's top edges already consumed must
not reappear; its remaining bottom edges and side decoration follow the existing
fragment rules. Exact paragraph discretionary state and consumed atomic
realizations must also survive.

Ancestor decorations and other parent-owned obligations stay with the parent.
They are not copied into every child result. Conversely, laying out all children
does not silently consume the parent's own structure or events. A subsequent
parent composition must account for those obligations exactly once.

Child margins remain distinct from parent geometry and sibling margin handling.
Laying out a child alone does not reproduce the original parent's complete
margin-collapse arrangement. The eventual composition/layout policy decides how
the independently positioned children participate together.

Obtaining or laying out item content is observational/speculative with respect
to the parent. There is no implicit parent advance. For a whole-container
arrangement, the proposed composition service can validate complete child
coverage and produce a selection for that parent. The following composition
contract also describes contiguous prefixes and continued parents, preserving
already-consumed edges and exact remaining coverage.

In particular, independently consuming parts of both `B` and `C` can leave a
disjoint set of residual material, not one source-order suffix of the parent.
That cannot silently become an ordinary parent `Content` under the current
suffix model. The proposed prefix composition below rejects such a selection;
ordinary sequential pouring through the parent remains another option.

### Required private support and implementation limits

Item content introduces a bounded scope as well as an exact starting state.
Conceptually, its private representation needs:

```text
source/preparation identity
selected child as layout root
exact starting state, or an untouched child start
exclusive child-end boundary
association with the parent content selection
```

The remaining child must keep the original checkpoint qualification or use a
checked core operation that derives an equivalent child-scoped execution program.
A numeric text offset, a fresh child fitter, or a new `Box` alone is insufficient.
Exhaustion now means reaching the end of the selected content scope, which can
precede the end of the original parent fitter's program. No such boundary or
checkpoint appears in the public API.

The ordinary fitter's stop mechanism still lays out open ancestors, and its
after-boundaries include adjoining ancestor closing operations. Block extraction
therefore projects a distinct program ending at the child's own exit. It retains
only that subtree's immutable nodes/operations and the appropriate suffix of the
open-container stack, preserving the exact paragraph checkpoint and locked atomics.
Later untouched siblings get a beginning-of-child state. Changing a root label
or passing an ordinary `Stop` does not supply these semantics.

Inspection, block execution and paragraph execution are implemented. Paragraph
scopes retain their original prepared group/owner and exact checkpoint, while
discarding the parent's layout role. Invalid extraction returns a structured
error, never whole material substituted for a remainder.

Neither enumeration nor creation of a supported immutable child view should
call typography or require live execution. Actual measurement/filling still
requires the matching live service. The view and its source/continuation data
retain the same lifetime distinctions as other `Content` values.

### Implementation plan: inspection and child execution

Status: inspection and `Item.Content()` for block and paragraph items are
implemented, including exact scoped filling and nested block extraction.
Individual layout uses `LayoutService.Fill`, with no additional layout service or
public cursor. The extraction contract covers both item kinds, including
those obtained from a remainder. Composition and Starlark bindings remain separate.

The central implementation change is **an immutable, bounded view of available
material**. It records a selected layout root, an exact available start, its own
end, and its association with the parent value. Source identity, execution scope,
and the exact starting checkpoint have different roles; one `Box` cannot stand
for all three.

#### 1. Inspection and availability contract (implemented)

Use the existing normalized structure as the item hierarchy. Preserve anonymous
block wrappers, expose a direct paragraph group as a single paragraph item, and
keep paragraph scopes as leaves. Reuse normalized child order and group ownership;
do not reconstruct children from DOM records, numeric BoxID order, or glyphs in a
previous output fragment. `content.SelectedBox.Children()` describes selected
output and is not an inventory of remaining prepared material.

`pagelayout/content` owns source inspection through
`PreparedSnapshot.Children(root, continuation)`, which returns copied `ChildInfo`
descriptors. It checks preparation and fitted-root identity before reading the
private tree and the core continuation's copied `Info()`. The facade translates
those descriptors into `Item` values while retaining their exact parent content;
raw node pointers and cursors remain private to their owning layers.

For a remainder, classify each immediate child using the exact retained structural
state: fully consumed, available from its beginning, or available as a suffix.
Core-owned checkpoint inspection must account for open containers, pending edges,
and within-offset paragraph progress. Public logical positions may explain a cut,
but cannot supply its execution authority. Text length, height, and an ancestor's
continued status cannot establish the child's state.

The acceptance example is a parent with original children `A`, `B`, and `C`:

| Parent state | Returned items |
| --- | --- |
| Whole | `A(0, whole)`, `B(1, whole)`, `C(2, whole)` |
| `A` consumed, `B` untouched | `B(1, whole)`, `C(2, whole)` |
| `A` consumed, part of `B` consumed | `B(1, continued)`, `C(2, whole)` |
| `B` also consumed | `C(2, whole)` |
| Exhausted | No items |

If the cut lies inside a descendant of `B`, keep `B` as the immediate item;
block extraction enables recursive `Items()` on its surviving children.
A zero-height item remains available until its actual obligations are consumed. A nonexhausted paragraph
scope returns no children, so an empty item list never establishes exhaustion.

`Items()` returns a fresh slice. `Item.Info()` returns copied information, and
each descriptor retains the exact parent view it came from. Repeating inspection
of that same view must preserve the association; it must not rely on the returned
slice's address or allocate a new execution identity merely for inspection.

#### 2. Exact block scopes in the CSS fitting core (implemented)

`layout.FitContinuation.BlockChild` derives a child program from the parent's
exact continuation without paragraph execution. `NewStructuralFitterFrom`
explicitly binds that immutable program to paragraph/intrinsic services, retaining
the source-font fallback. Checkpoint translation stays in the core that owns its
meaning; source nodes, offsets and logical positions cannot substitute for it.

The implemented contract is:

1. Validate membership in the parent's available material and retain its exact
   origin. Consumed children are unavailable. A later untouched sibling can be
   tried independently, without consuming earlier siblings in the parent.
2. Keep the selected child's subtree and its exclusive end. Preserve its open
   descendants, pending edges, paragraph checkpoint, and accepted atomic state.
   An untouched child starts at its own beginning; it must not inherit another
   child's paragraph checkpoint.
3. Lay out in coordinates relative to the child's receiver. Preserve the child's
   own fragment decoration, but exclude enclosing parent decoration and sibling
   geometry. Parent-owned obligations remain with the originating parent view.
4. Define completion relative to this scope. A full receiver must never let a
   child fill spill into its next sibling. A partial result produces another
   exact continuation within the same scope.

The child program uses the existing traversal and geometry replay on its own
subtree. Its after-cuts are clipped at its own exit, so completion includes its
closing edges without executing ancestor exits. Rebinding retains exact program
qualification; an independently constructed source-equivalent fitter still cannot
resume the projected checkpoint.

Use new receiving widths to resolve the child's used dimensions; do not restyle
the source or reuse a previous parent's used width. Already consumed top edges
must stay consumed, side edges continue, and bottom edges occur only at the end
of the selected child. Child margins follow standalone fitting rules; this does
not reproduce the enclosing parent's sibling margin-collapse arrangement.

Keep the association needed for later parent composition: original parent view,
selected child boundary, and checked projection origin. This increment neither
joins child checkpoints into a parent nor advances the parent after child layout.

#### 3. Paragraph scopes (implemented)

A paragraph item is a prepared inline group, while `content.NewFitter`
requires a normal-flow block root. This is a separate native case, not an ordinary
call to `NewContent(prepared, group)`.

`PreparedSnapshot.ParagraphChild` checks source/preparation/root association and
remaining availability. With zero parent continuation it creates a whole group
program using `layout.NewParagraphContinuation`; otherwise it delegates exact
projection to `layout.FitContinuation.ParagraphChild`. Both return a valid
paragraph-qualified continuation for `NewFitterFrom`.

The program retains the original `Group` and `Owner` preparation identity and
resolved source typography. The offered width is the line measure, independent
of the owner's width, margin, border and padding. Exact within-paragraph progress,
including within-offset steps, discretionary carry and consumed atomic
realizations, is preserved. Remaining atomic interiors resolve at the new width.

The core uses a private undecorated owner to reuse used-value, atomic and flow
layout. It retains source-owner identity for `GroupFitter` and preparation access,
but publishes no owner container, geometry, paint or used-value entry. Selected
atomic roots are relative to the receiver, with valid interior geometry. The
fitted allocation includes the line measure and selected physical bounds. The
source owner's original styles are unchanged.

Output `Root()` identifies the group. `SelectedRoot().Paragraph()` returns its
selected occurrence, preserving original group/owner identity; the owner is not
a coordinate parent in this output. `Content.Items()` remains empty for whole,
continued and exhausted paragraph content. An empty prepared group still needs
filling to establish exhaustion and can make progress at zero height.

View construction performs no preparation, measurement or shaping and requires
no live session. Filling reuses the existing backend protocol, including complete
enumeration, errors/limits and exact checkpoint cloning. Pinned-font regressions
compare source coverage and frozen rendering with direct parent resumption for
manual carry and accepted atomics at changed widths.

#### 4. Native scopes and extension values (implemented)

`pagelayout/content` wraps the core scope with preparation and source identity,
validates group coverage, and freezes results. It supplies checked public native
operations to `extension`; neither package accesses another package's private
state, and the core does not import the facade.

Private `contentData` carries an optional immutable scope and parent/item
association alongside the existing preparation and service qualification. The
scope contains no live fitter, session, or backend. `Item.Content()` creates that
bounded value without execution. For an item view, `Content.Info().Root` identifies
the original selected child and stays unchanged through its
remainders. The public `NewContent` factory continues to construct whole block
subtrees; paragraph content is obtained through a checked item extraction.

`LayoutService.Fill` resolves the appropriate execution scope through a cache keyed
by source root and extraction scope. Each `Item.Content()` call establishes a new
scope; copies and successive remainders retain it. Immutable structural nodes may
be shared while each program/checkpoint and exact parent association stays
distinct. Repeated fills or other extractions cannot replace a fitter needed by an
earlier remainder. Equal roots or logical endpoints do not authorize exchanging
checkpoints.

A child of whole, service-independent content can be tried with a matching service;
the resulting remainder becomes service-bound as today. Every child view obtained
from an already service-bound parent inherits that qualification, including an
untouched later child. It still retains its exact parent association for future
composition.

Preserve the existing lifecycle rules: `Items`, `Info`, and `Item.Content` use only
immutable data and remain usable after execution closes; `Fill` requires the
matching live service/session. Invalid handles return structured errors. No fit
returns the unchanged child view, errors publish no selection, and complete child
consumption produces a valid exhausted **child** value. The original parent value
is unchanged even when every child has been laid out individually.

#### 5. Verify the contract across package boundaries

Build the evidence in the owning packages, then exercise the public API from
`extension_test`:

- **Inspection:** normalized mixed block/inline content, anonymous wrappers, stable
  ordinals, nested continuations, cuts exactly between children, empty groups,
  exhausted values, and paragraph leaves. Count backend calls to prove inspection
  and child-view construction perform no execution, including after closure.
- **Exact execution:** partially fill `B` in the parent, extract it, and fill its
  suffix at a different width. Verify no `A` reappears and no `C` is consumed. Fill
  an extracted child partially again, then inspect/resume that remainder. Retry
  both older parent and child values. Use equal-position alternatives with
  different checkpoints to detect accidental reconstruction or merging.
- **Geometry and ownership:** decorated nested parents/children, continued edges,
  standalone margins, and paragraph-group output. Check that ancestor decoration
  is absent, source owner identities remain valid, and all geometry references
  resolve within the selected output/receiver.
- **Typography:** pinned real-font proofs for manual discretionary carry and
  accepted atomic interiors across unequal widths. Compare source coverage and
  retained carry with native fitting; do not require independently laid-out
  children to reproduce their parent's different margin geometry.
- **Failure and lifetime:** foreign preparation/scope/service rejection, no fit,
  late backend failure, cancellation, limits, reusable earlier values, copied
  inspection, and frozen output after service/session closure. Keep the existing
  complete-enumeration and dependency-boundary regressions.

Inspection and block/paragraph extraction/filling are implemented and tested. Core and
external-package regressions cover scope boundaries, changed widths, nested cuts,
edges, failures, lifetime and foreign qualification. Pinned real-font proofs compare
manual carry and accepted atomics with direct parent resumption, including frozen
rendering after closure. Paragraph proofs also cover empty groups, leaf inspection,
original group/owner identities and absence of owner decoration. Composition,
page arrangement, a CSS flex algorithm and Starlark remain
outside this increment.

## Composition: child selections become a parent selection

The inputs must contain the selected child results, not just their frozen
fragments. Geometry alone cannot establish what source material was consumed
or which exact checkpoint remains. Composition returns the same `Selection`
abstraction as filling: a parent fragment and a parent `Content` remainder.

### Proposed API

The following declarations are a concrete design sketch in package `content`.
`layout.Point` and `layout.Size` stand for the proposed small geometry values;
they do not imply that these types or methods already exist.

```go
type CompositionMode uint8

const (
    RequireComplete CompositionMode = iota + 1
    AllowPrefix
)

type ItemPlacement struct {
    Item      Item
    Selection Selection
    At        layout.Point
}

type ComposeRequest struct {
    ContainingWidth float32       // containing-width basis, CSS pixels
    ContentSize     layout.Size   // proposed allocation, checked against parent sizing
    Parts           []ItemPlacement
    Mode            CompositionMode
}

func (s *LayoutService) Compose(
    ctx context.Context, parent Content, request ComposeRequest,
) (Selection, error)
```

`At` translates the child result's local receiving origin into the parent's
content coordinates. It does not assign a new child width or scale its output.
Root margins already represented in that result must not be added a second time.
`ContentSize` is the proposed parent content allocation; effective padding and
borders are added using the parent's fragment state and source style. The
separate containing width supplies required percentage-resolution context.
Its width must agree with the parent's resolved source width; this is validation
of a proposed arrangement, not permission to override an authored width. A
mismatch is an error. The detailed composition API remains undecided.
Further unsupported sizing dependencies remain explicit errors.

The script supplies positions and sizes; composition performs neither space
distribution nor a hidden relayout. The request's parts are in logical item
order. Physical coordinates need not increase in that order. This initial API
retains source-order child painting within the parent; independent paint-order
control would need a separate contract.

### Qualifying the inputs

Each part must identify an item of the exact supplied parent selection and a
successful progressing selection from that item's available content. Matching
source `Box` values alone is insufficient. The host checks preparation, item
scope, exact starting state, and execution qualification. Alternative trials
with the same numeric endpoint cannot substitute for one another's checkpoints.

The initial contract admits at most one selection for each immediate item.
Supporting several successive pieces of one item in a single composition can
be added only with exact chain validation; it is not inferred by concatenating
fragments. No-fit child results are not placements. If the caller has no child
progress to offer in prefix mode, an empty parts list returns a valid no-progress
selection with the parent unchanged and no manufactured decoration fragment.

Invalid or foreign inputs, repeated items, mismatched selections, nonfinite
geometry, and unsupported source conditions return structured errors with no
result. Skipping an earlier unfinished item is a coverage error, not no fit.
The service does not silently sort, complete, trim, or discard supplied parts.

### Deriving the remainder

In `RequireComplete` mode, every remaining immediate item must be represented
and exhausted by its selection. Parent-owned closing obligations are included
as well. The returned parent remainder is exhausted. An incomplete supplied
selection is an incomplete-composition error; it does not trigger implicit
filling of the rest.

In `AllowPrefix` mode, the accepted selections must form a contiguous prefix of
the parent's remaining source order:

1. Zero or more items are completed in order.
2. At most one following item is partially consumed.
3. Every later item remains untouched and is not included in the request.

Completion still occurs if that prefix exhausts all remaining items and parent
obligations. The mode cannot be used to defer final parent edges to an otherwise
empty later fragment.

For a parent whose remaining items are `A`, `B`, and `C`:

| Supplied progressing selections | Parent remainder |
| --- | --- |
| Complete `A` | Untouched `B`, then `C` |
| Complete `A`, prefix of `B` | Exact `B` rest, then untouched `C` |
| Complete `A`, complete `B`, complete `C` | Exhausted |
| Prefix of `A`, then any part of `B` | Coverage error: residual is not a suffix |
| `B` while `A` is still available | Coverage error: source-order gap |

The same rules apply when the parent already represents a remainder. If its
items are `B` continued and `C` whole, completing the remaining part of `B` leaves
`C`; partially filling it leaves the new exact `B` suffix followed by `C`. None
of the material consumed before the supplied parent value can reappear.

An exhausted parent and no parts returns an unchanged exhausted no-work result.
A nonexhausted leaf is not made complete merely because `Items()` is empty:
composition operates on supported containers, while paragraph leaf output comes
from native layout/fitting. Empty-looking normalized items with structural or
event obligations must still be accounted for.

### Example use

Assume `items` came from `parent.Items()`, `a` completely consumes the available
content of `items[0]`, and `b` consumes a proper prefix of `items[1]`:

```go
combined, err := service.Compose(ctx, parent, content.ComposeRequest{
    ContainingWidth: 400,
    ContentSize: layout.Size{W: 400, H: 220},
    Mode: content.AllowPrefix,
    Parts: []content.ItemPlacement{
        {Item: items[0], Selection: a, At: layout.Point{X: 0, Y: 0}},
        {Item: items[1], Selection: b, At: layout.Point{X: 210, Y: 0}},
    },
})
if err != nil {
    return err
}

box := combined.Box()
remaining := combined.Rest() // exact B rest, then C
```

The coordinates illustrate that placement and consumption order are independent.
The selected child layouts must have compatible allocations and fit the eventual
receiver; the numbers alone do not prove this. For the anchored indivisible row,
the client instead supplies complete selections for every item and uses
`RequireComplete`.

### Parent-owned geometry and events

Composition creates a frozen parent container around the selected child output.
It preserves the children's frozen paragraphs and their retained source
coverage, applying placement exactly once. It derives the parent's `First` and
`Last` facts from the input scope and resulting remainder. Opening edges appear
only when still owed; closing edges appear on the final fragment; side edges
follow the existing split-container rules.

Parent-owned structural events must be accounted for at the corresponding
selected boundaries. Only events factually carried by the accepted child
fragments and parent structure are published. Inspection metadata and earlier
unselected trials cannot activate an anchor. Source events and edges are neither
dropped nor duplicated when transitioning between parent and child scopes.

Child margins and sibling placement policy remain explicit. This operation
honors supplied coordinates rather than silently invoking ordinary block-flow
margin collapse. The parent used-value/edge contract must still be satisfied;
broader margin or sizing cases are not admitted by this example alone.

Parent closing edges count in the final physical bounds. If the children fit
but the parent's closing decoration does not, the complete selection may fail
page acceptance. The caller must choose another arrangement or earlier cut;
the service cannot return a supposedly exhausted parent and leave its bottom
border for later.

### Composition is a trial, not acceptance

Successful composition certifies source accounting and produces frozen geometry;
it does not assert that the result fits a particular page receiver. Occupied
layout bounds remain distinct from the requested allocation. Final acceptance
checks the selected output and parent edges against the receiving rectangle.
Finite overflow is a physical non-fit, distinct from invalid geometry.

The result is a hypothetical parent selection. The parent, child inputs, their
selections, and register state remain unchanged. A page proposal can subsequently
attach the combined selection and its exact parent remainder to the original
target. Anchoring and page scoring remain the host's responsibility.

The execution service is useful here even though no child shaping or line
breaking should run: it qualifies existing selections, accounts for work, and
constructs the exact executable parent rest. Pure geometry operations remain
independent. If a necessary composition case would require an unrequested
relayout, the operation must report that limitation rather than silently change
the supplied child selections.

### New core support required

A child's checkpoint belongs to its own scope/program; it cannot simply be
assigned to the parent's fitter. Composition needs a checked join of the parent
context with the exact selected child state, including open ancestors,
remaining siblings, edge obligations, and consumed atomic realizations. That
join must produce a reusable parent continuation without reshaping or replaying
already consumed material. The existing fitter does not expose this operation.

The private representation may need an execution plan containing a scoped child
remainder and its untouched siblings rather than the single checkpoint in the
earliest `contentData` sketch. This is a refinement of private execution data;
the public result is still `Content`, and `Items`, `Empty`, and filling retain
their meanings. Source offsets or equal logical positions do not establish an
equivalent join.

The initial prefix restriction preserves the current source-order suffix model.
Allowing multiple unfinished items, as in fragmented parallel columns, would
require a richer residual structure with several independent states. The public
`Content` type could eventually hide that structure, but it is a separate
contract. It is not necessary for a complete row kept on one page.
