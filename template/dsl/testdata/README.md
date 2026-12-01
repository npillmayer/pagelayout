# Constraint-language inputs

Use [syntax.json](syntax.json) as input and expected output for the flat constraint
language. Each `source` is the exact string passed to `Parse`, including tabs,
CR/LF sequences, comments and the presence or absence of a final newline. JSON
escapes keep those bytes visible without relying on an editor's newline settings.

`statements` contains ordered equality sides (`sums`), each containing ordered
terms. A term records its binary operation, kind, spelling and source span.
`value` is the unscaled quantity name or original literal. Scaled quantities also
record the coefficient spelling and whether it precedes or follows the quantity.
This is a fixture format, not a prescribed Go representation for `Document`.

Spans use half-open UTF-8 byte offsets and one-based line/byte-column positions.
CRLF advances one line. An empty span at EOF identifies missing input. Diagnostic
spans select the unexpected token or invalid semantic value; diagnostic prose is
explanatory and is not an exact-message assertion. A parsing failure has no
statements or equality count, including after recovery across valid later lines.

`parse: success` with a binding diagnostic means syntax is valid but `template`
must reject it. For these checks, `binding_frames` lists the available names.
Well-formed unknown properties and unit suffixes survive parsing so the parent
can report reference or dimension errors. The cases distinguish unsigned
mantissas from exponent signs, source-spelled zero from numeric underflow, and
the DSL's unit allowlist from the shared converter's wider acceptance.

Use [limits.json](limits.json) to construct boundary inputs as:

```go
source := prefix + strings.Repeat(repeat, count) + suffix
```

Each recipe has below/at/above measurements and outcomes. Set the named limit
to `limit` and keep other limits above that recipe's work so they cannot mask the
boundary under test. Recipes use small limits; the separate `defaults` object
pins the provisional production values. No large generated input is committed.

- Input bytes include comments and line terminators.
- Line bytes include comments and exclude the line terminator. CRLF is one
  terminator, not two lines.
- The token recipe has no newline: `a.top=0px` contributes five tokens
  (`a`, `.`, `top`, `=`, `0px`), and each `+0px` adds two. EOF is not counted.
- Equality work counts adjacent pairs, including chains. Generated CSS anchors
  and box-alignment equations do not count as authored equalities.
- Diagnostic work counts failing lines, with at most one syntax diagnostic per
  line. Exceeding the diagnostic cap reports a structured limit failure, respects
  the cap and returns no parsed document. It never indicates infeasibility.
- Zero option fields select defaults; negative fields fail configuration checking.

Run the input-integrity checks from the module root:

```sh
go test ./template -run '^TestCA00(SyntaxFixtureIntegrity|LimitRecipes)$' -count=1
```

These checks verify spans, retained spelling, flat shapes and recipe counts.
They do not parse the sources: the `template/dsl` parser is not implemented yet.
Parser tests should consume these reviewed expectations without generating their
expected results from `Parse` itself.
