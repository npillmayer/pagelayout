# Template loading reference

The `template` package loads an HTML/CSS collection into an immutable catalog of
sized pages and receiving frames. It performs no content loading, font discovery,
resource fetching or pagination. See the [package guide](../template/README.md)
for client code and [SKETCH.md](SKETCH.md) for a complete collection.

## Entry points and file discovery

- `Load(reader, options)` loads caller-provided HTML. `SourceName` labels diagnostics.
- `LoadFS(fsys, name)` and `LoadFSWithOptions` load an explicit filesystem path.
- `LoadFile(name, hostIO)` and `LoadFileWithOptions` discover a named collection.
  A nil `IO` selects private OS I/O; callers can supply `UserConfigDir` and `DirFS`.

Relative discovery tries `UserConfigDir()/templates` before the current directory.
Absolute paths are used directly. Relative paths escaping through `..` use the
current directory only. Only a missing file allows fallback: an existing invalid
collection reports its failure. File APIs close opened files, preserve original
filesystem causes and report the selected source path. There are no config files,
search caches, implicit directory creation or system-wide repositories.

`LoadOptions.Stylesheets` is an ordered slice of `{SourceName, CSS}` values.
Additional sheets follow head CSS as author stylesheets; normal specificity,
inline precedence and importance rules apply. A later low-specificity declaration
does not override a stronger earlier one. Caller-provided CSS does not trigger
resource fetching.

## Collection structure

Each direct body child `<template id="…" data-type="page">` stores one definition.
Definition IDs are unique, nonempty and contain no whitespace. Each definition
contains one page DIV, whose direct DIV children are empty frames. Nested
receivers and flowing content inside a collection are outside the profile.
Collection structure is checked after HTML parsing, so identities describe the
parsed tree, including HTML repairs.

Frame HTML IDs are optional. Every present frame ID must match
`^[A-Za-z]+[0-9]*$`, even without equations: one or more ASCII letters followed
only by optional digits. Other identity domains, including template IDs,
page-root IDs and flow names, keep their own rules.

Each definition gets an isolated active document containing copied html/body
attributes, its page and its frames. The storage template and other definitions
are absent from selector ancestry. Original source mappings are retained, while
CSSOM state is fresh per definition. The input collection is never mutated.

## CSS inspection and cascade

Head CSS is inspected once. Inline styles and additional sheets are inspected
with source locations. Syntax, unsupported rules, selectors and declarations are
reported even when they lose the cascade or match no element. Validation uses
`w3c-dom` parsed declarations and checked values, not a second CSS parser.

The cascade supplies effective values for html/body, page and frames. Context
wrappers supply styles without adding geometry or paint. Supported shorthands
retain omitted-component resets, declaration order and `!important`. Reset-only
background and border-image longhands are checked internally; they do not expand
the authored property vocabulary.

## Supported HTML and CSS profile

| Area | Accepted values |
| --- | --- |
| Page | Static block/flow DIV; positive absolute width and height; content-box; zero margin, padding and effective border; auto insets. |
| Frames | Direct fixed block/flow DIVs; content-box; zero margins; visible receiving content. |
| Sizes and insets | Absolute lengths or unitless zero; explicit positive content size or auto size stretched by opposing insets; at least one definite inset per axis. |
| Bounds | Frame min-width/min-height: nonnegative absolute lengths or auto; max-width/max-height: nonnegative absolute lengths or none. Check final content dimensions without resizing. |
| Sizing directive | Secondary frame DIVs may declare data-frame-sizing="content-height" when a declaration or Go loader contributes a system. |
| Edges | Nonnegative absolute padding and effective border widths; none, hidden or solid borders. |
| Paint | Solid colors and transparency, with checked initial/current-color behavior. |
| Bindings | One non-none, case-sensitive decoded `flow-from` name per frame; no receiving flow on page/context boxes. |
| Role keywords | Static/fixed positioning, block/flow display, content-box sizing, visible, float none, horizontal-tb, LTR. |

The exact property vocabulary is in
[`profileProperties`](../template/profile.go). It includes physical sizes/insets,
margin/padding, border longhands and supported shorthands, background/background-color,
color, box roles and named-flow properties. Bounds use the checked extension in
`isBoundProperty`; page/html/body accept only their initial auto/none bounds. Fonts,
radii, custom properties and image/effect longhands are rejected, even when set
to a harmless reset. Transforms, clipping, images and generated content are not
supported.

