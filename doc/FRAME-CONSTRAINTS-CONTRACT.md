# Frame constraints: FC-00 contract

Status: adopted design. The public declarations below remain planned. Private
source access, sizing adaptation and constraint loading are implemented and tested;
constrained catalog publication and runtime resolution are not yet enabled.
The [implementation plan](FRAME-CONSTRAINTS-PLAN.md) identifies the publication
stages. The [review](FRAME-CONSTRAINTS-REVIEW.md), including the author's remarks,
remains the rationale for the scope.

## Loader boundary

Add the following to `template` in FC-03, with the private implementation tested
in FC-02. Existing `SourceName` and `Stylesheets` options are unchanged.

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

// Additional field in LoadOptions:
// Constraints ConstraintLoader
```

The loader creates one box for every frame before the first frame hook. Hooks
run once in source order and may refer forward to any frame. `Finish` runs once
after all hooks succeed and may add template-wide equations. It is not a cleanup
hook. Errors take precedence over simultaneously returned values; no subsequent
hook runs after failure. Propagate every equation-submission error, including
fluent-chain `Err()` results. A failed submission is not transactional.

A nil loader, `BeginTemplate` returning `nil, nil`, or `Finish` returning
`nil, nil` explicitly selects the fixed path. A non-nil system requests the
constrained path even if it contains only alignment equations. Nil/uninitialized
solvers, missing/extra associations, invalid boxes and boxes from another solver
are errors. No absence inference uses equation counts.

The returned construction system is borrowed until loading returns. Snapshot it
with `Clone`, copy the association map and `Rebind` every box into that direct
clone. Loaders may subsequently mutate their construction state. The private
base, default-resolution clone and each requirement clone are independent;
rebinding always follows an immediate clone boundary. No catalog retains a
loader, session, source view, resolver callback or mutable construction handle.

Callbacks are sequential within a load. Sharing a loader across concurrent loads
requires caller synchronization. Concurrent reads/clones of an unchanged private
base are permitted; mutable solver use remains sequential. This does not enable
concurrent pagination sessions.

## Loading input and source access

`ConstraintInput` and `SourceNode` are opaque read-only handles. Adopt these
accessors:

```go
func (in ConstraintInput) TemplateID() string
func (in ConstraintInput) Page() PageInfo
func (in ConstraintInput) Frames() []FrameInfo
func (in ConstraintInput) Frame(FrameID) (FrameInfo, bool)
func (in ConstraintInput) FrameByHTMLID(string) (FrameID, bool)
func (in ConstraintInput) Document() SourceNode
func (in ConstraintInput) TemplateElement() SourceNode
func (in ConstraintInput) FrameElement(FrameID) (SourceNode, bool)

func (n SourceNode) Name() string
func (n SourceNode) Attr(string) (string, bool)
func (n SourceNode) Text() string
func (n SourceNode) Children() []SourceNode
func (n SourceNode) Source() SourceRef
```

Geometry accessors return copies of CSS preferred geometry, before solving.
Frame IDs are one-based and template-local; HTML-ID lookup matches an exact ID
only among that template's frames. A flow name need not identify one frame.

Source access refers to the original parsed collection, including HTML repairs,
not the isolated styling clone. `Name` returns the normalized element name or
`#document`, `#text`, `#comment` or `#doctype`. `Children` includes text/comments
in source order and returns a new slice. `Attr` matches unnamespaced HTML
attribute names case-insensitively. `Text` returns a text/comment node's data;
for elements/documents it concatenates descendant text nodes in source order,
including inert text, without CSS whitespace processing. Other nodes return an
empty string. Zero handles return zero/empty values and failed lookups.

These handles are borrowed for the duration of loading and must not be retained
by the loader. No mutable DOM or style pointer is exposed. Source methods do not
fetch resources, execute scripts or broaden the admitted HTML/CSS profile.

## Sizing and bounds

Adopt `data-frame-sizing="content-height"` on secondary frame DIVs. The trimmed
value must be exactly `content-height`; an empty/unknown value, use on `main`, or
use on a page/context element is a `profile.frame-sizing` error. Absence means
no content-height requirement for that frame. A directive without a contributed
constraint system is `constraints.missing`; do not silently ignore it.

Bounds use the existing checked CSS values, after the ordinary author cascade:

| Property | Admitted values | Meaning |
| --- | --- | --- |
| `min-width`, `min-height` | Nonnegative absolute lengths; `auto`. | Numeric minimum or no additional minimum. |
| `max-width`, `max-height` | Nonnegative absolute lengths; `none`. | Numeric maximum or no maximum. |

