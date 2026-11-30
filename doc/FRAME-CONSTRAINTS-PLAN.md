# Implementation plan: constrained page frames

Status: FC-00 through FC-06, FC-07's two-main/one-notes milestone, FC-08's
bounded cross-channel milestone and FC-09's supported-family proofs are complete.
ARITHM-FC-01 is supplied by `polyn.Expr.Evaluate`. Constrained default catalogs are
publicly loadable and inspectable; explicit per-attempt height requirements resolve
independently.
Bounded main/secondary pagination is integrated with `PageAttempt`, search and delivery.
Its independent exhaustive comparison remains executable. Broader content and
receiver families remain unsupported. FC-09 supplies real-font, lifetime, search
and client-usage evidence without widening the dynamic content profile.
FC-07 and FC-08 have independent exhaustive references. FC-08 admits up to two
secondary channels, transitive activation and plain main paragraphs with span
breaks. Further receiver and content families remain open.

This plan implements the agreed scope in
[FRAME-CONSTRAINTS-REVIEW.md](FRAME-CONSTRAINTS-REVIEW.md). The author's remarks
remain in that document unchanged. The
[sibling integration plan](../../arithm/doc/FRAME_CONSTRAINTS_PLAN.md) supplies
the loader and clone/rebind proposals; where it describes broader completion,
width exploration or scoring, the narrower agreements in the review apply.

The first usable result is a constrained main-and-notes arrangement with fixed
receiving widths. Loading and geometry resolution are delivered before changing
page enumeration. Exploration is developed through small, independently checked
cases, not prescribed as a general algorithm in advance.

## 1. Agreed constraints on implementation

- Constraints are optional. A nil loader or explicit no-constraints result keeps
  the existing fixed-template geometry and page-selection behavior.
- Keep geometry acquisition separate initially. Share validation, scoring and
  publication where behavior is genuinely common; do not require permanent
  duplicate pipelines or immediate unification through equations.
- Each template has fixed receiving widths across attempts. Different templates
  may still have different widths. Dynamic width alternatives are outside scope.
- Content-height sizing is opt-in per secondary frame through
  `data-frame-sizing="content-height"`; belonging to a non-main flow does not
  activate it. Marked frames supply selected-content height requirements and may
  grow or shrink relative to their preferences. Unmarked secondary frames supply
  no such requirement: ordinary fixed templates use CSS geometry, while constrained
  templates use authored equations, which may pin CSS preferences or couple their
  geometry to other frames. Main receives geometry through those relationships;
  the composer does not infer how several main frames divide the remaining space.
- At loading, marked secondary CSS preferences supply default heights when these
  are not already implied. During attempts, selected content supplies their heights,
  raised to explicit minima. Main's preferred height is not another mandatory
  input. No generic preference backtracking.
- An empty shrinking frame uses an explicit positive minimum, otherwise its
  preferred height. All equations, bounds and positive receiving-size checks
  still apply. Never synthesize an epsilon-sized frame.
- Use one symbolic border rectangle per frame. Derive content rectangles from
  fixed effective edges; translate content requirements to border sizes once.
- The adapter uses CSS pixels. Keep `boxeq` unit-neutral and leave the shared
  `arithm.Epsilon` unchanged. Check the actual published `float32` geometry.
- Snapshot loader-owned systems privately. Clone/rebind for defaults and each
  alternative; never retain default-completion equations in the base. Published
  pages contain numeric geometry and frozen content, without solver handles.
- Main exploration is provisional. Final selected fragments determine activation;
  FIFO order, exact continuations, deferral and span draining remain unchanged.
- Keep the existing loss components, local ties, 32-path default beam and search
  semantics. Do not add geometry-deviation loss, merging, automatic widening or
  resizing until convergence.
- `NoFit` requires completed enumeration of the supported candidate family.
  Unsupported cases, numeric failures and interrupted work remain distinct.

## 2. Ownership and sibling-module impact

| Module/package | Work in this plan | Boundary to preserve |
| --- | --- | --- |
| `pagelayout/template` | Loader hook, sizing metadata, private solver ownership, defaults and attempt geometry, diagnostics. | No root/content/typography dependency; inspection remains numeric and read-only. |
| Root `pagelayout` | Bounded exploration, numeric requirements, candidate validation and publication. | No solver handles in state, registers or output; existing planning and search contracts. |
| `pagelayout/content` | Exercise `Fit` and `ComposeFragments` for selected prefixes; add regressions where needed. | No solver imports, restyling or replacement continuation abstraction. |
| `pagelayout/preparation/typography` | Fresh-fit/reuse comparisons and pinned-font proofs. | Preparation and exact checkpoint contracts remain; root gains no typography import. |
| `pagelayout/paint`, `pgtmpl` | Verify selected/default geometry respectively; usage documentation and examples. | Paint never resolves geometry. The viewer remains a startup template snapshot. |
| `arithm/polyn`, `arithm/boxeq` | Reuse implemented `Clone`, `Rebind` and checked dependency-aware `Expr.Evaluate`; no additional solver API is required for the agreed scope. | No CSS, min/max solving, activation, ranking or pagination policy. |
| `w3c-dom` | Reuse checked lengths and defaults for bounds. No production change currently required. | Template-specific profile decisions stay in `pagelayout/template`. |
| `css-box-layout` | Reuse `ResolveFixedGeometry`, finite-height fitting and fragment composition rules. No production change currently required. | No template solver, register redesign or relaxed final-fit checks. |
| `typography`, `khipu` | Reuse current preparation/trial/checkpoint APIs. No production change currently required. | Accepted prefixes and discretionary carry remain exact. |
| `tytui` | No work required. | Experimental app compatibility does not drive this integration. |

The direct `arithm` dependency and local replacement support public constraint
loading, private snapshots, checked queries and clone/rebind operations, plus the
independent fixture builders. Do not add solver imports to content or the CSS core. If evidence requires another sibling change, isolate
it in a named work package at its owning boundary and run that sibling's relevant
regressions; do not bury it in page enumeration.

Relevant existing seams are [loading](../template/load.go),
[adaptation](../template/adapt.go), [compilation](../template/compile.go),
[catalogs](../template/catalog.go), [page arrangements](../page_arrangements.go),
[composition](../content/compose.go), [outcomes](../outcomes.go) and
[paint traversal](../paint/paint.go).

## 3. Adopted FC-00 starting points

The starting points below are adopted. The
[FC-00 contract](FRAME-CONSTRAINTS-CONTRACT.md) fixes the loader/source API,
sizing spelling, bounds, numeric resolver boundary, conversion policy and
diagnostic codes. Loader and numeric-resolution APIs are available; the bounded
main/notes family uses these APIs during production page construction.

