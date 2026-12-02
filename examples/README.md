# Template collections

These files are template collections for `pgtmpl` and the `template` loaders.
Receiving frames are empty: content documents and their `flow-into` rules are
separate inputs. All frames are direct page children with `position:fixed`; dimensions
and insets are resolved against their containing page.

## Valid examples, from simple to more involved

| File | Templates | Demonstrates |
| --- | --- | --- |
| [01-minimal.html](01-minimal.html) | `note` | One small page and one `main` frame; inline styles and pixel dimensions. |
| [02-letterhead.html](02-letterhead.html) | `letter` | A4 dimensions in millimetres, three flow channels, and auto sizes resolved from opposing insets. |
| [03-magazine.html](03-magazine.html) | `magazine-opening`, `magazine-continuation` | Two page variants, an ordered two-column article chain, a separate notes frame, solid paint, padding and borders. |

Run from the module root:

```sh
go run ./pgtmpl load examples/01-minimal.html
go run ./pgtmpl load examples/02-letterhead.html
go run ./pgtmpl load examples/03-magazine.html
go run ./pgtmpl serve examples/03-magazine.html
```

Open the URL printed by `serve`. Flip between the magazine templates to see how
the same article channel receives a wide frame on one page and two narrower
frames on the next. This illustrates template geometry; it does not paginate or
flow article content. The notes frame also demonstrates the difference between
its content rectangle and its larger border rectangle. Toggle **Show frame
borders** to distinguish the viewer's diagnostic outlines from authored paint.

## Size frames to selected content

The [frame-relationship examples](constraints/README.md) put equations directly
in HTML head data blocks. Start with [main above notes](constraints/stacked.html),
then preview [two main receivers beside and below notes](constraints/main-notes.html):

```sh
go run ./pgtmpl serve examples/constraints/main-notes.html
go run ./pgtmpl serve examples/constraints/main-notes.html --css examples/constraints/notes-override.css
```

These collections load without a Go constraint loader. The override changes the
preferred notes height and moves the shared main/notes edge. The guide includes
syntax, reference and geometry error collections and their corrections.
For a larger geometry/preview example, try the [ten-frame editorial collection](constraints/editorial.html).
Its three main receivers and additional secondary channels are outside the
bounded content-height pagination profile.

The separate [Go-loader example](constraints/README.md#paginate-with-a-go-constraint-loader)
pairs `collection.html` with a content document and an application constraint
loader. Run its executable Go example to paginate and paint with explicit fonts;
it shows how selected page geometry can differ from catalog defaults. That
collection requires the programmatic loader; `pgtmpl` does not instantiate it.

## Override a collection without editing it

[`magazine-override.css`](magazine-override.css) customizes `03-magazine.html`:
white pages, gray headings with thinner borders, and a warmer notes frame with
more padding. Its notes content width shrinks from 192px to 184px while its outer
width stays 220px. The receiving rectangle reflects the added padding.

```sh
go run ./pgtmpl load examples/03-magazine.html --css examples/magazine-override.css
go run ./pgtmpl serve examples/03-magazine.html --css examples/magazine-override.css
```

The extra stylesheet follows the original styles in the ordinary CSS cascade.
These rules match the original specificity, so no `!important` is needed.
The HTML stays unchanged; omit `--css` to see the original. Paths to both files
are relative to the current working directory. The diagnostic frame outlines
remain independent: uncheck **Show frame borders** to inspect authored paint.

## Deliberately invalid examples

Names end in `_err.html`. Each file includes a comment explaining the defect
and its correction. These fail loading and produce no usable catalog.

| File | Expected diagnostic | Defect |
| --- | --- | --- |
| [nested-frame_err.html](nested-frame_err.html) | `structure/frame.content` | A template frame contains another DIV. |
| [percentage-width_err.html](percentage-width_err.html) | `profile/profile.value` | A percentage width is outside the supported CSS profile. |
| [overlapping-frames_err.html](overlapping-frames_err.html) | `geometry/geometry.overlap` | The second definition has overlapping frames; the entire collection is rejected, including the valid first definition. |

```sh
go run ./pgtmpl load examples/nested-frame_err.html
go run ./pgtmpl load examples/percentage-width_err.html
go run ./pgtmpl load examples/overlapping-frames_err.html
```

The CLI prints diagnostics to stdout and exits with status 1. `go run` additionally
prints its own `exit status 1` message to stderr. `serve` with any invalid example
reports errors and starts no server; `find` also validates before returning a
path. To try lookup, run `go run ./pgtmpl find examples/01-minimal.html`; the usual
user-configuration-directory search takes precedence over the local file.
