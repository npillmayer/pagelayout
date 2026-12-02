# Extension API: first-class content

Status: exploratory design discussion. The proposed API and language examples
below are sketches, not implemented interfaces or settled decisions.

The intended end-user extension language is Starlark. Clients implement their
algorithms in scripts. Our Go packages supply general content, measurement,
layout, and page-arrangement abstractions; a binding makes those services
available to Starlark. Flexbox is a motivating client implementation, not a
Flexbox implementation or Flexbox-specific API supplied by these libraries.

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
- Lay out an item at an assigned used size and inspect its occupied geometry.
- Retain the successful child layouts and position them in a container result.

The existing intrinsic and whole-tree layout APIs are starting points, not
complete Flexbox services. In particular, passing a containing width to current
`Layout` still lets the source CSS determine the root's used width. A formatter
needs a way to supply the item size selected by its algorithm while preserving
computed source styles. Intrinsic contribution rules likewise need examination
before reusing current width bounds as flex sizing inputs.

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

This example makes structured child access, native measurement, assigned-size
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

    # Extension code: use styles, metrics, and available width to resolve
    # bases, growth/shrinkage, and applicable minimum/maximum constraints.
    widths = flex_item_widths(items, metrics, width, gap)

    children = []
    x = 0 * px
    height = 0 * px
    for item, item_width in zip(items, widths):
        child = ctx.layout_complete(item, used_content_width=item_width)
        children.append(at(child, x=x, y=0 * px))
        x += item_width + gap
        height = max(height, child.size.height)

    return ctx.compose_complete(
        owner=container,
        content_size=size(width, height),
        children=children,
    )
```

`flex_item_widths` is an extension-defined function, not a native Flexbox
implementation hidden behind a service. The host performs child shaping and
layout; the extension decides the allocation and positions. The example's
zero-edge assumptions make content and border dimensions equal. A broader
profile needs explicit edge, margin, alignment, and baseline contracts.

`intrinsic` returns defined native width facts. The extension derives the flex
contributions it needs under its supported profile; current intrinsic widths
are not assumed to implement every Flexbox contribution rule. The future service
must make measurement constraints explicit where those rules require them.

`used_content_width` supplies the child root's allocated width for this invocation.
It does not rewrite computed CSS and is not merely a containing-block width.
`layout_complete` lays out all of the child without a finite-height cut. Its
success does not certify physical fit: occupied bounds can exceed assigned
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
    row = page.layout_complete(target.content, used_content_width=area.width)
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
| `css-box-layout/layout` | General layout building blocks: item views, intrinsic requests, assigned child sizes, child layout, geometry composition, and hooks for externally supplied container layout. Private implementations retain access to core trees and used-value machinery. |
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

This output boundary needs real design work: today `content.LayoutResult` owns
geometry while `preparation/typography.Result` joins it with typed paragraphs.
The proposed neutral `CompleteLayout` cannot simply be an alias for the latter,
because that would import the concrete typography adapter into orchestration.
Existing fitting output provides a useful precedent for neutral frozen payloads,
but its exact API need not be copied wholesale.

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

Owner: `pagelayout/content`.

`Content` is the working public name for an immutable value describing prepared
material still available for layout. It refines the earlier whole-subtree
`Material` sketch. Whole material and exact remainders have the same public type
and can both be supplied to filling operations. A content value has no final
receiving geometry and does not advance when inspected or tried.

| Candidate operation | Meaning |
| --- | --- |
| `prepared.Content(root)` | Obtain a whole prepared subtree after identity and coverage validation |
| `content.Info()` | Inspect source root, preparation identity, and copied metadata; distinguish source identity from the remaining selection |
| `content.Empty()` | Report material exhaustion, not absence of visible ink or nonzero dimensions |
| `content.Items()` | Obtain ordered child content views for a supported whole container |

`Items` is an initial name for structural child access, not an instruction to
apply Flexbox item-generation rules. The first useful version can extract whole
immediate block children. Extracting independently executable children from a
partial remainder needs a further contract and must fail explicitly until
supported. It must never return the original unconsumed subtree by mistake.
Read-only source inspection can remain available without authorizing extraction.

The private representation retains source/preparation qualification and, for a
remainder, exact fitter/checkpoint state. The execution service owns live sessions;
the script receives no cursor or khipu. Existing `Box`, `PreparedSnapshot`,
`Fitter`, and `FitContinuation` provide the basis. `Empty` is separate from
invalid-handle detection: the zero value need not mean valid exhausted content.

### 3. Execution services and their results

Owner: `pagelayout/content`, with existing explicit backends supplied by the host.
`LayoutService` is a working name for the capability that hides the matching
session, backend, and cancellation/work accounting from the script. It does not
discover fonts or install an implicit typography backend.

| Candidate operation | Result and purpose |
| --- | --- |
| `service.Intrinsic(content, context)` | Minimum/maximum intrinsic widths under specified resolution conditions |
| `service.Layout(content, request)` | Complete layout at a width, without a finite-height cut |
| `service.Fit(content, receiverSize, options)` | Complete enumeration of supported prefix choices, each with frozen output and exact remaining `Content` |
| `service.Fill(content, receiverSize, policy)` | Convenience selection of one fit choice under a documented policy |

`LayoutRequest` must distinguish the containing-block width from a parent-assigned
root content width. The latter is a proposed new capability; neither changes
computed source styles. Min/max constraints and box edges require explicit
resolution rules. The complete layout may overflow and is not itself a proof of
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

Existing `MeasureIntrinsic`, `Layout`, and `Fit` supply substantial machinery.
The public wrapper, assigned-root sizing, and uniform result relationship are
new. Existing whole-tree layout and intrinsic measurement are not automatically
correct for a remainder: those paths must honor its checkpoint semantics or
report unsupported input, rather than silently measuring the original root.
Filling exact remainders is the central supported behavior to preserve.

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
ComposeComplete(ownerContent, allocation, childPlacements) -> Selection
```