| Decision | Adopted starting point |
| --- | --- |
| Loader interface | Use the sibling proposal: `LoadOptions.Constraints`, `BeginTemplate`, source-ordered `LoadFrame`, then `Finish`. Create all frame boxes before hooks so forward references work. Avoid another equation language. |
| Source access | A borrowed read-only source view plus copied preferred `PageInfo`/`FrameInfo`, template-local `FrameID` lookup and exact HTML-ID lookup. Retain no source or loader callback in the catalog. |
| Absence and failure | Nil loader/session/result selects the fixed path. A non-nil system explicitly selects constraints, including an alignment-only system. Errors take precedence over returned values; invalid systems are errors, not absence. |
| Sizing notation | `data-frame-sizing="content-height"`, interpreted by the template adapter separately from equations. Opt-in per secondary receiver, never automatic for a non-main flow. Unmarked receivers contribute no selected-content height requirement. |
| Missing constraint program | An explicit content-sizing directive without a contributed system is a load error. Merely configuring a loader must not activate resizing. |
| Bounds profile | Nonnegative absolute `min-width`/`min-height`, with `auto`; nonnegative absolute `max-width`/`max-height`, with `none`. Existing CSS-wide handling remains. Bounds apply to content dimensions. Reject contradictory bounds; no post-solve clamp. |
| Bounds on fixed templates | Validate their resolved geometry against authored bounds without resizing it. Existing documents without the new properties retain their behavior. Page sizing remains fixed; define and reject nondefault page/context bounds outside the frame profile. |
| Initial horizontal policy | Require the loader's base to determine horizontal geometry independently of temporary secondary heights. Loaders can anchor left/width to supplied CSS preferences. Reject unresolved or content-dependent horizontal geometry explicitly. |
| Remaining vertical freedom | Only declared content-sized secondary frames receive temporary target heights. Unmarked frames and main must be determined by the equations and fixed inputs; do not automatically pin every CSS height or position. |
| Hard values versus preferences | During default completion, use `Expr.Evaluate()` to distinguish an implied height, remaining freedom and an error. Preserve a known height; submit the CSS preferred border height only when unknown; propagate errors. Use the checked query rather than `Value()`, which suppresses errors. A runtime content requirement that conflicts with a hard value rejects that requirement. |
| Zero occupied extent | Use the positive-minimum/preferred fallback also when selected material occupies zero height. Preserve its real material progress and activation; zero extent does not mean an empty selection. |
| Numeric resolution boundary | `Template.ResolveHeights` accepts a complete, copied set of secondary content-height requirements keyed by `FrameID` and returns detached resolved frames or an explicit rejection/error. It accepts no content/session/backend objects. |
| Diagnostics | Preserve `LoadError` ordering and causes; use the contract's `constraints` stage and runtime geometry codes. Distinguish invalid input, unsupported shape, rejected requirement and numeric/execution failure. |
| Authoring examples | Start with a small Go loader and HTML sizing attributes. A standard constraint notation and CLI configuration are separate choices; do not build a DSL merely to provide examples. |

Horizontal invariance is established by evaluating the required horizontal
coordinates on the private base before supplying temporary heights, not by trying
sample heights. A known width alone is insufficient if the frame can still move
horizontally. Ordinary left/width anchoring is sufficient; a coordinate that still
depends on an unresolved height is rejected. The query uses the solver's numeric
tolerance, so final published-width and conversion checks remain mandatory.

### Numeric resolver outcomes

| Condition | Meaning and handling |
| --- | --- |
| Complete validated geometry | Return independent frame values in source order, retaining identity, flow, edges and paint. |
| Selected heights contradict hard equations or violate geometric bounds | Reject this particular combination with structured evidence; another content choice may be attempted. |
| Missing/extra/duplicate frame requirements, invalid numbers or foreign associations | Invalid request/program error; never silently repair the input. |
| Unresolved geometry or unsupported arrangement | Explicit definition/profile error, not `NoFit`. |
| Numeric conversion cannot certify the required fit/relationships | Numeric failure; do not disguise it as an infeasible content choice. |
| Cancellation or work cap | Abort with the existing interruption/limit semantics; publish no provisional candidate. |

Default resolution converts any unsuccessful result to a load failure and
publishes no catalog. A failed preferred default does not prove that all possible
geometries are infeasible. The resolver does not itself establish content fit or
anchor validity; the composer performs those checks on the resolved rectangles.

## 4. Work packages and dependencies

FC-00 through FC-06, the bounded FC-07/FC-08 milestones and FC-09 are complete;
ARITHM-FC-01 is supplied by `arithm`. Further families remain open.
Each package has a reviewable result and relevant tests; code is not exposed as supported until its publication boundary
is complete.

| Package | Result | Depends on |
| --- | --- | --- |
| FC-00 (complete) | Adopted contract, fixture inputs, independent expected results and fixed baseline. | Agreed review. |
| FC-01 (complete) | Preferred geometry and reusable validation with unchanged fixed behavior. | FC-00. |
| FC-02 (complete) | Private sizing metadata, loader lifecycle and isolated base systems. | FC-01. |
| ARITHM-FC-01 (supplied) | Checked, read-only dependency-aware scalar query through `Expr.Evaluate`. | Implemented and verified in `arithm/polyn` and `arithm/boxeq`. |
| FC-03 (complete) | Public constrained defaults, checked queries, sizing inspection and immutable catalogs. | FC-02 and the supplied ARITHM-FC-01 query. |
| FC-04 (complete) | Content-independent height resolution, detached outcomes and checked numerical publication. | FC-03. |
| FC-05 (complete) | Bounded main/notes test model, independent exhaustive reference and learning checkpoint. | FC-04. |
| FC-06 (complete) | Supported main/notes `PageAttempt` with frozen resolved geometry. | FC-05. |
| FC-07 (initial milestone complete) | Two main receivers and one content-height notes receiver with exact chain exploration and independent exhaustive evidence; further chains remain open. | FC-06 and the independent completeness checkpoint below. |
| FC-08 (bounded milestone complete) | Up to two secondary channels, opt-in sizing, transitive activation and exact span draining. | FC-07 and separate exploration evidence. |
| FC-09 (supported-family complete) | Real-font, lifetime, search and client-usage proofs. | Supported FC-06/FC-07/FC-08 families. |

FC-03 is the first loading-only milestone. FC-06 plus the applicable FC-09 proofs
is a usable main/notes release; it need not wait for broader exploration.
FC-07 and FC-08 are incremental extensions, not permission to guess a general
search algorithm now. No package includes dynamic width exploration.

### FC-00: contracts and independent fixtures — complete

The [adopted contract](FRAME-CONSTRAINTS-CONTRACT.md) records section 3's choices.
[Template fixtures](../template/testdata/constraints/README.md) pin preferred
source geometry, coupled equations, edge translation, bounds, fallback and
numeric rounding. Small Go builders use the actual solver and clone/rebind APIs.
The implied-height fixture checks a known 55px height with unresolved top/bottom
positions through `Evaluate()`, plus conflicting-height isolation and unresolved
main distribution. Numeric expectations remain independent of the loader.

[Content/page fixtures](../testdata/frame-constraints/README.md) exercise current
ownership/FIFO, allocation arithmetic, loss comparisons and fixed pagination.
The fixed baseline selects `ABCDEF` then `GH` with exact continuation offsets
and component losses, preserving the initial state and frozen output.

Numeric fixtures distinguish actual requirement rejection from solver/narrowing
failures, including a positive measured height rounded below its requirement.
The contract specifies a corner-displacement conversion certificate and strict
receiving-height checks, without solver-prose parsing or epsilon changes.

Callback/profile/runtime protocol tables explicitly identify their later assertion
stage; their reference checks do not claim implementation of those APIs. The
only production sibling adjustment is selecting `polyn`'s equations tracer via
`tracing.Select`, because the workspace's `schuko` does not contain `gtrace`.

**Exit satisfied:** contracts and independent inputs/results are concrete. The
bounded exploration order and its evidence are recorded in FC-05 below; broader
families, pruning and reuse still require separate evidence.

### FC-01: separate preferred geometry from arrangement validation — complete

[Compilation](../template/compile.go) separates three internal operations:

- `resolvePreferredFrames` uses `layout.ResolveFixedGeometry` for independent CSS
  preferences. It retains resolved values even when their positions conflict or
  their receiving sizes are nonpositive. Unsupported inputs produce diagnostics
  with their original causes; failed frames are omitted without renumbering.
- `validateArrangement` checks detached numeric frames for positive border and
  receiving sizes, page containment and pairwise nonoverlap. It uses the existing
  tolerance and never changes rectangles. Invalid receivers are excluded from
  later overlap comparisons; out-of-page positive receivers still participate.
- `buildCatalog` copies validated page/frame values and builds source-order flow
  chains. `compileTemplates` validates page dimensions and gathers all independent
  failures before calling it, preserving source/check order and whole-collection
  publication.

The fixed path validates the CSS preferences directly. Numeric intermediates
retain source identity, edges and paint without DOM, CSSOM or style pointers.
The source cascade and authoring profile are unchanged. A later constrained
default can use the same arrangement checks after resolving its equations;
its size bounds belong to the later sizing contract.

[Stage regressions](../template/compile_test.go) cover overlapping preferences,
a separately adjusted touching arrangement, mixed input/receiving/bounds/overlap
failures, diagnostic ordering and ownership across both stage boundaries.
Existing catalog, preview and fixed-pagination fixtures remain unchanged.