Audit every declaration, including losing/nonmatching declarations and added
sheets. Retain the existing admitted CSS-wide values. Percentages, font-relative
lengths and intrinsic sizing keywords are outside this extension. Bounds apply
to receiving content dimensions. Numeric minimum greater than numeric maximum
is `profile.size-bounds`. Main and unmarked frames may have bounds too. Bounds
on fixed templates validate their existing resolved geometry without resizing.
Page/context elements accept only the effective defaults `auto`/`none` for these
properties; numeric bounds there are outside the profile.

The base must determine all horizontal coordinates before temporary secondary
heights are supplied. A loader may anchor left/width to CSS preferences or use
horizontal relationships that fully resolve. Remaining horizontal freedom,
including a width depending on an unresolved height, is `constraints.horizontal`.
Do not infer invariance from a few sample resolutions. Published receiving widths
must remain exactly the loading-time `float32` widths across attempts.

Only declared secondary frames receive temporary height requirements. The
equations determine all other geometry, including main's distribution across
multiple frames. Do not fill missing vertical relationships with arbitrary CSS
positions or main heights.

### Default and requirement resolution

Default resolution follows frame source order on a clone. An already-implied
height takes precedence over its CSS preference. Otherwise submit the secondary
preferred content height plus its effective vertical edges. Check bounds after
completion; defaults outside bounds fail loading rather than being clamped.

For FC-00's supported system, an isolated prospective submission suffices to
handle an implied height: clone the current consistent state, rebind, and attempt
the preference. On success use the new clone; on `ErrInconsistentEquation`
discard it and retain the implied height. Other errors fail resolution. Never
interpret `Expr.Value()` returning unknown as proof of freedom. This is not
backtracking through alternative preferences. ARITHM-FC-01 remains conditional;
no new solver query is required by these fixtures.

For an attempt, let `occupied` be the final selected secondary composition's
height, including effective spacing and fragment edges. At its fixed width:

```text
occupied > 0:  target = max(occupied, numeric minimum or zero)
occupied = 0:  target = positive numeric minimum, otherwise preferred height
border target = content target + top/bottom padding and borders
```

Validate nonnegative finite input first. The caller supplies exactly one
requirement per declared content-sized frame. Do not clip to maxima. A runtime
target conflicting with a hard height rejects that requirement; do not apply
the default-resolution preference-skipping rule to it. Both border/content sizes
remain strictly positive. Zero occupied extent can carry real material and
activation; the geometry operation does not classify logical progress.

## Numeric resolver API

Adopt a content-independent operation on the immutable template handle:

```go
type HeightRequirement struct {
    Frame    FrameID
    Occupied float32 // CSS pixels; zero uses the positive fallback policy.
}

func (t *Template) ResolveHeights(context.Context, []HeightRequirement) (GeometryResult, error)
```

`GeometryResult` is opaque. `Outcome()` distinguishes `GeometryResolved` and
`GeometryRejected`; zero is not a successful outcome. `Frames()` returns copied
source-ordered `FrameInfo` values only for a resolved result. `Rejection()` returns
copied structured rejection details with code, affected frame IDs/source context
and an optional wrapped cause. An error returns the zero result, without partial
geometry. A rejection contains no publishable frames. Nil contexts/handles,
nonfinite/negative heights and missing/extra/duplicate frame requirements are
invalid requests.

Fixed templates accept an empty requirement list and return copied compiled
geometry without solver work. They reject nonempty requirements. Inspection
remains side-effect free and never invokes this operation implicitly.

Use copied numeric sizing metadata for root orchestration: `Template.Sizing()`
returns source-ordered `FrameSizing` values containing frame ID, content-height
flag, preferred border/content rectangles and four optional content bounds.
Represent each optional bound as a value plus an explicit presence flag; a
maximum of zero is not the absence of a maximum. These values expose no solver
or source handle. Final field naming can follow surrounding Go conventions.

Root pagination counts geometry resolutions in its local work budget, checks
cancellation around them, and retains existing publication semantics. The
operation checks context cancellation between solver operations; it does not
promise to interrupt a single solver primitive midway. It accepts no fonts,
content objects, preparation sessions or root pagination state.

## Numeric policy

Solver inputs and outputs use `float64` CSS pixels; layout continues to receive
`float32` CSS pixels. Never change global `arithm.Epsilon`. Preserve the private
solver's unrounded correspondence values when checking a published rectangle;
do not reinsert rounded published coordinates as new hard equations.

