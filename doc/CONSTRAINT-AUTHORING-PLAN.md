# Constraint authoring: implementation plan

This plan implements the adopted contracts in
[CONSTRAINT-AUTHORING.md](CONSTRAINT-AUTHORING.md). The result is a collection
that carries its frame equations in an inert HTML data block and loads through
ordinary `template` APIs and `pgtmpl`, without a client-written Go loader.

**Status:** implementation is pending. The authoring decisions are settled;
numerical work limits remain working hypotheses. Work packages below are ordered
implementation and validation units, not additional language proposals. No git
operations are part of the work.

## Scope and invariants

The change supplies an authoring front end to the existing
[frame-constraints machinery](FRAME-CONSTRAINTS.md). Preserve its default
completion, fixed horizontal geometry, content-height opt-in, numeric checks,
immutable solver snapshots and runtime outcomes. Do not change pagination
enumeration, loss, activation, prepared content or frozen-page ownership.

The parser lives in `template/dsl`, uses handwritten recursive descent and a
dedicated tokenizer, and imports only the Go standard library. The parent
`template` package binds names, checks units and linearity, constructs equations
and publishes catalogs. No DSL or DOM objects enter the solver or frozen output.

Public loading must never accept a data block and ignore its equations. Discovery
and compiler helpers can be implemented and tested before they are connected to
`Load`; enable public data-block acceptance only when the complete loading path
is wired. Avoid temporary flags or a parallel loading implementation.

The frame-ID restriction is deliberate: every present HTML frame ID must match
`^[A-Za-z]+[0-9]*$`, including frames without a data block or equation reference.
Unnamed, unreferenced frames remain valid. Template IDs, page-root IDs, content
IDs and flow names keep their current rules.

## Existing implementation and sibling boundaries

The following APIs have been inspected. No production sibling-module changes
are required by the adopted design.

| Module/package | Existing capability | Required work |
| --- | --- | --- |
| `pagelayout/template` | Structural validation, isolated CSS, checked preferences, Go-loader lifecycle, snapshot/default/runtime resolution and value diagnostics. | Implement declaration discovery, DSL integration, semantic compilation, contribution selection, frame-ID validation and block-relative diagnostics. |
| `pagelayout/template/dsl` | New package. | Implement tokenizer, parser, owned syntax tree, source spans, structured syntax errors and limits. |
| `pagelayout/pgtmpl` | `load`, `serve` and `find` delegate to ordinary template loading; the viewer uses compiled catalog geometry. | Add declarative-path tests and examples; update usage documentation. No new CLI flag or parser in the CLI is required. |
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
| CA-03 | Name binding, dimensional checking and solver compilation. | CA-01, CA-02. |
| CA-04 | Ordinary loader integration, callback dispatch and immutable publication. | CA-02, CA-03. |
| CA-05 | CLI integration and client examples. | CA-04. |
| CA-06 | Pagination equivalence, isolation and lifetime proofs. | CA-04. |
| CA-07 | Representative measurements and documentation completion. | CA-05, CA-06. |

CA-05 and CA-06 are independent consumers of the integrated loader. Numerical
caps are not tightened merely because the implementation reaches either stage.

## CA-00: contract fixtures and expected results

**Purpose:** turn the agreed language and loading behavior into reviewable input
and output cases before implementing the parser or compiler.

1. Establish fixture groups for standalone DSL syntax and complete HTML
   collections, for example `template/dsl/testdata/` and
   `template/testdata/constraint-authoring/`. Give each group a usage README.
2. Record syntax-tree shape, statement/equality counts, literal spelling and
   diagnostic spans for precedence, unary signs, chains, comments, line endings
   and EOF. Distinguish parse success from later semantic failure.
3. Add the two-main/notes collection from the design, a simple stacked collection,
   an alignment-only fixed template, and a collection mixing fixed, declarative
   and programmatic templates. Give ordinary errors `_err` before the suffix.
4. Record loading outcomes, codes, source identity, callback traces, defaults
   and selected-height geometry in manually reviewed expectations. Expected
   rectangles come from elementary geometry, not the solver under test.
5. Add limit-boundary inputs that can be generated deterministically for tests
   without committing enormous fixtures. Record what each limit counts.

For the design's 300px by 510px page, the main/notes fixture has eight authored
statements and eleven equalities after expanding chains. With zero frame edges:

| Notes input | Main1 border rectangle `(x,y,w,h)` | Main2 border rectangle | Notes border rectangle |
| --- | --- | --- | --- |
| Default CSS height 190px | `(0,10,200,190)` | `(0,200,300,300)` | `(200,10,100,190)` |
| Occupied 100px | `(0,10,200,100)` | `(0,110,300,390)` | `(200,10,100,100)` |
| Occupied 250px | `(0,10,200,250)` | `(0,260,300,240)` | `(200,10,100,250)` |
| Occupied zero, no positive minimum | Same as default. | Same as default. | Same as default. |
| Occupied 490px | Rejected: Main2 has zero receiving height. | No geometry published. | No geometry published. |

