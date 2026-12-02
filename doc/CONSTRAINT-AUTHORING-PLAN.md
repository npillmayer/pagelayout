# Constraint authoring: implementation plan

This checklist maps the implemented contracts in
[CONSTRAINT-AUTHORING.md](CONSTRAINT-AUTHORING.md) to their validation evidence.
A collection carries its frame equations in an inert HTML data block and loads
through ordinary `template` APIs and `pgtmpl`, without a client-written Go loader.

**Status:** CA-00 through CA-07 are complete: fixtures/reference checks,
standalone parsing, HTML discovery/locations/frame IDs, exception collection,
CSS anchors, linear compilation, ordinary loader dispatch/publication and CLI
behavior/examples, pagination equivalence, isolation and lifetime proofs,
representative measurements and current documentation.
Public reader and file loaders accept declarative collections.
The authoring decisions are settled; numerical work limits remain working
hypotheses. Work packages below identify implementation and validation units,
not additional language proposals. No git operations are part of the work.

## Scope and invariants

The change supplies an authoring front end to the existing
[frame-constraints machinery](FRAME-CONSTRAINTS.md). Preserve its default
completion, fixed horizontal geometry, content-height opt-in, numeric checks,
immutable solver snapshots and runtime outcomes. Do not change pagination
enumeration, loss, activation, prepared content or frozen-page ownership.

The parser lives in `template/dsl`, uses a dedicated tokenizer and small iterative
functions for flat terms/sums/equality chains, and imports only the Go standard
library. The parent `template` package binds names, selects fixed CSS edge
anchors, converts units, constructs equations and publishes catalogs. No parsed
DSL or DOM objects enter the solver or frozen output.

Declarative equations are exceptions to a complete CSS arrangement. Collect the
whole block's syntactic mentions before generating anchors: `top` releases top,
`bottom` releases bottom, and `height` releases both. All horizontal edges and
unmentioned vertical edges receive their resolved CSS values. Do not separately
pin heights, infer more exceptions or restore omitted anchors after solving.
The content-height marker supplies a height without releasing edges.

Apply this policy only to declarative compilation. Programmatic loaders retain
their complete-system contract, with no added implicit CSS anchors.

Public loading never accepts a data block while ignoring its equations.
Discovery, parsing and compilation feed the ordinary loader; there is no
temporary flag or parallel loading implementation.

The frame-ID restriction is deliberate: every present HTML frame ID must match
`^[A-Za-z]+[0-9]*$`, including frames without a data block or equation reference.
Unnamed, unreferenced frames remain valid. Template IDs, page-root IDs, content
IDs and flow names keep their current rules.

## Existing implementation and sibling boundaries

The following APIs have been inspected. No production sibling-module changes
are required by the adopted design.

| Module/package | Existing capability | Required work |
| --- | --- | --- |
| `pagelayout/template` | Structural validation, isolated CSS, checked preferences, declaration preflight, contribution selection, Go-loader lifecycle, snapshot/default/runtime resolution and value diagnostics; equivalence/isolation/lifetime proofs and representative measurements. | Preserve source identity, numeric boundaries and immutable publication. |
| `pagelayout/template/dsl` | Standard-library tokenizer, flat parser, owned statements, source spans, structured errors and limits. | Reuse `Parse`, `Limits.Normalize` and `ValidFrameID`; keep HTML, binding and solver concerns outside the package. |
| `pagelayout/pgtmpl` | `load`, `serve` and `find` delegate to ordinary template loading; declarative-path tests cover command output/status, default SVG geometry, snapshot navigation and search fallback. | Preserve the startup snapshot and ordinary loading path. No new CLI flag or parser in the CLI is required. |
| `arithm/boxeq` | `NewBox`, six edge/dimension accessors, one solver namespace and `Rebind`. | Reuse unchanged. Allocate every frame box before translating references. |
| `arithm/polyn` | Immutable `Const`/`Add`/`Subtract`/`Times`, checked `AddEqualities`, `Evaluate` and `Clone`. | Reuse unchanged. Keep CSS units, HTML names, diagnostics and type checking in `pagelayout`. |
| `w3c-dom/dimen` | Checked `ParseAbsolute` with absolute-unit ratios, decimal/exponent input, signed rounding and range errors. | Reuse unchanged, with the DSL's seven-unit allowlist and explicit DU-to-CSS-pixel conversion in `template`. |
| `w3c-dom/style` | `ParseBoxLength` applies CSS property rules in addition to numeric/unit handling. | Continue using it for CSS; do not use property-specific width/height restrictions to validate DSL expression terms. |
| `css-box-layout` | `ResolveFixedGeometry` supplies CSS preferred rectangles. | Reuse unchanged; no parser, solver or new register payload belongs here. |
| `typography`, `khipu`, `opentype`, `tytui`, `gorgo/lr` | Outside the new authoring boundary. | No changes or new dependencies. Retain the existing test-only real-font adapters. |

