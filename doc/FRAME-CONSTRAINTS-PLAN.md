# Implementation plan: constrained page frames

Status: FC-00 through FC-02 are complete. FC-03 onward remains planned; constrained
loading and pagination are not enabled.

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
| `arithm/polyn`, `arithm/boxeq` | Reuse implemented `Clone` and `Rebind`; FC-00 uses current tracing selection; dependency-aware query remains conditional. | No CSS, min/max solving, activation, ranking or pagination policy. |
| `w3c-dom` | Reuse checked lengths and defaults for bounds. No production change currently required. | Template-specific profile decisions stay in `pagelayout/template`. |
| `css-box-layout` | Reuse `ResolveFixedGeometry`, finite-height fitting and fragment composition rules. No production change currently required. | No template solver, register redesign or relaxed final-fit checks. |
| `typography`, `khipu` | Reuse current preparation/trial/checkpoint APIs. No production change currently required. | Accepted prefixes and discretionary carry remain exact. |
| `tytui` | No work required. | Experimental app compatibility does not drive this integration. |

The direct `arithm` dependency and local replacement support private template
constraint loading, snapshots and clone/rebind operations, plus the independent
fixture builders. Public loading does not invoke the constraint lifecycle yet.
No sibling API changes are required for FC-02. Do not add solver imports to
content or the CSS core. If evidence requires another sibling change, isolate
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
diagnostic codes. These are design contracts for implementation, not APIs already
available to clients.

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
| Hard values versus preferences | During default completion, an already-implied dimension takes precedence over its CSS preference. Determine that through a checked query or an isolated prospective submission, never through `Expr.Value() == unknown` alone. A runtime content requirement that conflicts with a hard value rejects that requirement. |
| Zero occupied extent | Use the positive-minimum/preferred fallback also when selected material occupies zero height. Preserve its real material progress and activation; zero extent does not mean an empty selection. |
| Numeric resolution boundary | `Template.ResolveHeights` accepts a complete, copied set of secondary content-height requirements keyed by `FrameID` and returns detached resolved frames or an explicit rejection/error. It accepts no content/session/backend objects. |
| Diagnostics | Preserve `LoadError` ordering and causes; use the contract's `constraints` stage and runtime geometry codes. Distinguish invalid input, unsupported shape, rejected requirement and numeric/execution failure. |
| Authoring examples | Start with a small Go loader and HTML sizing attributes. A standard constraint notation and CLI configuration are separate choices; do not build a DSL merely to provide examples. |

Horizontal invariance must be established by the chosen contract, not inferred
from trying two sample heights. The adopted policy makes ordinary left/width
anchoring sufficient. If a broader allowed horizontal relationship needs symbolic
inspection, evaluate ARITHM-FC-01 before adopting it.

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

FC-00 through FC-02 are complete; the remaining rows are planned. Each package has a
reviewable result and relevant tests; code is not exposed as supported until its
publication boundary is complete.

| Package | Result | Depends on |
| --- | --- | --- |
| FC-00 (complete) | Adopted contract, fixture inputs, independent expected results and fixed baseline. | Agreed review. |
| FC-01 (complete) | Preferred geometry and reusable validation with unchanged fixed behavior. | FC-00. |
| FC-02 (complete) | Private sizing metadata, loader lifecycle and isolated base systems. | FC-01. |
| ARITHM-FC-01 | Optional read-only dependency-aware scalar query. | A demonstrated need from FC-00/FC-02. |
| FC-03 | Public loading of valid constrained default catalogs. | FC-02; ARITHM-FC-01 only if selected. |
| FC-04 | Content-independent per-attempt geometry resolution. | FC-03. |
| FC-05 | Small main/notes exploration model and exhaustive reference. | FC-04. |
| FC-06 | Supported main/notes `PageAttempt` with frozen resolved geometry. | FC-05. |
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
An isolated prospective submission handles an implied height without adding a
new query API. ARITHM-FC-01 is not required by the current fixture scope.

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