Derive widths/heights and content offsets in `float64`, narrow each published
field once with Go's ordinary nearest representable conversion, then validate
the actual stored rectangles. Reconstruct their corner coordinates in `float64`
from those stored fields. Check finiteness, positive sizes, exact configured
content bounds, exact fixed receiving widths and the existing page containment/
nonoverlap policy. Check every published content height against its required
target with no downward tolerance. Do not increase a height or weaken `Fits`
silently to repair an undershoot.

The conversion certificate bounds the displacement of every reconstructed
border corner from the solver's corresponding corner by the existing page-scale
`geometryTolerance`. Keep existing axis-aware caps for containment/nonoverlap.
For an affine equality normalized by the sum of absolute variable coefficients,
the additional residual caused by conversion is at most that maximum coordinate
displacement; auxiliary variables are unchanged. This checks conversion drift
without parsing solver prose or introducing another equation representation.
It relies on the solver's existing successful-equation numeric contract; it is
not a new proof of exact real-number solving or ill-conditioned input accuracy.

If conversion/solver rounding destroys positivity, fixed width, required height
or the conversion certificate, return `geometry.numeric`. This is an execution
failure, not rejection or `NoFit`. If the solved arrangement genuinely exceeds
an authored maximum, violates main's minimum, overlaps or lies outside the page,
reject that requirement with geometric evidence. Check the pre-conversion
solution as well as published values to distinguish an actual geometric violation
from a narrowing-induced one. No post-solve clamping or fallback search occurs.

For example, a measured `float32(0.10000004)` is about 0.1000000387430191.
The current solver rounds its required height to 0.1; publication yields
0.10000000149011612. This must be a numeric error despite the small difference.
The numeric fixtures also cover a tiny positive requirement rounded to zero.

## Diagnostics and publication

All load failures return nil catalog and `LoadError`, preserving original causes
and deterministic source ordering. Use `constraints` as the new diagnostic stage:

| Code | Context |
| --- | --- |
| `constraints.loader` | Callback failure; frame source for a frame hook, template source otherwise. |
| `constraints.system` | Invalid system/association or clone/rebind failure; preserve original cause. |
| `constraints.missing` | Sizing directive with no contributed system. |
| `constraints.horizontal` | Horizontal geometry not fixed by the base. |
| `constraints.incomplete` | Remaining unresolved geometry after permitted sizing inputs. |
| `constraints.default` | No valid default under the adopted preferences/bounds. Not a proof of global infeasibility. |
| `constraints.numeric` | Default numeric certification fails. |

Use existing `profile.value` for unsupported bounds syntax, plus
`profile.frame-sizing` and `profile.size-bounds` for directive/bounds semantics.
Sheet errors retain sheet/CSS locations without fabricated HTML positions.

Runtime codes are `geometry.request` for malformed requests,
`geometry.unsupported` for unsupported shapes, `geometry.incomplete` for an
invalid unresolved program, and `geometry.numeric` for numerical failure.
Rejections use `geometry.constraints`, `geometry.size-bounds`, and existing
receiving-size, page-bounds and overlap codes. Expose original causes through
`errors.Is`/`errors.As`; do not classify failures by their messages. Cancellation
preserves the context error. Root maps errors to its existing request/execution/
limit categories; only actual rejected alternatives contribute to exhaustive
`NoFit` enumeration.

## Fixtures and what FC-00 verifies

- [Template inputs and equation tables](../template/testdata/constraints/README.md)
  check preferred source geometry, the Go-authored coupled equations, clone
  isolation, implied heights, unresolved distribution and numeric boundaries.
- [Content and pagination tables](../testdata/frame-constraints/README.md) check
  current ownership/FIFO, hand-authored allocation facts, scoring tradeoffs and
  the unchanged fixed-template two-page baseline with exact continuation offsets.
- Callback, future profile/resolver and exploration outcomes are explicit
  specifications with their implementing stage. Reference-integrity checks are
  not claimed as tests of those unimplemented operations.

The fixture builders import `arithm` in tests only. Their first compilation also
requires `polyn` to select its equations tracer through current `schuko/tracing`;
the removed `schuko/gtrace` package cannot be used with the sibling workspace.
This changes tracer selection, not equation solving. No dependency-aware query,
template loader, geometry resolver or new exploration algorithm is implemented
by FC-00. Exploration bounds/order/pruning/reuse remain incremental work in
FC-05 onward.