The checked dimension converter also accepts units outside the DSL, such as
`bp` and `sp`. The adapter must reject these before conversion. Its DU result is
not a CSS-pixel value. `boxeq.NewBox` contributes four internal alignment
equations per frame; these are distinct from authored equations and should be
reported separately when measuring work.

If tests reveal a defect in a shared primitive, fix it in its owning sibling
with a focused regression before continuing the dependent work. Do not add a
duplicate converter or solver workaround in `pagelayout`, or broaden sibling
APIs speculatively. Sibling test execution is part of boundary validation; it
does not imply a required sibling source change.

## Sequence and dependencies

| Work package | Deliverable | Prerequisites |
| --- | --- | --- |
| CA-00 | Contract fixtures and independent expected results. | Adopted design. |
| CA-01 | Standalone `template/dsl` parser, limits and diagnostics. | CA-00. |
| CA-02 | HTML declaration discovery, source locations and frame-ID validation. | CA-00, CA-01. |
| CA-03 | Name binding, CSS exception selection and solver compilation. | CA-01, CA-02. |
| CA-04 | Ordinary loader integration, callback dispatch and immutable publication. | CA-02, CA-03. |
| CA-05 | CLI integration and client examples. | CA-04. |
| CA-06 | Pagination equivalence, isolation and lifetime proofs. | CA-04. |
| CA-07 | Representative measurements and documentation completion. | CA-05, CA-06. |

CA-05 and CA-06 are independent consumers of the integrated loader. Numerical
caps are not tightened merely because the implementation reaches either stage.

## CA-00: contract fixtures and expected results

**Purpose:** turn the agreed language and loading behavior into reviewable input
and output cases before implementing the parser or compiler.

**Available evidence:** [DSL fixtures](../template/dsl/testdata/README.md) pin flat
syntax, spelling, spans, recovery and limit recipes. [Collection fixtures](../template/testdata/constraint-authoring/README.md)
pin declarations, CSS exceptions/anchors, reference geometry, overrides and loader
protocols. `go test ./template -run '^TestCA00' -count=1` checks fixture integrity
and independent Go-authored geometry through the existing loader. The standalone
parser also executes the DSL fixtures. CA-04 tests execute the public-loader
outcomes and callback traces against the same manifests.

1. Establish fixture groups for standalone DSL syntax and complete HTML
   collections, for example `template/dsl/testdata/` and
   `template/testdata/constraint-authoring/`. Give each group a usage README.
2. Record flat term/sum shape, statement/equality counts, literal spelling and
   diagnostic spans for scaling, binary subtraction, chains, comments, line
   endings and EOF. Reject nesting, unary operators and division explicitly.
   Distinguish parse success from later binding/unit failure.
3. Add the two-main/notes collection from the design, a simple stacked collection,
   an alignment-only fixed template, and a collection mixing fixed, declarative
   and programmatic templates. Give ordinary errors `_err` before the suffix.
4. Record syntactic exception sets, generated CSS anchors, loading outcomes,
   codes, source identity, callback traces, defaults and selected-height geometry.
   Expected rectangles and anchors are manually reviewed from elementary
   geometry, not generated by the solver under test.
