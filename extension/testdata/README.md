# BOX-EXT-00 adapter acceptance expectations

Status: frozen expectations, 2026-12-11. No new runtime API is implemented by this
data. The [Content/Box contract](../../doc/EXTENSION_API.md#box-ext-00-contract) and
[cross-module roadmap](../../../css-box-layout/doc/Extension-Exec-Roadmap.md)
define ownership and the implementation packages.

`box-ext-00.json` complements the independent
[core geometry data](../../../css-box-layout/layout/testdata/extension/README.md).
From the css-box-layout checkout, run:

```sh
python3 layout/testdata/extension/verify.py --content-fixtures ../pagelayout/extension/testdata/box-ext-00.json
```

The checker validates selection outcome tables, linked root-spacing arithmetic,
simple per-owner text-bound cases and fake paragraph metrics. It calls no Go
library, requires no fonts and does not certify runtime ownership or fitting.

All dimensions are CSS pixels; rectangles are `[x,y,w,h]`. The text fixture uses
three indivisible 20px words separated by 5px spaces and 10px lines, greedy packing
with no hyphenation. Min/max widths are 20/70; widths 70 and 40 require one/three
lines. These metrics are a deterministic preparer specification, not real-font
expectations. Preparation occurs once; accepted output is immutable across trials.

| Data | Runtime evidence required later |
| --- | --- |
| Selection, native spacing and independent identities | BOX-EXT-03: adapt actual native outputs to Box without changing exact Rest/Progress or applying margins again |
| Copied payloads, duplicate coverage, service closure | BOX-EXT-03 and 05: source/paint retention, qualification and invalidation tests using public facade calls |
| Supplied text and preparation failure | BOX-EXT-04: injected preparation, generated origins, real retained-resource proof and atomic failure |
| Text overflow, source sizing and acceptance | BOX-EXT-03 and 06: preserve exact owner policy and native bounds; consume once only after accepted flow placement |

Today's `Selection.Fragment()==nil` corresponds to the future invalid Box cases.
Do not treat invalid, exhausted and visually empty Content as interchangeable.
Current native regression tests establish the existing Selection behavior; future
tests must execute these scenarios through the new Box result path before claiming
BOX-EXT-03–06 complete. Table repetition, penalties and spacer disposal are not
implemented or decided by this fixture set.
