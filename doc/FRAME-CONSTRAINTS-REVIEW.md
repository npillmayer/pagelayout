# Frame constraints: integration risk review

Review date: 2026-11-30.

This review assesses the proposed integration in
[arithm's FRAME_CONSTRAINTS_PLAN.md](../../arithm/doc/FRAME_CONSTRAINTS_PLAN.md)
against the current template compilation, fitting and pagination contracts.
The design decisions identified as agreed below are adopted for the integration;
they do not describe implemented functionality or finalize API signatures.
Exploration remains open and is developed step by step during implementation.
The goal is modest support for common frame interdependencies while preserving
the working fixed-template pipeline. The author's remarks are preserved verbatim.

## Overall assessment

The agreed model uses fixed receiving widths, content-sized secondary frames
and main receiving the remaining space through explicit frame relationships.
This is a useful supported design in its own right, without an expected later
generalization to variable widths. Most remaining integration risk lies in
candidate exploration. The equation solver remains a comparatively small part
of the process.

Optional constraints, private solver snapshots, independent clones, numeric
output and no repeated resizing until convergence remain agreed. Geometry
relationships belong in the solver; content selection, activation, deferral
and page quality remain composer responsibilities.

## Agreed contracts and remaining risks

### 1. Preserve the fixed-template path structurally

Current [template compilation](../template/compile.go) resolves CSS geometry
and validates the result directly. With constraints, raw CSS preferences may
overlap or violate the eventual relationships while the resolved arrangement
is valid.

This requires separating preferred-geometry calculation from final arrangement
validation. The danger is accidentally moving or weakening validation for
ordinary templates.

**Agreed immediate approach:** absent constraints use the existing compilation
and enumeration path. Constrained templates resolve geometry for selected content,
followed by the same geometric validation rules. Do not translate every existing
template into equations merely to unify the implementation.

This separation is an implementation precaution, not a commitment to permanent
duplication. The distinction is how frame geometry is obtained. Validation,
scoring, frozen output and delivery share their existing responsibilities wherever
practical. Later consolidation follows demonstrated common behavior; its extent
is not prescribed now.

Regression evidence should cover identical rectangles, selected pages, scores
and continuation results for unconstrained templates, including when a configured
loader returns no constraints.

**Remark**: I am not entirely sure about keeping the branch explicit throughout,
but I agree to it for the short run. At a later stage we may analyse the overlaps
between the two branches and possible merge some of them. (End of Remark)

### 2. Secondary sizing supplies the completion policy

The plan's completion discussion correctly identifies that choosing values
becomes layout policy once preferences and bounds coexist:

```text
height(A) + height(B) = 100
preferred height(A) = 80
minimum height(B) = 40
```

Choosing A's preference fails, although A=60 and B=40 works. Automatically finding
that alternative starts moving toward a general constraint optimizer, beyond
the intended pragmatic scope.

Two separate concerns need to be distinguished: determining what the equations
already imply, and choosing which remaining dimensions receive values.

The solver-query concern is technical. [Expr.Value](../../arithm/polyn/expr.go)
does not reduce symbolic dependencies. A height can already be fixed while its
endpoints remain unknown. Absence of a numeric value therefore does not mean
that a quantity is free to assign. A small, read-only dependency-aware query in
`polyn` remains a possible shared API addition. Such a query determines implied
values; it does not select preferences or optimize geometry. Its exact API remains
open.

**Agreed allocation policy:** for the initial main/secondary arrangement, supply
secondary sizing requirements before resolving main's remaining geometry:

- During loading, use the secondary frame's CSS preferred height to resolve the
  default arrangement.
- During a page attempt, use the selected secondary content's measured required
  height at its fixed receiving width, raised to an explicit minimum where needed.
- Translate content heights to border heights by adding effective edges once.
  Let the equations determine main's remaining height and frame positions.
- Check all bounds and geometric invariants. Never reduce a selected fragment's
  required height merely to satisfy a maximum or another frame's minimum.

Assigning roles makes the example concrete. The following heights are content
heights with zero edges and gap for simplicity:

```text
height(main) + height(notes) = 100
preferred height(main) = 80
preferred height(notes) = 40
minimum height(notes) = 40

default:                 notes = 40, main = 60
selected notes need 55:   notes = 55, main = 45
```

Main's preferred height is not a second mandatory sizing requirement. If main's
minimum rules out 45, that selected content combination fails; another notes
prefix may work. The composer does not shorten the measured content by assigning
it a smaller receiver.

For supported arrangements, the equations must determine all remaining frame
geometry once the declared sizing requirements and fixed geometry are supplied.
Unexpected remaining freedom produces a diagnostic identifying unresolved
geometry. Generic preference backtracking is outside the supported policy.
Failure to obtain a valid default under this policy must be distinguished from
contradictory mandatory equations and is not proof that every completion is
infeasible. Default-resolution equalities remain out of the reusable base.

**Remark**: Not sure I understand this recommendation. I understand the example
about a width being fixed without having its endpoints fixed, and I understand the
A/B example above, but not your recommendation. (End of Remark)

### 3. Fixed receiving widths define the supported design

The vertical model is particularly sensible because the current
[content profile](../content/profile.go) excludes explicit content heights and
height percentages. At a fixed width, selected fragments provide useful height
measurements without introducing general height-dependent content layout.

However, fixed width must be enforced. Measuring at the default width is
insufficient if a later equation can change it, for example by coupling a frame's
width to another frame's height.

**Agreed contract:** each template's receiving widths are resolved during loading
and remain unchanged across page attempts. Equations may establish those widths
at loading; content-driven vertical requirements cannot subsequently change them.
Different templates may still have different widths, using the existing exact
continuation and fitting contracts when switching templates.

This is the supported design, not a temporary restriction with a planned
generalization. Dynamic width alternatives are not a scheduled next stage.
Height-only reuse must not silently reuse line breaks at changed widths.

**Remark**: I actually think that preserving widths may be a good strategy in the
long run, too. I can imagine to never move to a more general strategy ever. (End of Remark)

### 4. Candidate exploration must include material enabled by resizing

Current [page enumeration](../page_arrangements.go) asks the fitter for alternatives
using catalog dimensions. Reusing that enumeration unchanged would miss longer
main-flow prefixes that become possible when a notes frame shrinks.

Conversely, exploring every prefix in every channel and combining them with
geometry alternatives can multiply the work substantially.

**Agreed process:** main is explored first but receives its final geometry after
secondary sizing. Secondary frames react to selected content; main reacts to the
geometry propagated by their requirements. The following describes the process,
not a finalized enumeration algorithm:

1. Explore main content using conservative upper bounds to identify potentially
   reachable anchors.
2. Consider secondary prefixes, including carried material, splitting and deferral,
   while preserving author order and accounting for transitive ownership.
3. Measure selected secondary material at its fixed receiving widths.
4. Submit the height requirements and resolve the remaining geometry, including
   main's receiving frames.
5. Enumerate relevant main prefixes that fit the resolved geometry.
6. Validate actual activation, final physical fit and loss using the selected
   fragments and those same rectangles.

Exploration may overestimate what is reachable, but must not discard reachable
targets. CSS preferred heights alone are insufficient when shrinking secondary
frames makes more main content reachable. Ownership is already known from the
plan; initial exploration does not establish factual activation. Carried targets
remain eligible according to existing rules even without an anchor on this page.
`DeferVerticalBounds` does not remove paragraph height ceilings.

Final main placement must consider shorter prefixes too. The longest fitting
prefix may introduce an additional anchor and carry cost, while a shorter one
produces a better page.

For example, with a vertical allocation of 600, a gap of 10 and a selected notes
height of 120, main receives 470. A selected note whose anchor would occur at
main height 500 makes this combination invalid. Another secondary prefix is a
separate candidate, not a reason to resize repeatedly until convergence.
Conversely, an additional anchor reached by final main placement may leave its
target pending without requiring another resize.

Main is a channel and may occupy several frames. The template must specify how
those frames share the remaining space, for example through equal heights and a
common bottom edge. The composer does not infer that distribution.

**Open, to be developed step by step:** the precise finite candidate family,
conservative exploration ceilings, deterministic enumeration order, pruning and
reuse strategy. Establish these through implementation and small exhaustive
examples. This is the principal algorithmic work still to be resolved.

The correctness boundaries are settled even while exploration develops: every
candidate is checked using its final rectangles, composed fragments and factual
activation; exact continuations belong to the selected content alternatives.
Exhausted work limits remain errors and cannot become `NoFit`. Any heuristic
restriction must be explicit rather than reported as complete enumeration.

**Remark**: I think in practive the main-flow will always be the first one to 
roughly estimate out (in order to get an idea of flow-material anchors), but then
the last one to receive a final dimension. I think we may treat "main" as special
in the overall process insofar, as we expect "main" to be the flow to "get all the
rest", i.e. we expect other  boxes to react to their content by fixing their geometry,
we then expect "main" to react to their propagated geometry by flowing content.
(End of Remark)

### 5. Numeric policy needs attention before exact-height shrinking

The solver uses a process-wide [arithm.Epsilon](../../arithm/arithm.go), and
[solved values are rounded](../../arithm/polyn/lineq.go). Template rectangles use
`float32`; final [fragment composition](../content/compose.go) checks physical
bounds strictly.

An equation specifying exactly the measured height can therefore produce a
published content rectangle slightly smaller than that measurement after
rounding and border/padding arithmetic.

**Agreed contract:** use CSS pixels as the adapter's numeric convention while
keeping `boxeq` unit-neutral. Define checked conversion and require final fitting
against the actual published rectangles. Do not fix discrepancies by globally
relaxing fitting or overlap checks. Border and padding offsets must be accounted
for exactly once.

Cloning does not isolate the global epsilon. The adapter should never change
it. If independently configurable numeric policies become necessary, they belong
to solver instances.

**Remark**: Fully agree.

### 6. Apply the ownership model consistently

The agreed ownership sequence is:

```text
loader system
    -> private base
        -> independent default-resolution clone
        -> independent page-attempt clones
```

The implemented [Clone](../../arithm/polyn/clone.go) copies equation storage and
removes resolver callbacks. Two mistakes would undermine this isolation:
retaining loader-owned handles, or using the completed default solver as the
base for subsequent attempts. The latter would silently turn preferences into
permanent constraints.

**Agreed contract:** keep the mutable solver entirely behind the template geometry
adapter. Root pagination supplies numeric requirements and receives detached
frame descriptions. Content, typography, registers and frozen pages need no
solver references. Rebind handles at each immediate clone boundary.

Failed submissions may leave partial solver changes, so discard the affected
clone. This is simpler and safer than introducing rollback.

**Remark**: Fully agree.

### 7. Geometry changes alter what the current score rewards

[Underfill scoring](../loss.go) depends on receiving-frame dimensions. Allowing
frames to shrink can reduce underfill without a corresponding improvement in
page composition, particularly if released space is not transferred to another
useful receiver.

Giving released space to main addresses much of this concern: receiving space
does not simply disappear to improve underfill. A generic penalty for deviation
from preferred heights could oppose the intended behavior when main grows
because notes are short.

**Agreed initial policy:** retain the existing scoring components and evaluate
concrete constrained examples before adding a geometry-deviation component.
Variable frame areas still change the weighting of underfill and need evidence.
Any future component must be zero for fixed templates and preserve existing
checked loss arithmetic and search bounds. Fitting, assessment and frozen output
must all use the same resolved rectangles.

## Agreed initial scope and implementation progression

1. **Loading-time relationships first.** Resolve and inspect constrained defaults,
   with ownership isolation and unchanged behavior for ordinary templates.
   Introduce no pagination changes in this step.
2. **One useful dynamic arrangement.** Support fixed-width main and notes frames,
   fixed outer anchors and gap, notes height determined by selected content,
   and main receiving the remainder.
3. **Explicit empty-frame behavior.** For an empty shrinking receiver, use its
   explicit positive minimum when present; otherwise retain its preferred height.
   The result must still satisfy all equations and bounds. Never invent an
   epsilon-sized frame or permit a zero receiving height.
4. **Develop exploration with small exhaustive proofs.** Compare each supported
   candidate family against independently constructed cases. Include deferred
   notes, split notes, newly admitted anchors, shorter final main prefixes,
   contradictory requirements and limit exhaustion. Compare reused fragments
   with fresh fitting where reuse is added.
5. **Demonstrate contracts before broader arrangements.** Multiple independently
   shrinking receivers need separate exploration evidence. Dynamic width
   alternatives are outside the supported design and are not an expected later
   implementation stage.

This keeps the initial work concentrated in `template` and local page
construction. There is no identified need to replace `ResolveFixedGeometry`,
redesign registers or change the preparation pipeline. The small solver-query
extension discussed above is a possible sibling-module change, not a decision
to build a broader constraint engine.

## Open implementation questions

- Develop exploration bounds and candidate enumeration incrementally, including
  multiple frames and transitive secondary ownership. Preserve truthful outcomes
  while measuring the cost of the supported candidate families.
- Decide whether a dependency-aware solver query is needed and, if so, its exact
  interface. Keep it separate from allocation policy.
- Finalize loader and geometry-adapter APIs, shrinking-directive notation,
  diagnostic details and numeric conversion mechanics within the agreed contracts.
- Use constrained examples to assess scoring quality before proposing additional
  loss components. No geometry-deviation penalty is currently adopted.

The sibling integration plan still contains broader proposals for preferred
completion, dynamic width alternatives and geometry-deviation scoring. The
decisions here narrow the intended integration; those broader proposals are not
requirements for this implementation. The sibling document is unchanged by this
review update.

## Review evidence

The review includes the full constraint integration plan and relevant code in
`arithm/polyn`, `arithm/boxeq`, template compilation, content fitting/composition,
page enumeration and loss assessment. The existing `polyn` and `boxeq` tests pass
with `go test ./polyn ./boxeq`. This establishes a baseline for the reviewed
solver packages; it does not establish correctness of the proposed integration.
