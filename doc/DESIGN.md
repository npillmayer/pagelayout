# Page layout architecture

Pagelayout composes prepared HTML content into frames from a separate HTML/CSS
page-template collection. Loading, preparation, pagination and delivery are
separate phases. Content keeps its source styles throughout; a receiving frame
supplies geometry, never a replacement CSS ancestry.

![Loading, preparation, pagination and delivery](diagrams/design-pipeline.svg)

## Responsibilities

| Package or module | Responsibility |
| --- | --- |
| `pagelayout/template/dsl` | Parse standalone flat equation text and report byte spans; standard-library-only, without HTML or geometry policy. |
| `pagelayout/template` | Inspect collections and bind embedded declarations or accept Go systems; compile immutable defaults, paint and channels; resolve explicit height requirements on private constraint clones. |
| `pagelayout/content` | Style the original content document, validate its profile, partition and normalize boxes, retain source mappings, and mediate preparation and fitting access. |
| `pagelayout/extension` | Expose immutable prepared content, exact remainders, remaining-item inspection and bounded block/paragraph extraction; select finite fills through a host-configured service using public content APIs. |
| `pagelayout/preparation/typography` | Adapt explicit typography services to preparation, intrinsic measurement, whole-tree layout and resumable fitting. |
| `pagelayout` | Validate ownership and forced breaks; construct pages, search template sequences, transition spans and deliver selected output. |
| `pagelayout/paint` | Traverse frozen pages through fixed frame and ordinary-block phases; attach coordinates and enter selected atomic interiors through paragraph callbacks. |
| `pagelayout/paint/typography` | Build immutable glyph results from typed frozen paragraphs; submit glyph ranges and enter atomic interiors at existing anchors. |
| `w3c-dom` | HTML/CSS inspection and cascade, checked values, source text styles and semantics. |
| `css-box-layout` | Box normalization and provenance, persistent generic registers, used values, geometry, structural fitting and fragment edges. |
| `typography` and `khipu` | Font-independent service protocols, reusable paragraphs, line breaking, discretionary continuations and frozen paragraph output. |
| `arithm` | Linear equations, checked expression queries and isolated solver/box cloning for template constraints. |
| Caller | Font discovery and concrete font/shaping adapters, service lifetime, template eligibility, rendering and export. |

![Package boundaries](diagrams/design-packages.svg)

The root, content, extension, template, paint and CSS core packages do not import the typography
bridge. The bridge uses abstract font and shaping services; concrete OpenType
adapters live in tests and client code. A dependency in `go.mod` does not imply a
production package import. Sibling modules can be adapted when a shared contract
improves the layout process; reuse their services instead of duplicating layout,
CSS parsing, shaping or line breaking here.

## Data and ownership

| Value | Meaning and lifetime |
| --- | --- |
| Template catalog | Immutable page/frame defaults in source order, with sizing metadata and optional private equations. Lookup performs no styling or geometry work; explicit height resolution clones the base. |
| Content document | Immutable source metadata and private unsized normalized trees. Qualified `content.Box` handles retain their source snapshot. |
| Register bank | Persistent queues of `content.Box`, main first and secondary channels in first-occurrence order. Each queue retains authoring order. |
| Prepared snapshot | Copied group input and opaque source/preparation identity. Register payloads remain unchanged. |
| Extension content/selection | Immutable whole material or exact remainder; selections retain input, frozen output and rest. Neither value retains a session, backend or mutable service. |
| Selected box | Read-only view over a frozen fragment's selected containers, paragraph groups and atomic interiors, reusing normalized source structure and retained placement. |
| Preparation session | Serialized access to effectful backend handles and borrowed services. It is not stored in a box or register. |
| Pagination state | Immutable bank version, exact head continuations, activation and span/page facts, qualified by one pagination context. |
| Page candidate | A frozen page, its assessed loss and exact successor state. Rejecting it consumes nothing. |
| Selected sequence | Complete pagespan output and final state; eligible for explicit delivery. |

Publication is atomic at each boundary. Invalid collections, failed content loads
and failed preparations expose no partial results. Page-attempt errors expose no
candidate. Search or document pagination can report completed work without
silently selecting an interrupted incumbent. Already selected spans survive a
failure in a subsequent span.

Immutable output may share immutable source data and borrowed font resources.
It retains no preparation session, mutable trial or discovery factory. Closing a
session prevents further execution without invalidating frozen output; the
caller keeps borrowed rendering resources valid for as long as needed.
Frozen pages also retain no template catalog, solver base, loading source view or
loader. Exact successor states and selected sequences intentionally retain the
context and checkpoints needed for resumption; retaining only their `Page` values
allows that execution state to be released.

`extension.LayoutService` borrows a preparation/session pair and a fitting backend,
and owns the exact fitter cache needed by its remainders. Closing it releases those
references without closing borrowed resources. Content inspection survives closure;
resumption requires the originating live service. Retaining only a selection's
`FitFragment` releases its checkpoint association. The [extension guide](../extension/README.md)
documents finite filling; the package does not participate in page selection.