**Exit satisfied:** fixed catalogs, previews and page-selection regressions pass.
Fixed geometry remains independent of optional constraint loading.

### FC-02: sizing metadata and isolated constraint loading — complete

[Sizing adaptation](../template/sizing.go) retains the content-height directive
and four optional receiving-content bounds as copied values, including explicit
zero maxima. The authoring profile reuses checked lengths, the existing
declaration inspection and the original source identities. It audits losing and
nonmatching declarations and added sheets, applies the normal cascade, and checks
contradictory bounds and page/context restrictions. Bounds validate resolved
content dimensions; they do not resize preferred geometry.

The [borrowed input/source view](../template/constraint_input.go) implements the
public `ConstraintInput` and `SourceNode` accessors. Geometry and child lists are copies. Source handles
refer to the original repaired collection, including storage wrappers and inert
text, with no mutable DOM or style pointer exposed. HTML-ID lookup is exact and
template-local; attribute lookup is ASCII case-insensitive and unnamespaced.

The [internal lifecycle](../template/constraints.go) runs `BeginTemplate`, each
source-ordered `LoadFrame`, and `Finish` sequentially. Errors win over returned
values and stop subsequent callbacks; `Finish` is not cleanup. Nil contributions
select fixed geometry, except that content-height directives require a system.
Non-nil alignment-only systems remain explicit contributions.

Snapshotting checks exact frame coverage, distinct box associations and solver
ownership through rebinding into a fresh direct clone. It rejects nil or
uninitialized solvers, missing/extra entries, invalid boxes, aliases and foreign
or ancestor handles with source-ordered diagnostics and preserved causes. The
private base retains its own solver, association map and frame order. Each use
clones and rebinds again; no defaults are added to the base, and no source view,
loader, session or construction resolver is retained.

[Lifecycle tests](../template/constraints_test.go) execute the FC-02 protocol
fixtures and cover nil contributions, forward references, submission failures,
map errors, source mutation, failed-then-successful clones and concurrent clones.
Weak-reference tests prove release of source, callback and construction state.
[Sizing tests](../template/sizing_test.go) and
[source-view tests](../template/constraint_input_test.go) cover the checked profile,
diagnostic context, original ancestry and copied inspection values.

**Exit satisfied:** loading lifecycle, isolation and source/lifetime checks pass.
FC-03 supplies default validation and public publication. Callers must propagate
every construction/submission
error; cloning cannot repair a discarded error. Sharing mutable loader state
across concurrent loads remains the caller's responsibility.

### ARITHM-FC-01: dependency-aware query — supplied by arithm

[`polyn.Expr.Evaluate`](../../arithm/polyn/evaluate.go) supplies the required
checked, read-only query. It reduces an expression against solved values and
symbolic dependencies, returning `(value, true, nil)` for a constant,
`(0, false, nil)` for remaining freedom, and `(0, false, err)` for invalid or
nonfinite results. `boxeq.Expr` aliases this type, so frame dimensions and
coordinates expose the same query without an adapter or new sibling API.

The query assigns no values, submits no equations, allocates no variable IDs,
invokes no resolver and exposes no mutable polynomial maps. Independent readers
may evaluate an unchanged solver concurrently. Rebind expressions to the intended
clone explicitly; neither solver mutation nor changes to `arithm.Epsilon` may
overlap those reads. CSS preferences and frame policy remain in `pagelayout`.

For default completion, query each declared secondary border height in source
order on the current default-resolution clone. Preserve a known height, submit
the CSS preferred content height plus effective vertical edges when unknown,
and propagate evaluation or submission errors. No extra speculative preference
clone is needed. The private base and separate default/attempt clones remain
required; successful preference equations must not enter the base.

“Known” follows the solver's floating-point tolerance, not exact symbolic
arithmetic. A height known before anchoring can still round below its requirement
when coordinates are solved and narrowed to `float32`. The existing conversion
certificate, strict receiving-height checks and fixed-width checks remain in
force; evaluation is not a substitute for validating final geometry.

The `polyn` and `boxeq` tests pass, including targeted `TestEvaluate` race tests.
They cover fixed differences with unresolved endpoints, term cancellation, transitive
relationships, remaining freedom, invalid/foreign expressions, nonfinite
arithmetic, unchanged state, callback exclusion and clone rebinding. Integration
probes confirm implied height 55 with unresolved top/bottom, known width with
unresolved position, unknown height-dependent horizontal coordinates, and the
continued need for strict numeric certification.

**Integration verified:**
[`TestFC00ImpliedHeightAndUnresolvedDistribution`](../template/frame_constraints_fixtures_test.go)
checks height 55 and unresolved endpoints through `Evaluate()`. Adapter tests
cover known, unknown and failed queries. The query meets the adopted requirements;
no additional `arithm` implementation is scheduled.

### FC-03: resolve defaults and publish constrained catalogs — complete

`LoadOptions.Constraints` accepts the public `ConstraintLoader`, including through
both options-aware file wrappers. `ConstraintInput` exposes borrowed original
source access and copied preferences. Bounds and secondary content-height
directives are enabled in the authoring profile. Nil contributions retain fixed
geometry; a content-height directive requires a contributed system.

For every contributed system, the loader:

1. Resolves independent CSS preferences without requiring their arrangement to
   be valid, then snapshots the loader's solver and exact frame associations.
2. Checks all horizontal coordinates on that base with `Evaluate()` before any
   default heights. A known width alone does not establish a fixed position.
3. Clones/rebinds for completion. In frame source order it preserves implied
   secondary heights and supplies preferred content height plus vertical edges
   only when unknown. Query/submission failures retain their causes. No main
   heights or arbitrary coordinates are supplied.
4. Extracts complete float64 geometry and validates sizes, bounds, containment
   and nonoverlap. It narrows each field once, certifies corner displacement and
   checks published positivity, fixed receiving widths and required heights.
   Genuine default violations and numerical failures have distinct diagnostics.
5. Publishes only after every definition succeeds. Numeric default geometry and
   copied preferences/sizing are retained alongside the untouched private base;
   the completed solver, source views and loader state are discarded.

`Page`, `Frames` and `FramesForFlow` expose the validated default.
`Template.Sizing()` returns copied `FrameSizing` values with optional `SizeBound`
values. Inspection never invokes callbacks or resolves geometry again. The base
supplies independent requirement clones without hardened CSS
preferences. The ordinary fixed path and its pagination baseline remain intact.

**Exit satisfied:** [public loading fixtures](../template/constraint_loading_test.go),
[file wrappers](../template/constraint_file_test.go) and the
[executable loader example](../template/constraints_example_test.go) cover default
geometry, source-order implied heights, additional sheets, diagnostics and
whole-collection failure. Alias/lifetime/concurrent-clone checks prove catalog
independence. [Pagination checks](../frame_constraints_loading_test.go) cover
`PageAttempt`, search and document pagination: content-height templates outside
the bounded family return `Unsupported` before fitting, with unchanged input;
static constrained catalogs use their compiled geometry.

### FC-04: resolve one set of selected-content requirements — complete

`Template.ResolveHeights(ctx, []HeightRequirement)` accepts exactly one finite,
nonnegative occupied height for each declared content-height receiver, including
zero. It validates the entire request before creating mutable scratch. Request
order does not change the source-ordered submission order. Unknown/undeclared,
missing and duplicate frame IDs are `geometry.request` errors with available
source context. No additional shape restriction applies to admitted catalogs;
requests for unmarked frames are invalid requests, not inferred resizing modes.

Positive selections are raised to their content minimum. Zero uses a positive
minimum, otherwise the CSS preference. Effective vertical edges translate those
content targets to border heights exactly once. Every target is submitted on a
fresh clone/rebind of the base, including when a height is already implied.
Conflicting hard heights produce a rejection with the original equation cause;
no preference-skipping or clipping rule applies at runtime.