**Exit satisfied:** contracts and independent inputs/results are concrete. No
constrained loading or exploration behavior is enabled. Exploration order,
pruning and reuse remain open for FC-05 and later packages.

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
No loader, constrained catalog or pagination behavior is publicly enabled.

### FC-02: sizing metadata and isolated constraint loading — complete

[Sizing adaptation](../template/sizing.go) retains the content-height directive
and four optional receiving-content bounds as copied values, including explicit
zero maxima. A private constrained profile reuses checked lengths, the existing
declaration inspection and the original source identities. It audits losing and
nonmatching declarations and added sheets, applies the normal cascade, and checks
contradictory bounds and page/context restrictions. The public `Load` path still
selects the fixed profile; bounds do not resize preferred geometry here.

The [borrowed input/source view](../template/constraint_input.go) implements the
adopted accessors privately. Geometry and child lists are copies. Source handles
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

**Exit satisfied:** private loading, isolation and source/lifetime checks pass.
Public loading remains unchanged until FC-03 resolves and validates every default
before publication. Callers must still propagate every construction/submission
error; cloning cannot repair a discarded error. Sharing mutable loader state
across concurrent loads remains the caller's responsibility.

### ARITHM-FC-01: dependency-aware query, only if needed

Do not schedule this merely because `Expr.Value()` is limited. If the selected
geometry contract needs to inspect an implied dimension before its endpoints
are numeric, add a checked, read-only query in `polyn` that reduces an expression
against solved values and dependencies.

Distinguish known constant, still dependent and invalid/nonfinite results. The
query assigns no values, submits no equations, allocates no solver variables,
invokes no resolver and exposes no mutable polynomial maps. Keep preference and
frame policy outside `arithm`; no priority or inequality solving is added.

Test a fixed difference with unresolved endpoints, cancellation of terms,
remaining freedom, foreign solver handles, invalid/nonfinite inputs and unchanged
source state. Preserve clone/rebind behavior and concurrent reads of a stable
base. Finalize naming and whether this replaces or supplements a query directly
from current needs, without compatibility-only entry points.

**Exit:** the calling template operation has a demonstrated use, or this package
is explicitly unnecessary for the supported scope.

### FC-03: resolve defaults and publish constrained catalogs

Expose the selected loader option through `Load` and the existing options-aware
file wrappers. Enable the chosen bounds/directive profile. Default inspection
continues through `Page`, `Frames` and `FramesForFlow`; add only the minimal copied
sizing/preference inspection needed by callers and the later composer.

For each contributed system:

1. Obtain CSS preferences and sizing metadata without accepting an invalid final
   arrangement. Keep original source information available to the loader only.
2. Take the private snapshot established in FC-02 and establish fixed horizontal
   geometry under the selected contract.
3. Clone/rebind for default resolution. Use declared secondary preferred heights
   only where not already fixed by the equations. Preserve implied dimensions,
   hard equations and fixed inputs. Do not force main's preferred height or add
   arbitrary defaults to remaining free coordinates. A failed prospective
   submission is discarded with its clone, never undone in place.
4. Require complete geometry, convert it with checked arithmetic and validate
   actual published border/content rectangles and configured bounds.
5. Publish the numeric default and independent preference/sizing metadata only
   when the entire collection succeeds. Discard the completed default solver.

Do not harden all defaults into the private base. Check fixed published receiving
widths against every later resolution; handle float64/float32 comparisons under
the explicit numeric policy rather than feeding rounded values back blindly as
new equations.

**Exit:** loading fixtures, wrappers, additional stylesheets, source locations,
alias mutation and stable-base concurrency checks pass. Inspection never invokes
the loader or solves again. Until FC-06, attempting pagination with a dynamic
constrained template returns an explicit unsupported error before backend work;
it must not silently paginate using the default geometry.

### FC-04: resolve one set of selected-content requirements

Implement the numeric template operation selected in FC-00. It accepts one target
for every content-sized receiver, including zero occupied extent, without knowing
which content produced it. Validate the complete input before mutating a clone.

