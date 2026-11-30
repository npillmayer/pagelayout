# Frame constraints: FC-00 contract

Status: loading, source access, sizing inspection, validated defaults and explicit
runtime height resolution are implemented. Bounded pagination supports one or two
main receivers and one receiver per secondary channel, for up to two secondary
channels, with transitive ownership and span draining. Content-height sizing is
opt-in; marked and unmarked secondary receivers may coexist. `PageAttempt`, search
and delivery use one local work budget and independent exhaustive checks. Broader
families remain unsupported.
The [implementation plan](FRAME-CONSTRAINTS-PLAN.md) identifies the publication
stages. The [review](FRAME-CONSTRAINTS-REVIEW.md), including the author's remarks,
remains the rationale for the scope.

## Loader boundary

`LoadOptions.Constraints` accepts the following public interfaces. Reader and
options-aware file loaders apply the same lifecycle and whole-collection checks.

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

`ConstraintInput` and `SourceNode` are opaque read-only handles with these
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

Use checked `Expr.Evaluate()` on the current clone: known means preserve the
implied height, unknown permits the preferred-height equation, and an error fails
loading with its original cause. `Expr.Value()` suppresses errors and must not be
used to infer freedom. No speculative preference clones or preference backtracking
are involved. The horizontal coordinate check uses the same query on the untouched
base before completion; a known width with unknown position fails loading.

`Template.ResolveHeights` applies the following requirement-resolution rules.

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

The immutable template handle provides a content-independent operation:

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
an independent `*GeometryDiagnostic`, or nil. Its `Code` and `Message` identify the
first source-ordered violation; parallel `Frames` and `Sources` slices identify
the affected boxes. Overlap names the later then earlier frame. Frame zero denotes
template-wide context; unknown IDs have no fabricated HTML node/path. `Unwrap`
retains an original cause when available. An error returns the zero result, without partial
geometry. A rejection contains no publishable frames. Nil contexts/handles,
nonfinite/negative heights and missing/extra/duplicate frame requirements are
invalid requests.

Templates without declared content-height receivers accept an empty requirement
list and return copied compiled geometry without solver work, including static
constrained templates. Nonempty requirements are `geometry.request` errors. Inspection
remains side-effect free and never invokes this operation implicitly.

Available sizing inspection supplies copied numeric metadata: `Template.Sizing()`
returns source-ordered `FrameSizing` values containing frame ID, content-height
flag, preferred border/content rectangles and four optional content bounds.
`SizeBound{Value, Present}` represents each optional bound; a maximum of zero
is not absence. `FrameSizing` contains `ID`, `ContentHeight`,
`PreferredBorderBox`, `PreferredContentBox`, `MinWidth`, `MaxWidth`, `MinHeight`
and `MaxHeight`. These copied values expose no solver or source handle.

Root pagination counts geometry resolutions in its local work budget
and checks cancellation around them. The implemented operation checks context
cancellation between solver operations; it does not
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
and deterministic source ordering. Constraint failures use the `constraints` stage:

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
Sheet errors retain sheet/CSS locations without fabricated HTML positions. Fixed
geometry rejects violated content bounds with `geometry.size-bounds`. Dynamic
templates outside the supported main/notes family return root `Unsupported` before
fitting. All catalogs retain their default rectangles for inspection and preview;
selected pages retain the actual resolved arrangement.

Runtime errors are `*GeometryDiagnostic` values with the following codes:

| Code | Meaning |
| --- | --- |
| `geometry.request` | Nil context/handle, nonfinite/negative occupied height, unknown or undeclared receiver, or duplicate/missing requirement. |
| `geometry.system` | Invalid private system or clone/rebind/submission failure, with the original cause. |
| `geometry.incomplete` | A program still has unresolved coordinates. |
| `geometry.numeric` | Nonfinite arithmetic or failed numerical publication certificate. |
| `geometry.cancelled` | Cancellation; the context cause is preserved. |

Rejections use `geometry.constraints`, `geometry.size-bounds`, and existing
receiving-size, page-bounds and overlap codes. Only genuine rejected alternatives
can contribute to a later exhaustive `NoFit` result. Errors return zero geometry
and are not proofs of infeasibility. `errors.Is/As` inspect causes and diagnostics;
classification never parses messages. Malformed entries are checked in request
order, missing entries in source order; valid equations are submitted in source
order regardless of input order. No further shape restrictions are imposed by
this numeric operation. Unsupported pagination families remain root errors.

## Fixtures and evidence

- [Template inputs and equation tables](../template/testdata/constraints/README.md)
  check preferred source geometry, coupled equations, clone isolation, implied
  heights, unresolved distribution and numeric boundaries.
- [Public loading tests](../template/constraint_loading_test.go) exercise the
  same default and protocol expectations through `Load`, including release of
  source/loader state and concurrent reads/clones of an immutable base.
- [File wrapper tests](../template/constraint_file_test.go) check stylesheets,
  selected paths, closure and failure without fallback. The
  [executable example](../template/constraints_example_test.go) shows a complete
  caller-supplied loader.
- [Content and pagination tables](../testdata/frame-constraints/README.md) check
  ownership/FIFO, allocation facts, scoring and the fixed two-page baseline with
  exact continuation offsets. Unsupported dynamic families are rejected before fitting.
- [Runtime resolution tests](../template/geometry_test.go) execute the FC-04
  protocol and numeric/geometry fixtures, with cancellation, exact widths/edges,
  successive trials, concurrent clones and detached result/rejection lifetime.
- [Bounded pagination tests](../page_constraints_test.go) check public outcomes,
  exact retry/draining, mixed search and selected-only delivery;
  [paint tests](../paint/constraints_test.go) check selected numeric geometry.
- [Real-font integration](../frame_constraints_realfont_test.go) checks the admitted
  one-/two-main and transitive families with exact source coverage, split edges,
  fresh/reused output, actual paint rectangles and release of execution services.
- [Resolved fitting proofs](../frame_constraints_fit_proof_test.go) check real
  ceiling-prefix coverage and exact continuations at unequal widths. Manual
  discretionary carry and atomic interiors use resolved geometry directly through
  fitting; constrained pagination still rejects those broader content families.
- [Search-quality observations](../testdata/frame-constraints/search-quality.json)
  pin comparisons with an independent exhaustive sequence walk at beam widths
  8, 32 and 128, including cuts, repeated vectors and exhaustive non-fit.
- [Client inputs and example](../examples/constraints/README.md) connect the
  programmatic loader, HTML collection/content, explicit fonts and selected paint.

The FC-05 [learning checkpoint](FRAME-CONSTRAINTS-PLAN.md#fc-05-establish-a-small-exploration-family--complete)
records the supported main/notes family, finite ceiling, deterministic order,
exact continuation checks and independent exhaustive comparison. FC-06 integrates
it for one main receiver; FC-07 adds a second main receiver with exact width-aware
continuations and independent chain evidence. Content-height sizing is opt-in per
secondary frame. FC-08 supplies independent cross-channel evidence for two
secondary channels, mixed marked/unmarked receivers, transitive activation and
forced span stops between plain main paragraphs. FC-09 supplies real-font,
lifetime, search-quality and usage evidence for these supported families.
Secondary receiver chains, broader content/receivers and local pruning remain
open; see the plan's explicit scope and work-budget limits. Scoring and numerical
limits remain working hypotheses.
