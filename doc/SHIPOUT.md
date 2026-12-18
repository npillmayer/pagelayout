# Pagination, selection and delivery

Pagination answers three questions at different scopes. Which legal placement
works best **on this template**? Which sequence of those pages works best
**up to the next forced break**? Which complete selections can the caller
**deliver**? Keeping the decisions separate allows many trials without
repeating external effects.

| Operation | Input | Successful result |
| --- | --- | --- |
| [`Plan`](../plan.go) | Loaded document | Ownership graph and ordered pagespans |
| [`NewPagination`](../state.go) | Compatible plan, catalog, preparation, session, fitter and options | Serialized execution with an explicit `InitialState()` |
| [`PageAttempt`](#one-page-attempt) | State and one template ID | Page candidate, `NoFit` or `SpanComplete` |
| [`PaginationSearch`](#searching-one-pagespan) | Current span state | A search report, with selection only on `SearchComplete` |
| [`AdvanceSpan`](#document-completion-and-retry) | Drained nonterminal state | Entry to the next span |
| [`Paginate`](#document-completion-and-retry) | Initial or resumable state | Reports for selected spans, completion status and exact state |
| [`Sequence.Shipout`](#delivery) | A selected sequence and page consumer | Delivery report |

See the [complete Go example](../shipout_example_test.go) for the call sequence.
[Fixture definitions](PAGINATION-FIXTURES.md) give independently checkable
inputs and expected outcomes.

## Ownership and pagespans

A **branch** is one queued source root. Main contains the residual document
when present. A **pagespan** is a main-flow interval plus every secondary
branch it owns, directly or transitively. A forced break bounds the interval.
An owning link makes a target eligible for placement once the link is placed.
It allows deferral within the span.

### Worked example

In [transitive.html](../testdata/pagination/content/transitive.html), chapter
one owns a note, the note owns a figure, and chapter two owns another note.

```html
<p>Chapter one <a href="#note" data-flow-anchor>1</a>.</p>
<section style="break-before:page">
  <p>Chapter two <a href="#later" data-flow-anchor>2</a>.</p>
</section>
<aside id="note" style="flow-into:notes">
  Note <a href="#figure" data-flow-anchor>F</a>.
</aside>
<figure id="figure" style="flow-into:figures">Figure material.</figure>
<aside id="later" style="flow-into:notes">Later note.</aside>
```

The [two-span test](../document_test.go) uses a deterministic paragraph backend
and [these receivers](../testdata/pagination/templates/receivers.html).
The selected pages illustrate why reaching a main break alone is insufficient.

| Page | Span | Template | Placement and successor |
| ---: | ---: | --- | --- |
| 1 | 1 | `note-first` | Chapter one and its note fit. The figure is active but pending. Main stops before chapter two. |
| 2 | 1 | `figures-only` | The figure drains the last target of span 1. The main checkpoint stays at the break. |
| 3 | 2 | `note-first` | Chapter two continues from that checkpoint and its note completes. The document is exhausted. |

The note can appear above the link on the same page. Its frame can even
precede main in the template. The selected fragments supply the evidence for
that placement. The first span costs 3,840,278 units and the second 1,000,000
under the test's geometry, backend and default scoring.

### Planning and activation

[`Plan`](../plan.go) validates these rules independently of page geometry.

- An active `<a data-flow-anchor href="#id">` must name a unique active
  secondary branch root in the same document. A descendant of a routed root
  is insufficient. Every active secondary branch requires exactly one active
  owner. Ordinary references and source proximity establish no ownership.
- Ownership must be acyclic and lead back to main. A plan-local `BranchID`
  identifies a branch. `PageSpan.Targets` retains source order. The plan
  records potential events without activating them.
- Suppressed owners cannot activate material. An active owner referencing an
  inactive target is an error. `*PlanError` exposes ordered diagnostics and
  related locations. `errors.Is(err, ErrInvalidPlan)` recognizes plan failures.

An owner with retained content activates once, on the first selected fragment
covering any of its content. Coverage follows logical source and indivisible
shaping clusters through bidi reordering, atomics and preserved whitespace.
An empty link or one with only omitted text attaches to the next retained
material in its block, otherwise the preceding material, otherwise a structural
boundary. At a break, affinity to following content puts the event in the new
span. A trailing link can stay in the closing span. A preserved LF can carry
an event without glyph coverage. [Source positions](../content/positions.go)
and [fitting](PREPARATION.md#finite-height-fitting) keep these facts separate.

For [structured paragraphs](CONTENT-LOADING.md#structured-paragraph-bindings)
the HTML host establishes source order. The generated group identifies
the supplied bytes. In the [five-page test](../page_structure_test.go),
an enclosing owner activates once on the first page. An empty link just
before the host attaches to its opening. One just after it, with no
following material in the block, attaches to its closing on page five.

All queues retain author order. A target that becomes eligible before an
earlier head must wait. In [cross-span-fifo.html](../testdata/pagination/content/cross-span-fifo.html)
the head belongs to a later span and blocks a current target. The ownership
graph is valid, yet no arrangement can drain the first span. Skipping the
head or advancing the span would violate source order.

### Forced boundaries

The [content loader](CONTENT-LOADING.md) accepts `break-before: auto` and
normalizes `page`, `left`, `right`, `recto` and `verso` to forced page breaks.
There is no parity adjustment or blank-page insertion. Avoidance, column and
region breaks and the legacy `page-break-before` property are unsupported.

Effective forced breaks require ordinary main-flow block boundaries outside
atomics. A structured host remains an ordinary block and accepts the break
directly. Active secondary, inline and `BoxCustom` locations fail planning
with `unsupported-break-location`. For a fixed or responsive host, put
the break on an [enclosing block](../content/README.md#rules-for-fixed-and-responsive-interiors).
Suppression removes active breaks. A first in-flow child's boundary propagates to include its
container's opening edges. Coincident and initial boundaries coalesce.
Terminal exhaustion still processes attached events and drains all targets.

## Immutable state and exact progress

`NewPagination` checks the plan's document identity, the snapshot/session pair
and the compiled catalog. It copies options and borrows the session and fitting
backend. Serialize calls including those using the same preparation elsewhere.
The caller closes borrowed resources. A nil fitter permits inspection and
search through already complete or certified empty spans. Constructing a page
requires a fitting backend.

`State` carries a persistent bank, head continuations, activation and pending
facts, the span and the next physical page number. It belongs to its originating
pagination context, even when another has identical options. `State.Info()`
exposes copied inspection facts. An unfinished branch stays at the queue head.

```text
entry          [A, B, C]    at the start of A
placement       all A       and a prefix of B
successor         [B, C]    with the exact continuation inside B
```

Completing a head removes its cursor too. Untouched channels retain their
versions. A logical position compares progress. An executable checkpoint
also preserves open containers, consumed edges, pending discretionary carry
and realized atomic interiors. Equal offsets or even equal logical progress
vectors cannot establish interchangeable continuations.

[Empty-range handling](../empty.go) lets search advance certified empty main
material to the current stop using the structural fitter. It processes due
owners without manufacturing a page. An empty main interval can still require
a notes-only page. Spacing, paint, definite widths and atomics can prevent
certification. A range containing a custom interior always requires fitting,
even when its wrapper has no text or children. Page numbering or metadata
alone never justifies a new page. Supplied paragraphs count as material
even when the HTML element had no source children.

### A warning across unequal frames

The [worked example](../../tyse-api/compose/README.md#let-a-warning-span-frames)
uses a heading kept with the first paragraph. If only the heading fits
after the preceding text, the entire pair waits. The opening border and
padding wait with it. When the body may split, the second frame takes
two lines of the last paragraph. The successor retains the paragraph
checkpoint and open section. Resuming at 426 px of inner width uses one
line for the suffix. Resuming at 220 px uses two. Both continuations
consume the same remaining bytes. The last fragment pays the bottom
padding and border, with no second top margin on the continued paragraph.

A keep that cannot fit never produces an empty progress page. A different
template may still work. Only exhaustive failure establishes
`SearchInfeasible`. Beam pruning and work limits have separate
[outcomes](#searching-one-pagespan). Content-height enumeration excludes
structured descendants even when the host is the body itself.

## One page attempt

[`PageAttempt`](../page.go) takes a template ID explicitly. The search
eligibility callback has no role in this operation.

1. Validate input, execution and template. Use the template's source-ordered
   frame chains. A frame's `ContentBox` gives its actual receiving rectangle.
2. [Enumerate arrangements](../page_arrangements.go) in main-first channel
   order, then secondary first-occurrence order. Within a chain, carry the
   exact checkpoint to each frame at its own width. Explore shorter legal
   prefixes and leaving a frame unused. A later, wider receiver may fit an
   object the first cannot accept.
3. Compose successive branch fragments in the same frame. Surviving margins
   and closing edges count toward fit. Margins never collapse across frames.
   A complete overflowing layout does not certify fit. Only authorized
   [preformatted text](WHITESPACE.md) can exceed its horizontal allocation.
4. Verify the complete arrangement. A secondary placement can tentatively
   precede its owner. Starting with activation at entry, follow owning events
   in actual eligible fragments until the transitive set is known. Every
   placed target must be active in the current span. A target that finishes
   here can itself activate another target.
5. For each feasible progressing arrangement derive its exact successor and
   score. [`CompareLocal`](../state.go) prefers lower page loss, then more
   main progress, then more progress in each secondary channel in order,
   then earlier enumeration. Within each channel compare completed branches
   before the continuing position. Only the local winner enters search.

A template with content-height receivers uses a
[bounded enumeration](FRAME-CONSTRAINTS.md#page-construction). It explores
possible owners, resolves selected secondary heights, refits main and checks
factual activation at the final geometry. A provisional owner can disappear
in that refit. Unsupported content fails before fitting. Unmarked templates
use their default rectangles, including defaults obtained from equations.

| Outcome | Meaning |
| --- | --- |
| `Constructed` | A complete `Candidate` pairs origin, frozen page, component score, progress and successor. This includes a page that finishes the span. |
| `NoFit` | Exhaustive local enumeration found no legal progressing page for this template and state. |
| `SpanComplete` | Input was already drained. No page is produced. |
| Error | Invalid or foreign input, unsupported family, backend failure, arithmetic failure, cancellation or limit. No candidate is available. |

For `NoFit`, inspect `Obstructions()` for `AwaitingOwner`, `FutureSpanHead`
or `MissingReceiver` and the pending branches behind the head. These
entry-state observations cannot prove failure of every template.

<a id="loss-algebra-settled"></a>

## Loss algebra

[`Loss`](../loss.go) is either a finite `uint64` or a distinct absorbing
blocked value. One point equals **1,000,000 units**. Finite zero is the
additive identity. Every finite value, including the largest, ranks ahead of
blocked. Adding blocked yields blocked. Finite overflow is an error.
`Info()` and JSON expose exact units and the blocked tag.

Page cost must be positive. The other coefficients are nonnegative.
Quantize each complete weighted component once to the nearest unit with
ties to even. Sum using checked arithmetic. Negative or nonfinite inputs
and unrepresentable totals fail. `AssessPage` scores validated facts.
`Score` preserves component losses, facts and participating and exempt frames.

| Component | Default points | Charge |
| --- | ---: | --- |
| `Page` | 1 | Every physical page. |
| `Underfill` | 0–1 | Area-weighted squared unused-height fraction below. |
| `OneLineSplit` | 10 | Each one-line fragment of a genuinely split paragraph, even across frames on one page. Adjacent pieces in one frame coalesce. An unsplit single line is exempt. |
| `Carry` | 1 | Each distinct activated target incomplete at page end, including its anchor page and each further carrying page. |
| `MissingMain` | 1 | Main remains in this span at entry and there is no main receiver. An unused but present main receiver is different. |

The total page loss is the sum of those five charges. A span's loss is
the sum of its page losses. Missing secondary receivers incur only the
ordinary pending-target charge. Placing an anchor and completing its
target on that page incurs no carry.

### Underfill

Participation is fixed at entry. Include main receivers if main remains in
the current span and secondary receivers for channels already pending.
Newly activated targets affect carry immediately. Their channels first
participate in underfill on the next page if still pending and absent
from the entry set.

For each participating frame let `A = width × height` and
`u = (height − occupied) / height`. Use the final receiving geometry and
the furthest allocated extent including spacing and edges. Ink overhang
does not determine occupancy. Invalid occupancy is rejected before scoring.

```text
underfill = roundEven(weight × sum(A × u² for nonexempt frames)
                             / sum(A for all participating frames))
```

No participants gives zero. Where main finishes its span, its finishing
frame and subsequent main frames contribute zero to the numerator and keep
their area in the denominator. Earlier gaps still count. With two equal
main frames, the first half used and main ending in the second, the
default underfill is `1,000,000 × 0.5² / 2 = 125,000` units.

The coefficients, underfill policy and numerical work caps are working
hypotheses. The [scoring cases](../testdata/pagination/scoring-expected.json)
separate those choices from arithmetic and ordering guarantees.

## Searching one pagespan

![Search extends states and retains the best completed span separately](diagrams/design-flows.svg)

[Graphviz source](diagrams/design-flows.dot)

[`PaginationSearch`](../search.go) explores one locally selected successor
per eligible template and state. By default all templates are eligible in
catalog order. A deterministic `TemplateEligibility` can exclude a template
for one state. It cannot reenter execution or use the borrowed session.
Errors abort the search.

1. Extend every retained unfinished path through every eligible template.
   `NoFit` removes that edge. Keep the best complete path separately and
   continue after finding the first completion.
2. After a full depth round, discard an unfinished path safely only if
   `accumulated loss + minimum page cost > best completed loss`. Equality
   matters because the sequence tie can still favor the unfinished path.
3. Rank remaining paths by accumulated loss, then lexicographically by
   zero-based catalog ordinals in page order. [`CompareSequences`](../state.go)
   uses no progress tie. Retain at most `BeamWidth` unfinished paths.
   Zero selects the default of 32. Complete paths take no beam slots.
4. Continue until no unfinished paths remain. The best complete path becomes
   a selection only on success. A pre-drained span can select zero pages.

There is no state merging, remaining-cost estimate, automatic widening or
retry. Without a width cut, optimality is relative to the configured
eligibility and the one-winner local policy. With cuts, a cheaper path may
have been discarded. The [quality comparison](PAGINATION-FIXTURES.md#beam-width-quality-and-work-counts)
shows a loss of 10 at widths 8 and 32 where exhaustive search finds 2.

| `SearchReport.Outcome()` | How to interpret it |
| --- | --- |
| `SearchComplete` | `Selected()` contains a full span. Check `HeuristicTruncated()` for lost alternatives. |
| `SearchInfeasible` | No completion exists under the exhausted policies. No width cut occurred. |
| `SearchHeuristicExhausted` | No retained path completed after width cuts. Feasibility remains unknown. |
| `SearchCancelled`, `SearchLimited`, `SearchFailed` | Inspect the error. A complete `Incumbent()` may exist for inspection only. It cannot be shipped. |

`Stats()` separates completed rounds, attempts (including an interrupted
round), no-fit edges, completions, safe cuts and width cuts. Only width cuts
set `HeuristicTruncated()`.

### Limits and failures

Nil `Policy` and `Limits` select defaults. An explicit `WorkLimits` requires
positive fields. `LocalSteps` defaults to 100,000 per page attempt,
`SpanAttempts` to 1,000,000 per span and `DepthRounds` to 10,000 per span.
The local budget covers partial exploration, fitting, backend alternatives,
composition and constraint resolution. It does not time the call. A context
can supply a deadline. Synchronous borrowed calls are checked at their
boundaries. Interruption publishes no partial local winner.

[`*PaginationError`](../outcomes.go) records the error kind and available
template, frame, channel, box and position context. Use `errors.Is` and
`errors.As` for original causes. Operational failure never proves infeasibility.

## Document completion and retry

[`Paginate`](../document.go) repeatedly selects a complete span and advances
to the next. `AdvanceSpan` accepts only an exact drained nonterminal state
in the live context. It preserves page numbering, queue roots and the main
checkpoint. A later span cannot reopen earlier selections. `DocumentComplete`
requires terminal main exhaustion and complete transitive draining.

Check **both the error and `DocumentResult.Complete()`**. Infeasibility and
heuristic exhaustion can leave an incomplete result with a nil error.
`Spans()` contains only selected reports. `LastSearch()` can describe an
unsuccessful search. Earlier selections survive a later failure. `State()`
retains the last selected boundary or entry to the unsuccessful span for
explicit retry while the original execution remains available. Invalid
requests can return a zero state. Changing configuration creates a new
context which cannot accept the old checkpoint.

## Delivery

[`Sequence.Shipout`](../shipout.go) accepts a selected sequence and a
synchronous `PageConsumer`. It walks pages in order with no session access
and stops on cancellation or a consumer error. It changes no selection.
Zero or unselected sequences fail before delivery.

`DeliveryReport.CompletedPages()` lists successful calls. `FailedPage()`
identifies a consumer failure. `NextPage()` identifies the first page without
a successful call, or zero. For a failure on page 2 of three, page 1 remains
complete, page 2 can have partial effects and page 3 is untouched.
`*DeliveryError` preserves the cause. Cancellation after the final successful
call can return an error with `Complete() == true`. The host owns recovery.
There is no external rollback or automatic retry.

[Painting](PAINT.md) consumes the frozen page's selected geometry. Retain
only the pages for rendering when resumption is unnecessary. A candidate,
sequence or retry state additionally retains state needed for inspection or
continuation.
