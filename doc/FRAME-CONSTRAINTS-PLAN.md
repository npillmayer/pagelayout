# Implementation plan: constrained page frames

Status: FC-00 through FC-06 are complete. ARITHM-FC-01 is supplied by
`polyn.Expr.Evaluate`. Constrained default catalogs are publicly loadable and
inspectable, and explicit per-attempt height requirements resolve independently.
Bounded main/notes pagination is integrated with `PageAttempt`, search and delivery.
Its independent exhaustive comparison remains executable. Broader content and
receiver families remain unsupported; real-font quality/lifetime proofs remain FC-09.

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
- Content-sized secondary frames supply heights; main receives the remaining
  geometry through authored relationships. The composer does not infer how
  several main frames divide that space.
- At loading, secondary CSS preferences supply default heights. During attempts,
  selected content supplies heights, raised to explicit minima. Main's preferred
  height is not another mandatory input. No generic preference backtracking.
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
| Sizing notation | `data-frame-sizing="content-height"`, interpreted by the template adapter separately from equations. Admit it only on secondary receivers. |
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

FC-00 through FC-06 are complete, and ARITHM-FC-01 is supplied by `arithm`.
FC-07 through FC-09 remain planned. Each package has a reviewable result and
relevant tests; code is not exposed as supported until its publication boundary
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
| FC-07 | Multiple receiving frames within the supported channels. | FC-06 and a bounded exploration contract for this extension. |
| FC-08 | Multiple secondary channels and transitive activation. | FC-07 and separate exploration evidence. |
| FC-09 | Real-font, lifetime, search and client-usage proofs. | FC-06 for the first release; extend after FC-07/FC-08. |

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
Production budget integration and shared final-choice assembly are in FC-06. Frame
chains and transitive secondary ownership still require FC-07/FC-08 proofs.

### FC-06: integrate the main/notes PageAttempt — complete

[PageAttempt](../page.go) dispatches templates with content-height receivers to
[bounded enumeration](../page_constraints.go). Templates without those receivers,
including statically constrained templates, retain the fixed enumeration and do
no runtime solver work. Dynamic inputs are checked before fitting: exactly one
main and one content-height notes receiver, channels `main`/`notes`, one span,
direct main-owned notes, and the flat nonempty ASCII paragraph/edge profile above.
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

**Scope limits:** one span is deliberate. Tests reject `AdvanceSpan` before notes
drain and after terminal exhaustion; documents with multiple spans are rejected
before dynamic fitting. No broader transition family is implied. Receiver chains,
transitive owners, atomics, nested groups, empty source paragraphs, non-ASCII text
and wider content edges need separate evidence before admission. FC-09 still owns
real-font reuse, quality and extended lifetime proofs. The CLI has no Go constraint
loader; its viewer remains a default template snapshot. Scoring and numeric caps
remain working hypotheses, unchanged by this integration.

### FC-07: receiving-frame chains

Extend one dimension at a time: first multiple main frames with explicitly solved
relationships, then secondary chains if supported by the evidence. Keep each
frame's width fixed; widths may differ between frames, so fitting each continuation
at the next frame still uses its actual width.

Explore different distributions of material across frames and retain shorter
prefixes. A maximal first-frame fit alone can miss a useful later-frame placement.
Source order determines frame chains; visual movement does not reorder them.
Do not infer how main divides remaining space when equations leave that free.

**Learning checkpoint:** extend the exhaustive oracle before enabling each shape.
Prove conservative exploration for the chain, exact suffix fitting, final activation
and complete enumeration. Keep unsupported chains explicit until then.

### FC-08: multiple secondary channels and transitive activation

Add independent secondary channels first, then ownership paths where selected
secondary content activates more secondary material. Retain possible activation
as an overestimate and validate the actual closure only from selected fragments.
Do not let channel visitation order exclude a valid owner/target arrangement.

Preserve authored FIFO, future-span obstruction, pending-target carry charges,
main span stops and transitive draining. The solver receives only selected frame
height requirements; it neither chooses activation nor sorts targets.

**Learning checkpoint:** compare the supported small cross-channel family with
independent exhaustive results and record its work growth. Numerical caps remain
explicit. Any proposed pruning or reuse needs its own completeness/equivalence
argument; no hidden heuristic pruning is introduced to make these cases finish.

### FC-09: integration proofs, examples and documentation

Run this package for the first FC-06 milestone and extend its cases as FC-07/FC-08
become supported. Use existing pinned sibling font fixtures and explicit adapters;
do not depend on installed fonts, font discovery or the network.

Prove source conservation, real owning-anchor coverage, manual discretionary
carry, continued decorations, atomic interiors and final physical fit as heights
change. Compare reused output with fresh fitting before enabling an optimization;
logical positions alone do not establish reusable continuation identity.

Lifetime proofs distinguish intentionally retained resumption state from frozen
output. Releasing catalogs, paginator/session and rejected alternatives must not
leave solver bases, clones, loaders or source views retained solely by selected
pages. Frozen output remains paintable with borrowed fonts still valid.

Extend existing search-quality cases with tiny constrained-page families,
preserving current beam/tie/lower-bound behavior. Check actual rectangles passed
to paint and selected-only delivery, not merely catalog inspection.

Provide a client example with a small Go constraint loader, HTML collection and
content. Explain preferred defaults versus per-page geometry. Update package
usage guides, godoc and the relevant template/pagination design documents with
supported behavior and limits. A programmatic loader is sufficient for the first
release: do not claim `pgtmpl` can instantiate arbitrary client loaders. If a
standard CLI-selectable notation is later chosen, wire it into load/find/serve
separately; the existing preview renderer can already consume numeric defaults.

**Exit:** the supported milestone has deterministic and real-font evidence,
client-visible examples, and documentation that does not imply the broader
unimplemented exploration or a new global optimization policy.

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
The next extension is FC-07: establish and integrate a bounded receiver-chain
family. FC-09 proofs can also be developed for the supported main/notes family. Loading and fixed-pagination checks
use `go test ./template ./pgtmpl .`; loading and runtime regressions use
`go test ./template . -run '^TestFC0[34]' -count=1`. Lifecycle and concurrent-clone
proofs use `go test -race ./template -run '^TestFC0[234]' -count=1`. The independent
FC-00 numeric and fixed-pagination subset remains
`go test ./template . -run '^TestFC00' -count=1`.

Exploration and public integration evidence runs with
`go test . ./paint -run '^TestFC0[56]' -count=1` and
`go test -race . ./paint -run '^TestFC0[56]' -count=1`. Ordinary tests never rewrite the
independent expectations or pinned work counts.
