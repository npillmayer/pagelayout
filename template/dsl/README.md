# Parsing frame equations

Use `dsl.Parse` to inspect a block of linear-equation text. It returns an owned
document of ordered statements, sums and terms, retaining literal spelling and
source locations.

To load an HTML collection, use the [template package](../README.md#supply-frame-relationships)
instead. Its ordinary loaders discover embedded blocks, parse them, bind frame
IDs, resolve CSS anchors and validate default geometry. You do not need to call
`dsl.Parse` yourself or pass its output to an HTML loader.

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

A chain has one equality for each adjacent pair of sums. A sum has ordered
terms with `Operator` set to `dsl.Add` or `dsl.Subtract`. Its first term uses
`Add` without an operator span. The term's `Kind` selects `Quantity` or `Literal`.
For scaled quantities, `Coefficient` is nonnil and `CoefficientFirst` distinguishes
`2 * notes.height` from `notes.height * 2`. `ScaleSpan` identifies the star.

Each line contains one complete equality or chain. The syntax accepts flat
addition/subtraction, literal coefficients on either side of one quantity,
unsigned dimensions, and unitless zero. For example:

```text
main1.height = 2 * notes.height
main2.top = main1.bottom + 5mm
frameA.top = @page.bottom - .5 * frameB.height
```

These are syntax examples; parsing does not establish a complete geometry system.
There are no parentheses, unary operators, division, implicit multiplication or
products of quantities. Express a negative first term as `0px - frameA.top`.
Frame names use ASCII letters followed by optional digits; `@page` is a distinct
namespace. A numeric unit must be adjacent to its number. Exponent signs belong
to the number, so `1e-2mm` is a single dimension.

Use `dsl.ValidFrameID(name)` to check a frame ID's spelling without parsing an
equation. It accepts nonempty names matching `^[A-Za-z]+[0-9]*$`; it does not
check whether a frame exists in your collection.

Blank lines and `#` comments are accepted. LF, CR and CRLF end a statement;
CRLF advances one line. EOF can end the final statement without a newline.
Comments may contain UTF-8; invalid encoding is rejected even inside comments.

For a larger block to inspect, use the eleven statements in the
[editorial collection](../../examples/constraints/editorial.html). Supply the
script's text to `Parse`, rather than the enclosing HTML. For full collection
validation, use the parent package's ordinary loader.

## Checking semantic values

A successful parse checks syntax only. Bind quantity names to your frames, check
allowed properties and units, and validate numeric ranges before constructing
equations. Unknown property names and alphabetic unit suffixes are retained so
the caller can issue precise semantic diagnostics. Number strings are not
converted to floating point, rounded or algebraically simplified.

`Literal` exposes separate `Number`, `Unit` and spans for both. `Quantity`
exposes the name, property and separator spans. All spans are half-open byte
ranges relative to the exact input string; lines and UTF-8-byte columns are
one-based. The first term's operator and an absent unit/coefficient have zero
spans. Whitespace around a quantity's dot or multiplication star remains covered
by the enclosing span.

Results own their slices and coefficient values. Independent calls share no
mutable result or work counters. Retained strings copy the relevant spellings;
the result does not retain the complete source. Keep the input yourself if you
want to slice it using the returned spans.

## Reporting errors

Every failure returns a nil document and a `*dsl.Error`. Use `errors.Is` for
`dsl.ErrSyntax`, `dsl.ErrLimit` or `dsl.ErrOptions`, and `errors.As` to inspect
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
the next newline. Any error discards the entire document. A work limit stops
parsing immediately. Diagnostic slices and unwrapped children are independent
copies; errors do not retain input text. Locations refer to the supplied text,
which may already have undergone HTML parsing or other preprocessing.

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
