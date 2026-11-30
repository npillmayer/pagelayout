# Frame constraints: integration risk review

Review date: 2026-11-30.

This review assesses the proposed integration in
[arithm's FRAME_CONSTRAINTS_PLAN.md](../../arithm/doc/FRAME_CONSTRAINTS_PLAN.md)
against the current template compilation, fitting and pagination contracts.
The recommendations below are proposals, not adopted API contracts or implemented
functionality. The goal is modest support for common frame interdependencies
while preserving the working fixed-template pipeline.

## Overall assessment

The idea fits the existing architecture. Most integration risk lies in
content-dependent resizing, preference completion and candidate enumeration.
The equation solver can remain a comparatively small part of this.

The plan already makes several sound choices: optional constraints, private
solver snapshots, independent clones, numeric output, and no repeated resizing
until convergence. These decisions should be preserved. Geometry relationships
belong in the solver; content selection, activation, deferral and page quality
remain composer responsibilities.

## Risks and recommendations

### 1. Preserve the fixed-template path structurally

Current [template compilation](../template/compile.go) resolves CSS geometry
and validates the result directly. With constraints, raw CSS preferences may
overlap or violate the eventual relationships while the resolved arrangement
is valid.

This requires separating preferred-geometry calculation from final arrangement
validation. The danger is accidentally moving or weakening validation for
ordinary templates.

**Recommendation:** use an explicit branch. Absent constraints use the existing
compilation and enumeration path. Constrained templates use the new resolver,
followed by the same geometric validation rules. Do not translate every existing
template into equations merely to unify the implementation.

Regression evidence should cover identical rectangles, selected pages, scores
and continuation results for unconstrained templates, including when a configured
loader returns no constraints.

### 2. Preferred completion is the largest unresolved design issue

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

There is also a concrete API gap: [Expr.Value](../../arithm/polyn/expr.go) does
not reduce symbolic dependencies. A width can already be fixed while its
endpoints remain unknown. Absence of a numeric value therefore does not mean
that a quantity is free to assign.

**Recommendation:** define a deterministic, deliberately limited completion
policy, with explicit rejection of cases it cannot resolve. A small, read-only
dependency-aware expression query in `polyn` would be reasonable shared
functionality. Generic preference backtracking should remain deferred.
Completion failure must remain distinguishable from inconsistent mandatory
equations; it does not establish that every possible completion is infeasible.

### 3. Make fixed widths a firm first-release restriction

The proposed vertical milestone is particularly sensible because the current
[content profile](../content/profile.go) excludes explicit content heights and
height percentages. At a fixed width, selected fragments provide useful height
measurements without introducing general height-dependent content layout.

However, fixed width must be enforced. Measuring at the default width is
insufficient if a later equation can change it, for example by coupling a frame's
width to another frame's height.

**Recommendation:** require horizontal geometry to be determined before measuring,
and verify that content-driven requirements cannot change it. Width alternatives
can follow separately, using fresh fitting from the incoming exact continuation.
Height-only reuse must not silently reuse line breaks at changed widths.

### 4. Candidate exploration must include material enabled by resizing

Current [page enumeration](../page_arrangements.go) asks the fitter for alternatives
using catalog dimensions. Reusing that enumeration unchanged would miss longer
main-flow prefixes that become possible when a notes frame shrinks.

Conversely, exploring every prefix in every channel and combining them with
geometry alternatives can multiply the work substantially.

**Recommendation:** define a precise finite candidate family and conservative
exploration ceilings derived from page geometry and supported bounds, rather
than merely the preferred heights. `DeferVerticalBounds` does not remove
paragraph height ceilings.

Every candidate must then be checked using its final rectangles, composed
fragments and factual anchor activation. Exact continuations must belong to the
selected content alternatives. Exhausted work limits remain errors and cannot
become `NoFit`. This is likely the most demanding integration proof.

### 5. Numeric policy needs attention before exact-height shrinking

The solver uses a process-wide [arithm.Epsilon](../../arithm/arithm.go), and
[solved values are rounded](../../arithm/polyn/lineq.go). Template rectangles use
`float32`; final [fragment composition](../content/compose.go) checks physical
bounds strictly.

An equation specifying exactly the measured height can therefore produce a
published content rectangle slightly smaller than that measurement after
rounding and border/padding arithmetic.

**Recommendation:** use CSS pixels as the adapter's numeric convention while
keeping `boxeq` unit-neutral. Define checked conversion and require final fitting
against the actual published rectangles. Do not fix discrepancies by globally
relaxing fitting or overlap checks. Border and padding offsets must be accounted
for exactly once.

Cloning does not isolate the global epsilon. The adapter should never change
it. If independently configurable numeric policies become necessary, they belong
to solver instances.

### 6. Apply the ownership model consistently

The proposed sequence is appropriate:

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

**Recommendation:** keep the mutable solver entirely behind the template geometry
adapter. Root pagination supplies numeric requirements and receives detached
frame descriptions. Content, typography, registers and frozen pages need no
solver references. Rebind handles at each immediate clone boundary.

Failed submissions may leave partial solver changes, so discard the affected
clone. This is simpler and safer than introducing rollback.

### 7. Geometry changes alter what the current score rewards

[Underfill scoring](../loss.go) depends on receiving-frame dimensions. Allowing
frames to shrink can reduce underfill without a corresponding improvement in
page composition, particularly if released space is not transferred to another
useful receiver.

The proposed geometry-deviation penalty may help, but introduces another design
preference and tuning parameter.

**Recommendation:** first constrain the supported relationships tightly enough
that released space has a clear destination, then evaluate scoring with small
examples. Any new component must be zero for fixed templates and preserve
existing checked loss arithmetic and search bounds. Fitting, assessment and
frozen output must all use the same resolved rectangles.

## Recommended first scope

1. **Loading-time relationships first.** Resolve and inspect constrained defaults,
   with ownership isolation and unchanged behavior for ordinary templates.
   Introduce no pagination changes in this step.
2. **One useful dynamic arrangement.** Support fixed-width main and notes frames,
   fixed outer anchors and gap, notes height determined by selected content,
   and main receiving the remainder.
3. **Explicit empty-frame behavior.** Require a positive minimum for shrinking
   an empty receiver, or retain its preferred height. Never invent an
   epsilon-sized frame.
4. **Small exhaustive proofs before broader arrangements.** Compare candidate
   enumeration against independently constructed cases. Include deferred notes,
   split notes, newly admitted anchors, contradictory requirements and limit
   exhaustion. Compare reused fragments with fresh fitting where reuse is added.
5. **Broaden only after those contracts are demonstrated.** Multiple independently
   shrinking receivers and width alternatives are separate extensions.

This keeps the initial work concentrated in `template` and local page
construction. There is no identified need to replace `ResolveFixedGeometry`,
redesign registers or change the preparation pipeline. The small solver-query
extension discussed above is a possible sibling-module change, not a decision
to build a broader constraint engine.

## Review evidence

The review includes the full constraint integration plan and relevant code in
`arithm/polyn`, `arithm/boxeq`, template compilation, content fitting/composition,
page enumeration and loss assessment. The existing `polyn` and `boxeq` tests pass
with `go test ./polyn ./boxeq`. This establishes a baseline for the reviewed
solver packages; it does not establish correctness of the proposed integration.
