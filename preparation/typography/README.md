# typography preparation

Prepare loaded content with selected fonts, measure intrinsic widths, lay out
whole subtrees, or fit resumable fragments into finite-height frames. Use an
import alias to distinguish this package from font and paragraph packages:

```go
import prep "github.com/npillmayer/pagelayout/preparation/typography"
```

## Supplied paragraphs

The same backend accepts `content.PrepareText(content.TextRequest, backend)`.
The neutral request supplies a string, one resolved `textstyle.Style` and a
`GeneratedOrigin`; content performs shared whitespace processing before this
adapter receives ordinary `GroupInput`. Existing itemization, explicit font
selection, bidi handling, paragraph preparation and unit conversions are reused.
No alternate compiler, DOM construction or font discovery is involved.

Generated groups and `FragmentSource.Generated` retain origin; mapped `Range`
addresses supplied bytes and `Source` remains absent. Located backend errors
preserve this distinction. Frozen output borrows fonts but retains no execution
session or source tree. Normal/pre whitespace and normal line height match the
source path; manual hyphenation still needs an explicit-marker hyphenator and may
prepare alternatives lazily. Merely composing or painting finished Boxes does
not prepare or shape again.

The [text service example](../../extension/README.md#prepare-supplied-text) exposes
this path as reusable Content. `text_test.go` compares source and supplied text
with pinned Gentium/Hebrew fixtures; the
[retained proof](../../extension/testdata/proof/README.md#supplied-text-proof)
checks mixed assembly and painting after closure.

For an existing mixed-style paragraph, [`PrepareGroup`](../../extension/README.md#prepare-an-existing-paragraph)
uses the same backend with the original style and paint spans. The
[supplied group proof](../../extension/testdata/proof/README.md#supplied-group-proof)
compares it with the original HTML paragraph and independently authored
`styled.Text` using pinned regular and bold faces. All three share the same
line breaks and paint, including after a change in receiver width.
The test reads the regular face from the sibling `opentype` checkout and
the bold face from `tytui/demo/testdata/tables/fonts`.

## Author a paragraph with styled.Text

Use `prep.GroupFromStyledText` to construct a fresh `content.GroupInput`
without a document, font or session. Start with
[`typestyle.Initial()`](../../../typography/style/README.md) and copy the
style for each variation. This example uses `cords/styled` and imports
`typography/style` as `typestyle`.

```go
regular := typestyle.Initial()
regular.Family = "Gentium Plus"
bold := regular
bold.Weight = 700

b := styled.NewTextBuilder()
if err := b.AppendString("The next stop is ", regular); err != nil {
    return err
}
if err := b.AppendString("Zürich", bold); err != nil {
    return err
}
input, err := prep.GroupFromStyledText(prep.StyledTextRequest{
    Text: b.Text(), Owner: regular,
    Origin: content.GeneratedOrigin{Name: "announcement"},
})
if err != nil {
    return err
}
paragraph, err := textService.PrepareGroup(ctx, input)
```

The last line uses a [configured text service](../../extension/README.md#prepare-supplied-text).
Inside a producer callback, use `return r.Services.PrepareGroup(input)`.
For direct backend access use [`content.PrepareGroup(input, backend)`](../../content/README.md#prepare-one-supplied-paragraph).

The owner supplies paragraph defaults, including for empty text. Every
nonempty run needs a concrete `typestyle.Style` value. Pointers, missing
styles and other style types fail even on whitespace that will disappear.
Choose one direction and one whitespace mode (`normal` or `pre`) for the
paragraph. Use normal bidi handling and resolved colors. The adapter sets
normal line height and disables hyphenation. Markup and placeholders remain
literal text.

Run positions and `content.PreparationError.Range` refer to the original
UTF-8 bytes. The processed text and paint ranges reflect whitespace changes
across runs. See the [executable example](styled_text_example_test.go)
for a space collapsed across a weight change.

## Prepare once and lay out at two widths

The following program accepts a font-file path. It uses the OpenType adapter to
load that font and supply fresh shaping streams. Save it as `preview.go` in an
application using this module, then run `go run preview.go /path/to/font.ttf`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: preview /path/to/font.ttf")
	}
	if err := run(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func run(fontPath string) error {
	services := glyphot.Services{}
	face, err := services.Load(context.Background(), fontPath, nil)
	if err != nil {
		return err
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: face.Resource.ID(),
		Size:    15 * dimen.BP,
		Faces:   []glyphing.FaceEntry{face},
	}, services)
	if err != nil {
		return err
	}
	backend, err := prep.New(prep.Config{
		Resolver: mapper,
		NewShaper: func() (contracts.StreamingShaper, error) {
			return glyphot.NewStream(32)
		},
	})
	if err != nil {
		return err
	}
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none">
      <section style="flow-into:main">Before
        <span style="display:inline-block;font-size:12px">Wide
          <span style="display:inline-block">Inner.</span>
        </span> after.</section>
    </body>`), content.LoadOptions{SourceName: "article.html"})
	if err != nil {
		return err
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		return err
	}
	defer session.Close()

	root, ok := doc.Bank().First("main")
	if !ok {
		return fmt.Errorf("missing main branch")
	}
	bounds, err := prep.MeasureIntrinsic(prepared, session, root, layout.ResolveContext{})
	if err != nil {
		return err
	}
	fmt.Printf("intrinsic border widths: %g..%g CSS px\n", bounds.MinContent, bounds.MaxContent)

	narrow, err := prep.Layout(prepared, session, root,
		prep.LayoutRequest{Width: 120, Breaker: paragraph.FirstFit})
	if err != nil {
		return err
	}
	wide, err := prep.Layout(prepared, session, root,
		prep.LayoutRequest{Width: 240, Breaker: paragraph.FirstFit})
	if err != nil {
		return err
	}
	fmt.Println("content widths:", narrow.Geometry()[root].Content.W, wide.Geometry()[root].Content.W)

	if err := session.Close(); err != nil {
		return err
	}
	group, ok := narrow.Group(narrow.Groups()[0].Group)
	fmt.Println("paragraph retained after Close:", ok && len(group.Paragraph.VList.Lines()) > 0)
	return nil
}
```

The two content widths are 120 and 240 CSS pixels. Intrinsic bounds and line
breaks depend on the supplied font. Both results remain usable after closing
the session. The [two-width SVG](testdata/two-widths.svg) illustrates the same
nested inline-block content with Gentium Plus.

## Select services and text policy

`New(Config)` requires a `Resolver` and a `NewShaper` factory. A
`glyphing.StyleMapper` supplies the resolver; its selected faces determine
which fonts are available. Each factory call must return a fresh, exclusively
owned stream. A failing factory must clean up its own resources and return no
stream. No fonts are discovered or downloaded by this package.

Use `Config.Hyphenator` to supply a manual-marker service when the source uses
`hyphens:manual`. This is the default source policy, so the example explicitly
sets `hyphens:none` to run without a hyphenator.

| Source policy | Preparation behavior |
| --- | --- |
| Uniform `none` | No hyphenator required; authored soft-hyphen bytes remain in the source mapping. |
| Uniform `manual` | Requires an explicit U+00AD-marker hyphenator, even when the group has no marker. |
| Mixed policies in one group, or `auto` | Rejected with `khipu.ErrUnsupportedPolicy`. |

Policy and service validation covers the whole document before preparation
resolves fonts or shapes text. Empty and object-only groups use their owner's policy; processed
text spans supply policy for other groups. Whitespace supports normal/pre; normal
line-height is required. Bidi isolates are supported except for coincident
nested openings or closings at the same processed-text offset. The adapter closes
and reopens external isolates at Unicode bidi-class-B boundaries without inserting
source characters. Continuation that creates coincident nested events is rejected
in preflight as well. Effective pre preserves source LF through the public loader. Markup is evaluated during paragraph construction and is not retained.

The document, its registers and its `content.Box` handles remain unchanged by
preparation. All groups are prepared, including residual content, empty groups
and inline-block interiors. Changing a layout width reuses this preparation.
Changing source styles or selected fonts requires a new preparation.

## Physical conversion policy

The bridge delegates CSS-pixel and big-point conversion into DU to
[`khipu/dimen`](../../../khipu/dimen/ReadMe.md#checked-physical-conversions).
Property rules remain here: fonts must be positive, sizes nonnegative and
margins may be signed. Source font sizes convert from DOM DU through big points.

| Boundary | DU rounding |
| --- | --- |
| Physical atomics, markers and margins; source font sizes | `Nearest` |
| Complete `Layout` paragraph receiving width | `Nearest`, retaining diagnostic overfull output |
| Finite `Fit` paragraph receiving width | `Floor` |
| Intrinsic atomic bounds, pending-marker minima and first-line minima | `Ceil` |

Height limits and retained placements stay fractional big points. Existing
float32 CSS coordinate summaries use nearest conversion; horizontal bounds use
outward conversion. They do not pass through integer DU just for publication.
Conversion failures retain `dimen.ErrConversion` alongside the bridge error
category, stage and source location. [Integration regressions](conversion_test.go)
check the layout/fit distinction, error causes, retry and frozen lifetime.

## Measure intrinsic widths

`MeasureIntrinsic(prepared, session, root, context)` returns `MinContent` and
`MaxContent` border-box widths in CSS pixels. They include the root's padding
and borders but exclude its own margins. The root must be a covered block
container from the prepared document.

Incoming atomic border-box bounds round outward to DU before paragraph
measurement; nearest conversion could otherwise erase a conservative CSS bound
after fractional edges were added. Signed margins keep checked nearest primitive
conversion and are added once. Realized atomic sizes and coordinates also retain
their existing physical conversion. CSS core owns edge aggregation and auto-width
reconstruction; no marker-specific padding adjustment belongs in this adapter.
Returned paragraph bounds round outward to CSS float32 as well. Repeated
aggregation can conservatively widen a bound; it is not an exact frozen advance.
Use `Fit` to check physical enclosure and height: signed margins, outside markers
or overflowing descendants of an explicitly sized box can still prevent a fit.

Use `layout.ResolveContext{ContainingBlock: layout.Rect{W: 600}}` when root
percentage lengths need a containing width. This context resolves constraints;
it is not a line-breaking width. Dependencies on an unknown auto width can
produce errors. Inline-block widths must be auto or fixed pixel values.

Measurement produces no final height or geometry. Manual hyphenation supports
bounded explicit alternatives; multiple eligible splits in one textbox can
return an unsupported-policy error. Such a failure leaves the preparation
usable. Manual alternatives can be shaped lazily during measurement or layout,
so reuse does not guarantee zero later service calls.

`FittingAdapter()` also supports `extension.LayoutService.Intrinsic` and
`content.Fitter.MeasureIntrinsic` for exact whole/continued block and paragraph
scopes. The adapter forwards its retained paragraph checkpoint through
`paragraph.MeasureRequest.Prefix`. Consumed atomic occurrences are excluded;
remaining ranges include their margins once. Measurement uses no final layout,
atomic heights or vertical metrics. Empty and silent discretionary carry remain
part of the suffix's trimming state. Existing unsupported-policy and percentage
limits apply without changing input or earlier output.

## Lay out and inspect results

Call `Layout` with `LayoutRequest{Width: width, Breaker: paragraph.FirstFit}`.
Width is a finite, nonnegative containing-block width in CSS pixels; source CSS
still controls each box's used width. `FirstFit` must be selected explicitly.
Other breakers are unsupported. Zero width and overfull lines may produce valid
results; a successful result does not prove that it fits a frame.

`Layout` returns a whole subtree without a height limit. It does not select
pages, create within-box continuations or advance a register bank. Keep multiple
results to compare widths; discard a candidate by dropping its result.
A failed call returns nil and leaves earlier results unchanged.

| Result accessor | Use |
| --- | --- |
| `Root()` | Identify the laid-out source box. |
| `Geometry()` | Obtain copied CSS geometry keyed by qualified `content.Box` handles. |
| `Groups()` | List laid-out groups in normalized preorder. |
| `Group(box)` | Obtain copied source/paint input and a frozen paragraph result for a group. |

Geometry coordinates use CSS pixels. A geometry record's `RelativeTo` identifies
its coordinate origin by BoxID within the result root's tree. Paragraph VList
coordinates and atomic placements use big points relative to the owner's content
origin; 1 CSS pixel equals 0.75 big points. Account for these units and origins
when drawing. Do not stack already positioned lines or atomic interiors again.

## Fit frames and resume

Create a reusable `content.Fitter` after preparation, then call `Fit` with an
explicit `paragraph.FirstFit` breaker. Both `hyphens:none` and supported
`hyphens:manual` use the same API. Width and height are CSS pixels.

```go
fitter, err := content.NewFitter(prepared, session, root)
if err != nil {
    return err
}
choices, err := prep.Fit(ctx, prepared, session, fitter, prep.FitRequest{
    FitRequest: content.FitRequest{Width: 240, Height: 300},
    Breaker: paragraph.FirstFit,
})
if err != nil {
    return err
}
if len(choices) == 0 {
    return nil // ordinary non-fit; retry other receiving dimensions
}
selected := choices[0]
fragment := selected.Fragment()
if !selected.Complete() {
    choices, err = prep.Fit(ctx, prepared, session, fitter, prep.FitRequest{
        FitRequest: content.FitRequest{
            Width: 180, Height: 300, Continuation: selected.Continuation(),
        },
        Breaker: paragraph.FirstFit,
    })
    if err != nil {
        return err
    }
}
_ = fragment // retain or render the selected prefix
```

For complete exact-scope layout, set `content.FitRequest.Complete: true` and
leave height and finite fitting options zero. `FittingAdapter()` supports this
through `extension.LayoutService.Layout` as well. The adapter starts a trial from
the exact checkpoint, assembles its available suffix, and derives the completion
height from those actual line bounds. It uses no guessed height ceiling or
repeated breaking trials. Overfull lines remain inspectable; finite `Fill`
continues to reject physical overflow. Empty groups can complete at zero height.

See [the executable two-receiver example](fit_example_test.go). The candidate
set contains supported whole-line/block prefixes in deterministic order.
`Progress`, `Complete`, `StopReached`, and `End` describe each alternative;
`Continuation` is its exact resumable remainder. Keep the same fitter and
preparation/session pair. `content.FitRequest.Stop` accepts a qualified structural
boundary, and `MaxSteps` supplies a local work cap. Interrupted or failed fits
return nil; an empty successful set means no fit. No bank advances automatically.

Retain `selected.Fragment()` for rendering without checkpoints or execution
handles. Its `Groups()` returns occurrence IDs; `Group(id)` gives a
`FragmentGroup` with copied source/paint input, frozen `Paragraph`, logical prefix
`Info`, original-source `Coverage`, and source `Events`. Two pieces of one source
group have different IDs. Use `Input.Group` to relate them to the original group.
Atomic interiors have separate group occurrences and matching retained geometry.

Group `X`/`Y` are receiver-relative CSS pixels; frozen paragraph coordinates are
local big points. Box `Geometry()` uses parent-content `RelativeTo` coordinates.
Use `UsedValues()` and `Containers()` for the actual retained borders, padding
and paint. Feed each frozen paragraph to typography's `render.BuildFragmentProof`
with its input text/paint; drawing atomic interiors and applying receiver transforms
remain application responsibilities.

Coverage retains whole shaping clusters and manual replacement source partitions,
including when one cluster overlaps several original nodes. `FragmentSource.Range`
addresses decoded source text, while `Start`/`End` address processed group bytes.
Generated replacement characters do not imply per-character source mappings.
Event associations follow logical coverage and empty-anchor affinity, never bidi
visual order. A group's continuation prevents replay of its reported events.
Use root pagination to apply those events to channel activation and forced
breaks; event records do not add text to the paragraph.

Receiver dimensions and unit-conversion limits are checked during fitting.
Consumed atomic interiors remain unchanged across narrower/wider suffixes.
Discard alternatives by dropping their handles; frozen bundles remain usable
after `session.Close()` while their borrowed font resources stay valid.

For complete pages, pass `Fitter: prep.FittingAdapter()` to
`pagelayout.NewPagination` with the same preparation and session. The adapter
selects FirstFit and retains the source none/manual policy. Page scoring and
owning-anchor activation use the resulting paragraph facts. Iterate each returned
page frame's `Fragments()` and call `prep.InspectFragment(fragment)` to recover the same typed `Fragment`
described above. Several branches can occupy one frame; their paragraph origins
already include their placement within it.
Inspection needs no live session or backend and performs no layout or shaping.

## Manage lifetime and errors

Keep each `PreparedSnapshot` with its matching `PreparationSession`, and use
boxes from the covered source document. The session must remain open for
measurement, layout and fitting. Serialize all operations sharing a session or
borrowed font/shaper/hyphenator services, including preparation and `Close`; separate
sessions do not make shared services safe for concurrent use.

Close the session when no more measurement, layout or fitting is needed. `Close` is
idempotent and releases owned execution state without closing borrowed services.
Frozen output and copied metadata remain usable afterward. Keep selected font
resources valid for as long as retained output needs their metrics or outlines.
Immutable metadata can be inspected concurrently.

Preparation failure returns no partial snapshot/session. Later measurement, layout or
fitting failures preserve the preparation for another request. Use `errors.As`
with `*content.PreparationError` to inspect stage, qualified group/owner and
source/range information when available. `errors.Is` and `errors.As` also reach
underlying font, policy, shaping and cleanup errors.

## Outside marker line constraints

The content adapter supplies `FirstLineMinimum` for a selected outside marker's
target paragraph. This bridge converts minima outward to DU (ceil after checked
CSS-pixel scaling), passes `paragraph.LayoutRequest.FirstLine`, and reports
`Top/Baseline/Bottom` from the assembled VList or selected Fragment. Active targets
cannot collapse margins. Empty targets retain a glyph-free owner-strut line;
nonempty targets keep their existing shaping, advances and break positions.

Core chooses the target, consumes the occurrence once and removes the requirement
on continuation. Typography checkpoints retain the accepted first-line geometry;
changed-width suffixes do not repeat it. No marker text, paint or bullet font
enters paragraph preparation. `Result.Markers()` delegates copied retained
records for whole layout; fitted fragments retain their selected records through
content. Tests in [marker_test.go](marker_test.go) cover real fonts, mixed bidi,
empty targets, signed margins, fallback barriers, atomic interiors, continuation,
physical overflow, source-scope extraction and painting after session closure.

## Inside generated markers

`GroupInput.Markers` maps to one copied `paragraph.Input.Leading` with generated
ID 1, separately qualified back to the core occurrence. The source item's fixed
metric width, height, baseline and gap are converted once per primitive into DU.
No bullet, space or U+FFFC is inserted; color and ink stay in retained content
records. All later pending metric requests must match the preparation snapshot.

Khipu measures and breaks that same material. A marker-only prefix advances
`ParagraphPosition.Step` with `Offset=0`; opaque checkpoints also retain the
accepted marker IDs. Suffix measurement/fitting cross-check pending and consumed
IDs, excluding the advance after consumption. Generated placements come from the
selected VList/Fragment. Intrinsic and layout width summaries round outward to
representable CSS values; fitting quantizes receiving widths inward. Coordinates
and physical marker primitives retain their existing conversion.

For a pending leading marker, both intrinsic bounds also contain its retained
CSS width-plus-gap. This minimum rounds outward to DU before publication, so
subsequent auto-width atomic conversion cannot erase it. Khipu already includes
the advance: the adapter takes the maximum of these bounds, never adds it twice.
Consumed markers impose no suffix minimum. Core remains the placement/consumption
validator; actual overflow is neither clamped nor admitted by a tolerance.

Inside markers paint at the selected paragraph occurrence before glyphs/atomics,
including independent paragraph scopes and accepted atomic interiors. Current
FirstFit and none/manual policy remain unchanged; marker-only, block-first,
real-font, scope, intrinsic and continuation tests are in
[inside_numeric_test.go](inside_numeric_test.go) and
[inside_marker_test.go](inside_marker_test.go). The numeric control is min/max
24/69 before the 17px marker prefix and 24/52 afterward; marker-only is 17/17.

[Fractional sizing regressions](marker_fractional_test.go) cover measured min/max
receivers, two levels of auto-width atomic nesting, sub-DU overflow rejection,
marker-only continuation and pinned-font retained output. The same outward-bound
conversion applies to ordinary paragraph widths; it does not move retained glyph
or marker coordinates. [Box-bound regressions](width_bounds_test.go) additionally
cover fractional padding/borders and margins, markerless controls, two levels of
atomic nesting, and an atomic suffix after a marker-only prefix. Measured min/max
bounds must be usable finite receivers for these admitted cases.
Visible RTL list-item admission belongs to content; generic
paragraph bidi and leading-box support remain unchanged.

## Whitespace admission and retained output

Public `Preflight` and `PrepareGroup` admit normal/pre and reject other modes
before font/shaper work. Overflow permission must match the exact pre owner;
an inline pre span in a normal owner does not grant permission. The bridge
projects `GroupInput.Whitespace` into `khipu.WhitespacePolicy` and supplies it to
`paragraph.Prepare`. No paint enters shaping styles. Spaces retain their shaper
advances and optional wrapping permissions remain independent of mandatory LF.
The generated inside-marker gap takes its wrapping permission from the exact
paragraph owner (`LeadingBox.NoWrapAfter` for pre), not its first source run.
Intrinsic sizing, both upstream breakers and continuation share that compiled fact.
Markers retain strict physical bounds; permission applies only to text overflow.

This document profile explicitly left-aligns **all pre lines**, including RTL,
with zero left skip and zero `ParFillSkip`. A physical right skip with zero
natural/minimum width and `fil` stretch absorbs positive slack before source
spaces, including normal-whitespace inline overrides. Bidi glyph ordering is unchanged.
Without this explicit EOF policy, default fill would shift only an RTL paragraph's
last unterminated line to the right. LF and EOF now have identical horizontal
placement, including at changed widths and after continuation. This is the agreed
ragged-right code-block policy, not CSS text-align support or a generic change to
khipu's default paragraph fill. Normal owners retain their existing policy.
Layout and fitting/continuation share the same owner-selected skips. Preserved
spaces stay fixed, normal spans remain collapsible/wrappable, and overflowing
fixed text has no skip shrink capacity. Frozen line widths include the realized
right skip; text bounds exclude it. See [mixed-mode alignment tests](pre_alignment_test.go).

For permitted overflow, allocated width is the receiver width while `TextBounds`
is computed from frozen knot advances, including preserved spaces. Atomics and
generated markers retain separate strict geometry. No font query, reshaping or
ink measurement is used to report bounds. Ordinary groups retain existing extent
behavior. `Result.ParagraphBounds()` and fitted `Fragment.AllocationBounds()` /
`ContentBounds()` expose copies through the neutral content results.

Height-fitting reuses Trial/FitPrefixes. Continuation uses first-fit as before;
no additional breaker profile is admitted. Source maps retain tab expansion and
blank/terminal LF consumption. Events on LF belong to the terminating line,
including blank lines, using retained HardBreak ranges rather than fabricated
glyph coverage. Such FragmentEvents have a nonnegative Line and HasCoverage=false.
Retained proof tests close preparation and seal font/shaper preparation services
before rendering, preserving the separate paint input.

## Retained finished Boxes

The shared `layout.Box` path uses the existing frozen typography output. Its
`BoxOutputRetainer` implementation replaces every original source handle with
detached inspection facts, including atomics, markers, text sources and coverage.
It retains no source/layout tree, preparation handle, session or checkpoint.
Paragraph geometry and borrowed font instances remain unchanged. Inspection and
`paint/typography.WalkBox` work after execution closes while those resources stay
valid; assembly and painting perform no shaping, fitting or preparation.
See the [text/image proof](../../extension/testdata/proof/README.md).

## Native table cells

The content adapter admits a bounded native table profile with inline-only,
top-aligned cells. The core table algorithm selects whole-table columns before
cell layout. Cell owner `GroupInfo.CellAlignment` supplies left/right/center
paragraph skip policy, shared by intrinsic, layout and fitting paths; paint does
not move or realign retained text. Ordinary paragraph alignment is unchanged.

Completed native table header/row subtrees can be retained as shared Boxes through
`content.BoxTable` and explicitly admitted for repeated-header fragmentation. That
process reuses frozen paragraphs and fixed cell geometry, without preparation or
paragraph fitting. The [real-font proof](../../paint/typography/table_test.go)
closes preparation before splitting and paints three fragments after all execution
closes. Borrowed font resources remain valid under the usual contract.
