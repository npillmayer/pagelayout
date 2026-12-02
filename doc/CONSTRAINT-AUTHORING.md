# Authoring frame constraints in HTML

Template designers start with a complete HTML/CSS frame arrangement and declare
exceptions to its fixed vertical geometry in an embedded, non-executable data
block. Unmentioned edges retain their resolved CSS positions. The equations
replace those defaults only for the edges they mention.

Ordinary reader and file loaders implement the authoring, parsing,
compilation and immutable publication contracts below. All declarations are
preflighted before Go callbacks. The standalone
[template/dsl parser](../template/dsl/README.md) remains available independently.
Contract fixtures and independent reference checks are available for
[DSL inputs](../template/dsl/testdata/README.md) and
[HTML collections](../template/testdata/constraint-authoring/README.md).
The loader also accepts complete equation systems through a Go `ConstraintLoader`,
with at most one contributing source per template. Numerical work-limit values
remain working hypotheses; their configuration and failure behavior are settled.

The [measurement report](CONSTRAINT-AUTHORING-MEASUREMENTS.md) records representative
work counts, benchmark results and reproducible commands. The
[implementation checklist](CONSTRAINT-AUTHORING-PLAN.md) links the verification
evidence. [Runnable examples](../examples/constraints/README.md) show authoring,
CSS overrides and diagnostics through the ordinary CLI.

The [frame-constraints design](FRAME-CONSTRAINTS.md) defines the implemented
geometry, ownership and pagination contracts. The data block supplies an authoring
front end to those contracts; it does not broaden the dynamic pagination profile
or add implicit CSS anchors to programmatic Go-loader systems.

## Design

- CSS defines the complete initial border rectangles, bounds and appearance.
  A declarative block lists exceptions to fixed vertical edge positions.
- All horizontal border coordinates stay fixed to resolved CSS geometry. Frame
  references in the DSL are limited to `top`, `bottom` and `height`.
- Mentioning a frame's `top` releases its CSS top anchor; mentioning `bottom`
  releases its bottom anchor; mentioning `height` releases both. Collect
  mentions from the whole block before generating any CSS anchors.
- Unmentioned vertical edges remain fixed. Do not separately pin CSS heights,
  infer further exceptions from solved values, or restore a released CSS
  position when the equations are incomplete.
- Equations are simultaneous relationships. References on either side count
  equally. An equation to a constant replaces the mentioned edge's CSS default
  and fixes its value through the authored equation.
- Retain the explicit `data-frame-sizing="content-height"` opt-in per secondary
  frame. It supplies a height requirement; it does not release edges by itself.
- Write one constraint per physical line, terminated by a newline or the end of
  the data block. Keep `#` comments, restricted frame IDs and explicit units.
- Use flat sums of length terms and literal-scaled quantities. There are no
  parentheses, unary operators, division, implicit multiplication or nested
  expressions.
- Keep a small iterative parser and tokenizer in `template/dsl`, using only the
  Go standard library. The parent `template` package binds names, selects CSS
  anchors, converts units, constructs equations and publishes catalogs.
- Reuse the existing solver, default completion, runtime height resolution and
  numeric checks. Content selection, activation, deferral and page loss remain
  paginator concerns. No parser framework or `gorgo/lr` dependency is introduced.

## CSS defaults and explicit exceptions

The compiler starts with the border rectangles already resolved from CSS by
`layout.ResolveFixedGeometry`. A DSL edge is a coordinate in the page viewport.
It is not the raw value of a CSS property such as the bottom inset.

For a preferred border rectangle `(x, y, w, h)`, the potential fixed anchors are
left `x`, right `x+w`, top `y` and bottom `y+h`. Horizontal anchors always apply.
Vertical anchors apply only when the corresponding edge is absent from the
block's exception set.

| Syntactic frame reference | CSS anchors released |
| --- | --- |
| `frame.top` | Top only. |
| `frame.bottom` | Bottom only. |
| `frame.height` | Both top and bottom. |
| No reference to the frame | None; its border rectangle stays fixed. |

The exception set is the union of mentions across all statements and equality
sides, before arithmetic cancellation or solver submission. A zero coefficient
or a redundant equality does not erase a syntactic mention. Page constants
never release a frame edge. Horizontal frame references are not accepted, even
as read-only constants.

Releasing an anchor means omitting its CSS equality, not guaranteeing that the
edge will vary. For example, both of these fix the bottom at 220px regardless of
its CSS preferred bottom:

```text
frameA.bottom = 220px
220px = frameA.bottom
```

These are alternative spellings of the same relationship. They do not assert
that the CSS bottom was already 220px. Another authored equation demanding a
different value is inconsistent.

No separate CSS-height equality is added: keeping top and height fixed would
indirectly fix a bottom that the block explicitly released. The identity
`height = bottom - top` remains part of the box representation.

### Height and vertical position

Mentioning `height` releases both vertical anchors without favoring the top.
The author must supply enough relationships to locate the frame, directly or
through other frames. For example:

```text
frameA.height = 100px
frameA.top = @page.top + 10px
```

The first line alone leaves vertical translation undetermined. The second
anchors it. Default completion must not silently recover the old CSS top.

A content-height marker supplies the selected receiving-content height, including
the existing minimum/empty-selection policy and frame-edge conversion. It does
not change which CSS anchors are present. If both vertical edges remain pinned,
a height requirement that conflicts with their implied height is rejected.

After CSS anchors and authored relationships are installed, use the existing
source-ordered preferred heights for marked frames to complete loading defaults.
Unresolved positions after that completion are errors. Bounds and geometry
checks do not select an arbitrary solution or create additional exceptions.

## HTML data block

The data block is a direct child of the collection's `<head>`, with this MIME
type and association attribute:

```html
<script type="application/x-pagelayout-constraints"
        data-template="article">
  main.bottom = notes.top
  notes.bottom = 500px
</script>
```

The MIME type is ASCII-case-insensitive; surrounding HTML whitespace is ignored.
Only this bare type is accepted, without parameters. The `data-template` value
is exact: it is neither trimmed nor case-normalized.