Also record the equivalent `@page` form and an additional stylesheet changing
notes' preferred height to 210px: the default shared boundary becomes 220px,
Main1 height 210px and Main2 height 280px. A stylesheet cannot override the hard
100px notes width; a minimum width above that hard width must fail validation.

**Acceptance:** expectations cover all adopted decisions and separate syntax,
semantic, construction, default-geometry and runtime-geometry failures. No test
refreshes its own expected output from production results.

## CA-01: standalone tokenizer and recursive descent parser

**Files:** new `template/dsl` package, its tests, `doc.go` and client README.

Implement `Parse(source string, options Options) (*Document, error)` with the
adopted owned result and nil-on-error contract. Use independent value types for
tokens, references, literals, operators, statements and half-open source spans.
Keep numeric spelling and unit tokens intact; do not resolve HTML identities or
perform CSS conversion here. Specify the concrete exported types without
exposing parent-package state or introducing semantic callbacks.

Implement in this order:

1. Limits/default normalization and a byte-position tracker. Support LF, CRLF
   and CR; count CRLF once. Preserve block-relative byte offsets and one-based
   line/byte-column positions without trimming or dedenting the input.
2. A tokenizer for restricted IDs, property names, `@page`, numeric literals,
   adjacent unit suffixes, punctuation, operators and significant line endings.
   `#` comments end at the physical line boundary. Comment bytes still count
   against size limits. Keep unknown property/unit spelling available for
   semantic diagnostics where the token structure itself is valid.
3. Primary/unary, multiplicative and additive parsing, followed by equality
   chains. Keep subtraction/division left-associative and multiplication explicit.
   Require a complete equality on each constraint line and reject trailing tokens.
4. Structured errors with one syntax error per line and recovery at the next
   newline. Continue for diagnostics only; never return a partially useful tree.
   Reject an empty/comment-only block.
5. Check limits before excessive allocation or recursive descent. Count adjacent
   equalities after chain expansion. Bound unary/parenthesis recursion and
   constructed expression depth, including long binary chains; a parenthesis-only
   depth counter is insufficient. Stop immediately on limit exhaustion.

**Required cases:** no final newline, multiple newline encodings, Unicode
comments and byte columns, `.5`, exponents, signs, `1.` and `10 px` rejection,
semicolon rejection, incomplete lines, invalid ID tokens, chained equalities,
all limit edges, and independent results across repeated parses. Keep invalid
encoding behavior explicit in parser tests without claiming original-byte
locations for text already repaired by the HTML parser.

Check that production imports and their transitive dependencies are standard
library only. A bounded parser-only fuzz target can test termination, no panics,
valid spans and the nil-on-error rule; deterministic fixtures remain the primary
contract evidence.

**Acceptance:** parser fixtures pass; no parent, DOM, solver or `gorgo` dependency;
no line continuation or ignored trailing input; no conversion of numeric literals
that would lose source spelling or error context.

## CA-02: HTML source discovery, locations and frame IDs

**Files:** `template/source.go`, `validate.go`, `diagnostic.go`, source tests and
new declaration helpers. Keep public data-block admission unwired until CA-04.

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

One known fixture migration is
`template/testdata/constraints/unresolved_err.html`: rename `main-a`/`main-b` to
valid IDs and update their CSS selectors and replacements in
`template/geometry_test.go` and `template/constraint_loading_test.go`. Preserve
the intended incomplete-geometry failure instead of letting ID validation mask
it. Inventory other fixture strings at implementation time; do not rename
hyphenated template IDs, content IDs or viewer control IDs.

**Acceptance:** source/location and ID tests pass, unchanged collections retain
their behavior apart from the adopted frame-ID restriction, and no public load
can silently accept an unprocessed block. If staged wiring cannot guarantee
that last condition, land the admission change together with CA-04.

## CA-03: semantic binding and affine compilation

**Files:** new private declaration-binding/compiler helpers in `template`, with
tests against `arithm` and `w3c-dom` APIs. No new public solver abstraction.

1. Bind exact, case-sensitive frame IDs within the selected definition. Permit
   forward references and repeated IDs in different template namespaces. Bind
   the six lowercase properties to border geometry and `@page` properties to
   the page viewport constants; never resolve by flow name.
2. Distinguish dimensionless scalar expressions from length expressions before
   solver submission. Preserve the unitless-zero exception without accepting a
   nonzero unitless length merely because conversion underflows or rounds it to
   zero. Test scalar factors and scalar subexpressions separately from lengths.
3. Allowlist the seven absolute units, then reuse `dimen.ParseAbsolute` and
   explicit DU-to-CSS-pixel conversion. Cover signed terms, exponent input,
   fractional rounding and range boundaries. Do not reimplement conversion
   ratios or import CSS property restrictions into the DSL.