Apply minimum/preferred fallback rules, convert receiving targets to border
requirements, clone/rebind the base, submit the equations and extract complete
geometry. Reject excessive requirements rather than clipping them. Validate
positive sizes, content bounds, page containment, nonoverlap, effective offsets
and unchanged widths. Return detached frames and structured outcomes only.

Test independent successive heights, failed alternatives followed by successful
ones, immutability of defaults, nonfinite/overflow input, exact-fit rounding,
empty and zero-extent selections, and bounds consumed by edges. A public operation
must also define how invalid IDs and unsupported requests are diagnosed.

**Exit:** geometry can be exercised without preparation, fonts, a session or
pagination state. Failed resolutions leave the base and previous results intact.

### FC-05: establish a small exploration family

Use one main receiver and one content-sized secondary receiver, with fixed widths
and outer anchors. Initially exercise carried targets and direct main ownership;
unsupported structures remain explicit. Build the exploration model in tests or
private helpers before replacing any production enumeration.

Derive conservative finite exploration ceilings from page containment, edges and
bounds. Prove they cover the chosen family, including the existing geometric
tolerance. Neither CSS preferred heights nor `DeferVerticalBounds` alone supplies
that proof. Do not use infinite receiver heights.

Explore main reachability provisionally, then enumerate secondary prefixes,
including no placement, split prefixes and multiple FIFO items in the receiver.
Measure composed secondary geometry using `ComposeFragments`, including margins
and fragment edges. Resolve each height choice and enumerate relevant main
prefixes in its actual geometry, including shorter choices. Recheck activation
from final fragments; new anchors may leave targets pending.

Compare against an independent exhaustive table of small content/geometry choices.
Determine a deterministic order and count exploration, fitting, composition and
geometry work. No heuristic pruning or cache is required for this first proof.

**Learning checkpoint:** record the supported family, bounds argument, exact
continuation handling, tie order and observed work counts. Adjust the algorithm
from this evidence. Do not claim `NoFit` for an unfinished or narrower search than
the declared family.

### FC-06: integrate the main/notes PageAttempt

Add an explicit constrained branch at the [page-attempt boundary](../page.go).
Use the FC-05 family; leave ordinary fixed-template enumeration unchanged. Reject
unsupported constrained shapes before consuming backend work or changing state.

Retain existing factual activation, FIFO, span-stop, state advancement, scoring
and local ranking behavior. Extend work accounting to the new operations, with
cancellation checks at meaningful boundaries. A limit cannot return a provisional
best candidate as a completed attempt.

All physical acceptance uses the final resolved rectangles and final composed
fragments. Do not retain main exploration's provisional anchor hits. Freeze those
same frame descriptions into `PageFrame`; use their dimensions in assessment.
Paint reads selected-page geometry and never falls back to catalog defaults.
Reuse common final checks where possible without duplicating source/ownership
logic or forcing the fixed path through the solver.

Test different notes heights from the same input, new and disappearing anchors,
shorter main choices, splits, empty main while draining carried notes, and mixed
fixed/constrained template selection. Rejected candidates retain no state changes.
Exercise search, exact retry state, span transition and selected-only delivery.

**Exit:** the narrow dynamic arrangement is usable end to end. Fixed-page results,
loss components and tie behavior remain unchanged; both loading and pagination
limits are documented honestly.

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
- If ARITHM-FC-01 changes the solver, run `go test ./polyn ./boxeq`, the associated
  race suites and `go vet ./...` in `arithm`. Other sibling production changes
  require their own focused regression plan and module guidance.

No git commands are part of this plan; commits and pushes remain with the user.
The recommended next task is FC-03. Run the private lifecycle, profile and lifetime
checks with `go test ./template -run '^TestFC02' -count=1`, and their concurrency
proof with `go test -race ./template -run '^TestFC02' -count=1`. Compilation,
preview and fixed-page regressions use `go test ./template ./pgtmpl .`. The FC-00
fixture subset remains available with `go test ./template . -run '^TestFC00' -count=1`.
