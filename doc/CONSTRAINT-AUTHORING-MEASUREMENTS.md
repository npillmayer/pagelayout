# Constraint-authoring measurements

These measurements separate authored input, generated equations and loading
costs. The collections use the ordinary HTML loader and its default parser limits.
The numerical limits remain working hypotheses; none are changed by these results.

## Inputs and deterministic counts

Each input contains one definition and one declaration block:

| Case | Collection | Purpose |
| --- | --- | --- |
| Stacked | [stacked.html](../template/testdata/constraint-authoring/stacked.html) | One main receiver above content-height notes. |
| Main/notes | [main-notes.html](../template/testdata/constraint-authoring/main-notes.html) | A narrow upper main receiver beside notes and a full-width lower receiver. |
| Transitive | [declarative-transitive.html](../testdata/frame-constraints/declarative-transitive.html) | Two main receivers and two marked secondary receivers; the real-font proofs exercise notes-to-figures ownership. |
| Editorial | [editorial.html](../examples/constraints/editorial.html) | Ten frames with heading/deck, three main receivers, illustration/caption, notes and footer material. Loading/preview and explicit geometry resolution only; outside the bounded dynamic-pagination family. |

The [count manifest](../template/testdata/constraint-authoring/measurements.json)
pins these observations. File paths in that manifest are module-root-relative.
Ordinary tests check it without rewriting it. The editorial defaults also have
an independently specified rectangle table in the test.

| Case | Frames | HTML bytes | Block bytes | Longest line bytes | Tokens | Terms | Statements | Expanded equalities |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Stacked | 2 | 677 | 24 | 23 | 8 | 2 | 1 | 1 |
| Main/notes | 3 | 853 | 40 | 39 | 12 | 3 | 1 | 2 |
| Transitive | 4 | 1,088 | 68 | 39 | 21 | 5 | 2 | 3 |
| Editorial | 10 | 2,671 | 577 | 76 | 121 | 35 | 11 | 16 |

HTML bytes include the entire file. Parser limits apply to the **parsed block
text**, including indentation, comments and newlines, rather than the HTML file.
Longest-line bytes exclude the terminator. HTML parsing normalizes these inputs'
line endings to LF. Token counts include every newline; spaces, comments and EOF
do not count. A quantity has three tokens (name, dot, property); a dimension is
one token. A term is one operand in a flat sum. An equality chain is one statement
with an equality for each adjacent pair of sums.

Token counts are calculated from the owned syntax and newline count, then checked
against the real parser: the exact budget succeeds and one fewer token fails.
The same boundary check covers block bytes, line bytes and expanded equalities
where a positive smaller limit exists. A zero option selects the default, so a
one-equality block cannot be tested with a zero-equality budget.

| Case | Released vertical edges | Generated CSS anchors | Internal box-alignment equations | Authored + CSS + internal |
| --- | ---: | ---: | ---: | ---: |
| Stacked | 2 | 6 | 8 | 15 |
| Main/notes | 3 | 9 | 12 | 23 |
| Transitive | 5 | 11 | 16 | 30 |
| Editorial | 17 | 23 | 40 | 79 |

Released edges count unique syntactic mentions, before cancellation. Every frame
has four CSS border edges, so released edges plus retained anchors equals four
times the frame count. `boxeq.NewBox` contributes four corner-alignment equations
per frame. These counts describe construction submissions, not elimination work,
solver rank or default/runtime height equalities. Only authored adjacent
equalities consume the parser's equation budget.

The ten-frame page needs **11 statements / 16 equalities**, below the design
estimate of forty authored rules. Its CSS anchors provide the remaining fixed
geometry. No redundant equations are added to meet that estimate. Forty internal
alignment equations happen to arise from ten boxes; those are not authored rules.

## Benchmark method and environment

Recorded on **2026-12-02**, with Go **1.27.4**, `darwin/arm64`, Apple M1 and
8 GiB RAM. `-cpu=1` fixes GOMAXPROCS to one. CGO is enabled; GOGC, GOMEMLIMIT,
GOFLAGS and GODEBUG are unset. The runs use ordinary compiler settings without
race instrumentation, installed-font lookup or network access.

From the module root:

```sh
go test ./template -run '^TestCA07RepresentativeCounts$' -count=1
go test ./template -run '^$' -bench '^BenchmarkConstraintAuthoring$' -benchmem -benchtime=250ms -count=5 -cpu=1
```

The [benchmark source](../template/declaration_benchmark_test.go) reads fixtures
and prepares immutable source/style/geometry inputs outside the timed operations.
Each iteration owns fresh work and output. Phases have these boundaries:

- **Parse:** `dsl.Parse` on the block text with default limits, including result
  allocation. No HTML, CSS, binding or solver work.
- **Bind:** name/property/unit checking, numeric conversion, term binding and
  exception collection from the already parsed document and CSS preferences.
- **Compile:** binding **plus** frame-box allocation, CSS anchors, authored
  equalities and checked solver queries. Excludes parsing, CSS, snapshot/default
  completion and catalog publication.
- **Load:** `template.Load` on in-memory HTML, including HTML/CSS processing,
  parsing, compilation, snapshot/default resolution and publication. Excludes
  filesystem reads, HTTP preview rendering and content pagination.

Compile includes Bind; Load includes the other phases. The columns must not be
added together. Full-load time beyond compilation also includes snapshot and
default-geometry work; it cannot all be attributed to CSS.

## Observed time and allocation

Values are per-column medians of five samples. Time is microseconds per operation;
B/op is total allocated bytes per operation, **not retained memory or peak heap**.
Allocs/op counts allocation events. The [raw output](../template/testdata/constraint-authoring/benchmarks.txt)
preserves each sample and the Go benchmark environment header.

| Case | Phase | µs/op | B/op | allocs/op |
| --- | --- | ---: | ---: | ---: |
| Stacked | Parse | 0.892 | 1,421 | 14 |
| Stacked | Bind | 0.259 | 320 | 5 |
| Stacked | Compile | 153.248 | 85,532 | 2,063 |
| Stacked | Load | 1,490.654 | 3,822,684 | 11,417 |
| Main/notes | Parse | 1.309 | 2,176 | 19 |
| Main/notes | Bind | 0.347 | 448 | 6 |
| Main/notes | Compile | 280.498 | 152,447 | 3,592 |
| Main/notes | Load | 2,249.518 | 5,306,061 | 16,770 |
| Transitive | Parse | 2.196 | 3,544 | 30 |
| Transitive | Bind | 0.518 | 704 | 7 |
| Transitive | Compile | 436.928 | 232,947 | 5,280 |
| Transitive | Load | 3,111.339 | 7,399,179 | 23,959 |
| Editorial | Parse | 14.657 | 26,728 | 165 |
| Editorial | Bind | 12.200 | 10,104 | 411 |
| Editorial | Compile | 2,577.561 | 1,220,672 | 26,077 |
| Editorial | Load | 8,521.413 | 17,011,831 | 66,203 |

The editorial full-load samples range from 8.514 to 8.552 ms; its parsing samples
range from 14.615 to 14.915 µs. Parsing is about 0.17% of median full-load time in
this case. Solver construction and the remaining loading stages account for most
of the measured cost. The allocation volume makes those stages useful profiling
targets if loading becomes performance-sensitive, but these measurements do not
identify individual hot spots or justify a cache or ownership change.

These are local observations, not performance promises. No ordinary test asserts
wall-clock, allocation or benchmark thresholds. Machine load, toolchain changes
and fixture changes can alter results; rerun the documented command when comparing
them, and review count or fixture edits explicitly.

## Work-limit assessment

The largest block uses 0.88% of the 64 KiB input cap, its longest line uses 1.86%
of the 4 KiB line cap, its tokens use 1.48% of 8,192, and its 16 equalities use
6.25% of 256. All four valid inputs produce zero diagnostics, so they do not
calibrate the 32-diagnostic cap; existing invalid-input tests check that boundary.

The current caps comfortably admit these representative pages. Keep them unchanged
as working hypotheses. Four examples do not establish worst-case solver cost,
adversarial-input bounds or the needs of every page designer. In particular,
authored equality count alone does not capture dependency shape, generated
anchors or solver elimination cost. The ten-frame example establishes no new
receiver-count limit or broader content-height pagination profile.