5. Add limit-boundary inputs that can be generated deterministically for tests
   without committing enormous fixtures. Record what each limit counts.

For the design's 300px by 510px page, the main/notes fixture has one statement:

```text
main1.bottom = notes.bottom = main2.top
```

It expands to two authored equalities. There are nine generated CSS anchors
(six horizontal and three vertical) and twelve internal box-alignment equations.
Only the authored pairs count against the expanded-equation limit. With zero
frame edges:

| Notes input | Main1 border rectangle `(x,y,w,h)` | Main2 border rectangle | Notes border rectangle |
| --- | --- | --- | --- |
| Default CSS height 190px | `(0,10,200,190)` | `(0,200,300,300)` | `(200,10,100,190)` |
| Occupied 100px | `(0,10,200,100)` | `(0,110,300,390)` | `(200,10,100,100)` |
| Occupied 250px | `(0,10,200,250)` | `(0,260,300,240)` | `(200,10,100,250)` |
| Occupied zero, no positive minimum | Same as default. | Same as default. | Same as default. |
| Occupied 490px | Rejected: Main2 has zero receiving height. | No geometry published. | No geometry published. |

Also record an additional stylesheet changing notes' preferred height to 210px:
the default shared boundary becomes 220px, Main1 height 210px and Main2 height
280px. Test consistent horizontal overrides in CSS: Main1 width 180px, notes
left 180px and width 120px. DSL equations remain unchanged. An isolated override
that causes overlap/out-of-page geometry still fails validation.

For an unmarked `frameA` with CSS top 10px and height 190px, freeze these
exception cases separately:

| Authored rule(s) | Released CSS anchors | Expected result |
| --- | --- | --- |
| `frameA.bottom = 220px` | Bottom. | Top 10px, bottom 220px, height 210px. |
| `220px = frameA.bottom` | Bottom. | Identical result; equality is symmetric. |
| `frameA.top = 20px` | Top. | Bottom stays 200px; height becomes 180px. |
| `frameA.height = 100px` | Top and bottom. | Unresolved vertical position; fail loading. |
| Height rule plus `frameA.top = 10px` | Top and bottom. | Bottom 110px; no old CSS-bottom anchor survives. |

Add cases for an entirely unmentioned frame staying fixed, both sides of a
relationship contributing mentions, zero/cancelled terms still contributing
mentions, and content-height annotations not releasing any edge. A pair of
conflicting authored constants must fail even though each overrides the CSS
default successfully on its own.

**Acceptance:** expectations cover all adopted decisions and separate syntax,
semantic, construction, default-geometry and runtime-geometry failures. No test
refreshes its own expected output from production results.

## CA-01: standalone tokenizer and flat parser

**Files:** new `template/dsl` package, its tests, `doc.go` and client README.

**Available evidence:** [the parser](../template/dsl/README.md) implements the
flat owned representation, checked limits, one-error-per-line recovery and
detached diagnostics. Its tests execute the unchanged syntax/limit fixtures,
exercise invalid UTF-8 and independent ownership, and provide bounded parser-only
fuzz coverage. Production imports, including transitive dependencies, are Go
standard library only. No HTML admission or semantic binding is enabled here.

Implement `Parse(source string, options Options) (*Document, error)` with the
adopted owned result and nil-on-error contract. Represent a statement as ordered
sums and a sum as ordered terms with add/subtract operations. Terms retain length
or zero literals, quantity names, optional literal coefficients and spans.
There are no nested expression nodes or semantic callbacks.

Implement in this order:

1. Limits/default normalization and a byte-position tracker. Support LF, CRLF
   and CR; count CRLF once. Preserve block-relative byte offsets and one-based
   line/byte-column positions without trimming or dedenting the input.
2. A tokenizer for restricted IDs, property names, `@page`, unsigned numeric
   literals, adjacent unit suffixes, punctuation, operators and significant line
   endings. A sign inside an exponent is part of that number, not a unary
   operator. `#` comments end at the physical line boundary and still count
   against size limits.