Default and runtime resolutions share extraction, arrangement validation and
numeric certification. Solved and published rectangles must satisfy positive
sizes, content bounds, containment and nonoverlap. Published widths must match
loading-time widths; receiving heights may not undershoot requirements. Conversion
failures are execution errors, not rejected alternatives. Templates without
content-height receivers return copied compiled geometry for an empty request,
without solver work, including statically constrained templates.

`GeometryResult` publishes copied frames for `GeometryResolved`, or one copied
`GeometryDiagnostic` for `GeometryRejected`. Errors return a zero result. The
first source-ordered geometry violation identifies affected frame IDs and source
locations (both frames for overlap). `geometry.system`, `geometry.incomplete`,
`geometry.numeric` and `geometry.cancelled` distinguish execution failures;
`errors.Is/As` preserve original causes. Cancellation is checked around cloning,
rebinding, submission and extraction, and before publishing. A single solver
primitive is not interruptible.

**Exit satisfied:** [runtime tests](../template/geometry_test.go) execute the
independent geometry, numeric and FC-04 protocol fixtures. They cover successive
and failed-then-successful heights, all request errors, fixed templates, source
order, coupled targets, edges/minima, zero selections, exact fit, overflow-sized
input, overlaps, width certification and deterministic cancellation. Lifetime and
concurrency proofs establish detached results/rejections and unchanged defaults
and bases. The [executable example](../template/constraints_example_test.go) needs
no preparation, fonts, session or pagination state. Page construction consumes
this operation through the bounded FC-06 family; no sibling-module change is required.

### FC-05: establish a small exploration family — complete

The [exploration harness](../frame_exploration_model_test.go) observes the
[production enumerator](../page_constraints.go). It calls real `content.Fit`,
`ComposeFragments`, `Template.ResolveHeights` and factual source activation. Final
advancement, scoring and local comparison reuse the fixed-page machinery. There
is one bounded enumerator, with no parallel test implementation. [Tests and the independent reference](../frame_exploration_test.go)
check complete candidate sets, geometry, pending targets, component losses and
winners, not just a selected result.

#### Learning checkpoint: supported family

- One main receiver and one content-height notes receiver, fixed widths, fixed
  outer vertical anchors and a gap. The Go fixture loader supplies these equations;
  the model does not infer equations from defaults or sample heights.
- One pagespan with directly main-owned note branches. Existing activation and
  exact carried suffixes are supported, including an exhausted main while notes
  drain. Notes remain FIFO; an unreachable head blocks later notes.
- One nonempty ASCII paragraph per branch in the synthetic complete-enumeration
  backend. Notes may have nonnegative absolute vertical margins, padding and
  borders; main has no content-root edges. Horizontal content-root edges are zero
  and widths are auto. Template frame edges and content min/max bounds are allowed.
- No atomics, nested block groups, negative/relative content edges, transitive
  ownership, other channels, multiple spans or receiver chains in this proof.
  The model rejects these structural families before fitting. The proof exercises
  synthetic line alternatives, not real-font pagination quality.

Zero-extent material is represented by a real nonempty paragraph choice with zero
physical height. Its progress, source activation and exhaustion survive; the
receiver uses the positive-minimum/preferred fallback. Empty selection is a
separate alternative. Empty source paragraphs are outside this initial model.

#### Finite ceiling and completeness argument

Let `H` be page height and `h` a candidate border height. The shared containment
policy checks `y >= -t` and `y+h <= H+t`, with the axis cap
`t <= min(H,h)/2`. Thus `h <= H+2t <= 2H`, even when the page-scale tolerance is
large. FC-04 checks this policy before and after publication. For a receiving
content rectangle use:

```text
ceiling = upwardFloat32(2H - effectiveTopEdge - effectiveBottomEdge)
ceiling = min(ceiling, explicitContentMaximum)  // when present
```

Compute edge groups and subtraction in the resolver's float64 order, then round
upward once. Monotonic arithmetic preserves the bound; never round it downward.
Reject a nonfinite or nonpositive ceiling rather than use infinity. The tolerance
regression resolves a legitimate 100.0078125px main receiver on a 100px-high page:
using page height alone would exclude it. A separate regression covers upward
rounding and content maxima.

In this flat family every paragraph rectangle in a valid final composition must
fit within its receiver, so its own height is no greater than this ceiling.
`DeferVerticalBounds` retains standalone branch fragments while their margins are
composed; it does not relax the paragraph ceiling. Every branch is fitted against
the full conservative ceiling, not a guessed remaining height. There is no
pruning based on a standalone extent or summing independently fitted extents.

The supported family is exhausted by these steps:

1. Fit main at its conservative ceiling. Union owning events from all provisional
   choices with entry activation to obtain a reachability upper bound. It grants
   no factual activation and is not used to advance state.
2. Visit notes in FIFO order. Enumerate every partial prefix, recurse to the next
   item after complete consumption, and include stopping/no placement. No later
   item can bypass a blocked head. A split retains its exact fitter checkpoint.
3. Measure each complete selected prefix with `ComposeFragments`, including
   adjoining margins and first/last fragment edges. Resolve its occupied height
   once. Reject invalid geometry; propagate execution/numeric errors.
4. Recompose notes in the resolved receiver, requiring `Fits`. Fit main afresh at
   its resolved height and retain **all** alternatives, including shorter choices
   and no placement. Compose main and require final `Fits` too.
5. Recompute owning hits from the final fragments only. Discard placements whose
   provisional owner disappeared. Additional final owners may leave notes pending;
   there is no resize-to-convergence loop. Apply the existing advancement and loss
   rules to each factual arrangement.

Any valid pair has a reachable notes FIFO prefix, a height resolution and a final
main prefix covered by those enumerations. The independent Cartesian reference
visits every main byte prefix and every notes byte prefix directly, without calling
fitting, composition, the resolver, activation/assessment helpers or local ranking.
Its separate edge arithmetic and exact rational scoring confirm this claim for
the small cases. This is evidence for the stated family, not a general proof of
broader typography/content profiles.

#### Deterministic order, ties and work

Within each `Fit` retain provider order. Extend a completed note with subsequent
FIFO items before offering that shorter prefix; offer no placement last. For each
notes selection visit final main provider order, then empty main. Local selection
remains loss, main progress, notes progress and stable enumeration order.
Duplicate logical endpoints with distinct backend alternatives remain separate;
a regression proves that the earlier equally ranked alternative wins.

Count one unit for each reachability/notes-recursion/final-pair visit, high-level
`Fit`, backend measure/paragraph call, emitted paragraph alternative,
`ComposeFragments`, and `ResolveHeights`. No geometry or fit-choice cache, state
merging, heuristic pruning or widening is used. Existing fitter handles are reused
only to preserve continuation authority. Each core fit additionally receives the
remaining structural-step cap; these work units are not CPU timings or solver
primitive counts. Loading and preparation are outside exploration accounting.

The [pinned fixtures](../testdata/frame-constraints/exploration.json) record these
observed counts (measure calls are zero for this flat family):

| Case | Valid choices | Fit calls | Compositions | Resolutions | Total work |
| --- | ---: | ---: | ---: | ---: | ---: |
| Newly reachable anchor | 12 | 4 | 24 | 2 | 85 |
| Disappearing owner | 12 | 8 | 62 | 6 | 205 |
| Shorter main wins | 26 | 12 | 71 | 9 | 249 |
| FIFO obstruction | 4 | 6 | 17 | 3 | 61 |
| Multiple notes and margins | 6 | 7 | 20 | 4 | 67 |
| Split margins and edges | 5 | 7 | 24 | 5 | 76 |
| Content bounds | 24 | 8 | 42 | 6 | 130 |
| Exhausted non-fit | 0 | 4 | 6 | 2 | 25 |
| Zero-extent material | 2 | 4 | 8 | 2 | 29 |
| Receiver edges and gap | 11 | 7 | 30 | 5 | 94 |

The ten fixtures contain 102 accepted choices; 54 further Cartesian cases cover
357 choices. Their independent comparison includes reversed owner order, split
prefixes, margins, edges, bounds and loss changes. The late-owner fixture's best
choice stops before that owner (7 main bytes, no notes); introducing it with an
unfinished note costs more. In the split fixture the first page consumes three
note bytes with 41px occupied height, and the carried suffix consumes the last
byte at 27px, dropping top edges and retaining bottom edges. A foreign fitter
cannot resume its checkpoint. Inputs, catalog defaults and earlier fragments stay
unchanged.

