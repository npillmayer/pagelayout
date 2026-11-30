# Content-sized notes

Use [collection.html](collection.html) with the Go constraint loader in the
[complete example](../../frame_constraints_example_test.go). Load
[content.html](content.html) separately, prepare it with an explicit font backend,
and pass the two inputs to `pagelayout.NewPagination`.

The loader pins the receivers' horizontal geometry and sets three vertical
relationships: main starts at the page top, main ends at notes, and notes ends
at the page bottom. Only notes opts in to `data-frame-sizing="content-height"`.
Its top border is 2px; its content height is bounded between 12px and 100px.
The content's `data-flow-anchor` link activates the note when the link is placed.

Run from the module root, with the sibling font fixture available:

```sh
go test . -run '^ExampleNewPagination_constrainedFrames$' -v
```

The example selects `../opentype/testdata/fonts/GentiumPlus-R.ttf` explicitly and
checks its SHA-256. It does not discover installed fonts or fetch resources.
Applications supply their own font resources and keep them valid through painting.
The selected page has these receiving rectangles, in page-local CSS pixels:

| Receiver | Default y | Default height | Selected y | Selected height |
| --- | ---: | ---: | ---: | ---: |
| main | 0 | 124 | 0 | 148.70 |
| notes | 126 | 54 | 150.70 | 29.30 |

Values are printed to two decimal places. Notes' border occupies the 2px between
main and its content. `Template.Frames()` continues to return the defaults;
`Page.Frames()` and the paint callbacks carry the selected rectangles. The example
closes preparation before delivery and uses `paint/typography.WalkPage` to obtain
glyph ranges and their page origins. Replace its callbacks with your drawing or
export operations.

Supply the loader through `template.LoadOptions.Constraints`. A collection alone
does not encode these Go equations; `pgtmpl load` and `serve` cannot instantiate
an arbitrary application loader. Use the Go API for these inputs.

For two main columns, the loader also accepts a second `flow-from:main` receiver;
each ends at notes and consumes main material in source order at its fixed width.
It also accepts an optional marked `figures` receiver below notes. The
[root usage guide](../../README.md) describes the bounded content and receiver
profile, exact continuations, search outcomes and delivery errors.