3. Iterative term, sum and equality-chain parsing. Admit only quantity terms,
   literal lengths/zero and a literal coefficient times one quantity, in either
   coefficient order. Scaling uses explicit `*`; sums use binary `+`/`-`.
   Require complete lines and reject trailing input. No recursive expression
   parsing, distribution, division or unary-sign handling is needed.
4. Structured errors with one syntax error per line and recovery at the next
   newline. Continue for diagnostics only; never return a partially useful
   document. Reject an empty/comment-only block.
5. Check input, line, token, expanded-equation and diagnostic limits before
   excess work/allocation. Count adjacent equalities after chain expansion.
   There is no expression-depth limit or option to preserve.

**Required cases:** no final newline, newline encodings, Unicode comments and
byte columns, `.5`, exponent signs, both scaling orders, binary subtraction,
unitless zero, `1.` and `10 px` rejection, semicolons, incomplete lines, invalid
ID tokens, chained equalities, all limit edges and independent repeated parses.
Reject parentheses, unary operators, every division form, products of quantities,
products of literals and chained multiplication. Retain well-formed property/unit
names for binding diagnostics where appropriate. Keep invalid encoding behavior
explicit without claiming original-byte locations for repaired HTML text.

Check that production imports and their transitive dependencies are standard
library only. A bounded parser-only fuzz target can test termination, no panics,
valid spans and the nil-on-error rule; deterministic fixtures remain the primary
contract evidence.

**Acceptance:** flat-parser fixtures pass; no parent, DOM, solver or `gorgo`
dependency; no nested expression machinery, line continuation or ignored input;
no numeric conversion that loses spelling or error context.

## CA-02: HTML source discovery, locations and frame IDs

**Files:** `template/source.go`, `validate.go`, `diagnostic.go`, source tests and
new declaration helpers. Ordinary loading shares this source-discovery path.

**Available evidence:** private discovery and syntax-preflight helpers in
`template/declaration.go` retain raw block text, explicit template associations
and detached DSL locations. `go test ./template -run '^TestCA02' -count=1`
checks carrier/profile fixtures, HTML raw-text repair, source-order diagnostics,
copied errors and original causes, file wrapping, independent per-block limits,
isolated styling and file-loader error wrapping. The HTML validator and parser
share `dsl.ValidFrameID`; unnamed frames and other identity domains retain their
rules. These helpers construct no solver system or catalog.

1. Discover only direct-head inline blocks with the designated MIME type and
   `data-template` association. Reject forbidden placement, external `src`,
   missing/unknown associations, duplicate blocks and unsupported script forms.
   Associate blocks after discovering templates so forward associations work.
2. Read script text as HTML raw text, preserving the text supplied to the DSL
   parser. Do not decode character references a second time or treat markup
   strings inside the block as frame definitions. Document normal HTML repair
   and script-end-tag behavior in tests.
3. Keep block source order and HTML source identity distinct from template
   declaration order. Retain the associated template ID explicitly: a head
   block does not inherit it from template ancestry.
4. Add a detached DSL-location field to internal/public diagnostics rather than
   reusing `CSSLocation`. Preserve it through public copies, `Error`, `Unwrap`
   and file-loader wrapping. Sort DSL diagnostics by block order and span while
   preserving established ordering for HTML/CSS and additional-sheet diagnostics.
5. Validate every present frame ID with the new ASCII rule. Keep IDs optional
   for unnamed/unreferenced frames and leave other identity domains unchanged.
6. Preserve isolated styling: blocks stay in original source metadata and never
   enter `activateTemplate`, CSS registration or selector ancestry. Continue
   auditing all CSS declarations, including losing/nonmatching declarations.

`template/testdata/constraints/unresolved_err.html` uses `main1`/`main2`, with
matching selectors and replacement hooks in `template/geometry_test.go` and
`template/constraint_loading_test.go`. Its regressions still exercise incomplete
geometry. Hyphenated template IDs, content IDs and viewer control IDs retain
their existing meaning.

