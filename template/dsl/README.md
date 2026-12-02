# Frame equations: the mini-language and parser

Use frame equations to make selected vertical edges of a page template depend
on one another. CSS supplies a complete starting arrangement; equations describe
exceptions to its fixed positions. For example, a notes receiver can grow while
the main receivers above or beside it change height to make room. Frame widths
and horizontal positions stay fixed.

This guide describes both the language accepted by HTML template loading and
how to inspect its syntax with `dsl.Parse`. For normal use, put equations in the
HTML collection and call the [template loader](../README.md#supply-frame-relationships).
It discovers, parses and validates them automatically. Call `dsl.Parse` directly
when building an equation editor, linter or another tool that needs the parsed
statements; parsing alone does not bind frames or solve geometry.

## Start with a complete CSS arrangement

This collection has a narrow upper main receiver beside notes and a full-width
main receiver below them. The notes frame explicitly opts into content-height
sizing. Save it as `article.html`:

```html
<!doctype html>
<html>
<head>
  <meta charset="utf-8">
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
  <script type="application/x-pagelayout-constraints" data-template="article">
    main1.bottom = notes.bottom = main2.top
  </script>
</head>
<body>
  <template id="article" data-type="page">
    <div class="page">
      <div id="main1" class="frame"></div>
      <div id="main2" class="frame"></div>
      <div id="notes" class="frame" data-frame-sizing="content-height"></div>
    </div>
  </template>
</body>
</html>
```

The chain makes three edges share a coordinate. It releases their CSS positions:
`main1.bottom`, `notes.bottom` and `main2.top`. The upper frames' tops remain at
10px; the lower main frame's bottom remains at 500px. All horizontal edges keep
their CSS coordinates.

At loading time, the unresolved notes height takes its CSS preference of 190px,
so the shared boundary is y=200px. When resolving a different occupied notes
height, the boundary moves and both main heights follow:

| Notes content height | Shared boundary Y | Main1 height | Main2 height |
| ---: | ---: | ---: | ---: |
| 100px | 110px | 100px | 390px |
| 190px (loading default) | 200px | 190px | 300px |
| 250px | 260px | 250px | 240px |

These values assume the example's zero padding and borders. Use
[`Template.ResolveHeights`](../README.md#resolve-selected-heights) to supply
heights explicitly, or let pagination supply them for an admitted content and
receiver arrangement. The [executable Go example](../declaration_example_test.go)
loads this collection and resolves each row of the table. Loading an equation
system does not itself paginate
content. The [pagination restrictions](../../doc/FRAME-CONSTRAINTS.md#supported-scope)
apply independently of the language.

The data block must be a direct child of `<head>`. `data-template` must exactly
match one page-template ID; at most one block is allowed for each template.
A block must contain an equation. It is inert data, not JavaScript, and neither
executes nor loads resources. Browsers do not apply these relationships themselves.
The ordinary `pgtmpl load` and `serve` commands validate them; `serve` previews
the solved loading defaults. See the [runnable collections](../../examples/constraints/README.md)
for commands, stylesheet overrides and a ten-frame example.

## What an edge reference changes

References use **border-box coordinates**, measured from the page viewport's
origin. `frame.bottom` is the coordinate `top + border height`, not the CSS
`bottom` inset. The receiving content rectangle is inside the padding and border.

| Reference anywhere in the block | CSS anchors removed |
| --- | --- |
| `frame.top` | That frame's top coordinate. |
| `frame.bottom` | That frame's bottom coordinate. |
| `frame.height` | Both its top and bottom coordinates. |
| No reference to a frame | None; its CSS rectangle stays fixed. |
| `@page` reference | None; page values are constants. |

An anchor is an equality fixing an edge to its resolved CSS coordinate. Releasing
it makes that coordinate the equations' responsibility. It does not guarantee
that the edge can vary: `notes.bottom = 220px` releases the CSS bottom but fixes
the new bottom at 220px.

Equations are simultaneous relationships, not assignments. There is no read-only
side: `main.bottom = notes.top` releases **both** main's bottom and notes' top.
If notes' top must stay at a specific coordinate, also state, for example,
`notes.top = 400px`. That is a hard coordinate, so later stylesheet changes cannot
move it. Keep an edge unmentioned when its position should follow the CSS cascade.

Mentions count across the entire block, even in `0 * notes.top` or in terms that
cancel. `notes.top = notes.top` therefore removes the CSS top anchor without
supplying a replacement position. The loader does not silently restore it.

There is no separate fixed CSS-height equation: such an equation would prevent a
released edge from moving. In particular, this line alone does not locate a frame:

```text
notes.height = 100px
```

It releases both vertical anchors and fixes only their distance. Supply a position
as well, directly or through other frames:

```text
notes.height = 100px
notes.top = @page.top + 10px
```

The resulting height is fixed at 100px. To make height respond to selected content,
use the explicit `data-frame-sizing="content-height"` marker on a secondary
(non-main) frame and leave enough freedom in its equations. The marker supplies
a height requirement; it does **not** release edges. If both edges stay pinned,
a conflicting occupied height is rejected.

For loading defaults, marked frames whose heights remain unresolved receive
preferred CSS content heights in frame source order. Already implied heights win;
there is no automatic main-height or position fallback. At runtime, supplied
occupied heights are content heights: the resolver adds padding and borders once.
An empty selection does not mean a zero-height receiver; it uses a positive
content minimum, if present, otherwise the preferred height.

Equations must determine valid geometry after default completion. Contradictions,
unresolved coordinates, nonpositive receiving sizes, overlaps and out-of-page
frames reject the collection. Touching edges are allowed. CSS min/max bounds
check content dimensions; they do not clamp a solution or select one of several
possible solutions. No partial catalog is published on failure.

## Allowed expressions

Write one complete equality or equality chain per physical line. Each side is
a flat sum of length terms. These illustrate expression shapes; they are not
a complete arrangement when combined:

```text
# Full-line and trailing comments use a hash
main1.bottom = notes.bottom = main2.top  # Two adjacent equalities
main2.top = main1.bottom + 5mm
main1.height = 2 * notes.height
main1.height = notes.height * .5
main2.bottom = @page.bottom - 10px
notes.top = 0px - 5mm
```

The last line is syntactically valid but places the top outside the page, so it
cannot be used as-is in a valid collection. Binary subtraction can produce a
negative intermediate value; final geometry must still pass validation.

Frame references use exact, case-sensitive HTML IDs, never flow-channel names
or CSS selectors. IDs consist of ASCII letters followed by optional digits:
`main`, `main1`, `notes17` and `Main2` are valid; `main-left`, `main_1`, `main1a`
and `1main` are not. Every present frame ID must obey this rule, including frames
not referenced by a block. Unreferenced frames may omit an ID. Template IDs,
page-root IDs and flow names are not subject to this spelling rule.

| Quantity | Allowed properties and meaning |
| --- | --- |
| A frame, such as `notes` | `top`, `bottom`, `height`; height is the border-box height. |
| `@page` | `top` and `left` are zero; `bottom` and `height` are viewport height; `right` and `width` are viewport width. |

Property names are lowercase. `@page` is the page viewport, not a margin or
content area. A horizontal page constant may appear in a vertical equation;
frame `left`, `right` and `width` references are not accepted, even as constants.
A frame named `page` is distinct from `@page`.

Lengths accept `px`, `pt`, `pc`, `in`, `cm`, `mm` and `q`, case-insensitively,
with the unit immediately after the number. Values are converted to CSS pixels
with checked absolute-unit conversion. Use `10px`, not `10 px`. Unitless zero is
allowed; a nonzero unitless number is allowed only as a coefficient of a quantity.
Coefficients must be finite and have no unit.

Numbers may be integers, decimals such as `0.5` or `.5`, or exponent forms such
as `1e2px` and `2.5E-1mm`. A decimal point requires following digits (`1.` is
invalid). A sign inside an exponent is part of the number. A leading sign is
not allowed; use binary subtraction, for example `0px - notes.top`.

Spaces and tabs may separate tokens. Blank lines and `#` comments are allowed;
comments may contain UTF-8. LF, CR and CRLF terminate lines, and the last equation
may end at EOF. Empty or comment-only input is rejected. In HTML, a script end
tag terminates the data block even inside a DSL comment; character references
are not decoded within script text.

## What you cannot write

| Unsupported form | Example | How to express the intent |
| --- | --- | --- |
| Parentheses or nested expressions | `2 * (notes.height + 5px)` | Write `2 * notes.height + 10px`. |
| Division | `notes.height / 2` | Write `.5 * notes.height`. |
| Products of quantities | `main.height * notes.height` | Only a numeric literal may scale one quantity. |
| Products of literals | `2 * 10px` | Write the resulting length, `20px`. |
| Unary signs | `-notes.height`, `+10px` | Use a flat sum with binary `+` or `-`. |
| Implicit multiplication | `2 notes.height` | Use `2 * notes.height`. |
| Relative lengths or percentages | `2em`, `50%` | Use absolute lengths or an explicit scaled `@page` constant. |
| Horizontal frame relationships | `main.right = notes.left` | Set horizontal geometry in CSS. |
| Inequalities or preferences | `notes.height <= 100px`, `preferred notes.height = 50px` | Use CSS min/max content bounds and the marked frame's CSS preferred height. |
| Multiple statements on a line or line continuation | `a.top = 0; b.top = 0` | Put each complete equality on its own physical line. |

There are no functions, variables, imports, quoted identifiers or CSS selectors.
Relationships do not add floats, collision avoidance, automatic frame placement
or content routing. A CSS override can change retained anchors, preferred sizes
and paint with normal cascade rules; it cannot override an explicit equation.
Two conflicting equations fail rather than letting the last one win. A block
also cannot be combined with a nonnil Go constraint-system contribution for the
same template.

## Inspect syntax from Go

`dsl.Parse` returns an owned document of ordered statements, sums and terms:

```go
import (
    "fmt"

    "github.com/npillmayer/pagelayout/template/dsl"
)

func inspect() error {
    document, err := dsl.Parse(
        "main1.bottom = notes.bottom = main2.top\n",
        dsl.Options{},
    )
    if err != nil {
        return err
    }
    for _, statement := range document.Statements {
        fmt.Printf("line %d: %d equalities\n",
            statement.Span.Line, len(statement.Equals))
        for _, sum := range statement.Sums {
            for _, term := range sum.Terms {
                if term.Kind == dsl.QuantityTerm {
                    fmt.Println(term.Quantity.Name, term.Quantity.Property)
                }
            }
        }
    }
    return nil
}
```

A successful parse checks **syntax only**. For example, `notes.width = 10em`
parses, but HTML loading rejects the frame property and unit. Names, property
allowlists, units, numeric ranges and geometry require semantic validation.
Unknown property spellings and alphabetic unit suffixes are retained so callers
can report precise errors. Number strings are not converted, rounded or
algebraically simplified. Use the parent loader for those checks on HTML
collections; you do not pass it a parsed `Document`.

Use `dsl.ValidFrameID(name)` to check spelling separately. It accepts nonempty
names matching `^[A-Za-z]+[0-9]*$`; it does not check whether a frame exists.

A chain has one equality for each adjacent pair of sums. A sum has ordered
terms with `Operator` set to `dsl.Add` or `dsl.Subtract`. Its first term uses
`Add` without an operator span. The term's `Kind` selects `Quantity` or `Literal`.
For scaled quantities, `Coefficient` is nonnil and `CoefficientFirst` distinguishes
`2 * notes.height` from `notes.height * 2`. `ScaleSpan` identifies the star.

`Literal` exposes separate `Number`, `Unit` and spans for both. `Quantity`
exposes the name, property and separator spans. All spans are half-open byte
ranges relative to the exact input string; lines and UTF-8-byte columns are
one-based. The first term's operator and an absent unit/coefficient have zero
spans. Whitespace around a quantity's dot or multiplication star remains covered
by the enclosing span.

Results own their slices and coefficient values. Independent calls share no
mutable result or work counters. Retained strings copy the relevant spellings;
the result does not retain the complete source. Keep the input yourself if you
want to slice it using the returned spans. To inspect an embedded block, supply
its parsed text to `Parse`, not the enclosing HTML.

## Reporting errors

Every parsing failure returns a nil document and a `*dsl.Error`. Use `errors.Is`
for `dsl.ErrSyntax`, `dsl.ErrLimit` or `dsl.ErrOptions`, and `errors.As` to inspect
the ordered diagnostics:

```go
document, err := dsl.Parse(source, dsl.Options{})
if err != nil {
    var failure *dsl.Error
    if errors.As(err, &failure) {
        for _, diagnostic := range failure.Diagnostics() {
            fmt.Printf("%d:%d: %s\n", diagnostic.Span.Line,
                diagnostic.Span.Column, diagnostic.Message)
        }
    }
    return err
}
// Use document only after success.
```

Syntax recovery reports at most one syntax diagnostic per line and resumes at
the next newline. Any error discards the entire document. Invalid UTF-8 is
rejected, including in comments. A work limit stops parsing immediately.
Diagnostic slices and unwrapped children are independent copies; errors do not
retain input text. Locations refer to the supplied text, which may already have
undergone HTML parsing or other preprocessing.

When using the parent loader, inspect `*template.LoadError` instead. Its
diagnostics add template and HTML source identities; `Diagnostic.DSL` keeps
locations relative to the parsed block text, not the whole HTML file. Syntax
causes remain reachable through `errors.Is` and `errors.As`. Binding and combined
geometry failures are reported by the loader, not by `dsl.Parse`.

HTML loading adds a `*template.ConstraintAuthoringError` context, reachable with
`errors.As` from each load diagnostic. Its formatted message includes related
equation excerpts, an explanation and a suggested next step. For example,
`notes.height = 100px` without a position reports that the border height is known
but top and bottom remain unresolved, explains that the height reference released
both anchors, and suggests locating one edge explicitly.

Use `Explanation()`, `Suggestion()` and `Excerpts()` for a custom presentation;
see the [loader error-handling example](../README.md#report-errors). Excerpts are
copied and bounded, with block-relative locations and clipping flags. Combined
geometry failures show related lines without pretending that one line caused the
whole failure. A contradiction can depend on multiple equations and retained CSS
anchors. A work limit means parsing stopped, not that those equations contradict
one another. The loader applies no suggested repairs automatically.

## Limiting work

Zero options use `dsl.DefaultLimits()`. Override individual fields with positive
integers; zero fields still use defaults and negative fields fail configuration
checking. There is no unlimited sentinel.

Call `limits.Normalize()` to validate configuration and obtain a copy with
defaults filled in before there is any source to parse. Failures return a zero
`Limits` value and `*dsl.Error` wrapping `dsl.ErrOptions`; no counters are shared
between parses.

```go
options := dsl.Options{Limits: dsl.Limits{
    InputBytes: 16 * 1024,
    Equations:  80,
}}
document, err := dsl.Parse(source, options)
```

| Field | Default | Counts |
| --- | ---: | --- |
| `InputBytes` | 65,536 | All input bytes, including comments and terminators. |
| `LineBytes` | 4,096 | Physical line bytes, excluding its terminator. |
| `Tokens` | 8,192 | Scanned tokens and newlines; a dimension is one token, a reference has name/dot/property tokens, and CRLF is one newline. |
| `Equations` | 256 | Equality separators reached by parsing, including in subsequently rejected lines. |
| `Diagnostics` | 32 | Returned diagnostics, including a limit failure. |

Spaces, comment text and EOF consume no token slots. Recovery skips the discarded
line suffix without tokenizing it; its newline still counts. Failed lines do not
refund work. When another syntax diagnostic would exceed the cap, the last slot
becomes a diagnostic-limit failure. Other work-limit failures keep their original
limit identity when occupying that slot. A limit diagnostic's `Limit` and
`Maximum` identify the field and its configured cap.

The defaults remain adjustable working hypotheses. Only authored adjacent
equalities consume the equation budget; generated CSS anchors and internal box
alignment do not. For HTML loading, set `template.LoadOptions.ConstraintLimits`
to apply these budgets independently to each block. Exceeding a work limit is
an error, not evidence that the page geometry is impossible.
