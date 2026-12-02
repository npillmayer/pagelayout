# Constraint-authoring collections

Use these complete HTML collections with the
[constraint-authoring contract](../../../doc/CONSTRAINT-AUTHORING.md).
The embedded data blocks specify exceptions to resolved CSS geometry.
Reader and file loaders compile these blocks automatically; no Go loader is
needed unless a fixture specifically exercises a programmatic contribution.
For concise authoring instructions and runnable CLI examples, see the
[example collections](../../../examples/constraints/README.md).

| Inputs | Contract exercised |
| --- | --- |
| [main-notes.html](main-notes.html) | Two source-ordered main receivers share a movable boundary with one content-height notes receiver. |
| [stacked.html](stacked.html) | Main above notes; a selected notes height moves their common edge. |
| [alignment.html](alignment.html) | Two fixed receivers align at an explicitly anchored top. |
| [fixed.html](fixed.html), [unnamed.html](unnamed.html) | No declaration; unnamed frames and hyphenated template IDs remain valid. |
| [mixed.html](mixed.html) | Fixed, declarative and Go-authored templates in one collection, reusing a frame ID in separate namespaces. |
| [bottom-constant.html](bottom-constant.html), [bottom-reversed.html](bottom-reversed.html), [top-constant.html](top-constant.html) | A constant replaces the mentioned CSS anchor; equation sides are symmetric. |
| [height-anchored.html](height-anchored.html), [two-pass.html](two-pass.html) | Explicit positions after releasing both ends; mentions from later statements must be collected before adding any anchors. |
| [inset.html](inset.html) | CSS `bottom: 10px` on a 300px page anchors the border bottom at 290px, not at coordinate 10px. |
| [pinned-notes.html](pinned-notes.html) | A content-height marker alone releases no edge; a conflicting runtime height is rejected. |
| [height-position_err.html](height-position_err.html), [marked-height-position_err.html](marked-height-position_err.html) | A known height cannot locate a frame vertically, whether marked or unmarked. |
| [zero-mention_err.html](zero-mention_err.html), [cancelled-mention_err.html](cancelled-mention_err.html), [redundant-mention_err.html](redundant-mention_err.html) | Syntactic mentions release anchors even when algebra removes their contribution. |
| [conflicting-constants_err.html](conflicting-constants_err.html) | Two authored constants conflict after replacing the CSS default. |
| Other `*_err.html` inputs | Invalid syntax, binding, carrier, association or frame identity; missing systems; preflight and diagnostic ordering. |

Apply the additional stylesheets after the embedded CSS with normal cascade rules:

- [notes-height.css](notes-height.css) changes the preferred shared boundary.
- [horizontal.css](horizontal.css) consistently changes the fixed horizontal
  arrangement while retaining the same equations.
- [constant-preference.css](constant-preference.css) changes a released CSS bottom
  without overriding the authored constant.
- [unmentioned.css](unmentioned.css) changes an unmentioned frame through CSS.
- [overlap_err.css](overlap_err.css) and [outside_err.css](outside_err.css) produce
  invalid final geometry; equations do not repair horizontal positions.

## Expected results

[geometry.json](geometry.json) records CSS preferences, content-height markers,
released edges, retained CSS anchors, equation counts and loading/runtime results.
Frame arrays follow HTML source order. Rectangles are `[x, y, width, height]` in
CSS pixels; these inputs have no padding or borders, so border and content
rectangles coincide. `declaration` pins the exact block text corresponding to
each independently written Go reference program. `cause`, when present, records
the underlying geometry diagnostic beneath the loading error.

The main/notes example has two authored equalities, nine generated CSS anchors
and twelve internal alignment equations. Its fixed top is 10px and lower bottom
is 500px. For notes height `h`, the shared boundary is `10+h`, Main1 height is
`h`, and Main2 height is `490-h`. Thus 100/190/250px notes yield boundaries
110/200/260px. An empty selection uses the 190px preference; 490px rejects the
zero-height Main2. The 210px CSS override yields boundary 220px and Main2 height
280px. These expectations are elementary geometric calculations, not captured
solver output.