**Acceptance:** source/location and ID tests pass, unchanged collections retain
their behavior apart from the adopted frame-ID restriction, and no public load
can silently accept an unprocessed block.

## CA-03: exception collection, CSS anchors and linear compilation

**Files:** private declaration-binding/compiler helpers in `template`, with
tests against `arithm` and `w3c-dom` APIs. No new public solver abstraction.

**Available evidence:** [declaration_compile.go](../template/declaration_compile.go)
implements the two passes, checked absolute-unit conversion and solver
construction. `go test ./template -run '^TestCA03' -count=1` executes the unchanged
binding diagnostics and geometry manifests. It checks exception masks and ordered
CSS anchors against reviewed expectations, then compares defaults and runtime
height choices with the independent Go-authored reference systems. Additional
checks cover all page constants, units/scaling/subtraction, namespace isolation,
unnamed frames, border/content separation, numeric overflow, original causes,
failed construction and independent/concurrent compilation. No sibling production
changes or public loader admission are required by this work package.

Use two explicit passes: collect the exceptions for the whole block, then build
the system. Do not derive exceptions from solver results.

1. Bind exact, case-sensitive frame IDs within the selected definition. Permit
   forward references and repeated IDs in different template namespaces. Frame
   properties are only `top`, `bottom` and `height`; bind the six `@page`
   properties to viewport constants. Reject horizontal frame references even
   when their CSS values are known; never resolve by flow name.
2. Collect syntactic mentions from every term and equality side. Release top or
   bottom as named; a height mention releases both. Collect before cancellation,
   zero-coefficient reduction or equation submission. Page constants do not
   release edges. Keep this mask private and local to declaration compilation.
3. Validate length/zero terms and literal scalar coefficients, allowlist the
   seven absolute units, then reuse `dimen.ParseAbsolute` and explicit
   DU-to-CSS-pixel conversion. Preserve the unitless-zero exception without
   accepting a nonzero length because rounding/underflow produced zero. Check
   finite coefficient and arithmetic results. Do not import CSS property
   restrictions or reimplement conversion ratios.
4. Allocate one `boxeq.Box` per frame in source order using a fresh solver.
   From each resolved CSS border rectangle, submit left/right anchors and the
   unreleased top/bottom anchors in stable frame/edge order. Submit no independent
   CSS-height equality. Generate all anchors only after the mention pass.
5. Translate flat sums with `Const`, `Add`, `Subtract` and `Times`, then use
   `AddEqualities` for each adjacent pair in statement order. The syntax already
   excludes nonlinear term shapes; no general expression normalizer or
   solver-dependent admission check belongs here.
   Check resulting quantities with `Expr.Evaluate` to reject nonfinite substituted
   values/dependencies without requiring all positions to be resolved.
6. Retain statement spans and original causes on authored construction failures;
   generated-anchor failures identify their frame/CSS geometry instead of a
   fabricated DSL span. Redundant equations may succeed; contradictions fail.
   Discard the whole construction system on failure because submission is not
   transactional. Never restore a released anchor to obtain a solution.

Use existing border-edge/height accessors and solver algebra directly. Do not
create another general affine representation or duplicate `polyn` simplification.
Discard parsed/source references and mention masks after integration consumes the
complete compiled system.

**Acceptance:** the exception matrix, independent geometry table and equivalent
hand-built Go systems match. A height mention requires sufficient position
relationships; constant equations override CSS in either direction; unmentioned
frames remain fixed. Diagnostics distinguish syntax, reference/unit/numeric
failures, inconsistent equations and incomplete geometry. A frame's
`page.height` remains distinct from `@page.height`.

## CA-04: loader dispatch and immutable publication

**Files:** `template/load.go`, `compile.go`, `constraints.go`, `file.go`,
diagnostic handling and integration tests.

