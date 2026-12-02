# Frame constraints

Frame constraints let a template designer express relationships between receiving
frames. A common arrangement places main text above notes: short notes release
space to main, while longer notes reduce it. The page size and each frame's
receiving width stay fixed; authored equations determine vertical positions and
heights from selected content.

The design combines two operations. The template package resolves linear
relationships into numeric rectangles. The paginator chooses content prefixes,
checks that they fit those rectangles and that their owners are placed, then
ranks valid pages. The solver has no knowledge of text, ownership or page quality.
It does not choose which notes to defer or search for a preferred completion.

This document describes the contracts and mechanics of that combination. For
client code, start with the [content-sized notes example](../examples/constraints/README.md)
and the [template API guide](../template/README.md#supply-frame-relationships).
The general template profile is in [TEMPLATE-LOADING.md](TEMPLATE-LOADING.md), and
pagination state, scoring and delivery are defined in [SHIPOUT.md](SHIPOUT.md).

## A main/notes example

Consider a 100px-high page with zero frame padding, borders and gap. The loader
fixes horizontal geometry and contributes these border-edge equations:

```text
main.top = 0
main.bottom = notes.top
notes.bottom = 100
```

Notes opts in to content-height sizing. Its CSS preferred height and minimum are
40px; main's preferred height is 80px.

| Input to resolution | Notes height | Main height | Result |
| --- | ---: | ---: | --- |
| Loading defaults | 40 | 60 | Valid default arrangement. |
| Selected notes occupy 55px | 55 | 45 | Valid if main has no larger minimum. |
| Selected notes occupy 20px | 40 | 60 | Notes' explicit minimum applies. |
| No notes selected | 40 | 60 | A positive receiver is retained. |
| Notes occupy 55px; main minimum is 50px | 55 | 45 | This selection is rejected. |

Main's 80px preference is not another mandatory height. The equations give main
the remaining space. A rejected selection may have a shorter notes prefix that
works, but resolution never compresses the selected 55px into a smaller receiver.

Frame equations operate on **border boxes**. In a separate example with no
content minimum, selected notes occupying 20px plus 6px of frame padding and
borders require a 26px border height. With a 5px gap on a 100px page and no main
edges, main's border height is 69px.
Content's own margins and fragment decorations are already included in its
composed occupied height; they are distinct from these frame edges.

For two side-by-side main columns, the author can give both the same top and
bottom relationships to notes. The columns consume material in HTML source order
at their own fixed widths. The paginator does not infer a division of remaining
space between columns.

## Responsibilities and data flow

| Component | Responsibility |
| --- | --- |
| `template/dsl` | Parse inert equation text into owned flat terms and source spans; no HTML, CSS or solver dependencies. |
| `template` | Discover HTML blocks, bind frame IDs, generate CSS anchors, compile equations, resolve defaults and selected heights, validate geometry and publish immutable catalogs/results. |
| Optional caller-supplied `ConstraintLoader` | Construct a complete border-box equation system for a template without an HTML declaration. It receives no implicit CSS anchors. |
| Root `pagelayout` | Explore content selections, form height requirements, validate activation and fit, advance exact remainders, score pages and search sequences. |
| `content` and its fitting backend | Fit prepared source at explicit dimensions, preserve exact continuations and source events, and compose frozen fragments. |
| `arithm/polyn` and `arithm/boxeq` | Linear equations, checked expression queries, solver cloning and box rebinding. They carry no CSS or pagination policy. |
| `css-box-layout` | Preferred fixed geometry, structural fitting, fragment geometry and persistent registers. It owns no template constraint solver. |
| Paint and delivery | Consume selected numeric frame rectangles and frozen content without resolving geometry. |

Templates and content have separate CSS cascades. Attaching content to a receiver
does not reparent or restyle it. Loading, preparation, pagination and delivery
are separate phases; a page attempt starts with prepared registers. Constraints
do not change register payloads or introduce solver objects into content boxes.

```mermaid
flowchart TD
    H[HTML data block and CSS preferences] --> L[Declarative compiler or Go loader system]
    L -->|Clone and Rebind| B[Immutable private base]
    B -->|Independent clone| D[Resolve CSS defaults]
    D --> C[Catalog default rectangles]
    B -->|Independent clone per requirement vector| R[Resolve selected heights]
    S[Selected secondary prefixes] -->|Composed occupied heights| R
    R --> F[Check secondary fit and refit main]
    F --> A[Validate activation, advance and score]
    A --> P[Frozen page with selected rectangles]
```

A template without content-height receivers uses its compiled rectangles during
pagination, even if a loader supplied equations to obtain them. Ordinary fixed
templates require no equations. Both paths use the same geometric invariants,
final activation/advancement, scoring and frozen-page contracts.

## Supported scope

The numeric template API and dynamic pagination have different admission rules.
`Template.ResolveHeights` can resolve any successfully loaded constraint system
under the template profile. Content-height pagination admits the bounded family
below so that complete enumeration has a defined meaning.

| Aspect | Dynamic pagination contract |
| --- | --- |
| Main receivers | One or two, unmarked for content-height sizing. Source order defines the chain; widths may differ. |
| Secondary receivers | One receiver for each of one or two document secondary channels, including channels used only in other spans. |
| Sizing | At least one secondary frame is marked content-height. Marked and unmarked receivers may coexist across channels. |
| Secondary content | One nonempty, root-owned ASCII paragraph per branch, with inline source styling and owning links permitted. |
| Main content | One nonempty ASCII root paragraph, or a sequence of direct, non-nested `<p>` children with nonempty ASCII text. |
| Content geometry | Static, auto-width blocks with zero horizontal margins, padding and borders. Main root/paragraph vertical edges are zero; secondary roots may have nonnegative absolute vertical edges. |
| Ownership | Acyclic, main-rooted ownership, including secondary-to-secondary links and carried targets. Queues retain author order. |
| Spans | Forced main paragraph breaks supply exact stops. Every transitively related target must drain before advancing to the next span. |

Use `margin:0` on authored main paragraphs. Secondary channel names are ordinary
flow names; `notes` and `figures` in examples have no special meaning. A secondary
frame is not automatically sized to content merely because it is non-main.
An unmarked frame follows the authored equations, may move or resize through
them, and contributes no selected-content height requirement.

Atomics, soft-hyphen text, other non-ASCII text, empty source paragraphs,
arbitrary nested blocks, negative/relative content edges, additional main or
secondary receivers, and secondary receiver chains are outside this dynamic
profile. Unsupported families fail before backend fitting. Fixed-template
pagination and direct fitting retain their broader content support.

Horizontal geometry is invariant within a template. Different templates and
receivers may have different widths, but content-height requirements cannot
change them. Dynamic width exploration is outside this design, not an assumed
next step toward a general constraint optimizer.

## Authoring and loading

### Sizing declarations and CSS preferences

Collections use the normal page/template structure: direct body `<template>`
definitions, one page DIV, and empty direct frame DIVs with `position:fixed` and
`flow-from`. Mark a secondary frame explicitly:

```html
<div id="notes" data-frame-sizing="content-height"
     style="position:fixed;left:0;bottom:0;width:100px;height:40px;
            min-height:20px;max-height:70px;flow-from:notes"></div>
```

After trimming HTML whitespace, the attribute must be exactly `content-height`.
It is invalid on main, page or context elements. Absence means no height
requirement; an empty or unknown value is an error. A marked frame requires a
contributed constraint system.

The ordinary author cascade supplies preferences, effective edges, paint and
bounds. Additional stylesheets retain normal cascade precedence. Every retained
declaration is checked, including losing and nonmatching declarations.

| Bound | Values | Interpretation |
| --- | --- | --- |
| `min-width`, `min-height` | Nonnegative absolute length or `auto` | Numeric receiving-content minimum, or no additional minimum. |
| `max-width`, `max-height` | Nonnegative absolute length or `none` | Numeric receiving-content maximum, or no maximum. |

CSS-wide values follow the template loader's checked handling. Percentages,
font-relative bounds and intrinsic sizing keywords are outside the profile.
Numeric minimum greater than maximum is invalid. Bounds can apply to main and
unmarked frames too; on fixed templates they validate resolved geometry without
resizing it. Page/context bounds must retain effective `auto`/`none` defaults.

CSS preferred rectangles are obtained with `layout.ResolveFixedGeometry` before
constraint resolution. Their arrangement may overlap or otherwise fail final
geometry checks. With a contributed system, it is the resolved arrangement that
must be valid. Without a system, the preferred arrangement itself is validated.
This distinction allows main's 80px and notes' 40px preferences on a 100px page.

### Embedded equations

Ordinary reader and file loaders compile a direct-head data block associated
with one template ID:

```html
<script type="application/x-pagelayout-constraints" data-template="article">
main.bottom = notes.top
</script>
```

Start with complete CSS rectangles. Frame IDs use `[A-Za-z]+[0-9]*`; references
are exact and template-local. One physical line contains an equality or chain
of equalities, with flat sums, literal scaling, absolute lengths and `#` comments.
Frame properties are `top`, `bottom` and `height`; `@page` supplies fixed viewport
coordinates and dimensions. See [constraint authoring](CONSTRAINT-AUTHORING.md)
for the full grammar and diagnostic contract.

Collecting all syntactic mentions determines the exceptions to CSS: top/bottom
mentions release their respective border edges, while height releases both.
This applies on either side of an equation, including zero or cancelling terms.
All horizontal edges and unmentioned vertical edges are anchored to their CSS
coordinates. No separate height anchor is added. In the block above, main's
top and notes' bottom remain fixed by CSS, and their shared boundary moves.
Mark notes for content-height sizing to supply its default and selected heights.

`template/dsl` owns syntax only. The parent package handles checked absolute-unit
conversion, frame binding and compilation through `arithm/boxeq` and `polyn`.
`LoadOptions.ConstraintLimits` configures independent block budgets. Their
[measured counts and costs](CONSTRAINT-AUTHORING-MEASUREMENTS.md) are separate
from pagination work limits; numerical defaults remain working hypotheses.

All blocks are checked before Go callbacks. The sole equation contribution for
each definition is snapshotted and completed through the same geometry path.
`pgtmpl load`, `serve` and `find` accept these collections automatically; `serve`
shows compiled defaults rather than selected content-height arrangements.

### Go loader lifecycle

`LoadOptions.Constraints` accepts these interfaces, shared by `Load`,
`LoadFSWithOptions` and `LoadFileWithOptions`:

```go
type ConstraintLoader interface {
    BeginTemplate(ConstraintInput) (ConstraintSession, error)
}

type ConstraintSession interface {
    LoadFrame(FrameID) error
    Finish() (*ConstraintSystem, error)
}

type ConstraintSystem struct {
    Solver *polyn.LinEqSolver
    Boxes  map[FrameID]*boxeq.Box
}
```

`BeginTemplate` creates all frame boxes before the first frame hook so forward
references work. `LoadFrame` runs once per frame in source order. `Finish` runs
after successful hooks and may add template-wide equations. It is not cleanup.
Errors take precedence over returned values and stop subsequent callbacks.
The loader must propagate every submission error, including fluent-chain
`Err()` results: a failed equation submission is not transactional.

A nil loader, a `nil, nil` session, or a `nil, nil` finished system abstains from
contributing. Loading then uses an associated HTML declaration when present,
otherwise fixed CSS geometry unless a content-height directive requires a system.
A nonnil Go system conflicts with a declaration for the same template. Declarations
are preflighted before callbacks; see [constraint authoring](CONSTRAINT-AUTHORING.md).
Go systems receive no implicit CSS anchors. A nonnil system explicitly selects
constraint resolution, including a system containing
only box-alignment equations. There must be exactly one distinct box per frame,
all owned by the supplied initialized solver. Missing, extra, aliased or foreign
associations are errors.

The adapter snapshots the construction solver with `Clone`, copies the frame
map and uses `Rebind` across that immediate clone boundary. The caller may mutate
its construction objects after loading returns. The catalog retains an immutable
private base, independent of default completion. No source view, loader/session
callback, construction handle or solver resolver callback enters that base.

### Borrowed source access

`ConstraintInput` exposes template-local information without mutable DOM or style
pointers:

| Accessors | Returned information |
| --- | --- |
| `TemplateID`, `Page`, `Frames`, `Frame` | Template identity and copied CSS preferred geometry, before solving. |
| `FrameByHTMLID` | Exact, case-sensitive HTML-ID lookup among this template's frames. |
| `Document`, `TemplateElement`, `FrameElement` | Read-only handles to the original repaired collection, including its storage template elements. |

Frame IDs are one-based and template-local. A flow name may identify several
frames, so it is not a unique frame key. Geometry accessors return copies; their
preferences are not yet a certified arrangement.

`SourceNode` provides `Name`, `Attr`, `Text`, `Children` and `Source`. Element names
are normalized; other node kinds use names such as `#text` and `#document`.
Attribute lookup is ASCII case-insensitive and unnamespaced, with parsed values.
`Children` returns a new source-order slice including text/comments. `Text` returns
text/comment data, or concatenated descendant text for an element/document,
including inert text and excluding descendant comments. It performs no CSS
whitespace processing. Zero handles return empty values or failed lookups.

These handles refer to the original parsed collection, not an isolated styling
clone. They are borrowed for loading and must not be retained by the loader.
Source inspection neither executes scripts nor fetches resources.

### Resolving the default

Loading resolves a constrained template in this order:

1. Evaluate all horizontal corner coordinates on the untouched private base.
   Every coordinate must be known before any temporary height is supplied. A
   known width with an unknown horizontal position is insufficient.
2. Clone and rebind the base for default completion. Visit only marked secondary
   frames in source order. Query each border height with checked `Expr.Evaluate()`.
   Preserve an implied height; if unknown, submit its preferred content height
   plus effective frame padding and borders. Propagate query/submission errors.
3. Extract complete geometry and validate both solver values and published
   rectangles. Check bounds rather than clamping them. Any unresolved vertical
   coordinate is an error; no default main height or arbitrary position is added.
4. Publish the entire catalog only after every definition succeeds. Retain numeric
   default geometry, independent preferences/bounds and the untouched private base.
   Discard the default-resolution clone.

`Expr.Evaluate()` reduces symbolic dependencies and returns a known value,
remaining freedom, or an error without changing the solver. A dimension can be
known even when its endpoints are not. `Expr.Value()` suppresses errors and is
not used to decide whether a preference can be assigned. Source order matters
when supplying one preferred height makes a later height implied.
Known values follow the solver's floating-point tolerance; the query does not
replace final numeric and geometry checks.

There is no preference backtracking. Failure to obtain a valid default under
this policy is a load failure, not proof that all geometric completions are
impossible. The equations must supply enough relationships to determine every
unmarked frame and main once marked heights are supplied.

`Template.Frames()` and `FramesForFlow()` return copied default geometry.
`Template.Sizing()` returns copied `FrameSizing` values: frame ID, `ContentHeight`,
preferred border/content rectangles and optional min/max bounds.
`SizeBound{Value, Present}` distinguishes an explicit zero maximum from no bound.
Lookup and inspection never rerun styling, callbacks or resolution.

## Resolving selected heights

The content-independent runtime boundary is:

```go
type HeightRequirement struct {
    Frame    FrameID
    Occupied float32 // Receiving-content height in CSS pixels.
}

func (t *Template) ResolveHeights(
    context.Context, []HeightRequirement,
) (GeometryResult, error)
```

Supply exactly one finite, nonnegative occupied height for every marked frame,
including an explicit zero for an empty selection. Requirements for unmarked
frames are invalid. IDs belong to the receiving template. The complete request
is validated and copied before mutable solver scratch is created; caller order
does not change source-ordered equation submission.

For each marked receiver:

```text
occupied > 0:  content target = max(occupied, numeric minimum or zero)
occupied = 0:  content target = positive numeric minimum, otherwise CSS preference
border target = content target + frame top/bottom padding and borders
```

Occupied height is the selected fragments' **composed** allocation at the fixed
width, including effective spacing and first/last fragment edges. Summing their
standalone extents can miss margin composition. Frame edges are added once by
the resolver. A zero-height material choice can still carry source progress and
activation; zero occupied height does not mean that no material was selected.
Within a receiver, composition applies sibling margin rules and fragment edges:
top edges belong to the first fragment, bottom edges to the last, and side edges
continue throughout. There is no margin collapse across receivers.

Every target is submitted to a fresh clone, even if the height is already implied.
A conflict rejects that choice; runtime requirements do not use the default
policy of preserving a hard height in preference to the requested one. Maxima
never clip selected content. Empty frames remain strictly positive through the
minimum/preference fallback, and must still satisfy all equations and bounds.

`GeometryResult.Outcome()` distinguishes `GeometryResolved` from
`GeometryRejected`. Successful `Frames()` values retain source identity, flow,
paint and edges with their new numeric rectangles. A rejection provides a copied
diagnostic through `Rejection()` and no frames. Execution/input errors return
the zero result. Results retain no template, solver, source view or requirement
slice. Defaults, base equations and previous results remain unchanged.

Templates without marked receivers accept an empty request and return their
compiled geometry without solver work. This includes statically constrained
templates. The resolver accepts no fonts, content, preparation session or root
pagination state. Successful geometry alone establishes neither content fit nor
valid ownership; those checks belong to page construction.

## Page construction

### Conservative exploration

Enumerating only within default frame heights would miss valid pages: shrinking
notes can expose main anchors below the default main frame. Exploration therefore
uses a finite conservative height for each receiver, at its fixed width.

Let `H` be page height and `h` a valid border-box height. Containment permits
`y >= -t` and `y + h <= H + t`, with axis tolerance `t <= min(H,h)/2`. Therefore
`h <= 2H`. The receiving-content ceiling is computed in the resolver's float64
edge/subtraction order, intersected with any explicit content maximum, and
rounded upward once to float32:

```text
bound = 2*H - frameTopEdge - frameBottomEdge
if a content maximum is present: bound = min(bound, maximum)
ceiling = upwardFloat32(bound)
```

A nonfinite or nonpositive ceiling is unsupported. Page height alone is not a
valid bound under the tolerance policy, and preferred heights are not bounds.
The deliberately loose ceiling permits complete exploration without equation
sampling or guessed space distributions.

For the admitted flat content family, increasing the fitting height must retain
coverage of legal prefixes and their exact continuation behavior. This is a
requirement on fitting services, not an inference from equal source positions.
Nonnegative secondary edges ensure that each paragraph in a fitting composition
is also bounded by the receiver ceiling. `DeferVerticalBounds` permits intermediate
branch geometry for composition; it does not remove paragraph height ceilings.

### Enumeration and factual activation

One page attempt performs the following operations from its unchanged input state:

1. **Explore main provisionally.** Visit the main chain in source order at its
   conservative ceilings and current span stop. Follow each partial choice's exact
   continuation at the next width, and include empty placements. Union owning
   events across all these paths with activation already established at entry.
2. **Overestimate secondary reachability.** Close that possible set over ownership
   edges in the current span. A possible owner need not fit or pass a FIFO head;
   this step only prevents enumeration from excluding reachable targets. It
   neither advances state nor grants factual activation.
3. **Enumerate secondary FIFO prefixes.** Visit receivers in HTML source order
   and enumerate the Cartesian product of their choices. At each fixed width,
   retain fitter order, exact carried checkpoints, partial heads, complete heads
   followed by later items, and stopping/empty choices. An impossible or future-span
   head blocks later items; the paginator never sorts or skips around it.
4. **Compose and resolve.** Compose every selected secondary prefix within its
   conservative receiver ceiling. For fitting compositions, submit a single
   vector containing the occupied heights of marked frames only, in source order.
   Resolve once. A geometric rejection discards this vector; an execution or
   numerical error aborts the attempt.
5. **Fit at final geometry.** Recompose every secondary selection, including
   unmarked receivers, and require `Fits` in its actual resolved rectangle.
   Refit the entire main chain from the original page cursor using the resolved
   dimensions. Retain all shorter and empty alternatives as well as maximal ones,
   and require final composition to fit each main receiver.
6. **Assess the final placement.** Derive transitive activation solely from entry
   facts and owning events in the selected fragments. Reject placed targets
   without factual owners. Advance exact FIFO cursors, compute loss and compare
   the arrangement with the best valid one. Publish only after enumeration ends.

The source plan supplies an acyclic, main-rooted graph. Owning links use
`data-flow-anchor`; ordinary references do not activate targets. A target can
precede its owner in receiver visitation order, so the possible set must be a
conservative graph closure rather than a side effect of visiting receivers.
Final activation remains tied to actual source coverage, including ligatures.

Suppose notes need 120px in a 600px allocation with a 10px gap. Main then has
470px. A selected note owned by material at main height 500 is invalid for that
arrangement. A shorter notes prefix is a separate choice. Conversely, an extra
owner reached in final main can leave a target pending with carry loss. Neither
case initiates a resize-until-convergence loop.

Every main-chain alternative carries its exact opaque fitter continuation.
An empty receiver leaves the cursor unchanged, allowing material to reach a
later, wider receiver without skipping source. Exhaustion leaves later receivers
empty. Equal logical endpoints do not make alternatives interchangeable: their
output, owner coverage or future continuation behavior may differ. There is no
position-based merging or cache of fitting alternatives.

### Completeness, order and work

Coverage follows through the main chain by applying the height-ceiling contract
to each exact continuation at the next fixed width. Every newly activated target
has a finite ownership path from entry activation or a reached main event, so it
belongs to the possible closure. Enumerating all eligible FIFO prefixes and their
Cartesian product includes its secondary allocation. The requirement vector
determines geometry; final main fitting and factual activation remove incompatible
combinations. This argument depends on the admitted content and receiver profile.

Local selection compares current-page loss, total main progress, secondary
progress in authored branch order, then stable enumeration order. Within a fit,
provider order is retained. Complete secondary heads are extended before offering
the shorter prefix; empty placement is last. Main visits recurse in receiver
source order with empty placement last. There is no extra preference for filling
the first column. Physical positions do not reorder either chain or register.

One `LocalSteps` budget covers reachability, ownership-edge visits, prefix/chain
exploration, high-level fits, backend measurement/paragraph calls and emitted
alternatives, compositions, resolutions and final assessments. Each core fit
also receives the remaining structural-step cap. Input/profile inspection,
loading and preparation are outside this budget. Work units are not elapsed time
or solver-primitive counts. Cancellation is checked between significant operations;
a synchronous solver primitive is not interruptible midway.

No local heuristic pruning, merging, hidden widening or automatic retry is used.
Cartesian work can grow substantially even with a small number of channels.
Limits and cancellation discard the provisional winner; they cannot establish
`NoFit`. A span closes only after main reaches its exact stop and all transitively
related targets drain, including carried material whose owner is on an earlier page.
Metadata-only advancement cannot create a page; zero-extent material with real
source progress remains a distinct case.

## Geometry validation and numerical policy

The adapter uses CSS pixels. `boxeq` itself is unit-neutral. Solver values are
float64; published layout rectangles use float32. Border/content origins are
page-local, and content origins already include frame offsets and edges.

Every resolved arrangement must have finite, strictly positive border and
receiving-content sizes, satisfy exact content min/max bounds, lie inside the
page and have nonoverlapping border boxes. Touching is permitted. Containment
and overlap use the shared scale-aware tolerance: the larger of one source DU
in CSS pixels (`1 / dimen.PX`) and eight float32 spacings below the larger page
dimension, capped per axis at half the smaller compared span. Endpoints are
summed in float64. This tolerance neither alters rectangles nor relaxes positive
sizes, content bounds or final fragment `Fits` checks.

Validation checks solver geometry before narrowing, then derives each published
field once and checks the actual stored rectangles. Published receiving widths
must equal the loading-time float32 widths exactly. Content heights may not
undershoot their requirements, even by a small rounding difference.

The conversion certificate bounds each reconstructed border corner's displacement
from its solver counterpart by the page-scale geometry tolerance. For an affine
equality normalized by the sum of absolute coefficients, additional residual from
this coordinate conversion is bounded by that displacement. It certifies conversion
drift; it does not replace the solver's numerical contract or prove exact arithmetic
for ill-conditioned systems. Rounded coordinates are never reinserted as equations.

An actual maximum/minimum, containment or overlap violation rejects a height
choice. If solver rounding or float32 conversion loses positivity, fixed width,
required height or the conversion certificate, resolution fails numerically.
For example, a required float32 height near `0.10000004` that publishes as `0.1`
is an error, despite the tiny difference. The adapter does not clamp dimensions,
inflate undersized results or change process-wide `arithm.Epsilon` to make them fit.

## Outcomes and diagnostics

| Boundary and outcome | Meaning |
| --- | --- |
| Load failure | `LoadError` and no catalog. Every definition must succeed before publication. |
| `GeometryResolved` | Copied numeric frames; content fit and activation still require validation. |
| `GeometryRejected`, nil error | This height vector conflicts with equations or violates geometric constraints; another vector may work. No frames are published. |
| Geometry error | Invalid input, system/incomplete geometry, numerical failure or cancellation. Zero result; no inference of infeasibility. |
| `Constructed` | Complete page enumeration selects a candidate with frozen geometry, assessed loss and exact successor state. |
| `NoFit` | The admitted family is exhausted without a valid page. FIFO obstructions may be reported. |
| `SpanComplete` | The input span is already drained; no page is produced. |
| Unsupported or interrupted page attempt | An error and no candidate, including when a provisional best existed. Input remains reusable. |

Load diagnostics use `profile.frame-sizing` for directive errors,
`profile.size-bounds` for bound semantics and `profile.value` for unsupported
values. Constraint-stage codes are:

| Code | Meaning |
| --- | --- |
| `constraints.loader` | Callback failure, located at its template or frame. |
| `constraints.system` | Invalid system/association, query or clone/rebind failure. |
| `constraints.missing` | Marked sizing without a contributed system. |
| `constraints.horizontal` | Horizontal coordinates are not fixed on the base. |
| `constraints.incomplete` | Geometry remains unresolved after permitted defaults. |
| `constraints.default` | Invalid completion under the default policy; not global infeasibility. |
| `constraints.numeric` | Numerical failure in default resolution or publication. |

Runtime errors are `*GeometryDiagnostic` with codes `geometry.request`,
`geometry.system`, `geometry.incomplete`, `geometry.numeric` or
`geometry.cancelled`. Rejection codes are `geometry.constraints`,
`geometry.size-bounds`, `geometry.receiving-size`, `geometry.bounds` and
`geometry.overlap`. Root `PaginationError` preserves underlying geometry and
backend causes; unsupported dynamic profiles use `Unsupported`.

Use `errors.Is/As` and diagnostic codes, never parsed error prose. Geometry
diagnostics return copied parallel `Frames` and `Sources` slices; an overlap
names the later frame then the earlier one. Frame zero denotes template-wide
context; unknown IDs have no fabricated HTML identity. Invalid request entries
are checked in request order, missing entries in source order, and geometry
reports the first source-ordered failure. Load diagnostics retain deterministic
source ordering; additional sheets use CSS locations without invented HTML nodes.

## Search, frozen output and lifetime

Pagination search chooses sequences of locally selected pages. The default beam
retains 32 unfinished paths after each complete depth round, ranking accumulated
loss and then lexicographic template ordinals. The best completion is retained
separately. Safe lower-bound cuts use strict greater-than so ties remain eligible.
There is no state merging, remaining-cost heuristic, hidden widening or automatic
retry. Beam truncation is reported separately from exhaustive infeasibility;
optimality without truncation is relative to the configured local page policy
and template eligibility.

Scoring uses the same resolved rectangles as physical acceptance and output.
Released notes space can improve main placement, but changing receiver areas also
changes underfill weighting. There is no penalty for deviating from CSS preferred
geometry. Loss coefficients, final-page underfill treatment and numerical work
caps remain configurable working hypotheses; the equation solver does not tune them.

`Page.Frames()` contains the selected arrangement. Paint callbacks use these
rectangles and the frozen content's existing offsets, never catalog defaults.
`Template.Frames()` remains suitable for default inspection. The
[runnable example](../examples/constraints/README.md) shows notes changing from
54px to 29.30px while main grows from 124px to 148.70px, with its 2px notes border
preserved. `pgtmpl` previews numeric defaults and cannot instantiate arbitrary
application Go loaders; those collections use the programmatic API. Embedded
declarations use the ordinary CLI loading path, including `--css` for load/serve.

The private base is read-only. Each default or requirement operation owns a fresh
solver clone and rebound boxes; failed submissions discard that clone rather than
roll back mutations. Independent base reads/resolutions may run concurrently.
Loader callbacks run sequentially within a load; callers synchronize shared loader
state across loads. Pagination, preparation-session use and borrowed shaping
services remain serialized.

Frozen pages retain numeric geometry and selected content, not catalogs, solver
bases/clones, loader source views, preparation sessions or rejected alternatives.
Selected boxes may retain immutable content snapshots. Exact states, candidates
and selected sequences also retain context/checkpoints for resumption; retaining
only `Page` values allows that execution state to be released. Closing preparation
does not invalidate frozen paint while borrowed font/rendering resources remain
valid. `Shipout` delivers only selected sequences and has no solver/session access.

## Code and verification map

| Concern | Entry points and evidence |
| --- | --- |
| HTML equation authoring | [Parser](../template/dsl/README.md), [declaration compiler](../template/declaration_compile.go), [HTML fixtures](../template/testdata/constraint-authoring/README.md), [measurement report](CONSTRAINT-AUTHORING-MEASUREMENTS.md). |
| Sizing and source input | [sizing.go](../template/sizing.go), [constraint_input.go](../template/constraint_input.go), and their focused tests. |
| Loader ownership | [constraints.go](../template/constraints.go), [lifecycle tests](../template/constraints_test.go), [loading tests](../template/constraint_loading_test.go). |
| Defaults and numeric publication | [constraint_geometry.go](../template/constraint_geometry.go), [compile.go](../template/compile.go), [numeric fixtures](../template/testdata/constraints/README.md). |
| Height resolver | [geometry.go](../template/geometry.go), [runtime tests](../template/geometry_test.go), [detached lifetime proof](../template/constraint_lifetime_test.go). |
| Page exploration and shared assessment | [page_constraints.go](../page_constraints.go), [page_arrangements.go](../page_arrangements.go), [public attempt](../page.go). |
| Independent arrangement references | [Main/notes](../frame_exploration_test.go), [main chains](../frame_chain_reference_test.go), [cross-channel ownership](../frame_channels_reference_test.go), and [fixture guide](../testdata/frame-constraints/README.md). |
| Real typography and lifetime | [Selected-page proofs](../frame_constraints_realfont_test.go), [ceiling/continuation proofs](../frame_constraints_fit_proof_test.go), [paint checks](../paint/constraints_test.go). |
| Search quality | [Constrained search comparisons](../frame_constraints_search_test.go) and [pinned observations](../testdata/frame-constraints/search-quality.json). |
| Declarative equivalence and ownership | [Real-font/Go comparisons](../constraint_authoring_proof_test.go), [enumeration/search comparisons](../constraint_authoring_search_test.go), [loading isolation/lifetime](../template/declaration_proof_test.go). |

The independent arrangement references enumerate scalar cuts and calculate
geometry, source conservation, activation and rational loss without production
fitting, composition, resolution or ranking helpers. Tests compare complete
candidate sets and winners, not just total consumed material. They include
unreachable/disappearing owners, future-span FIFO obstruction, split edges,
equal-endpoint alternatives with different continuation behavior, and interruption
after a provisional winner.

Real-font tests use a checksum-pinned sibling GentiumPlus fixture and explicit
adapters, with no installed-font discovery or network access. They compare reused
preparation with fresh output, exercise actual owning-link coverage and paint
coordinates, and retain paintable pages after execution objects are collected.
Manual discretionary carry and atomic interiors are tested through direct fitting
at resolved dimensions; these boundary tests do not admit them to dynamic pagination.

Search tests compare widths 8, 32 and 128 with an independent exhaustive sequence
walk. Local winners follow the separately checked arrangement contract. Small
matching cases do not guarantee optimality after a beam cut; general search tests
also demonstrate lost quality under truncation. Work observations are reviewed
fixtures, not performance promises, and ordinary tests never regenerate them.

From the module root, the relevant checks are:

```sh
go test ./...
go vet ./...
go test -race . ./template ./paint/...
go test . -run '^ExampleNewPagination_constrainedFrames$' -v
```

Broader content/receiver families, tighter exploration bounds or local pruning
need their own coverage and lifetime evidence before admission. Floats into
designated frames require separate material-matching and placement contracts.
Equation-block overrides, richer expression syntax and CLI-selectable application
Go loaders remain outside the public contract. None of these extensions is implied
by numeric solver support.
