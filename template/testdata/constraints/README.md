# Frame-constraint contract inputs

Use these collections with a Go-authored `template.ConstraintLoader`, following
the [constraint contract](../../../doc/FRAME-CONSTRAINTS-CONTRACT.md). Public
loading and sizing inspection are supported. `fixed.html` needs no loader;
`stacked.html`, `anchored.html` and `edges.html` require the authored equations.
The CLI does not supply a Go loader. `Template.ResolveHeights` resolves explicit
occupied-height requirements independently of content preparation and pagination.

All geometry is in CSS pixels. Frame IDs follow source order: main is 1 and notes
is 2 in the two-frame collections. Rectangles in JSON are `[x, y, width, height]`.

| Input | Intended use |
| --- | --- |
| [fixed.html](fixed.html) | Unchanged 60/40 main/notes catalog and pagination baseline. |
| [stacked.html](stacked.html) | Preferred 80/40 heights overlap; the equations resolve a 60/40 default within 100. |
| [anchored.html](anchored.html) | Fixed top/bottom and 5px gap; selected notes can release space to main. |
| [edges.html](edges.html) | Translate 20px content plus 6px vertical edges into a 26px border box. |
| [unresolved_err.html](unresolved_err.html) | Two main heights without an authored distribution relationship. |
| [directive_err.html](directive_err.html) | Invalid content-height directive on main. |
| [bounds_err.html](bounds_err.html) | Contradictory receiving-height limits. |
| [audit_err.css](audit_err.css) | Unsupported bound in a losing, nonmatching declaration. |

[geometry.json](geometry.json) records independent numeric expectations and
optional candidate bounds. Per-case bounds supplement the source inputs for
numeric resolver tests. [numeric.json](numeric.json) pins required heights and
published float32 bits. [protocol.json](protocol.json) specifies callback order,
absence, diagnostic context and runtime resolver outcomes. Its `gate` names the
stage that implements each assertion.

Run the current fixture checks from the module root:

```sh
go test ./template -run '^TestFC00' -count=1
go test ./template -run '^TestFC0[234]' -count=1
go test ./template -run '^Example(ConstraintLoader|Template_ResolveHeights)' -v
```

The test-only Go builder in
[frame_constraints_fixtures_test.go](../../frame_constraints_fixtures_test.go)
creates every box before adding horizontal anchors, outer vertical anchors and
the gap relationships. It uses `boxeq` directly, without a fixture expression
language. A private clone then receives an explicit notes border height.
The checks compare that solver result with the hand-authored rectangles.
Preferred geometry is independently checked through styling and fixed resolution
against the same manifest; these reference checks do not use the public loader.

The lifecycle tests verify callback order and causes, source access, bounds
inspection, solver ownership, independent clones and release of borrowed state.
The FC-03 tests exercise the protocol/default entries through public loading,
including additional sheets, fixed horizontal coordinates, source-ordered coupled
heights and the updated implied-height query. Wrapper tests cover selected paths,
closure and failure without discovery fallback. Catalog lifetime and concurrent
clone checks verify that loading retains neither source nor caller-owned systems.

The FC-04 tests execute the runtime protocol entries and every non-default
geometry expectation through `ResolveHeights`. They check numeric undershoot and
collapse, finite excess, exact fit, zero selections, bounds/edges, conflicts,
malformed requests, cancellation and fixed-width certification. Independent
concurrent trials preserve the base/default, and result/rejection lifetime proofs
show that detached output retains no template or solver.