**Exit satisfied:** complete enumeration is distinct from interruption. Limits,
backend errors and cancellation return no choices or provisional best. The
cancellation proof interrupts after a valid candidate is found; the exhaustive
non-fit case completes with no candidate. FC-06 checks these distinctions through
public `NoFit`, `SpanComplete` and transactional candidate publication too.

**Remaining decisions:** reducing the deliberately loose `2H` ceiling, widening
the content family, real-font reuse/quality and any pruning need separate evidence.
Production budget integration and shared final-choice assembly are in FC-06. The
two-main chain is verified in FC-07; FC-08 supplies cross-channel and transitive
ownership proofs. Further receiver chains require separate evidence.

### FC-06: integrate the main/notes PageAttempt — complete

[PageAttempt](../page.go) dispatches templates with content-height receivers to
[bounded enumeration](../page_constraints.go). Templates without those receivers,
including statically constrained templates, retain the fixed enumeration and do
no runtime solver work. The FC-06 family has one main and one content-height
notes receiver, channels `main`/`notes`, one span, direct main-owned notes, and the
flat nonempty ASCII paragraph/edge profile above. FC-07 extends the same enumerator
to two main receivers; unsupported inputs are rejected before fitting.
The conservative ceiling applies to every accepted final rectangle; equations
remain caller-authored and are never inferred from preferred geometry.

The FC-05 enumeration, provider order and pinned work counts are unchanged. One
`LocalSteps` budget spans reachability, prefix exploration, fitting, backend calls
and emitted alternatives, compositions and resolutions. Core fits also receive
the remaining structural cap. Input/profile inspection, loading and preparation
are outside this budget; solver primitives are checked before and after their
synchronous calls, not preempted or individually counted. Cancellation checks
surround significant work. Errors and limits discard the provisional best and
return a zero `PageAttemptResult`, with template/frame/channel and original
causes preserved. Genuine geometry rejections skip only their arrangement;
`NoFit` requires completed enumeration.

Both paths use `pageEnumeration.recordChoice` and `assess` for final source hits,
activation closure, exact checkpoints, FIFO advancement, loss and local ranking.
Provisional main hits never enter these facts. Both final compositions require
`Fits`; the resolved frames supply assessment dimensions and the same frozen
`PageFrame` descriptions. Only the best candidate is retained by normal execution.
An internal observer lets the exhaustive tests compare all accepted choices;
it does not perform delivery and its provisional observations are discarded on
failure. The independent Cartesian reference remains separate from all production
fitting, composition, activation and ranking operations.

**Exit satisfied:** [public integration tests](../page_constraints_test.go) cover
the fixture winners and geometry, exhaustive non-fit, source/profile rejection
before backend work, cancellation/error/limit after a provisional best, reentry,
exact retry from a split note, carried-note draining, terminal `SpanComplete`,
mixed fixed/dynamic search and catalog-order ties. An actual solver rounding
failure remains `ExecutionFailure` with its `GeometryDiagnostic`, not `NoFit`.
Selected-only delivery rejects interrupted-search incumbents. The
[paint regression](../paint/constraints_test.go) closes preparation and then
paints the selected 90/10 arrangement while the catalog retains its 40/60 default.
All 64 independent reference cases and their 459 accepted arrangements still
match, including component loss and deterministic work counts. Fixed-page
regressions retain their results and ties.

**Scope limits:** the FC-06 fixtures use one span. Tests reject `AdvanceSpan` before
notes drain and after terminal exhaustion. FC-08 admits multiple spans separated
by forced breaks between plain main paragraphs; arbitrary block structures remain
unsupported. Beyond the bounded FC-07/FC-08 extensions, further receiver chains,
atomics, nested groups, empty source paragraphs, non-ASCII text and wider content
edges need separate evidence before admission. FC-09 supplies
real-font reuse, quality and extended lifetime proofs. The CLI has no Go constraint
loader; its viewer remains a default template snapshot. Scoring and numeric caps
remain working hypotheses, unchanged by this integration.

### FC-07: receiving-frame chains

**Initial milestone complete.** [Bounded enumeration](../page_constraints.go)
explores every admissible distribution in the two-main/one-notes family before
selecting a page or reporting `NoFit`. The independent exhaustive reference below
checks complete candidate sets. The FC-06 family retains its choices and pinned
work counts unchanged.

#### Initial receiver and content family

The initial extension has exactly two unmarked main receivers and one
content-height notes receiver. Retain FC-06's other restrictions: one pagespan,
channels `main`/`notes`, directly main-owned notes, one nonempty flat ASCII
paragraph per branch, static auto-width roots and zero horizontal content-root
edges. Main has zero vertical content-root edges; notes admit nonnegative absolute
vertical margins, padding and borders. Atomics, nested block groups, transitive
owners and broader content profiles are outside this FC-07 subfamily; FC-08 below
extends ownership and admits plain main paragraphs with span breaks. Unsupported
dynamic shapes are rejected before fitting or changing input state.

Each receiver's width is fixed across attempts; widths may differ between
receivers. Main follows its frames in HTML source order regardless of their
visual positions. The author's equations must determine all frame geometry once
the selected notes height is supplied. The composer supplies no missing rule for
distributing space between main receivers.

For example, two side-by-side columns above notes can use these border-edge
relationships, with their horizontal geometry fixed separately:

```text
main1.top = main2.top = page.top
main1.bottom = main2.bottom = notes.top - gap
notes.bottom = page.bottom
```

With zero frame edges, page height 600, notes height 120 and gap 20, each main
receiver has height 460. All content bounds, positive sizes, page containment and
nonoverlap checks still apply; the equations must produce a valid arrangement.

**Opt-in sizing remains a general rule.** The sole secondary receiver in this
initial family happens to be marked content-height. That does not require every
non-main receiver in the design to be marked. Unmarked secondary frames are
fitted at their resolved geometry and supply no content-height requirement;
their geometry can still change through authored relationships. FC-08 below admits
mixed marked and unmarked receivers for distinct secondary channels with independent
evidence. Mixed receivers within a secondary channel
remain outside the supported family.

#### Exact choices and conservative coverage

A main alternative is an entire chain of fitting choices. Fit the first receiver,
then resume each partial choice in the second at its actual width using that
choice's exact continuation. Retain shorter prefixes as well as maximal ones.
Include empty placement in each receiver: advancing the receiver index leaves
the input cursor unchanged. This permits material to reach a later, wider receiver
without skipping any source material. Exhausting main leaves subsequent main
receivers empty; the page remainder retains the last selected exact checkpoint
when main is unfinished.

Choices with equal logical endpoints remain distinct when their checkpoints or
output differ. Do not merge them, reconstruct a checkpoint from a position, or
reuse a fit at another width. Provisional exploration output never substitutes
for fitting the final arrangement.

Use FC-05's finite, tolerance-aware ceiling separately for each receiver, derived
from page containment, effective vertical edges and any explicit content maximum.
Reject an unavailable finite positive ceiling as unsupported; preferred heights
and guessed distributions are not conservative exploration bounds.

Explore all main-chain paths under those ceilings. The union of owning events
encountered, together with entry activation, is only a reachability overestimate
for notes. It does not establish factual activation or advance state. Events from
different provisional paths may occur in this union without being jointly
placeable; final validation must reject any unsupported combination.

**Coverage obligation:** for the admitted fitting family, increasing a height
ceiling must preserve coverage of legal prefixes and their subsequent continuation
behavior. Establish this for the chain, including changes of width between
receivers. A maximal first-frame fit or equality of endpoint coordinates is not
a proof. If this coverage cannot be established, keep the affected family
unsupported rather than silently narrowing exploration.

#### Final arrangement enumeration

For every eligible FIFO notes prefix, including carried material, splits and
deferral:

1. Compose its fragments at the notes receiver's fixed width, preserving sibling
   margins and first/last fragment edges, and obtain its occupied height.
2. Submit that requirement once and resolve the template. Genuine geometry
   rejection discards this alternative; numerical or execution failures abort
   the attempt with their original cause.
3. Recompose notes in their resolved receiver and require final `Fits`.
4. Enumerate the complete main chain afresh from the page's input state using
   every resolved receiver's actual width and height. Retain all admissible
   prefix distributions, including shorter and empty placements, and require
   final physical fit in each receiver.
5. Derive owning events only from the final fragments. A selected note whose
   owner disappears invalidates the arrangement. Additional final owners may
   leave notes pending with the existing carry loss; they do not trigger a
   resize-to-convergence loop.
6. Apply the shared activation, FIFO advancement, scoring and publication checks.
   Use the same resolved rectangles for assessment and frozen `PageFrame` output.
   Preserve source conservation, exact continuations and split-edge rules, with
   no cross-frame margin collapse.

Keep the existing local ranking: page loss, total main progress, secondary
source-order progress, then stable enumeration order. Within each notes selection,
visit main receivers in source order, retain fitter alternative order, recursively
explore following receivers, and offer empty placement last. Notes-prefix order
remains FC-05's order. There is no extra ranking preference for filling the first
main receiver. Backend alternatives with otherwise equal ranks retain their
enumeration tie-break.

#### Work, outcomes and independent evidence

One `LocalSteps` budget covers the whole attempt: provisional chain exploration,
notes selection, fits and backend alternatives, compositions, resolutions and
final chain enumeration. Count chain visits and pin observed work counts in the
new fixtures. Retain the existing structural fit caps and cancellation boundaries.
Do not introduce state merging, unproved pruning, hidden widening or automatic
retry to reduce the larger search space.

`NoFit` requires exhaustion of the supported family. Unsupported shapes,
cancellation, numerical failure and exhausted work budgets remain errors and
publish no provisional winner. A successful candidate contains frozen resolved
geometry, final loss facts and exact remainder state; rejected alternatives leave
the input unchanged.

The independent reference enumerates Cartesian combinations of first-main prefix,
second-main suffix prefix and notes prefix directly. It computes geometry,
activation, source conservation and component losses independently of production
fitting, composition, resolution and ranking. Compare complete accepted candidate
sets and winners, including per-frame allocations; equal total consumption alone
does not identify an arrangement. Use explicit alternative identities where equal
endpoints have different continuation behavior.

Required evidence includes:

- Equal and unequal main widths, an empty first receiver, and shorter first
  prefixes that change later-frame placement or win on loss.
- Anchors reachable only through the second receiver, owners disappearing after
  resolution, additional owners causing deferral, and carried-note draining.
- Frame source order preserved under visual movement; exact suffix fitting and
  distinct checkpoint alternatives at equal logical endpoints.
- Final geometry/bounds, source conservation, split edges, component loss,
  deterministic enumeration and unchanged fixed/FC-06 outcomes.
- Complete non-fit and interruption after finding a valid provisional candidate,
  with exact input/retry state preserved.

**Learning checkpoint and exit satisfied:** the
[reference](../frame_chain_reference_test.go) calculates independent byte-cut
triples, width-dependent whole-line boundaries, FIFO note composition and exact
rational component losses, including nearest-even quantization. The
[comparisons](../page_chains_test.go) check all 164 accepted distributions in ten
[fixtures](../testdata/frame-constraints/chains.json), plus 2,772 distributions
across 144 small Cartesian cases. They compare source intervals, per-frame
rectangles/extents, activation, component costs and stable winners, including
reversed visual column positions and notes preceding main in source order.

Coverage follows by induction through the chain. At a fixed width and exact
input checkpoint, the fitting contract uses height only as an acceptance ceiling.
Every legal prefix at a final height is therefore represented at the conservative
ceiling, with its own continuation behavior. Each such partial choice is resumed
at the next frame's fixed width; the same argument applies there. Complete choices
leave later receivers empty, and empty choices retain their input checkpoint.
Thus the provisional event union covers every final chain, without requiring
checkpoint equality between independent executions or permitting position-based
merging. Final enumeration starts from the original page input and refits at the
resolved dimensions.

The [protocol checks](../frame_chain_protocol_test.go) compare actual fitter paths
under the conservative ceilings with 48 smaller height/width combinations. Tagged
alternatives at equal endpoints keep distinct continuation behavior; one can be
unusable in the second receiver while the other succeeds. Equal viable choices
retain stable provider order. FC-09 additionally checks real-font ceiling prefixes,
their unequal-width continuations and fresh/reused output. Custom fitting services must honor
complete prefix enumeration and the height-ceiling contract.

Chain visitation is recursive in source order. Each additional provisional frame
visit and each interior final-chain visit counts against `LocalSteps`; leaf
assessments count final arrangement visits. Fit/backend, composition and geometry
counts retain their existing meanings. There is no fit-choice cache, state merge
or heuristic pruning. Reviewed complete-enumeration observations are:

| Case | Choices | Fits | Compositions | Resolutions | Total work |
| --- | ---: | ---: | ---: | ---: | ---: |
| Equal columns | 18 | 18 | 68 | 2 | 225 |
| Unequal columns | 17 | 21 | 68 | 2 | 243 |
| Empty first receiver | 3 | 11 | 16 | 2 | 83 |
| Late owner | 18 | 25 | 99 | 5 | 329 |
| Split penalty | 24 | 21 | 72 | 3 | 215 |
| Notes split edges | 18 | 22 | 71 | 7 | 196 |
| FIFO with reversed owners | 18 | 23 | 80 | 3 | 245 |
| Edges, bounds and source order | 38 | 35 | 166 | 4 | 463 |
| Complete non-fit | 0 | 7 | 8 | 2 | 39 |
| Zero-height note | 10 | 15 | 40 | 2 | 139 |

The late-owner case selects `2/2/0`: two bytes in each main receiver and no notes.
Balanced shorter prefixes reduce underfill while stopping before the fifth-byte
owner avoids carry loss. The notes-edge case selects `2/0/4`; its next page drains
the exact two-byte notes suffix with top edges removed and bottom edges retained.
Public tests exercise main continuation from the second receiver onto the next
page, simultaneous main/notes continuation, exact retry after failure, terminal
draining, limits and cancellation after a provisional candidate. Unsupported
secondary chains, including mixed marked/unmarked notes receivers, fail before
backend work. The [paint regression](../paint/constraints_test.go) closes
preparation, then delivers only selected output: main heights 30/30 and notes 10,
with paragraph attachment at each actual frame origin, while defaults remain
20/20/20. Scoring, beam policy and ordinary fixed enumeration are unchanged.

**Further chains remain open:** more than two main receivers and secondary
receiver chains need separate evidence. FC-08 supplies evidence for mixed marked
and unmarked receivers serving distinct secondary channels.
For multiple notes receivers, enumerate per-receiver FIFO allocations with exact
continuations and actual fixed widths. Compose each selection separately and
resolve the complete vector of requirements for marked frames together, preserving
source-ordered submission. A single combined notes height cannot represent this
distribution. Do not enable these families implicitly with the first extension.

### FC-08: multiple secondary channels and transitive activation

**Bounded milestone complete.** The shared [enumerator](../page_constraints.go)
supports independent secondary channels and main-rooted transitive ownership.
The [reference](../frame_channels_reference_test.go),
[candidate comparisons](../page_cross_channels_test.go) and
[protocol checks](../frame_channels_protocol_test.go) exercise the public inputs
and preserve fixed-pagination behavior and the pinned FC-05/FC-07 observations.
No sibling production changes or additional public API are required.

#### Admitted family and sizing

- One or two unmarked main receivers, with fixed, possibly unequal widths.
- One receiver for each document secondary channel, with one or two secondary
  channels. Channel names are ordinary flow names, not special `notes`/`figures`
  keywords. A receiver must exist even when its channel is empty in this span.
- At least one secondary receiver opts in with
  `data-frame-sizing="content-height"`. Marked and unmarked receivers can coexist
  across channels. An unmarked receiver follows the authored equations, may change
  geometry through them, and contributes **no** selected-height requirement.