**Available evidence:** `go test ./template -run '^TestCA04' -count=1` executes
the complete protocol and geometry manifests through ordinary loading. It checks
preflight before callbacks, contribution conflicts/abstention, error precedence,
independent limits, all file entry points, selected paths/closing/search fallback,
CSS overrides, explicit edges, hard heights, failed reloads, concurrent loads and
catalog lifetime. Targeted race checks cover the new publication cases and the
existing geometry lifetime proofs. No sibling-module changes are required.

Loading separates whole-collection declaration preflight from source-ordered
Go contribution collection, selection, snapshotting and default resolution.
Shared `dsl.Limits.Normalize` validates configuration even without a block.

1. Add `LoadOptions.ConstraintLimits` using the parser's limit configuration.
   Normalize/copy configuration once, propagate it through all loading wrappers,
   and reject invalid settings before callbacks. Do not retain mutable options
   in the catalog or reuse counters across independent blocks/loads.
2. Prepare preferred geometry and preflight all declarations before starting
   programmatic callbacks. A malformed or semantically invalid later block must
   not allow an earlier template's callback to run first. Preflight includes
   declaration construction/consistency checks; selected-system default geometry
   still goes through the existing completion/validation path.
3. Separate programmatic contribution collection from snapshotting. Run the
   existing callback lifecycle exactly: nil session and nil finished system are
   abstention; callback errors dominate values and stop later callbacks.
4. Select the sole contribution per template. Reject a declarative block plus
   a nonnil programmatic system before snapshot/publication. With neither,
   preserve fixed geometry and the missing-system error for marked frames.
   Do not fall back after declaration or callback failures.
5. Route the chosen system through existing association validation,
   `snapshotConstraints`, Clone/Rebind and `resolveDefaultGeometry`. Keep generated
   declarative CSS anchors in the base, but add none to a programmatic system.
   Never reinsert a released CSS edge during default completion. Keep the base
   free of temporary preferred-height constraints.
6. Publish only after every definition succeeds. Preserve original sources,
   detached diagnostics, original causes, file closing and search behavior.
   Selection and `ResolveHeights` must never reparse or reinvoke the compiler.

Test the complete contribution matrix, nil/error return combinations, mixed
collections and callback ordering, including a bad block in a later definition.
Verify `Load`, `LoadFS`, `LoadFSWithOptions`, `LoadFile` and
`LoadFileWithOptions`, selected-path preservation, errors on closing, and no
search fallback after finding a malformed collection.

Geometry regressions include the independent notes and exception tables, CSS
anchor selection and overrides, border/content conversion, hard implied heights,
failed default completion, bounds/overlap/containment and repeated runtime height
requests. Preserve the existing Go-loader rejection of height-dependent horizontal
geometry; declarative horizontal frame references fail during binding. A rejected
runtime choice must not affect another request or the compiled defaults.

**Acceptance:** complete declarative loading works with zero client loader
configuration. Ordinary fixed and Go-authored collections retain their current
contracts, subject to the adopted ID rule. Failure exposes neither a partial
catalog nor a provisional arrangement.

## CA-05: CLI behavior and author-facing examples

**Status:** complete. The [authoring examples](../examples/constraints/README.md)
include stacked and two-main/notes collections, a preferred-height CSS override,
and syntax/reference/geometry failures. The separate Go-loader pagination example
remains available. [CLI tests](../pgtmpl/constraints_test.go) exercise actual
command parsing, stdout/stderr and exit status, live default-geometry previews,
navigation, startup snapshots and missing-file-only search fallback. Invalid
declarations/defaults reject the whole catalog before listening. Run
`go test ./pgtmpl -run '^TestConstraint' -count=1` for these checks.

**Files:** `pgtmpl` tests, `examples/constraints/`, fixture READMEs and package
usage guides. Keep existing Go-loader examples useful as examples of that API.

1. Add a small stacked declarative collection and the two-main/notes collection,
   with concise authoring instructions and an override stylesheet. Include a
   few focused syntax/reference/geometry error collections named `_err.html`.