This short fragment illustrates the carrier, not a complete constraint system.
HTML supports inline data blocks using `script` with a valid non-JavaScript MIME
type. The browser does not execute this block or apply its equations; another
tool interprets the data. The custom MIME type above names our format rather
than a standardized layout language. See the
[HTML Standard's script element](https://html.spec.whatwg.org/multipage/scripting.html#the-script-element).

`data-template="article"` selects `<template id="article" data-type="page">`.
Putting the block in the head keeps it outside the one-page-DIV/direct-frame-DIV
structure. The template ID must match exactly, including case; a missing or
unknown association is an error. At most one block is permitted per template.
Duplicate or empty blocks are errors; blocks do not concatenate or cascade.
Templates without a block retain their existing fixed or programmatic loading
behavior.

Required layout information does not belong in comments: tools may remove them,
and authors should be able to use comments as explanations without changing the
layout. Equations are also not executable JavaScript. No script execution,
external `src`, imports or implicit resource fetching is introduced.

Source discovery collects the designated blocks as data and keeps them out of
active styling and frame discovery. Loading compiles their equations before
publication; it never ignores a malformed block. Ordinary executable scripts
remain outside the active
collection profile. Constraint blocks outside the direct head, including inside
inert storage templates, are rejected.

HTML raw-text rules apply before DSL parsing. A script end tag terminates the
block, including inside a DSL comment. The HTML parser normalizes newlines and
replaces NUL characters; diagnostics refer to that parsed text. Character
references such as `&amp;` remain literal raw text and are not decoded again.

## Example: notes beside the first main receiver

The main flow traverses two frames. `main1` occupies the upper left and is narrow
enough to leave room for notes on the right. `main2` starts below both upper
frames and uses the full width. Main and notes are flush at the top of the page's
content area. There are no gaps, frame padding or borders in this example.

CSS supplies the 200px-wide upper main frame, the adjacent 100px-wide notes
frame, and the 300px-wide lower main frame. It also sets the upper frames' top
to 10px and the lower main frame's bottom to 500px. The block contains only:

```text
main1.bottom = notes.bottom = main2.top
```

This releases exactly three vertical CSS anchors. The other vertical anchors
and all horizontal coordinates remain fixed. The selected notes height
determines the shared boundary; its CSS preferred height supplies the loading
default. No horizontal equations or general preference operator are needed.

### Complete illustrative collection

This uses a 300px by 510px page, leaving 10px above and below the receiving area.
The ordinary template loaders accept the collection directly.

```html
<!doctype html>
<html>
<head>
  <meta charset="utf-8">
  <title>Main text with notes at the upper right</title>
  <style>
    .page { width: 300px; height: 510px; }
    .frame { position: fixed; }

    #main1 {
      flow-from: main;
      left: 0; top: 10px; width: 200px; height: 190px;
    }
    #main2 {
      flow-from: main;
      left: 0; top: 200px; width: 300px; height: 300px;
    }
    #notes {
      flow-from: notes;
      left: 200px; top: 10px; width: 100px; height: 190px;
    }
  </style>
  <script type="application/x-pagelayout-constraints"
          data-template="article">
    main1.bottom = notes.bottom = main2.top
  </script>
</head>
<body>
  <template id="article" data-type="page">
    <div class="page">
      <div id="main1" class="frame"></div>
      <div id="main2" class="frame"></div>
      <div id="notes" class="frame"
           data-frame-sizing="content-height"></div>
    </div>
  </template>
</body>
</html>
```

The block has one authored statement and two adjacent equalities. Its three
frames contribute nine fixed CSS edge anchors: six horizontal and three
vertical. The solver's internal rectangle-alignment equations are separate.

At loading time, notes' bottom is released while its top stays at 10px. Its
unknown height receives the preferred content height of 190px. With zero frame
edges, the shared boundary is therefore 200px. The main heights follow from the
authored relationships and their remaining fixed edges; no main-height default
is inserted.

At page construction time, notes height comes from the selected notes material,
subject to the existing sizing policy:

| Resolved notes height | Shared boundary Y | Main1 height | Main2 height |
| ---: | ---: | ---: | ---: |
| 100px | 110px | 100px | 390px |
| 190px | 200px | 190px | 300px |
| 250px | 260px | 250px | 240px |

All three rows have `main1.width = 200px`, `notes.width = 100px` and
`main2.width = 300px`. Touching border edges are permitted. A height that leaves
either main frame with a nonpositive receiving size is rejected.

The main flow visits `main1` and then `main2` because of their HTML source order.
Notes retain their independent channel and existing owning-anchor requirements.
The visual arrangement resembles float-right, but does not introduce CSS float
layout, exclusion shapes or a different routing mechanism.

No selected notes does not imply a zero-height receiver. The implemented policy
uses a positive content minimum if present, otherwise the original CSS preferred
content height. Here the empty selection therefore retains a 190px notes frame.

## Expression language

### Lines and frame identifiers

Each constraint occupies one physical line and contains one complete equality
or equality chain. Spaces and tabs are permitted between tokens and at the start
or end of a line. LF, CRLF and CR end a line; CRLF counts as one newline. EOF
terminates the last statement without requiring a final newline. Here EOF means
the end of the data block passed to the DSL parser, not the end of the HTML
collection. Blank lines are ignored. An unfinished expression at either boundary
is an error. There is no line continuation, including an escaped newline.
Semicolons are not accepted as terminators or separators.

Every authored HTML frame `id`, when present, must match the complete pattern:

```text
^[A-Za-z]+[0-9]*$
```

An ID consists of one or more ASCII letters, optionally followed by digits.
Matching remains case-sensitive. Valid examples are `main`, `main1`, `notes17`
and `Main2`; invalid examples are `main-left`, `main_1`, `main1a` and `1main`.
Collection validation reports an invalid ID against its frame, including on
frames that are not referenced in equations. A referenced frame must have an ID;
unreferenced frames may remain unnamed as in the existing collection profile.

The restriction applies to frame IDs, not page-template IDs, page-root IDs or
flow-channel names. It does not change the internal numeric `FrameID` type.
DSL references use the bare ID followed by a geometry property, such as
`main1.bottom`. There are no quoted identifiers, CSS selectors or identifier
escape sequences.

### Comments

`#` starts a full-line or trailing comment, which ends at the physical line
boundary. Comment text may contain UTF-8 characters. There are no block comments,
comment escapes or line continuations.

```text
# Shared boundary below the upper receivers
main1.bottom = notes.bottom
main2.top = main1.bottom  # No gap
```

Comment-only lines contribute no equations. A block containing only comments and
whitespace is empty and rejected. Comment bytes count toward input and line-size
limits. The HTML script raw-text rules still apply inside DSL comments.

### Flat equation grammar

Equalities are simultaneous relationships, not ordered assignments. A chain
`a = b = c` expands to `a = b` and `b = c` in that order. Each side is a flat
sum of length terms. The core grammar has no recursive productions:

```text
statement ::= sum ( "=" sum )+
sum       ::= term ( ( "+" | "-" ) term )*
term      ::= quantity | DIMEN | ZERO
            | NUMBER "*" quantity | quantity "*" NUMBER
quantity  ::= frameRef | pageRef
frameRef  ::= FRAME "." ( "top" | "bottom" | "height" )
pageRef   ::= "@page" "." ( "left" | "right" | "top" | "bottom"
                         | "width" | "height" )
```

`FRAME` follows the restricted ID rule. `NUMBER` is an unsigned numeric
literal, `DIMEN` is an unsigned numeric literal with an immediately adjacent
unit, and `ZERO` is a unitless zero literal. The grammar's grouping notation is
not syntax authors can write. Comments and line endings delimit statements as
described above.

Scaling is explicit and applies to one frame/page quantity with one literal
coefficient. Products of quantities, products of literals, scalar subexpressions,
division, parentheses and unary operators are not accepted. There is no general
expression tree to simplify or distribute. Each admitted term can be translated
directly into existing linear-expression operations.

```text
main1.height = 2 * notes.height
main2.top = main1.bottom + 5mm
frameA.top = @page.bottom - 0.5 * frameB.height
```

These illustrate term shapes, not a complete constraint system or additions to
the zero-gap collection above. Subtraction is binary; a negative first term can
be expressed using a zero term, such as `0px - frameA.top`. There is no
`-frameA.top` or `-5mm` unary form. Sum terms retain source order and their
add/subtract operation.

### Numbers and units

Numeric literals accept integers, decimals including `.5`, and `e`/`E`
exponent notation, such as `1e2` or `2.5E-1`. A decimal point requires
following digits: `1.` is invalid. The mantissa has no leading sign. A sign
inside an exponent is part of the numeric token, so `1e-2mm` remains valid.

A length unit must immediately follow the number: `10px` is valid and `10 px`
is invalid. The absolute units are `px`, `pt`, `pc`, `in`, `cm`, `mm`
and `q`, matched case-insensitively. Geometry property names are lowercase;
frame IDs remain case-sensitive. Percentages, font-relative units, nonfinite
values and dimensionally invalid terms are rejected.

Nonzero unitless numbers are coefficients only, not standalone length terms.
Unitless zero is allowed as a length term; determine that from the literal,
not from floating-point underflow or DU rounding. All terms in a sum denote
lengths, including scaled page constants.

`template/dsl` records numeric spelling and unit tokens without converting
them. The parent `template` package reuses checked absolute-unit conversion in
`w3c-dom/dimen.ParseAbsolute` and explicitly converts physical DU to CSS pixels.
Do not import the property-specific rules of `style.ParseBoxLength` into the
DSL. Binary subtraction can produce a negative intermediate length, while final
receiving widths and heights must be positive.

### Page constants

`@page` denotes constants in the same page viewport used by the geometry
adapter:

| Reference | Value |
| --- | --- |
| `@page.left`, `@page.top` | Zero. |
| `@page.right`, `@page.width` | Page viewport width. |
| `@page.bottom`, `@page.height` | Page viewport height. |

These constants do not release frame edges or denote a margin/content area.
Horizontal page constants may occur in vertical equations; horizontal frame
references are excluded. A frame named `page` remains addressable, for example
as `page.height`, independently of `@page.height`.

```text
main2.bottom = @page.bottom - 10px
```

On the example's 510px page, this releases Main2's CSS bottom anchor and replaces
it with the hard coordinate 500px. Omitting that equation instead retains its
CSS-derived bottom, which can follow a later stylesheet override.

### Existing execution limits

Language expressiveness does not remove existing execution limits:

- Every horizontal coordinate is fixed from resolved CSS before any
  content-height requirement is supplied. Height-dependent widths or horizontal
  positions remain invalid.
- Default completion supplies only the existing source-ordered marked-secondary
  height preferences. It preserves implied heights, adds no arbitrary main
  height or position, and performs no preference backtracking.
- Frames retain positive receiving sizes, checked content bounds, page
  containment and nonoverlapping border boxes. Numeric checks and tolerances
  remain those of the existing geometry adapter.
- Dynamic pagination still admits only the receiver and content family in the
  [frame-constraints design](FRAME-CONSTRAINTS.md#supported-scope). A valid
  equation system alone does not establish that a content family is supported.

The example's two main receivers with different fixed widths and one marked
secondary receiver fit that geometric family. Notes height moves a horizontal
boundary; it does not change any receiver's width.

## Integration and diagnostics

### Package boundary

`template/dsl` is a separate package in this module. The dependency is one-way:

```text
template -> template/dsl
```

| Package | Responsibility |
| --- | --- |
| `template/dsl` | Scan and parse statements into flat sums and terms. Retain identifiers, literal spelling, coefficients, operators, unit tokens and spans. Report syntax errors relative to the block text. |
| `template` | Discover blocks, validate IDs, bind quantities, collect vertical exceptions, generate fixed CSS anchors, check numeric/unit values, compile linear terms and apply existing catalog and geometry contracts. |

The parser does not import `template`, the DOM/CSSOM or the solver packages. Its
parsed document contains independent values rather than `FrameID`, `SourceNode`,
`ConstraintInput` or private template structures. No template internals need to
be exported for this separation. The parent package adds the collection and HTML
source identity to parser diagnostics and preserves their original causes.

Parsing uses a dedicated tokenizer and small iterative functions for terms,
sums and equality chains. They retain line boundaries and source spans. Every
constraint consumes its complete line; trailing tokens, nested expressions and
unfinished statements are errors. There is no recursive expression parser,
general algebraic normalization or expression-depth option.

The grammar admits only linear term shapes. Unsupported products and operators
are syntax errors, rather than input to a later nonlinear-expression evaluator.
Binding still validates reference names, allowed properties, units and finite
numeric arithmetic. The parser performs neither CSS conversion nor solving.

### Parser API and ownership

The parser entry point in `template/dsl` is:

```go
func Parse(source string, options Options) (*Document, error)
```

Zero options select defaults. Success returns an exclusively owned parsed
document; failure returns nil and a structured error even if some lines parsed
successfully. A statement contains a source-ordered list of sums, and each sum
contains a flat source-ordered list of terms with their add/subtract operations.
A term is a literal length/zero or a quantity with an optional literal
coefficient. Preserve original spelling and source spans, including both
coefficient orders. No nested expression nodes, semantic/solver callbacks or
parent-package types enter the API.

The public representation uses `Statement.Sums`, `Sum.Terms` and tagged `Term`
values, with separate quantity/literal fields and an optional literal coefficient.
`Statement.Equals` retains separator spans. `*dsl.Error` exposes copied
diagnostics and unwraps syntax, work-limit or option errors. Its locations refer
only to the supplied string; invalid UTF-8 in that string, including comments,
is rejected without claiming to recover bytes changed by HTML parsing.

The parsed representation describes syntax, not another solver or catalog policy.
Compilation preserves term, statement and adjacent-equality order. The existing
constraint snapshot discards loading-only parsed/source ownership and retains
the compiled private base.

The private compiler binds one value or frame quantity per syntactic term and
collects the complete vertical-exception mask before creating solver boxes.
It keeps the parsed sum structure; `polyn` performs all expression arithmetic.
CSS anchors are submitted in frame source order, then left/right/top/bottom
order with released edges omitted. Authored adjacent equalities follow statement
order. Checked evaluation after each equality detects nonfinite substituted
values and dependencies, including earlier frame quantities affected by a later
equation. Unresolved quantities remain valid until default completion.

Compilation returns an exclusively owned `ConstraintSystem` with no DOM, parsed
document, source mappings or exception masks. The loader selects the sole
contribution, snapshots it and resolves defaults through the shared geometry
stages. Catalog publication retains only compiled geometry and the immutable
private base, independent of temporary default-height equations.

### Loading and runtime behavior

Declarative loading is built into ordinary collection loading so that
`pgtmpl load` and `serve` can use declarations without client Go code. A
declarative and a programmatic system must not both contribute to the same
template: competing systems are rejected, not merged or silently overridden.

Declarations are parsed and validated before programmatic loaders run. A
configured `LoadOptions.Constraints` loader follows its existing lifecycle: a
nil session or nil finished system is abstention, and callback errors remain
errors. A nonnil finished system and a data block for the same template are a
conflict detected before snapshot/publication.

| Data block | Programmatic contribution | Result |
| --- | --- | --- |
| Present and valid | None or abstention | Use declarative equations. |
| Absent | Nonnil system | Use programmatic equations. |
| Present and valid | Nonnil system | Reject the conflicting contributions. |
| Absent | None or abstention | Use the existing fixed-geometry path, including the error when content-height sizing lacks a system. |

A malformed block is never ignored. A callback error never triggers fallback to
the declarative system or fixed geometry. This permits declarative and
programmatic templates in one collection while retaining one equation source per
template.

The implementation belongs at collection loading, before immutable catalog
publication:

1. Discover permitted blocks and page definitions, preserving source identity and
   block-relative locations. Style and resolve the complete CSS preferred border
   rectangles through the existing template pipeline.
2. Parse flat statements in `template/dsl`. Bind all frame/page references and
   validate terms in `template`; collect the entire block's syntactic exception
   set before submitting CSS or authored equations.
3. Create one box per frame. In stable frame/edge order, add CSS equalities for
   every horizontal edge and every unreleased vertical edge. Do not separately
   pin heights or infer exceptions from intermediate solver state.
4. Translate sums with checked constants, scaling, addition and subtraction;
   submit authored adjacent equalities in statement order. Discard construction
   state after any failure. Do not restore omitted CSS anchors to repair
   unresolved positions.
5. Apply the contribution rules above. Snapshot the chosen complete system,
   resolve defaults on an independent clone using existing marked-height
   completion, and publish only after every definition succeeds.
6. At pagination time, resolve selected-height vectors on independent clones.
   Never reparse, recascade, regenerate the exception set or retain borrowed
   source objects in the solver base or frozen output.

The implicit CSS-anchor policy belongs only to the declarative compiler.
A Go `ConstraintLoader` continues to supply a complete system under its existing
contract; it receives no additional implicit CSS equations.

Unknown templates or frame IDs, malformed terms, inconsistent equations,
unresolved coordinates and invalid geometry need distinct, useful
diagnostics. Retain the offending statement location and available frame/source
identities, and preserve solver causes. A contradiction may involve several
equations; do not claim that the last submitted equation is its sole cause.
No malformed block is silently ignored and no partial catalog is published.

Runtime outcomes retain their existing meaning. A valid input vector that
produces impossible geometry rejects that page alternative. Input, execution,
cancellation and numeric failures remain errors. Only complete page enumeration
can establish `NoFit`.

### Diagnostic locations and recovery

Source spans are half-open byte ranges with zero-based offsets relative to the
block text. Line numbers and UTF-8-byte columns are one-based; CRLF counts as one
newline. The parent package adds the collection name, block HTML path and
associated template ID. It does not fabricate whole-file offsets that the HTML
parser does not provide.

Diagnostics are ordered by block source order, then source position. The parser
reports at most one syntax error per line and recovers at the next newline.
Recovery permits further diagnostics; any error suppresses the complete
parsed-document result. Limit exhaustion stops work with a structured error.

The loading boundary distinguishes these DSL diagnostic categories:

| Category | Meaning |
| --- | --- |
| `constraints.dsl.syntax` | Invalid tokens or statement syntax. |
| `constraints.dsl.reference` | Unknown frame/page references or geometry properties. |
| `constraints.dsl.dimension` | Invalid units or dimensionally invalid terms. |
| `constraints.dsl.limit` | Invalid declarative work-limit configuration or exhausted limit. |

Unsupported products, division, unary operators and parentheses use the syntax
category. No separate nonlinear-expression diagnostic is needed for this flat
grammar. Existing solver and geometry categories and their original causes are
retained.

Syntax diagnostics originate in the independent parser; `template` supplies the
loading-category mapping and semantic diagnostics.

Binding reports the first semantic failure in a block. Reference failures locate
the whole quantity; unsupported or out-of-range lengths locate the literal and
retain checked-converter causes. A nonfinite coefficient uses `constraints.numeric`
at its literal. Authored equation failures locate the statement and preserve the
solver cause, using `constraints.numeric` for nonfinite arithmetic and
`constraints.system` for construction failures such as inconsistent equations.
Generated-anchor failures instead identify their HTML frame without a fabricated
DSL span. Every failure discards the complete construction system.

`Diagnostic.DSL` is a detached `DSLLocation` value with half-open `Start`/`End`
byte offsets and one-based `Line`/`Column` coordinates in the parsed block text.
Carrier and association errors leave it zero; they identify the HTML node without
inventing a DSL location. Mapped parser errors unwrap to the original
`dsl.Diagnostic`, including syntax/limit categories and limit metadata. Diagnostic
copies, formatted errors and file-loader wrapping preserve these locations and
causes. Within one HTML node, non-DSL diagnostics precede DSL diagnostics;
existing HTML/CSS and additional-sheet ordering remains unchanged.

### Author-facing explanations

Declarative carrier, parsing, binding, construction and default-geometry failures
retain their existing `LoadError`/`Diagnostic` categories and wrap their original
causes in `ConstraintAuthoringError`. Formatting introduces the general constraint
authoring context, then the precise source diagnostic, related excerpts, an
explanation and an explicit suggested action. `errors.Is` and `errors.As` still
reach original parser, converter and solver causes. Invalid parser options and
work-limit exhaustion remain distinct from contradictory equations; numeric or
execution failures do not establish mathematical infeasibility.

For incomplete defaults, checked solver queries record whether top, bottom and
height are known on the actual failed completion clone. The authoring explanation
combines these detached facts with syntactic mentions and CSS preferences. It
distinguishes a known height with a free position from a missing height, states
which vertical anchors were released or retained, and explains that either side,
zero coefficients and cancelling terms count. It never parses solver error prose,
restores an omitted anchor or automatically applies a suggested equation.

A contradiction identifies its detection point, not a uniquely responsible
equation or a computed minimal conflict set. Combined-geometry diagnostics keep
their original HTML identity and zero DSL location; related statement excerpts
are separate context. Excerpts are copied from parsed block text, ordered by
source position, capped at four per diagnostic and 240 bytes each, with exact
substring locations and clipping flags. Formatting quotes control characters.
Retained failures own no DOM, parsed document, original block allocation or solver.

The standalone parser continues to report syntax and work errors independently
of HTML semantics. Unrelated Go callback failures and runtime height-resolution
outcomes retain their existing context and are not classified as authoring errors.

## Work limits

Limit configuration and failure behavior are adopted contracts. Parser options
expose `dsl.Options.Limits`, and collection loading exposes corresponding
`LoadOptions.ConstraintLimits`. Zero fields select defaults, negative fields are
invalid, and no value implicitly means unlimited. `dsl.Limits.Normalize` supplies
the shared validation/defaulting operation. Loading validates copied options
even without a block and before reading HTML or invoking callbacks. Each block
uses fresh counters; catalogs retain no options or parse budgets. The limits
govern declarative loading, not the programmatic solver API.

Input/line limits count comment bytes too. The equation limit counts authored
adjacent equalities after chain expansion. Generated CSS anchors and internal
box-alignment equations are measured separately. The flat grammar needs no
expression-depth limit. Work stops on limit exhaustion with a structured error;
this never means geometry rejection, mathematical infeasibility or `NoFit`.

**Working hypotheses:** the following numerical defaults apply per block. Boundary
tests check their enforcement, and [representative measurements](CONSTRAINT-AUTHORING-MEASUREMENTS.md)
show the work used by two-, three-, four- and ten-frame collections. This sample
does not establish universal limits; the caps remain adjustable, rather than
fixed properties of the language or solver.

| Limit | Default value |
| --- | ---: |
| Input size | 64 KiB |
| Physical line size | 4 KiB |
| Tokens | 8,192 |
| Equations after equality-chain expansion | 256 |
| Diagnostics | 32 |

## CSS preferences and overrides

CSS provides both the fixed edge anchors and the preferred rectangles retained
for default completion. Only the authored mention set determines which vertical
CSS anchors are omitted. Additional stylesheets retain normal cascade precedence
and therefore can change all unmentioned edge positions, fixed horizontal
geometry, bounds, appearance and marked-height preferences.

For the example, changing notes' CSS height changes the default shared boundary.
Changing a horizontal arrangement requires consistent CSS changes, such as
narrowing Main1 to 180px while moving notes to left 180px and widening it to
120px. Changing just one receiver can produce a bounds or overlap failure; the
equations do not repair horizontal geometry.

A released edge follows authored relationships and any existing marked-height
completion. Its CSS position is not a fallback. An equation such as
`main2.bottom = 500px` replaces the CSS anchor and cannot be undone by changing
a stylesheet. Bounds remain validators, not optimization constraints.

There is no general `preferred expression = value` operator, explicit
read-only CSS-value reference, or equation-block override facility. Semantic
conveniences, broader term syntax and richer dynamic pagination remain separate
extensions. The language describes vertical exceptions using the
existing geometric mechanism and actionable errors.

## Decision status

No authoring-contract decisions remain open for the supported language. The
numerical work-limit values above remain working hypotheses. Deferred extensions
are outside this scope; implementing them requires a separate design decision.