- Each secondary branch contains one nonempty, root-owned ASCII paragraph.
  Main is either one root paragraph or a flat sequence of direct `<p>` children,
  each with nonempty ASCII text. All content blocks are static and auto-width with
  zero horizontal edges. Main roots and paragraphs have zero vertical edges;
  secondary roots retain nonnegative absolute vertical margins, padding and borders.
- Main paragraph boundaries may carry forced `break-before` events. The source
  plan supplies exact span stops and transitive target membership. A span closes
  only after main reaches its stop and all its targets drain.

Atomics, empty paragraphs, arbitrary nested blocks, more secondary channels and
secondary receiver chains remain unsupported. The plain main-paragraph extension
is deliberately narrow: it exposes source span boundaries without admitting
unproved nested geometry or margin behavior. Use `margin:0` for authored main P
paragraphs; root-owned text remains supported unchanged.

#### Enumeration and activation contract

1. Explore the complete main chain at its conservative per-frame ceilings, using
   the current span stop and exact continuations. Union the actual main owning
   events with entry activation, as in FC-07.
2. Close that **possible** set over secondary ownership edges in the current span.
   This is a graph overestimate: it does not assert that a secondary owner fits,
   renders its link, or can pass its channel's FIFO head. The existing source plan
   guarantees acyclic, main-rooted ownership. Do not use receiver visitation order
   to exclude a possible target.
3. Enumerate the Cartesian product of secondary FIFO prefixes in receiver HTML
   source order. Within each receiver retain fitter order, complete heads before
   offering shorter prefixes, and offer empty placement last. Fit each eligible
   head at that receiver's fixed width and conservative ceiling. Continue a
   carried head with its exact checkpoint; stop at an unactivated or future-span
   head, without sorting or bypassing it.
4. Compose each selected secondary prefix independently, preserving branch spacing
   and fragment edges. Submit one vector containing only the marked receivers'
   occupied heights, in receiver source order, and resolve geometry once. Empty
   marked selections still supply zero and use the established positive-size
   fallback. Unmarked receivers contribute no target, even when they hold material.
5. Require final composition to fit **every** secondary rectangle, including
   unmarked receivers. Refit the entire main chain from the original page input at
   the resolved dimensions. Geometry rejection discards this vector; execution or
   numeric failures abort enumeration with their original causes.
6. Reuse shared final assessment: compute transitive activation solely from entry
   facts and rendered events in selected fragments, reject placed targets without
   factual owners, advance exact FIFO cursors, and calculate loss. An additional
   reached owner may leave a pending target with carry loss. The solver neither
   chooses activation nor rearranges material, and there is no resize loop.

The local loss/progress/enumeration ranking is unchanged. Secondary progress uses
**authored branch order**, not receiver visitation or ownership order. Distinct
alternatives at equal endpoints remain distinct, including alternatives with
different rendered event coverage. Only selected geometry reaches frozen pages.

#### Coverage and work

For every admissible final page, FC-07's ceiling argument covers its main paths.
Every newly activated secondary target has a finite ownership path from a reached
main event or entry activation; induction along this path places it in the possible
set, independently of channel order. This set may include mutually incompatible
placements; final closure rejects them rather than narrowing the upper bound.

At each fixed secondary width, the height-ceiling contract preserves every legal
paragraph prefix and continuation. Nonnegative root edges and sibling margins
ensure a constituent paragraph of a fitting composition is bounded by the same
finite ceiling. Enumerating all FIFO prefixes and their Cartesian product therefore
includes every final secondary allocation. Selected occupied heights determine the
same requirement vector; unmarked geometry is determined by the equations. Final
composition and main refitting complete the coverage argument. Plain main P
paragraphs add only zero-edge sequencing and exact structural stops to the same
core fitter. No checkpoint is reconstructed from a logical position.

One `LocalSteps` budget covers everything. `Explore` additionally charges each
secondary ownership-edge visit during possible closure and each recursive
secondary-prefix visit. The unchanged single-secondary direct-ownership cases do
no extra closure work and retain their pinned counts. Fit/backend alternatives,
compositions and vector resolutions keep their existing units. There is no state
merge, fit cache, heuristic pruning, hidden widening or automatic retry. Exhausted
budgets and cancellation discard the provisional best; `NoFit` requires exhaustion.
Numerical caps and loss coefficients remain working hypotheses.

The independent Cartesian reference checks all **137 accepted arrangements in
11 fixtures**, plus **1,196 arrangements in 96 grid cases**. It uses authored byte
cuts, scalar FIFO/edge arithmetic, ID-based ownership closure and exact rational
loss, without production fitting, composition, geometry, activation or ranking
helpers. Comparisons cover per-frame geometry/extents, source slices, first/last
edges, FIFO remainders, activation/pending sets, component loss and stable winners.
The fixtures' cut vectors list main receiver counts, then branch counts in authored
source order. Reviewed observations in [channels.json](../testdata/frame-constraints/channels.json):

| Case | Best cuts | Choices | Fits | Compositions | Resolutions | Total work |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Independent channels | 3/2/0 | 18 | 14 | 75 | 9 | 228 |
| Target before owner | 2/2/3 | 20 | 17 | 103 | 12 | 278 |
| Two main widths | 3/4/0/0 | 25 | 51 | 236 | 9 | 663 |
| Three ownership links | 2/2/2/1 | 14 | 19 | 84 | 12 | 223 |
| Reversed FIFO | 1/0/0/0 | 1 | 10 | 28 | 6 | 91 |
| Lost secondary owner | 4/0/0 | 12 | 19 | 109 | 15 | 328 |
| Mixed sizing | 4/0/0 | 18 | 13 | 72 | 12 | 211 |
| Edges and FIFO | 3/2/1/0 | 14 | 18 | 78 | 10 | 220 |
| Zero-height owner | 1/2/2 | 9 | 14 | 60 | 9 | 160 |
| Complete non-fit | — | 0 | 8 | 20 | 4 | 71 |
| Same-channel activation | 2/1/1 | 6 | 6 | 15 | 3 | 55 |

These counts expose Cartesian work growth; they are reviewed evidence, not tuned
limits. For example, the two-main-width fixture makes nine vector resolutions and
51 fits. Ordinary tests never regenerate expectations or work counts.

Public protocol checks cover split owners, fully drained owners with carried
children, exact retry, secondary-only draining, delivery after session close,
plain main paragraph continuations, main stops and transitive drain-before-advance.
A future-span FIFO head yields a factual obstruction while current-span material
behind it remains pending; no backend call touches future material. Equal endpoints
with silent versus rendered owner events retain different activation outcomes.
Limits, cancellation and backend failure after a provisional candidate publish
nothing and preserve the input. Mixed sizing checks include a nonempty unmarked
receiver with spare space, proving it is not implicitly shrunk to content.

**Remaining extensions:** more than two secondary channels, secondary receiver
chains, broader content and more efficient exploration need separate evidence.
FC-09 supplies real-font quality/reuse, extended lifetime and search-quality proofs.

### FC-09: integration proofs, examples and documentation — complete

**Supported-family complete.** The proofs use the pinned sibling fixture
`opentype/testdata/fonts/GentiumPlus-R.ttf` with SHA-256
`fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8`
and explicit shaping/rendering adapters. No installed fonts, discovery service or
network resource is used. No sibling production API changes are required.

The [real-font integration](../frame_constraints_realfont_test.go) exercises one
main receiver, two unequal-width main receivers, and two main receivers with
notes-to-figures transitive ownership. Each document produces four pages with
conserved source intervals, actual ligature coverage for an owning link, exactly
one placement of each owner event, split note decorations and final physical fit.
Target-first source/receiver order does not invent or suppress activation.
Competing successful and failed attempts leave the input and defaults unchanged.
An independent fresh preparation produces identical selected rectangles,
fragment geometry and glyph-outline proofs. The admitted `hyphens:none` examples
perform no additional shaping after preparation; no new fit-choice cache or
continuation-equivalence rule is introduced.