2. Exercise `pgtmpl load` without a Go loader, including `--css`, structured
   locations rendered to stdout, nonzero failure status and complete failure of
   a collection containing one invalid definition.
3. Exercise `serve` through the ordinary loading path. Assert SVG rectangles
   match catalog defaults, navigation remains correct and invalid declarations
   fail before listening. The viewer stays a startup default-geometry snapshot,
   not a content-pagination or live-editing service.
4. Exercise `find` on declarative collections through its existing search and
   validation path. Preserve stdout paths/errors and missing-file-only fallback.
5. Document `template/dsl` usage separately from HTML loading. Package READMEs
   contain client examples and error handling, not the work-package history.

**Acceptance:** CLI examples need no injected loader or new command-line option;
all three commands use the same validated catalog behavior as library clients.

## CA-06: pagination, isolation and lifetime proofs

**Status:** complete. [Geometry and real-font proofs](../constraint_authoring_proof_test.go)
compare ordinary declarative loading with explicit Go reference systems, including
overrides, border/content geometry, rejection, malformed requests and cancellation.
The two-main/notes and transitive fixtures use the pinned font adapter; fresh and
reused preparation preserve selected rectangles, glyphs, source coverage, factual
activation, component scores and span loss. Frozen pages paint after session
closure and release execution/loading ownership.

[Enumeration/search proofs](../constraint_authoring_search_test.go) run all eleven
multi-channel fixtures against the independent scalar oracle, preserve reviewed
work counts, compare beam widths 8/32/128 with exhaustive template-sequence search,
and retain the unsupported-content guard. [Template proofs](../template/declaration_proof_test.go)
check default-failure equivalence, independent sources/options/overrides, parsed
allocation and raw-block-text collection, compiler-workspace exclusion and detached
geometry lifetime. Private weak references and reachability checks cover both the
snapshot boundary and the public loading path without API instrumentation.

Run `go test . ./template -run '^TestCA06' -count=1`. The existing real-font and
independent enumeration/search regressions remain applicable. No production
sibling changes or pagination/profile changes are required.

**Files:** focused additions to template integration/lifetime tests and root
frame-constraint proofs; use the existing pinned-font test adapters.

1. Compare declarative and equivalent Go-authored systems for the same source,
   defaults and sequence of height vectors. Build equivalent CSS anchors
   explicitly in the Go fixture; the loader must not add them implicitly to that
   programmatic system. Compare actual border/content geometry and rejection/error
   outcomes, not only successful parsing.
2. Paginate admitted content through the two-main/notes arrangement. Verify
   source-order main continuation at unequal fixed widths, factual owning-anchor
   activation, selected geometry and source conservation. Compare selected
   pages/loss with the equivalent programmatic fixture.
3. Exercise an admitted multi-secondary/transitive fixture through declarative
   loading to ensure authoring does not narrow or broaden the existing bounded
   exploration family. Reuse existing independent enumeration/search evidence.
4. Verify parsed term lists, exception masks, block text, DOM/source views,
   compiler environments and construction solvers are not retained by published
   catalogs beyond the intended private cloned base. Detached numeric results and
   frozen pages must release catalog/solver ownership when other handles are dropped.
5. Preserve frozen output after preparation-session closure while borrowed font
   resources remain valid. Repeated loads with distinct CSS overrides, parser
   options and source documents must not share mutable compilation state.

Do not add concrete font imports to production code, a new parser cache or a
runtime DSL evaluator. Keep lifetimes observable through private test helpers,
not public instrumentation hooks.

**Acceptance:** parser/compiler integration changes no fitting, selection or
delivery semantics. Existing real-font and geometry proofs continue to pass,
and new retention checks cover the newly introduced loading objects.

## CA-07: measure representative pages and finish documentation

