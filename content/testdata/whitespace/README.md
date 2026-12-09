# Explicit-break inputs (WS-00)

These reviewed fixtures pin the source-backed LF contract in
`tytui/doc/WHITESPACE.md`, agreed on 2026-12-08. PRE-5 now admits normal/pre;
these original decoded-source and normal-mode controls remain unchanged.

`explicit-lines.html` supplies nine empty/blank/EOF cases, UTF-8 input, and two
adjacent controls from different inline nodes. Character references distinguish
decoded node bytes from HTML file bytes. `expected.json` records decoded text,
paragraph-relative control byte ranges, and normal-mode node-local source maps.
Identity, collapsed and omitted contributions are explicit. IDs name original DOM
elements, never box IDs. Tests never regenerate expectations.

Executable checks:

- `TestWhitespaceExplicitBreakInputs`: decoded sources and control locations.
- `TestWhitespaceNormalSourceMaps`: actual normal extraction and exact maps.
- `TestWhitespaceLoaderAdmitsPreOnly`: normal/pre admission, deferred-mode rejection,
  HTML pre hint and normal override.
- `TestPreSourceProcessingThroughAdmission`: independent PrepareInline expectations
  and public extraction, including HTML initial-newline/CRLF handling, fixed tab
  expansion, UTF-8 maps and inline run ownership.
- `TestPreAdmissionMixedScopesAndOwnerPermission`: normal/pre mixtures, highlighting,
  anonymous groups and nested/atomic owner policy.

Typography's `glyphing/paragraph/testdata/whitespace/explicit-breaks.json` records
assembled-line and continuation targets. Khipu exercises those targets through
both breakers and freezing; typography checks struts, bidi scopes, continuation
and retained real-font proofs. The pagelayout bridge's public pre tests also
cover source events on blank LF lines, continued isolates, changed-width fitting,
post-close rendering and separate allocation/text bounds. Other whitespace modes,
tab-size, authored overflow controls and generated `<br>` remain unsupported.