CSS inspection and template-profile validation have separate responsibilities.
Current w3c-dom accepts syntactically valid custom declarations such as
`--size:12px`; the template loader rejects them at stage `profile`, with code
`profile.property`, rather than treating them as CSS syntax failures. This audit
includes inline styles, losing declarations and nonmatching rules, retaining
source locations and causes and publishing no validated collection on failure.
Malformed selectors, unsupported at-rules and invalid named-flow values still
fail at stage `css`. The stage regression and custom-property cases in
[`template/profile_test.go`](../template/profile_test.go) cover this boundary.

Absolute units are px, pt, in, cm, mm, pc and Q. Sizes/insets and minima may be auto;
margins must be zero. CSS-wide initial, inherit and unset are supported. Rollback,
math and variable functions are rejected, including in losing/nonmatching rules.
Static selector matching is owned by CSSOM; interactive pseudo-classes have no
active UI state.

No active template box may supply a `flow-into` channel. Nonmatching content-flow
declarations can be valid source metadata, but actual routing belongs in the
separate content document. A collection does not require a matching content
channel at load time. Use `flow-from: main` for the default content channel.

Percentages, font-relative template lengths, border-box sizing, bleed and
decorative overlap are outside this profile. The fixed-geometry service has a
broader typed domain than the HTML authoring profile.

## Geometry compilation

Validated inputs are detached values with no DOM or styling pointers. Default
core constructors preserve symbolic auto values. `layout.ResolveFixedGeometry`
resolves frames against the zero-origin page viewport without box normalization,
inline callbacks or intrinsic measurement. Content-dependent sizing is an error;
empty content is never a fallback for an unresolved dependency.

Compilation separates independent CSS preferred rectangles, numeric arrangement
validation and catalog construction. Fixed templates use the preferences directly
as their arrangement. Geometry intermediates retain source identities, edges and
paint without styling pointers. Resolution failures keep their original causes;
arrangement checks collect the remaining independent failures in source order.
Catalog storage is constructed only after every definition passes validation.

Border and receiving content sizes must be finite and strictly positive. Border
boxes must lie inside the page and may not overlap any other frame, including
frames of different channels. Touching edges and corners are allowed.

The comparison tolerance is the larger of one source DU in CSS pixels
(`1 / dimen.PX`, about 0.000020345 px) and eight float32 spacings immediately
below the larger page dimension. On each axis it is capped at half the smaller
compared span. Page containment is accepted within that tolerance; overlap is rejected
when penetration exceeds it on both axes. Endpoints are summed in float64.
Positivity is strict. Published geometry is never snapped or clipped.

Both border and content rectangles use page coordinates. A content origin already
includes frame position and edges: do not add the border origin again. Flow
chains filter frames in source order, without sorting by geometry or selector.

## Constraint loading and defaults

Direct-head inline data blocks with type `application/x-pagelayout-constraints`
and an exact `data-template` association contribute linear equations. One block
is allowed per template. The compiler pins resolved CSS border edges except for
explicitly mentioned vertical edges; a height mention releases top and bottom.
Horizontal frame coordinates remain fixed. See
[CONSTRAINT-AUTHORING.md](CONSTRAINT-AUTHORING.md) for grammar and anchor rules.

`LoadOptions.Constraints` optionally supplies a `ConstraintLoader` to reader and
options-aware file APIs. The lifecycle receives copied CSS preferences and
borrowed original-source access, creates one box per frame, runs source-ordered
hooks and snapshots the completed system. Callbacks stop on the first error;
original causes survive. Nil sessions/results abstain. A declaration and a
nonnil Go system conflict; neither overrides or merges with the other. Without
either contribution, fixed geometry applies unless a content-height directive
requires a system. Only declarative systems receive implicit CSS anchors.

Loading resolves all CSS preferences and preflights all declarations before any
Go callback, including declarations for later templates. `ConstraintLimits` uses
`dsl.Limits`, copied and normalized for the load with fresh per-block counters.
Negative fields fail even without a block; zero fields select defaults. Work caps
do not apply to Go systems. Selected systems share association validation,
Clone/Rebind, default completion and whole-collection publication.

The parser in `template/dsl` depends only on the Go standard library. The parent
package uses checked `w3c-dom/dimen.ParseAbsolute` conversion and `arithm` for
linear arithmetic, construction and snapshotting. No parsed statements or
compiler workspace survive publication. Per-block defaults are 64 KiB input,
4 KiB per physical line, 8,192 tokens, 256 expanded authored equalities and
32 diagnostics. These numerical work caps remain provisional; the
[representative measurements](CONSTRAINT-AUTHORING-MEASUREMENTS.md) separate
authoring counts, generated equations and loading costs.

