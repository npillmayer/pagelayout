# Authoring frame constraints in HTML

Template designers start with a complete HTML/CSS frame arrangement and declare
exceptions to its fixed vertical geometry in an embedded, non-executable data
block. Unmentioned edges retain their resolved CSS positions. The equations
replace those defaults only for the edges they mention.

All reader and file loaders accept declarations. Try the
[runnable examples](../examples/constraints/README.md) with `pgtmpl`.
The [standalone parser](../template/dsl/README.md) accepts just the block text.
[Parser examples](../template/dsl/testdata/README.md) and
[collection fixtures](../template/testdata/constraint-authoring/README.md)
illustrate valid input and located errors.

Start with a [complete HTML example](#example-notes-beside-the-first-main-receiver).
Use the [expression rules](#expression-language) to check an equation and
the [diagnostic guide](#integration-and-diagnostics) to locate a loading error.
For large collections, check the [per-block limits](#work-limits).

[Frame constraints](FRAME-CONSTRAINTS.md) covers the alternative Go loader,
default and trial resolution, and the narrower family admitted to pagination.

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

The example associates equations with `<template id="article" data-type="page">`.
Each template accepts at most one nonempty block. A missing or unknown
association, a duplicate block or a block outside the direct head, even
inside a storage template, fails loading. Other templates can use fixed
geometry or a Go loader.

The [script element](https://html.spec.whatwg.org/multipage/scripting.html#the-script-element)
carries inert data. The custom MIME type identifies this module's language.
The loader excludes the data from active styling and frame discovery.
It does not execute scripts, follow `src` or fetch imports.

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

With no notes selected, the receiver still has positive height. It uses
a positive content minimum if present, otherwise its CSS preferred height.
Here an empty selection retains a 190px notes frame.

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

### Limits of the equations

Horizontal positions and widths stay fixed. Only unknown heights of marked
secondary frames receive defaults. Bounds, containment and nonoverlap are
validation checks. A valid system can still fall outside the
[dynamic pagination profile](FRAME-CONSTRAINTS.md#supported-scope).

## Integration and diagnostics

### Parsing and binding

[`template/dsl.Parse`](../template/dsl/parse.go) takes a string and options.
The parser uses only the standard library. The [syntax tree](../template/dsl/document.go)
is independently owned and retains spellings, spans and operators. On error
the document is nil and `*dsl.Error` exposes diagnostics with original causes.

| Parser value | Meaning |
| --- | --- |
| `Document.Statements` | Complete lines in source order. |
| `Statement.Sums` and `Statement.Equals` | Flat sums and spans of the equality signs between them. |
| `Sum.Terms` | Source-ordered, signed terms. A tagged term contains a literal or a quantity with an optional literal coefficient. |

The parser rejects invalid UTF-8 even in comments. Its input is already
parsed HTML raw text when used by the loader. No HTML node, frame ID
binding, CSS conversion or solver callback belongs to the parser.

[The compiler](../template/declaration_compile.go) binds quantities, checks
units and numbers, and collects all vertical mentions before generating any
anchors. It submits anchors in frame source order, then left, right, top and
bottom order with released edges omitted. It submits authored adjacent
equalities in statement order.

`polyn` performs expression arithmetic. Checked evaluation after each equality
detects nonfinite substituted values, including earlier frame quantities
affected by a later equation. Unknowns can remain until default completion.
Failure discards the entire construction system. Successful compilation
produces a `ConstraintSystem` independent of parsed statements, source
mappings and the temporary set of released anchors.

### Loading and runtime behavior

Ordinary loading preflights every declaration before any programmatic
loader runs. A nil Go session or result abstains. A callback error aborts
loading. These rules apply independently to each template.

| Data block | Programmatic contribution | Result |
| --- | --- | --- |
| Present and valid | None or abstention | Use declarative equations. |
| Absent | Nonnil system | Use programmatic equations. |
| Present and valid | Nonnil system | Reject the conflicting contributions. |
| Absent | None or abstention | Use the existing fixed-geometry path, including the error when content-height sizing lacks a system. |

[Default completion](FRAME-CONSTRAINTS.md#resolving-the-default) fills
unknown marked secondary heights on a private clone. An unresolved
position fails loading. On each page trial the paginator submits a
[complete height vector](FRAME-CONSTRAINTS.md#resolving-selected-heights)
without reparsing or recascading. An impossible geometric combination
rejects that candidate. Invalid input, cancellation and numerical errors
abort the operation.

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

Parser options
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

The numerical defaults below apply per block. Boundary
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
extensions.
