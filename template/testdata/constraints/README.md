# Frame-constraint contract inputs

Use these collections with a Go-authored constraint loader following the
[FC-00 contract](../../../doc/FRAME-CONSTRAINTS-CONTRACT.md). The contract is
adopted; the production loader option and bounds/sizing extension are not yet
available. `fixed.html` is usable with the current `template.Load` API. The other
files specify inputs for constrained loading, not currently supported CLI examples.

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
absence, diagnostic context and future resolver outcomes. Its `gate` names the
stage that implements each assertion.

Run the current fixture checks from the module root:

```sh
go test ./template -run '^TestFC00' -count=1
go test ./template -run '^TestFC02' -count=1
```

The test-only Go builder in
[frame_constraints_fixtures_test.go](../../frame_constraints_fixtures_test.go)
creates every box before adding horizontal anchors, outer vertical anchors and
the gap relationships. It uses `boxeq` directly, without a fixture expression
language. A private clone then receives an explicit notes border height.
The checks compare that solver result with the hand-authored rectangles; they
do not regenerate expectations or simulate the future public loader lifecycle.

Preferred geometry is checked through styling and fixed geometry resolution
without the current template profile gate. This test-only step verifies the
source/manifest agreement; it does not make the new declarations supported by
`Load`. Protocol reference checks likewise do not prove future API behavior.

The FC-02 checks exercise the private sizing profile and loading lifecycle with
these same inputs. They verify callback order and causes, source access, bounds
inspection, solver ownership, independent clones and release of borrowed loading
state. The FC-03/FC-04 gates still describe public loading and runtime outcomes
that are not yet enabled.