The contributed base must fix all horizontal coordinates before default heights
are inserted. On a private clone, `Expr.Evaluate()` checks each declared secondary
height in source order. Known heights are preserved; unknown heights receive the
CSS preferred content height plus effective vertical edges. Equations must resolve
all remaining geometry. Main heights and arbitrary positions are never supplied.

Both raw solver geometry and published float32 rectangles are validated. Content
bounds are exact, without clamping. Corner conversion is certified against the
page-scale tolerance; published widths must match the base's fixed receiving
widths, and published heights must meet their default requirements without a
downward allowance. Invalid defaults use `constraints.default`; numerical
publication failures use `constraints.numeric`. See the
[frame-constraints design](FRAME-CONSTRAINTS.md#geometry-validation-and-numerical-policy)
for the full policy.

Catalogs retain an immutable base independent of the completed default, with no
source, loader or construction-state ownership. `Template.Sizing()` returns
source-ordered copied preferences and optional bounds; `Frames()` exposes the
validated default. `Template.ResolveHeights` accepts one occupied-content height
per declared receiver and returns detached resolved geometry or a structured
rejection. Input, cancellation, system and numeric errors publish no geometry.
It uses independent clones, enforces every target and preserves defaults. See
the [usage guide](../template/README.md#resolve-selected-heights).

Root pagination uses this operation for its bounded main/secondary family: one
or two main receivers, up to two secondary channels with one receiver each, and
content-height sizing opted into per secondary frame. Its flat ASCII content
profile is narrower than this numeric API. The paginator supplies the complete
marked-height vector, checks actual composed fit and factual activation, and
freezes the selected rectangles into `Page.Frames()`. Painting uses those values;
`Template.Frames()` remains the validated default arrangement. See the
[end-to-end example](../examples/constraints/README.md). Arbitrary Go loaders are
not selectable from `pgtmpl`.

## Publication and diagnostics

A catalog is returned only when every definition compiles. Accessors return
independent handles or copied values, and lookups never recascade or rerun fixed
geometry. Read-only access is safe concurrently. Failed reloads and accessor
mutations cannot affect a retained catalog.

`LoadError` retains ordered diagnostics and original causes. HTML diagnostics
identify the source name, template, node and path; CSS diagnostics include
rule/declaration/line/column when known. Additional stylesheet diagnostics use
the sheet label and CSS location without inventing an HTML identity. Geometry
failures identify the source HTML box. Ordering follows HTML source order, then
additional sheet order; stable ties preserve check order.

`Diagnostic.DSL` carries separate, detached byte offsets and one-based
line/byte-column coordinates in parsed constraint-block text. Carrier errors
leave this location zero. Within a block, DSL diagnostics follow source span
order; non-DSL diagnostics precede them at the same HTML node. Configuration
errors have no fabricated block location. File wrappers preserve locations and
causes, append close failures and never fall back after selecting an invalid file.

## Examples and validation

[Executable examples](../template/example_test.go) cover reader, filesystem and
discovery entry points, geometry, chains, source inspection and errors. Tests
cover isolated cascades, losing declarations, combined CSS overrides, stretch
geometry, bounds/overlap tolerance, close failures and catalog lifetime. The
[constraint loader example](../template/constraints_example_test.go) and public
loading tests cover equations, sizing, wrappers, numerical failures, concurrent
base clones and independence from source and construction state.
The [detached geometry lifetime proof](../template/constraint_lifetime_test.go)
keeps accepted and rejected results while releasing the private base and all
loading views. The [real-font pagination proof](../frame_constraints_realfont_test.go)
checks selected geometry through actual paint callbacks after execution closes.
Declarative [geometry/pagination comparisons](../constraint_authoring_proof_test.go)
use equivalent explicit Go systems, and [isolation/lifetime tests](../template/declaration_proof_test.go)
cover independent source/options/overrides and collection of parser/compiler state.
The [representative benchmarks](../template/declaration_benchmark_test.go) measure
parsing, binding, compilation and full loading separately. A ten-frame collection
is valid for loading and preview; it does not extend the dynamic-pagination family.

```sh
go test ./template -run '^Example' -v
go test ./template
```
