# Content for constrained frames

These inputs accompany the
[FC-00 contract](../../doc/FRAME-CONSTRAINTS-CONTRACT.md) and the
[template collections](../../template/testdata/constraints/README.md).

Load the content files with `content.Load` and inspect ownership with
`pagelayout.Plan`. The content syntax is already supported:

- [baseline.html](content/baseline.html) contains eight synthetic lines for the
  fixed-template regression.
- [anchors.html](content/anchors.html) introduces two notes in authored FIFO order.
- [transitive.html](content/transitive.html) has main own a note which owns a figure.

[expected.json](expected.json) separates the fixed-page baseline, source ownership,
numeric arrangement examples, loss comparisons and future exploration protocols.
Rectangles are `[x, y, width, height]` in CSS pixels. The allocation field excludes
the gap. Synthetic anchor coordinates are independent arithmetic examples; they
do not replace source coverage checks in real pagination.

The baseline uses the existing test backend: one ASCII byte is a 10px line.
The 60px main receiver selects `ABCDEF`, then resumes the exact continuation for
`GH`. Each page costs one fixture loss unit. The first page has no underfill;
the final page uses the existing main-tail exemption. No installed font is needed.

The scoring comparison holds geometry fixed. At carry weight 10, a full main
prefix with one deferred target costs 11, while the shorter prefix costs 12.
At weight 20 the shorter prefix wins, 12 versus 21. These are explicit test
weights, not new scoring defaults or calibration results.

Run the executable checks from the module root:

```sh
go test . -run '^TestFC00' -count=1
```

The current checks use actual content planning, scoring and fixed-template
pagination. Entries in `future_protocols` describe required outcomes for their
named implementation stage; FC-00 does not implement their exploration behavior.
Expected results are hand-authored and ordinary tests never rewrite them.