The [fitting boundary proofs](../frame_constraints_fit_proof_test.go) match twelve
real low-height prefixes against their ceiling alternatives and resume the exact
returned checkpoints at unequal widths in both directions. Manual discretionary
carry and percentage-width atomic interiors are checked with `ResolveHeights`
geometry through the fitting API: source and owner events are conserved, consumed
interiors stay frozen, suffix interiors rebind, accepted discretionary work is
reused, and fresh preparations agree. **These are boundary proofs, not admission
to dynamic pagination.** Soft hyphens and atomics still return `Unsupported`
before its fitting backend is called. Broader content requires its own bounded
enumeration/completeness evidence.

Lifetime checks retain only frozen pages and numeric/output records, then release
catalog handles, loader/construction state, preparation handles, shaping services,
paginator and unselected page payloads. Pages still paint after session closure
and garbage collection, with borrowed fonts valid. The
[template ownership proof](../template/constraint_lifetime_test.go) separately
checks private base/solver, compiled template, construction boxes and original
loading source views while accepted and rejected numeric results survive.
Existing clone-isolation and detached-rejection proofs cover independent trials.
Exact resumption states intentionally retain their context and checkpoints;
immutable content snapshots retained by selected boxes are not leaks.

The [search comparisons](../frame_constraints_search_test.go) use actual dynamic
page attempts and an independent exhaustive sequence walk without beam pruning
or merging. Local winners are the already independently checked FC-05/07/08
contract. Beam widths 8, 32 and 128 match the reference loss and sequence in all
four tiny families. [Pinned observations](../testdata/frame-constraints/search-quality.json)
record attempts, assessed local alternatives, fitting/composition/resolution work,
retained paths, repeated vectors and cuts; ordinary tests never regenerate them.

| Family | Reference result | Attempts at widths 8 / 32 / 128 / exhaustive |
| --- | --- | --- |
| Repeated main/notes | `t0,t0,t0`, loss 3 | 90 / 234 / 258 / 258 |
| Transitive main chain | `t0,t0,t0`, loss 3 | 52 / 84 / 84 / 84 |
| Strict lower bound | `t0,t1`, loss 2 | 12 / 12 / 12 / 18 |
| Exhaustive non-fit | No completion | 2 / 2 / 2 / 2 |

The repeated-family case reports 28 beam cuts at width 8 and four at width 32;
the transitive case reports eight at width 8. The strict-bound case makes one
safe cut and keeps the catalog-order winner among equal-cost completions. These
small cases are evidence, not a general optimality claim for a truncated beam.
The existing search-quality fixtures continue to demonstrate quality loss from
truncation. Default beam width, tie rules, scoring and work limits are unchanged;
scoring and numerical limits remain working hypotheses.

The [client example](../examples/constraints/README.md) includes a Go loader, HTML
collection and content, explicit font setup, complete pagination and paint after
preparation closes. Notes shrink from the 54px default to 29.30px; main grows
from 124px to 148.70px while the 2px notes border stays intact. Actual paint
callbacks receive selected rectangles and translated glyph origins. Catalog
inspection remains unchanged. Package usage guides, godoc and the template and
pagination design references describe the supported scope. `pgtmpl` cannot
instantiate arbitrary Go loaders; a standard CLI-selectable notation remains a
separate decision.

## 5. Required fixture families

FC-00 provides the initial numeric/source fixtures and named protocol expectations
in the linked fixture directories. Later packages attach the actual adapter and
exploration assertions and expand the more involved families. All numeric
examples use CSS pixels; zero edges apply unless stated.

| Case | Independent expected result |
| --- | --- |
| Fixed and absent loaders | Same geometry, page sequence, component losses, material progress and continuations as the fixed baseline. |
| Basic remainder | `main + notes = 100`, preferred main 80, preferred/min notes 40 gives default main 60/notes 40; selected notes 55 gives main 45. |
| Main minimum | With main minimum 50, reject notes 55; notes 40 remains a valid alternative. Do not compress the selected 55-height material. |
| Anchored pair | Main top 40, notes bottom 640, gap 5: default notes 145 gives main 450; notes 85 gives main 510 and notes top 555. |
| Edge translation | Notes content 20 plus vertical edges 6 requires border height 26. With outer allocation 100 and gap 5, main border height is 69. |
| Empty receiver | Positive minimum wins; absent/zero minimum uses preferred height. Zero receiving area is never published. |
| Zero-height material | Positive receiver fallback does not erase structural/text progress or anchor activation. |
| Invalid source/program | Bad directive, unknown reference, missing association, wrong solver, invalid bounds and callback failures publish no partial catalog and preserve causes. |
| Incomplete geometry | Omitted relationship between multiple residual main dimensions gives an unresolved-geometry diagnostic, not an arbitrary distribution. |
| Width invariant | Every attempt of a template uses its loading-time receiving widths; unsupported cross-axis freedom is diagnosed. Different templates may still differ. |
| Newly reachable anchor | In the anchored pair, an anchor beyond default main 450 but within resized main 510 remains discoverable. |
| Lost anchor | Allocation 600, gap 10, notes 120 leaves main 470: a newly selected note owned at main height 500 is invalid. Notes 60 leaves main 530 and can be valid. |
| Deferral and shorter main | Two reached anchors may place only the first target; compare against a shorter main prefix that avoids the second carry charge. Specify exact expected loss with the chosen fixture policy. |
| Composition and splits | Include collapsing margins, continued edges, multiple FIFO items, negative margins permitted by the content profile and exact split continuation. |
| Chains and transitive owners | Source-ordered frame chains, late-visited owners, secondary-to-secondary activation and future-span FIFO obstruction. |
| Numeric boundaries | Fractional dimensions, small positive sizes, border-consumed receivers, narrowing, overflow and relationship residuals; no tolerance-induced acceptance of zero or undersized receivers. |
| Isolation and interruption | Loader mutation after publication and failed/default/parallel independent clones cannot affect other results; cancellation and caps preserve input state and return no completed candidate. |
| Frozen publication | Selected frames differ from defaults where expected, retain identity/paint, and remain usable without solver or execution ownership. |

## 6. Verification and completion discipline

Run checks appropriate to each package rather than repeating the full sibling
stack for every local change. Add evidence with the change, not at the end.

- Template stages: `go test ./template ./pgtmpl`; root fixed-path regressions
  after shared geometry changes. Run focused race checks for stable-base cloning
  and catalog isolation when introduced.
- Page stages: `go test . ./content ./preparation/typography ./paint/...`, with
  independent fixture comparisons and the relevant pinned-font proofs.
- Integration milestone: `go test ./...`, `go vet ./...` and relevant lifetime/
  race checks. Regenerate expected artifacts only through explicit reviewed work;
  ordinary tests do not rewrite them.
- Query integration reuses the supplied `arithm` implementation. Its focused
  checks are `go test ./polyn ./boxeq` and
  `go test -race ./polyn ./boxeq -run '^TestEvaluate' -count=1` in `arithm`.
  Any further sibling production changes require their own focused regression
  plan, module guidance and relevant vet/race checks.

No git commands are part of this plan; commits and pushes remain with the user.
The bounded FC-07/FC-08 milestones and FC-09 proofs are complete. Further receiver or cross-channel
families need their own bounded exploration evidence.
Loading and fixed-pagination checks use `go test ./template ./pgtmpl .`; loading and
runtime regressions use
`go test ./template . -run '^TestFC0[34]' -count=1`. Lifecycle and concurrent-clone
proofs use `go test -race ./template -run '^TestFC0[234]' -count=1`. The independent
FC-00 numeric and fixed-pagination subset remains
`go test ./template . -run '^TestFC00' -count=1`.

Exploration and public integration evidence runs with
`go test . ./template ./paint -run '^TestFC0[56789]' -count=1` and
`go test -race . ./template ./paint -run '^TestFC0[56789]' -count=1`. Ordinary tests never rewrite the
independent expectations or pinned work counts.

Run the client example with
`go test . -run '^ExampleNewPagination_constrainedFrames$' -v`.