This operation certifies a complete layout of a supported whole container from
its already-laid-out children. The client calculates sizes and positions. The
service preserves the owner's decoration and each child's geometry, frozen
paragraphs, source coverage, and events, and verifies complete nonduplicated
coverage. It does not choose an arrangement algorithm or reshape the children.
Its result has an exhausted remainder for that owner content.

Composition and physical acceptance remain distinct. Occupied bounds outside
the allocation must stay inspectable; placement into a finite receiver requires
an explicit final fit check. Any overlap policy belongs to the enclosing layout
contract, not a universal rectangle helper.

This is neither text concatenation nor creation of new unsized content. The
existing `ComposeFragments` specifically performs vertical flow composition of
independent fitted roots with margin handling; it does not supply arbitrary
child coordinates. The proposed composition is additional capability with its
own source and coordinate contract. Partial-container composition, repeated
source placement, and combining unrelated documents remain separate questions.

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
selections, and frozen fragment inspection. Assigned-size child layout and
checked composition extend that foundation for client-defined arrangements.
Page drafts then connect those results to the existing pagination engine.
The earlier whole-subtree `Material` sketch is only a starting representation;
it must not displace the agreed content-and-remainder behavior.

## Concrete Content API sketch

This proposal concentrates on whole prepared block subtrees and their exact
suffixes. It introduces no arbitrary text slicing or content editing. The code
below describes proposed declarations in package `content`; it is not an
implementation or an executable example against the current module.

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
    Root        Box
    Preparation PreparationID
}

// Content returns the whole covered subtree. It performs no font or layout
// work and does not require access to a live preparation session.
func (p *PreparedSnapshot) Content(root Box) (Content, error)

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

type FillPolicy uint8

const (
    // MostProgress selects the furthest supported logical endpoint;
    // equal endpoints retain stable enumeration order without merging choices.
    MostProgress FillPolicy = iota + 1
)

type FillRequest struct {
    Width, Height float32 // finite, nonnegative CSS pixels
    Policy        FillPolicy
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
func (s Selection) Fragment() *FitFragment
func (s Selection) Rest() Content
func (s Selection) Progress() bool
```

This narrow sketch uses the existing `FitFragment` for output. It does not
require the proposed common complete-layout `Fragment` representation to be
settled first. `MostProgress` is an explicit example local policy for this
sketch; page selection retains its existing richer ranking. Choosing a policy
does not make incomplete enumeration an acceptable result.

The private selection retains its exact input association as well as output and
rest, so later page attachment can validate a result against the offered target.
`Rest` returns `Content`, never a different remainder type. Success does not
imply progress, so a client must inspect the result:

| Outcome | `Fragment()` | `Rest()` | `Progress()` |
| --- | --- | --- | --- |
| A proper prefix fits | Frozen prefix | Valid exact suffix | true |
| All remaining material fits | Frozen complete selection, possibly zero-height | Valid exhausted content | true |
| No progress fits for nonexhausted input | nil | The unchanged input value | false |
| Input is already exhausted | nil | The unchanged exhausted input | false |
| Error or interrupted work | Invalid selection | No published remainder | No published progress |

An invalid selection has `Valid() == false`; its convenience accessors return
nil/invalid/false. Every successful selection has valid `Rest`. Completion is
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
article, err := prepared.Content(root)
if err != nil {
    return err
}

first, err := service.Fill(ctx, article, content.FillRequest{
    Width: 240, Height: 300, Policy: content.MostProgress,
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
    second, err := service.Fill(ctx, remaining, content.FillRequest{
        Width: 180, Height: 300, Policy: content.MostProgress,
    })
    if err != nil {
        return err
    }
    remaining = second.Rest()
    // Inspect second.Progress() before treating this as a placed fragment.
}

// article still describes the original whole material.
// first.Fragment() is independent of remaining's execution requirements.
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
source/preparation metadata while dropping obsolete resumption data.

The service owns the live fitter instances and any mutable relay state. On a
whole-content fill it selects or creates a fitter for the source/preparation.
On a remainder fill it verifies the private execution identity and retrieves
the exact fitter identified by the retained checkpoint. It must not recreate a
fitter from `Root` and hope that equal positions are sufficient.

This fits the current implementation's separation: `FitContinuation` retains
qualified immutable checkpoint data, whereas `Fitter` uses mutable relay fields
during execution. Putting `*Fitter` in `Content` would conceal rather than remove
that execution dependency. The proposed service instead retains fitter mappings
for its lifetime; they cannot be evicted while reusable remainders depend on them
without an explicit rebinding design. Serialization requirements remain intact.

Returned suffixes privately retain the exact discretionary state, open-container
obligations, and consumed atomic realizations already supplied by fitting.
Closing execution leaves `Valid`, `Info`, and `Empty` usable but prevents further
filling. Frozen fragments have their existing independent lifetime, subject to
borrowed font validity. Live remainders intentionally retain more state than
frozen output and are not serializable reconstruction recipes.

`Items()` and richer source/range inspection remain separate additions to this
minimal value API. They must respect remaining coverage; neither is needed to
establish that a whole article and its successive suffixes share one abstraction.
