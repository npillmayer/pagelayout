# Authoring frame constraints in HTML

Template designers declare frame relationships in an embedded, non-executable
data block containing a small linear-equation language. The collection remains
an HTML document; CSS supplies preferred geometry, bounds and appearance, while
the equations describe relationships between frames.

**Status:** the authoring, parsing and integration contracts below are adopted.
Declarative constraint loading and the new validation rules are not implemented.
The current loader accepts equations through a Go `ConstraintLoader` and rejects
script elements in collections. Examples below show the adopted authoring
format. Numerical work-limit values remain working hypotheses; their
configuration and failure behavior are settled.

[CONSTRAINT-AUTHORING-PLAN.md](CONSTRAINT-AUTHORING-PLAN.md) defines the staged
implementation, sibling API boundaries and required validation.

The [frame-constraints design](FRAME-CONSTRAINTS.md) defines the implemented
geometry, ownership and pagination contracts. This extension supplies an authoring
front end to those contracts; it does not broaden the dynamic pagination profile.

## Adopted design

- Store equations inline in a typed HTML data block, not in HTML comments or a
  separate required file. The block is associated with one page template.
- Use a small declarative language for linear equalities between frame geometry
  expressions. Authors can combine relationships without choosing from a finite
  catalog of layouts such as stacks or columns.
- Write one constraint per physical line. A newline ends the constraint; the end
  of the data block also ends its final constraint. There are no semicolons or
  line continuations.
- Refer to frames by exact, case-sensitive, template-local HTML IDs matching
  `^[A-Za-z]+[0-9]*$`. Flow names identify channels and may belong to several
  frames; they are not unique equation references. Quoted frame identifiers and
  identifier escaping are unnecessary and are not part of the language.
- Use border-box geometry for frame edges and dimensions, consistent with the
  existing solver adapter. Bounds and selected occupied heights retain their
  existing receiving-content-box meanings.
- Keep ordinary CSS preferences, bounds and paint, and retain the explicit
  `data-frame-sizing="content-height"` opt-in on each adjustable secondary frame.
- Compile equations during loading into the existing solver representation.
  Content selection, activation, deferral and page loss remain paginator concerns.
- Keep syntax parsing in `template/dsl`, independent of the parent package.
  `template` owns HTML association, semantic binding, unit conversion and solver
  integration.
- Use a handwritten recursive descent parser and a small dedicated tokenizer.
  The parser package uses only the Go standard library; it adds no dependency on
  `gorgo/lr` or another parser framework.

Semantic conveniences such as a stack declaration could later expand into
equations. They are optional conveniences, not the limit of what a designer can
express.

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

The collection validator needs an explicit allowance for the designated data
block. Its contents must be collected as data and kept out of active styling and
frame discovery. Ordinary executable scripts remain outside the collection
profile. The HTML raw-text rules still apply, including termination at a script
end tag; the DSL cannot redefine those rules.

## Example: notes beside the first main receiver

The main flow traverses two frames. `main1` occupies the upper left and is narrow
enough to leave room for notes on the right. `main2` starts below both upper
frames and uses the full width. Main and notes are flush at the top of the page's
content area. There are no gaps, frame padding or borders in this example.

The designer's relationships, with the original unitless numbers understood here
as CSS pixels, are:

```text
main1.top = notes.top = 10
main1.left = main2.left = 0
main1.bottom = main2.top
main1.right = notes.left
main2.bottom = 500
notes.right = 300
main1.bottom = notes.bottom

preferred main1.bottom = 200
```

The final line expresses a preference, not a hard equality or an adopted DSL
keyword. Two horizontal specifications complete the arrangement:

```text
main2.right = 300px
notes.width = 100px
```

The 100px notes width is an illustrative design choice. It fixes `notes.left`
and `main1.right` at 200px. An explicit `main1.right = 200px` could instead fix
that division. The right edge of `main2` needs its own relationship; sharing the
left edge does not imply sharing the width.

This leaves one intentional vertical freedom: the shared boundary
`main1.bottom = notes.bottom = main2.top`. The selected notes height determines
it. Both main widths are known before content fitting, as required by the current
geometry contract.

### Complete illustrative collection

This uses a 300px by 510px page, leaving 10px above and below the receiving area.
It illustrates the adopted authoring format; the collection is not yet accepted
by the loader.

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
    main1.top = notes.top = 10px
    main1.left = main2.left = 0px
    main1.bottom = main2.top
    main1.right = notes.left
    main2.bottom = 500px
    main2.right = notes.right = 300px
    main1.bottom = notes.bottom
    notes.width = 100px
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