For `frameA` at CSS top 10px/bottom 200px, replacing bottom with 220px yields
height 210px; replacing top with 20px yields height 180px. Releasing both edges
and fixing only height leaves translation unresolved. No old CSS position may
be restored to repair it. Unmentioned `frameB` remains at its CSS rectangle.

[protocol.json](protocol.json) specifies public-loader outcomes, diagnostic
codes/source identities and exact callback traces. `none` means no Go loader;
`nil-session` and `nil-result` exercise the two abstention points. `complete`
contributes a complete Go system. On `fixed.html` it places frameA at
`[0,20,100,50]`, deliberately differing from CSS, and leaves frameB fixed.
`selective` abstains for the first two definitions in `mixed.html` and contributes
that geometry for `programmatic-page`. The error modes return a sentinel at the
named callback; `session-and-error` and `result-and-error` return both a value
and the error. No error permits fallback or later callbacks.

Carrier errors reuse the collection head/body categories; an unknown association
uses `constraints.dsl.reference`, an invalid frame ID uses `element.id-invalid`,
and competing equation sources use `constraints.system`. Contradictory authored
equations retain `polyn.ErrInconsistentEquation`; a failing submission does not
identify the sole cause of a contradiction. Paths name nodes in repaired HTML.
Head-block template identity comes from `data-template`, never ancestor inference.
Block-relative diagnostics use the standalone DSL span conventions.

## Checking the fixtures

From the module root:

```sh
go test ./template -run '^TestCA00' -count=1
go test ./template -run '^TestCA02' -count=1
go test ./template -run '^TestCA03' -count=1
go test ./template -run '^TestCA04' -count=1
go test ./template -run '^TestCA06' -count=1
```

The checks validate manifests, byte spans, HTML source paths and referenced files.
Geometry checks remove blocks from a private test copy and supply explicit Go
equations to the existing loader. This exercises real CSS preferences, normal
stylesheet overrides, default completion, immutable catalogs and runtime height
resolution against hand-authored rectangles. The test builder does not parse DSL
text or infer released anchors. Its anchor lists are supplied by the manifest.

The source-discovery checks execute carrier/association and syntax-location
expectations from `protocol.json`, including raw-text repair, block ordering and
restricted frame IDs. They verify diagnostic copying/wrapping and that blocks
remain outside active styling.

Compiler checks parse the declarations and compare released edges and ordered
CSS anchors with `geometry.json`. They pass the compiled systems through the
existing snapshot/default/runtime geometry stages and compare the results with
both the manifest rectangles and the independent Go reference systems. These
checks include unresolved positions, numeric and construction failures. Public
loading tests execute the protocol traces and geometry tables through ordinary
reader/file APIs, including options, source locations, close errors and immutable
publication. The standalone parser executes the
[DSL fixtures](../../dsl/testdata/README.md) in its own package tests. Do not
regenerate expectations from production output.

The isolation/lifetime checks retain catalogs across distinct source documents,
stylesheets, parser budgets and failed reloads, then interleave independent
height queries. They watch parsed slices, block-text storage, DOM/source objects
and construction solvers at private loading boundaries. Published catalogs retain
a private cloned equation system instead of loading workspace; detached geometry
releases that base as well.
The [pagination fixtures](../../../testdata/frame-constraints/README.md#declarative-pagination-collections)
add real-font, border/content-geometry, transitive activation and search comparisons.

## Representative measurements

[measurements.json](measurements.json) records module-root-relative collection
paths and reviewed byte, token, term, statement, equality and frame-edge counts.
It covers the small stack, two-main/notes collection, transitive pagination
collection and ten-frame editorial preview. All inputs load with default limits.

```sh
go test ./template -run '^TestCA07RepresentativeCounts$' -count=1
go test ./template -run '^$' -bench '^BenchmarkConstraintAuthoring$' -benchmem -benchtime=250ms -count=5 -cpu=1
```

Run from the module root. Tests check exact parser budgets and editorial default
rectangles without rewriting the manifest. [benchmarks.txt](benchmarks.txt)
contains the recorded raw observations; the [measurement report](../../../doc/CONSTRAINT-AUTHORING-MEASUREMENTS.md)
specifies the environment, phase boundaries and median results. Benchmark time
and allocations are observations, not ordinary-test thresholds. Numerical work
caps remain unchanged working hypotheses.