**Status:** complete. The [measurement report](CONSTRAINT-AUTHORING-MEASUREMENTS.md)
records four representative inputs, pinned syntax/anchor/alignment counts,
separate Parse/Bind/Compile/Load benchmarks and five raw samples per operation
with environment details. The [ten-frame editorial collection](../examples/constraints/editorial.html)
uses 11 authored statements / 16 expanded equalities. It is a loading/preview
example, outside the bounded dynamic-pagination family. The
[deterministic checks](../template/declaration_benchmark_test.go) verify the
counts, exact parser-budget boundaries and default geometry without timing or
allocation thresholds. Numerical caps remain unchanged working hypotheses.

The documentation index, template/constraint/authoring references, package guides,
godoc and working guidance describe ordinary data-block loading and the separate
parser/HTML/solver responsibilities. No sibling-module changes are required.

Keep the numerical defaults as working hypotheses:

| Per-block limit | Default value |
| --- | ---: |
| Input bytes | 64 KiB |
| Physical line bytes | 4 KiB |
| Tokens | 8,192 |
| Expanded authored equalities | 256 |
| Diagnostics | 32 |

1. Measure the small stack, two-main/notes case, an admitted multi-secondary
   case and a more involved design with roughly ten frames. The forty-rule
   estimate is a reference, not a target: record a smaller authoring count when CSS
   defaults make it sufficient, rather than adding redundant rules to reach it.
   The larger case is a template-loading/preview benchmark; it does not extend
   the bounded dynamic-pagination receiver family.
2. Record bytes, longest line, tokens, terms, authored statements, expanded
   authored equalities, released edges, generated CSS anchors and internal
   box-alignment equations separately. Measure parse, binding/compilation and
   full-load time/allocations so CSS and solver work are not attributed to the
   parser.
3. Use deterministic inputs and reviewed operation counts. Timing/allocation
   observations belong in benchmarks with environment details; do not enforce
   wall-clock thresholds or auto-refresh expected results in ordinary tests.
4. Treat ten frames/forty rules as a useful representative complex case, not a
   newly imposed limit. Leave numerical caps unchanged until measurements and
   boundary tests justify a deliberate adjustment. Limits are work guards, not
   evidence of geometric infeasibility.
5. Update the design's implementation status only after its contracts are
   implemented. Update `doc/README.md`, `TEMPLATE-LOADING.md`,
   `FRAME-CONSTRAINTS.md`, affected authoring guides, package godoc/READMEs and
   `AGENTS.md` to describe actual data-block support and dependency boundaries.
   Keep deferred features and provisional limits explicit.

**Acceptance:** representative measurements are reproducible, documentation
matches the public loading behavior, and the author has evidence to review the
generous caps without changing them speculatively.

## Verification and completion

Run checks appropriate to each package as it becomes available, then one final
module-wide check after integration:

```sh
go test ./template/dsl -count=1
go test ./template/... ./pgtmpl -count=1
go test ./... -count=1
go vet ./...
```

Run targeted race checks for the new load isolation/lifetime tests and affected
existing constraint proofs. Benchmarks are run explicitly using the command in
the measurement report; bounded fuzz runs remain optional extra checks. Ordinary
tests retain deterministic fixtures and limit boundaries.

Relevant sibling regressions, run from their respective module directories:

| Module | Check | Purpose |
| --- | --- | --- |
| `w3c-dom` | `go test ./dimen ./style ./style/css -count=1` | Shared absolute units, rounding and checked CSS boundaries. |
| `arithm` | `go test ./polyn ./boxeq -count=1` | Arithmetic, equalities, errors, snapshots and rebinding. |
| `css-box-layout` | `go test ./layout -count=1` if shared geometry is changed | Fixed-geometry boundary; no production change is currently required. |

Do not broaden or repeat testing once relevant checks pass without a new change
or unresolved concern. No tests require installed fonts, the network or a new
dependency. No git commands are needed.

Completion requires automatic declaration loading through all entry points,
faithful errors and source spans, passing independent geometry and lifetime
proofs, client examples and measured work. Parser completion alone does not
complete this plan. Soft preferences, explicit CSS-value references, equation
overrides, convenience macros, horizontal frame references, nested/general
expression syntax, dynamic widths and broader pagination families remain
outside its scope.