The CSS rectangles describe the preferred arrangement. They are not all added
as hard equations. At loading time the marked notes frame has an unknown height,
so its CSS preferred content height of 190px supplies the default. With zero
frame edges and a top of 10px, this gives the desired boundary at 200px.
The unmarked main frames acquire their heights from the equations.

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
is an error; neither parentheses nor an escape can continue it onto another
line. Semicolons are not accepted as terminators or separators.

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

### Linear expressions and units

The intended mathematical domain is affine linear geometry. Frame references
provide `left`, `right`, `top`, `bottom`, `width` and `height`, with the usual box
identities. Equalities are simultaneous relationships, not ordered assignments.
Chained equality is shorthand for adjacent equalities, such as
`a = b = c` becoming `a = b` and `b = c`.

Expressions support addition, subtraction, unary signs, parentheses, and
multiplication or division by finite constant scalars. Multiplication must be
explicit. Unary signs bind most tightly, then multiplication/division, then
addition/subtraction; binary arithmetic is left-associative. A divisor must be
nonzero. For example, each of these is a linear relationship:

```text
main1.width = 2 * notes.width
main2.top = main1.bottom + 5mm
main1.height = notes.height
```

These are separate illustrations, not additional equations for the zero-gap
collection above. Geometry constants require absolute CSS length units, except
that zero may be unitless. Scalar factors are dimensionless. Numeric literals
accept integers, decimals including `.5`, and `e`/`E` exponent notation, such as
`1e2` or `2.5E-1`. A decimal point requires following digits: `1.` is invalid.
Leading signs are unary operators; an exponent may contain its own sign.

A length unit must immediately follow the number: `10px` is valid and `10 px`
is invalid. The absolute units are `px`, `pt`, `pc`, `in`, `cm`, `mm` and `q`,
matched case-insensitively. Geometry property names are lowercase; frame IDs
remain case-sensitive. Percentages, font-relative units, nonfinite values and
dimensionally invalid expressions are rejected.

`template/dsl` recognizes these tokens and retains their spelling without
converting units. The parent `template` package reuses the checked absolute-unit
conversion in `w3c-dom/dimen.ParseAbsolute` and explicitly converts physical DU
to CSS pixels. This does not import the property-specific rules of
`style.ParseBoxLength` into the DSL. A negative length can be a valid expression
term even though a final receiving width or height must be positive.

Products of unknown dimensions, division by an unknown, arbitrary functions,
loops, conditionals, general inequality optimization and weighted soft-constraint
solving are outside the initial language. CSS min/max bounds remain validators
of resolved geometry; they are not equations that the solver optimizes against.

### Page references

`@page` identifies constants in the same page viewport used by the geometry
adapter:

| Reference | Value |
| --- | --- |
| `@page.left`, `@page.top` | Zero. |
| `@page.right`, `@page.width` | Page viewport width. |
| `@page.bottom`, `@page.height` | Page viewport height. |

These are not solver unknowns or references to a margin/content area. The
distinct notation keeps a frame named `page` usable as `page.width`.

```text
main2.right = @page.right
main2.bottom = @page.bottom - 10px
```

For the example's 300px by 510px page, these can replace the explicit 300px right
edge and 500px bottom edge without changing the arrangement.

### Existing execution limits

Language expressiveness does not remove existing execution limits:

- Every horizontal coordinate must resolve before any content-height requirement
  is supplied. Height-dependent widths or horizontal positions remain invalid.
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
| `template/dsl` | Scan and parse the block text into expressions and equations. Retain identifier strings, numeric literals, unit tokens and source spans. Report syntax errors relative to the block text. |
| `template` | Discover HTML blocks and their associations, validate authored frame IDs, resolve frame/page references, check dimensions and linearity, convert units, submit solver equations and apply existing catalog and geometry contracts. |

The parser does not import `template`, the DOM/CSSOM or the solver packages. Its
syntax tree contains independent values rather than `FrameID`, `SourceNode`,
`ConstraintInput` or private template structures. No template internals need to
be exported for this separation. The parent package adds the collection and HTML
source identity to parser diagnostics and preserves their original causes.

Parsing uses handwritten recursive descent, with a dedicated tokenizer that
retains line boundaries and source spans. Parser functions handle equality
chains, additive expressions, multiplicative expressions, unary operators and
primary expressions. Every constraint must consume its complete line; trailing
tokens and unfinished expressions are errors. Recursive nesting is checked
against an explicit depth limit before further descent.

No generated parser or LR-parsing dependency is required. Recognizing an
expression does not establish that it is dimensionally valid or linear: those
checks remain in `template`. The parser records numeric literals and unit tokens
without implementing CSS unit conversion or solver evaluation.

