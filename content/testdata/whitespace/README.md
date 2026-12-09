# Explicit-break inputs (WS-00)

These are reviewed contract fixtures for the source-backed LF contract in
`tytui/doc/WHITESPACE.md`, agreed on 2026-12-08. They do **not** enable preserved
whitespace. `content.Load` still admits only `white-space: normal`.

`explicit-lines.html` supplies the nine agreed empty/blank/EOF cases, a UTF-8
case, and two adjacent controls from different inline nodes. The latter uses
character references to distinguish decoded node bytes from HTML file bytes.
`expected.json` records decoded text, paragraph-relative control byte ranges,
and today's normal-mode text and node-local source maps. Identity, collapsed
and omitted contributions are explicit, including two source nodes contributing
to the same collapsed space. IDs name original DOM elements, never box IDs.

Executable checks:

- `TestWhitespaceExplicitBreakInputs`: decoded sources and control locations.
- `TestWhitespaceNormalSourceMaps`: actual normal extraction and exact maps.
- `TestWhitespaceLoaderProfileRemainsClosed`: structured rejection of all five
  other modes, HTML `pre` default rejection, and an explicit normal override.

Assembled-line targets and continuation consumption are reviewed neutral data
in typography's `glyphing/paragraph/testdata/whitespace/explicit-breaks.json`.
Khipu's `TestExplicitBreakSourceBoundaries` independently pins source penalties
and scalar/byte endpoints. Khipu now also executes these neutral targets through both breakers, horizontal
freezing and knot-based checkpoints using `KTHardBreak`/`FrozenLine.HardBreak`.
TYPE-WS-01 now verifies typography struts, source metrics, bidi scopes, height
fitting and retained real-font proofs. The bridge tests private processed LF
inputs for CSS isolate continuation and blank-line margin-collapse facts. This
does not enable preserved whitespace in content. These source fixtures need no
fonts; preserved-mode admission and generated `<br>` remain later delivery gates. Tests never regenerate expectations.

PRE-1 adds `TestPreSourceProcessingBeforeAdmission` without changing these
fixtures. It sends decoded HTML text through `css-box-layout/text.PrepareInline`,
checking initial-newline handling, literal CRLF preprocessing, four-space tab
expansion, exact UTF-8 maps and inline run ownership. Public loading still rejects
`pre`; a normal override keeps its existing text. Content projection uses
`text.WhiteSpaceNormal` after the shared enum's move; normal extraction continues
through `NormalizeNormal`, now an entry into the same processing engine.