4. Accept addition/subtraction of compatible dimensions and scaling/division by
   finite constant scalars. Check zero divisors and arithmetic failures. Reject
   unsupported products and variable divisors without asking the solver whether
   an earlier equation happens to make a frame quantity known. Syntax admission
   must not depend on equation submission order.
5. Allocate one `boxeq.Box` for every frame in source order using a fresh solver.
   Translate through existing edge accessors, `Const`, `Add`, `Subtract` and
   `Times`; implement division through checked scalar evaluation and scaling.
   Use `AddEqualities` to submit each adjacent pair in statement order.
6. Preserve the statement span on construction errors and retain solver causes.
   Redundant equations may succeed; contradictory equations fail. Submission
   is not transactional, so discard the entire construction system on failure.

Use a private typed intermediate only as needed for binding and dimensional
checking. Do not create another general-purpose affine algebra or duplicate
`polyn` simplification. Keep each block's construction state independent and
discard AST/source references after integration consumes the compiled system.

**Acceptance:** independent scalar expectations and equivalent hand-built Go
systems match. Tests distinguish unknown references, wrong dimensions,
nonlinearity, arithmetic errors, inconsistency, unresolved geometry and valid
redundancies. A plain frame named `page` remains distinct from `@page`.

## CA-04: loader dispatch and immutable publication

**Files:** `template/load.go`, `compile.go`, `constraints.go`, `file.go`,
diagnostic handling and integration tests.

The current compiler resolves a template and invokes its Go loader in one loop;
it also treats `loader == nil` as absence of any contributed system. Refactor
these assumptions deliberately rather than adding an unrelated loader path.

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
   `snapshotConstraints`, Clone/Rebind and `resolveDefaultGeometry`. Add no
   blanket CSS-position or main-height equations. Keep the saved base free of
   temporary preferred-height constraints.
6. Publish only after every definition succeeds. Preserve original sources,
   detached diagnostics, original causes, file closing and search behavior.
   Selection and `ResolveHeights` must never reparse or reinvoke the compiler.

Test the complete contribution matrix, nil/error return combinations, mixed
collections and callback ordering, including a bad block in a later definition.
Verify `Load`, `LoadFS`, `LoadFSWithOptions`, `LoadFile` and
`LoadFileWithOptions`, selected-path preservation, errors on closing, and no
search fallback after finding a malformed collection.

Geometry regressions include the independent notes table, CSS overrides,
border/content conversion, hard implied heights, height-dependent horizontal
geometry rejection, failed default completion, bounds/overlap/containment and
repeated runtime height requests. A rejected runtime choice must not affect
another request or the compiled defaults.

**Acceptance:** complete declarative loading works with zero client loader
configuration. Ordinary fixed and Go-authored collections retain their current
contracts, subject to the adopted ID rule. Failure exposes neither a partial
catalog nor a provisional arrangement.

## CA-05: CLI behavior and author-facing examples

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

**Files:** focused additions to template integration/lifetime tests and root
frame-constraint proofs; use the existing pinned-font test adapters.

1. Compare declarative and equivalent Go-authored systems for the same source,
   defaults and sequence of height vectors. Compare actual border/content
   geometry and rejection/error outcomes, not only successful parsing.
2. Paginate admitted content through the two-main/notes arrangement. Verify
   source-order main continuation at unequal fixed widths, factual owning-anchor
   activation, selected geometry and source conservation. Compare selected
   pages/loss with the equivalent programmatic fixture.
3. Exercise an admitted multi-secondary/transitive fixture through declarative
   loading to ensure authoring does not narrow or broaden the existing bounded
   exploration family. Reuse existing independent enumeration/search evidence.
4. Verify ASTs, block text, DOM/source views, compiler environments and
   construction solvers are not retained by published catalogs beyond the
   intended private cloned base. Detached numeric results and frozen pages must
   release catalog/solver ownership when other handles are dropped.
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

Keep the initial numerical defaults as working hypotheses:

| Per-block limit | Initial value |
| --- | ---: |
| Input bytes | 64 KiB |
| Physical line bytes | 4 KiB |
| Tokens | 8,192 |
| Expression depth | 64 |
| Expanded authored equalities | 256 |
| Diagnostics | 32 |

1. Measure the small stack, two-main/notes case, an admitted multi-secondary
   case and a more involved design with roughly ten frames and forty authored
   rules. The latter is a template-loading/preview benchmark; it does not extend
   the bounded dynamic-pagination receiver family.
2. Record bytes, longest line, tokens, expression depth, authored statements,
   expanded equalities and internal box-alignment equations separately. Measure
   parse, binding/compilation and full-load time/allocations so CSS and solver
   work are not attributed to the parser.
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
existing constraint proofs. Parser benchmarks and bounded fuzz runs are explicit
extra checks; ordinary tests retain deterministic fixtures and limit boundaries.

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
overrides, convenience macros, dynamic widths and broader pagination families
remain outside its scope.