### Parser API and ownership

The parser entry point in `template/dsl` is:

```go
func Parse(source string, options Options) (*Document, error)
```

Zero options select defaults. Success returns an exclusively owned syntax tree;
failure returns a nil document and a structured error, even if some lines parsed
successfully. An equality chain is represented as a source-ordered list of
expressions. Expression nodes retain literal spelling, identifier/property names
and source spans. No semantic/solver callbacks or parent-package types enter the
API.

Syntax-tree types represent syntax, not another solver or catalog policy.
Compiler traversal preserves the statement and adjacent-equality order when
lowering chains. The existing constraint snapshot discards loading-only
syntax/source ownership and retains the compiled private base.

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

1. Discover permitted data blocks and page definitions, retaining source
   identities and equation locations. Resolve template associations explicitly.
2. Parse the block in `template/dsl`. In `template`, resolve frame IDs against
   the selected template, check semantics and normalize expressions into affine
   terms. Allocate all frame boxes before submitting equations so forward
   references work.
3. Use checked length conversion into CSS pixels and checked solver submission.
   Apply the contribution rules above, then feed the selected result into the
   existing constraint snapshot and geometry validation path. Do not introduce a
   second resolver or default-completion policy.
4. Publish only after all definitions and blocks pass. Keep the immutable private
   base independent of the clone used to complete default geometry.
5. At pagination time, resolve complete selected-height vectors on independent
   clones. Do not reparse HTML/DSL, recascade CSS or retain borrowed source views
   in the solver base or frozen output.

Unknown templates or frame IDs, malformed or nonlinear expressions, inconsistent
equations, unresolved coordinates and invalid geometry need distinct, useful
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
syntax-tree result. Limit exhaustion stops work with a structured error.

The loading boundary distinguishes these DSL diagnostic categories:

| Category | Meaning |
| --- | --- |
| `constraints.dsl.syntax` | Invalid tokens or statement syntax. |
| `constraints.dsl.reference` | Unknown frame/page references or geometry properties. |
| `constraints.dsl.dimension` | Invalid units or dimensionally invalid expressions. |
| `constraints.dsl.nonlinear` | Expressions outside the admitted affine operations. |
| `constraints.dsl.limit` | Declarative loading exceeds a work limit. |

Existing solver and geometry categories and their original causes are retained.
Syntax diagnostics originate in the independent parser; `template` supplies the
loading-category mapping and semantic diagnostics.

## Work limits

Limit configuration and failure behavior are adopted contracts. Parser options
expose `dsl.Options.Limits`, and collection loading exposes corresponding
`LoadOptions.ConstraintLimits`. Zero fields select defaults, negative fields are
invalid, and no value implicitly means unlimited. The limits govern declarative
loading, not the existing programmatic solver API.

Input/line limits count comment bytes too. Equation counts apply after expanding
each chain into adjacent equalities. Work stops on limit exhaustion with a
structured error; this never means geometry rejection, mathematical infeasibility
or `NoFit`.

**Working hypotheses:** the following numerical defaults apply per block and
need validation with tests. They are adjustable work caps, not fixed properties
of the language or solver.

| Limit | Initial value |
| --- | ---: |
| Input size | 64 KiB |
| Physical line size | 4 KiB |
| Tokens | 8,192 |
| Expression depth | 64 |
| Equations after equality-chain expansion | 256 |
| Diagnostics | 32 |

## CSS preferences and overrides

CSS preferred marked heights remain the only default-completion inputs. There
is no general `preferred expression = value` operator and no implicit pinning of
every CSS rectangle. Explicit read-only references to CSS preferred geometry are
deferred. The initial language uses the existing marked-height defaults and
authored hard equations without a general soft-preference optimizer.

Additional stylesheets continue to use normal CSS cascade rules. They can change
preferred dimensions, bounds and appearance, but a CSS override does not remove
a hard equation from the block. For this example, overriding `#notes` height
changes the default shared boundary; overriding its CSS width alone does not
replace `notes.width = 100px`. Conflicting bounds cause validation failure rather
than weakening an equation. A separate facility for overriding equation blocks
is not adopted.

General soft preferences, semantic convenience declarations and richer dynamic
pagination remain separate extensions. The immediate task is to expose the
existing geometric mechanism faithfully in HTML with readable expressions and
actionable errors.

## Decision status

No authoring-contract decisions remain open for the initial language. The
numerical work-limit values above remain working hypotheses. Deferred extensions
are outside this scope; implementing them requires a separate design decision.