`content.SelectedBox` exposes structural children, selected container decoration
and paragraph occurrences. It preserves the existing horizontal output from
`khipu` and `typography`; ordinary inline spans and text do not become inspection
nodes. `paint.WalkPage` consumes that view with shared decoration/content phases
across a frame's ordinary roots. Paragraph callbacks enter immediate selected
atomic interiors at their existing anchors; the walker applies the same local
phases inside them. Source styling and effective continuation edges remain intact.
The [paint guide](../paint/README.md) describes callback ownership and coordinates.
`paint/typography` supplies the typed paragraph join, using `FragmentResult` and
existing atomic anchors without changing paragraph painting rules. Its production
imports exclude concrete font adapters and drawing backends; preparation retains
no dependency on `typography/render`. Backend drawing and display-list design
remain separate from both traversal packages.

## Loading and preparation

Template frames are direct fixed-position children of a page DIV. The page is
their viewport. Fixed geometry is compiled before any content fitting. Border
and receiving rectangles, paint and source identities are values in the catalog.
The [template reference](TEMPLATE-LOADING.md) defines the accepted profile.

Embedded data blocks express exceptions to CSS vertical border edges; unmentioned
edges and horizontal geometry retain CSS anchors. An optional Go constraint
loader instead supplies a complete system with explicit anchors. The two sources
cannot both contribute to one definition. Loading snapshots equations and resolves valid
defaults. During pagination, marked secondary frames supply their selected
occupied heights; the template resolver returns independent numeric rectangles.
The immutable catalog's defaults do not change, and no content is restyled.
See [constraint authoring](CONSTRAINT-AUTHORING.md) for the source contract and
[representative measurements](CONSTRAINT-AUTHORING-MEASUREMENTS.md) for parser,
compiler and full-load costs. The authoring path does not broaden pagination's
bounded receiver/content family.

Content is styled once in its original HTML ancestry. Non-nested named block
branches are extracted before normalization. Residual content is the sole `main`
item; a valid `flow-into: main` is redundant after routing validation. Suppressed
and inert sources retain provenance without owning material. The
[content reference](CONTENT-LOADING.md) describes admission and source identities.

Preparation extracts normalized horizontal groups and resolves their fonts and
base shaping through caller-supplied services. It does not fix line breaks or
inline-block dimensions. Used values, line breaking and atomic interiors depend
on the receiving width. Whole-tree layout and finite-height fitting reuse the
same preparation/session pair; [PREPARATION.md](PREPARATION.md) specifies this
boundary and its policy limits.

## Page construction and pagination

![Immutable state branching and selection](diagrams/design-flows.svg)

A **Page attempt** fits one template from one immutable state and selects its
best admissible arrangement using current-page loss. Its frames are visited in
channel-chain order. Exact opaque checkpoints carry unfinished material between
frames, including frames of different widths. Summed frame heights are not a
substitute for fitting each receiver.

Constrained content-height pagination admits one or two main receivers and up to
two secondary channels, each with one receiver. Sizing is opt-in per secondary
frame. The bounded enumerator explores FIFO prefixes at fixed widths, resolves
the complete marked-height vector, refits main at the resulting geometry, and
checks composition and factual transitive activation before selecting a page.
It accepts flat nonempty ASCII paragraphs, with a sequence of zero-edge direct
main paragraphs also permitted. Atomics, soft hyphens, additional receiver chains
and broader block structures remain outside this dynamic profile; fixed-template
pagination retains its wider content support. The
[frame-constraints design](FRAME-CONSTRAINTS.md) explains the geometry boundary,
supported families, enumeration and verification. The
[client example](../examples/constraints/README.md) shows default and selected
rectangles, explicit fonts and paint after preparation closure.

A **Pagination search** explores sequences of these locally selected pages for
one **pagespan**. Forced page breaks delimit spans. Explicit owning links activate
secondary targets as placement relationships; they permit penalized deferral
without closing a span. All transitively related material must drain before a
span closes. Queues never reorder material to match anchor order.

Search retains a configurable beam of unfinished candidates, with deterministic
ties and a separate best completion. It does not merge states or estimate
remaining cost. Selected spans are not revisited to improve subsequent spans.
[SHIPOUT.md](SHIPOUT.md) specifies exact remainders, loss, outcomes and delivery.
[SHIPOUT-PLAN.md](SHIPOUT-PLAN.md) maps the contracts to validation and open work.

## Deferred direction: floats into designated template frames

HTML-authored image or table floats may need receivers appropriate to their
material. An illustration frame can extend from the body-text area into a wide
margin, allowing the template designer to control its placement while the source
author expresses float intent.

Float support is deferred. Frame-kind syntax, material matching, source anchors,
text exclusion/overlap, fitting and deferral rules remain open. The current
content profile rejects floats and replaced images; it does not silently turn
float intent into ordinary in-flow material.

## Open extensions

The [BOX-EXT-00 contract](EXTENSION_API.md#box-ext-00-contract) freezes the shared
Content/Box boundary for future composition. `extension.Content` remains prepared
input; the facade exposes core's canonical `layout.Box` while `content` owns
retained source/generated payloads and coverage. Native root spacing is retained
once; manual packing applies no sibling margin collapse. The contract and fixture
expectations add no runtime API or source-profile admission.

The current restricted profile does not provide general tables, replaced
content, running headings, arbitrary positioned content, rich backgrounds or
inline decoration fragmentation. Broader whitespace, line-height and hyphenation
policies require corresponding preparation and fitting contracts. Execution is
serialized; concurrency requires explicit guarantees from every shared service.

Scoring coefficients, final-page underfill treatment and numerical work caps are
working hypotheses. Search-quality evidence informs their tuning and any future
state-merging or widening policy. These are distinct from the implemented
ordering, exact-continuation and immutable-publication contracts.
