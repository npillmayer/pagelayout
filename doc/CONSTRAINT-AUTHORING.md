# Authoring frame constraints in HTML

Template designers declare frame relationships in an embedded, non-executable
data block containing a small linear-equation language. The collection remains
an HTML document; CSS supplies preferred geometry, bounds and appearance, while
the equations describe relationships between frames.

**Status:** the embedded data block and linear-equation DSL are adopted design
choices. Declarative constraint loading is not implemented. The current loader
accepts equations through a Go `ConstraintLoader` and rejects script elements in
collections. Examples below show the intended authoring format, with exact syntax
and integration decisions still open where indicated.

The [frame-constraints design](FRAME-CONSTRAINTS.md) defines the implemented
geometry, ownership and pagination contracts. This extension supplies an authoring
front end to those contracts; it does not broaden the dynamic pagination profile.

## Adopted design

- Store equations inline in a typed HTML data block, not in HTML comments or a
  separate required file. The block is associated with one page template.
- Use a small declarative language for linear equalities between frame geometry
  expressions. Authors can combine relationships without choosing from a finite
  catalog of layouts such as stacks or columns.
- Refer to frames by template-local HTML IDs. Flow names identify channels and
  may belong to several frames; they are not unique equation references.
- Use border-box geometry for frame edges and dimensions, consistent with the
  existing solver adapter. Bounds and selected occupied heights retain their
  existing receiving-content-box meanings.
- Keep ordinary CSS preferences, bounds and paint, and retain the explicit
  `data-frame-sizing="content-height"` opt-in on each adjustable secondary frame.
- Compile equations during loading into the existing solver representation.
  Content selection, activation, deferral and page loss remain paginator concerns.

Semantic conveniences such as a stack declaration could later expand into
equations. They are optional conveniences, not the limit of what a designer can
express.

## HTML data block

The proposed concrete spelling places the block in the collection's `<head>`:

```html
<script type="application/x-pagelayout-constraints"
        data-template="article">
  main.bottom = notes.top;
  notes.bottom = 500px;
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
structure. The MIME spelling, association attribute and placement restrictions
are proposed details to finalize before implementation.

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
main2.right = 300px;
notes.width = 100px;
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
The equation syntax is proposed; this collection is not yet accepted by the
loader.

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
    main1.top = notes.top = 10px;
    main1.left = main2.left = 0px;
    main1.bottom = main2.top;
    main1.right = notes.left;
    main2.bottom = 500px;
    main2.right = notes.right = 300px;
    main1.bottom = notes.bottom;
    notes.width = 100px;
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

## Expression language and existing limits

The intended mathematical domain is affine linear geometry. Frame references
provide `left`, `right`, `top`, `bottom`, `width` and `height`, with the usual box
identities. Equalities are simultaneous relationships, not ordered assignments.
Chained equality can be shorthand for adjacent equalities, such as
`a = b = c` becoming `a = b` and `b = c`.

The recommended expression vocabulary includes addition, subtraction,
parentheses, and multiplication or division by finite constant scalars. A
divisor must be nonzero. For example, each of these is a linear relationship:

```text
main1.width = 2 * notes.width;
main2.top = main1.bottom + 5mm;
main1.height = notes.height;
```

These are separate illustrations, not additional equations for the zero-gap
collection above. Exact lexical rules and units remain open below.

Products of unknown dimensions, division by an unknown, arbitrary functions,
loops, conditionals, general inequality optimization and weighted soft-constraint
solving are outside the initial language. CSS min/max bounds remain validators
of resolved geometry; they are not equations that the solver optimizes against.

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

The implementation belongs at collection loading, before immutable catalog
publication:

1. Discover permitted data blocks and page definitions, retaining source
   identities and equation locations. Resolve template associations explicitly.
2. Parse and validate the DSL, resolve frame IDs against the selected template,
   and normalize expressions into affine terms. Allocate all frame boxes before
   submitting equations so forward references work.
3. Use checked length conversion into CSS pixels and checked solver submission.
   Feed the result into the existing constraint snapshot and geometry validation
   path; do not introduce a second resolver or default-completion policy.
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

## Open decisions

The choices below are recommendations to settle before implementation, not
additional adopted language features.

| Decision | Recommended starting point |
| --- | --- |
| Data-block spelling and placement | Use the illustrated `application/x-pagelayout-constraints` MIME type and `data-template` attribute; permit blocks only as direct head children. Require an exact, case-sensitive page-template ID. Reject a missing or unknown association. |
| Multiple blocks and declarations | Permit at most one block per template initially; reject duplicates rather than implicitly concatenate, override or cascade them. Define whether an empty block is an error; recommended: reject it. Templates without a block retain their existing loading behavior. |
| Grammar, IDs and comments | Use semicolon-terminated equalities with conventional arithmetic precedence, unary signs and parentheses; accept chained equality. Support an explicit quoted frame-reference form for HTML IDs containing punctuation or other characters outside bare identifiers. Specify escaping, numeric literals and DSL comments before freezing the grammar. Never reinterpret frame references as CSS selectors. |
| Units and dimensions | Require absolute CSS length units for nonzero geometry constants, allow unitless zero, and distinguish dimensionless scalar factors from lengths. Reuse shared checked unit handling and explicit physical-unit conversion; reject percentages, font-relative units, nonfinite values and dimensionally invalid expressions. |
| Page references and coordinates | Define coordinates relative to the same page viewport used by the geometry adapter. Offer explicit page-edge/dimension references as constants, with syntax that cannot collide with a frame ID. Do not silently interpret an edge as a margin or content-area edge. |
| CSS values and explicit preferences | Keep CSS preferred marked heights as the only default-completion inputs initially. Do not add a generic `preferred expression = value` operator without defining priority, conflict resolution and interaction with runtime height requirements. Do not implicitly pin every CSS rectangle. Decide separately whether explicit read-only references to CSS preferred geometry are needed. |
| Loader API and programmatic equations | Recommend built-in recognition for ordinary collection loading, so `pgtmpl load` and `serve` can use declarations without client Go code. Define its interaction with `LoadOptions.Constraints`; reject competing declarative and programmatic systems for the same template initially rather than silently merge or override them. |
| Diagnostics and work limits | Fix stable diagnostic categories, statement spans, reporting order and source-location representation. Set explicit parser/submission work limits and their failure outcomes without presenting numerical caps as mathematical infeasibility. |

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
