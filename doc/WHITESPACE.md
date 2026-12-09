# Whitespace: design and implementation plan

Status: **archived initial proposal**. The baseline descriptions and proposed APIs
below record the starting point, not the current implementation. PRE-1–5 have
since delivered normal/pre processing, fixed four-space tabs, explicit LF,
no-wrap fixed advances, scoped overflow, public admission and retained proofs
(2026-12-09). The maintained cross-module delivery plan is
[tytui/doc/WHITESPACE.md](../../tytui/doc/WHITESPACE.md). Current public contracts
are documented in [content](../content/README.md#prepared-whitespace-and-retained-overflow)
and [typography preparation](../preparation/typography/README.md#whitespace-admission-and-retained-output).
Deferred modes, CSS tab stops and dynamic content-height admission remain closed.

## 1. Objective and current boundary

Support CSS whitespace preservation without changing the source document,
restyling content in a receiving frame, or weakening exact continuation and
immutable-output contracts. A mode becomes supported only when extraction,
measurement, line breaking, assembly, fitting and frozen output agree.

The current boundary spans several packages:

| Component | Current behavior and limitation |
| --- | --- |
| `w3c-dom/style/textstyle` | Resolves all six whitespace keywords and the HTML `pre` hint before detachment. It describes policy; it does not transform text. Checked `tab-size` support is missing. |
| `pagelayout/content` | Audits authored declarations and effective styles for `white-space:normal`, projects `layout.WhiteSpaceNormal`, and calls `text.NormalizeNormal` for each complete normalized inline group. |
| `css-box-layout` | Has all six `layout.WhiteSpace` values and mode-aware anonymous-box suppression. Its shared text transformer implements `normal`; the enum alone does not provide preserved-space layout. |
| `pagelayout/preparation/typography` | Independently rejects non-normal whitespace during preflight. It carries source policy, processed bytes, source maps, atomic occurrences and out-of-band events into reusable preparation. |
| `typography` / `khipu` | Provide reusable shaping, measurement, line breaking, exact suffix fitting and freezing. Fixed spacing controls elasticity, not preservation. Current glue discardability and glyphless mandatory-break handling cannot implement all preserved-whitespace cases. |

Consequently, active `<pre>` requires an author override to
`white-space:normal`. Removing the profile guards would admit text which later
stages either reject or lay out incorrectly. Some mandatory breaks and
nonempty whitespace line assembly already work; the missing contract concerns
their complete treatment, including leading and repeated glyphless breaks.

This plan extends the content pipeline. The template catalog, frame geometry and
`pgtmpl serve` snapshot viewer do not perform content whitespace processing.
Tytui needs no compatibility updates. The starting reference is its
[deferred plan](../../tytui/doc/WHITESPACE.md); this document is the plan for
pagelayout, including responsibilities absent from that document pipeline.

## 2. Target profile and scope

The target modes are:

| Mode | Segment breaks | Spaces/tabs | Soft wrapping | Trailing spaces |
| --- | --- | --- | --- | --- |
| `normal` | Collapse | Collapse | Yes | Remove |
| `nowrap` | Collapse | Collapse | No | Remove |
| `pre-line` | Preserve | Collapse | Yes | Remove |
| `pre` | Preserve | Preserve | No | Preserve |
| `pre-wrap` | Preserve | Preserve | Yes | CSS hanging rules |
| `break-spaces` | Preserve | Preserve | Yes, including after preserved spaces | Retained for wrapping |

This is a summary, not an algorithm. Use the
[CSS Text whitespace rules](https://www.w3.org/TR/css-text-3/#white-space-property),
[processing phases](https://www.w3.org/TR/css-text-3/#white-space-rules) and
[line-breaking details](https://www.w3.org/TR/css-text-3/#line-break-details)
to derive reviewed fixture expectations. Record the specification revision with
those fixtures. In particular, terminal breaks, hanging and atomic boundaries
need individual cases rather than inference from this table.

Recommended delivery order is `nowrap` and `pre-line`, then `pre`, then
`pre-wrap` and `break-spaces`. Blank-line assembly and exact resumption belong
**before the first delivery gate**, not in the last preserved-space stage.

Other profile limits remain: normal line height, current bidi/isolate support,
explicit none/manual hyphenation, supported block/inline/atomic structures and
current paint. `<br>`, general inline decorations, vertical writing, floats,
new wrapping properties and a browser UA stylesheet are separate extensions.
Enabling `<pre>` does not itself introduce monospace font selection or margins.

Current `normal` behavior is a regression baseline. Its collapsible character set
is the one in `css-box-layout/text.IsCollapsible`, not all Unicode whitespace.
Do not copy the broader separator normalization of a terminal experiment or use
`strings.Fields`. Any independently discovered standards correction to existing
normal processing needs explicit expectations and review.

## 3. Responsibilities and proposed data flow

| Owner | Required responsibility |
| --- | --- |
| `w3c-dom` | Checked source grammar, inheritance, defaults and detached computed `tab-size`; retain existing whitespace/HTML semantics. No font discovery or text transformation. |
| `css-box-layout/text` | Pure source-aware whitespace processing, with run modes, inline ancestry and atomic fences. Return processed bytes, complete mappings and line-policy facts. |
| `css-box-layout/layout` | Preserve mode-aware box generation and owner defaults. Keep structural fitting consistent with line extents, blank-line participation and any explicit hanging metrics. |
| `pagelayout/content` | Build processing input from normalized provenance, project computed modes, preserve source identities, and publish copied neutral group data. Maintain authored and effective profile checks. |
| `pagelayout/preparation/typography` | Translate detached CSS policy into neutral typography operations, convert units, validate the entire document before services, and map source coverage/events back from selected fragments. |
| `khipu` | Neutral wrapping, preserved-space, hard-break and tab operations; common candidate metrics, intrinsic widths, both breakers, exact checkpoints and frozen advances. No DOM or CSS-core imports. |
| `typography` | Carry those operations through paragraph preparation, shaping and bidi boundaries, font-dependent tab metrics, line-height assembly and finite prefix selection. No concrete font provider dependency. |
| Root `pagelayout` | Preserve factual activation, span boundaries, progress, page rejection and deterministic search. Explicitly guard constrained exploration against newly admitted but unproven modes. |
| `extension`, `paint`, `paint/typography` | Preserve policy through exposed preparation/filling/extraction; inspect and paint selected frozen lines without text reconstruction or re-layout. |

`uax` is a conditional sibling dependency: inspect its current bidi and boundary
interfaces before adding anything. A change there is needed only if preserved
paragraph separators or neutral boundary overrides cannot be represented through
the existing interfaces. No change to `cords`, concrete OpenType adapters or
font discovery is assumed; use their existing abstractions and pinned test fonts.

### Source processing

Use a shared, font-free input resembling `text.InlineInput`: text runs with
computed whitespace modes, compact inline ancestry, owner defaults and atomic
occurrences. A proposed `text.PrepareInline` returns a processed inline plan.
Neither structure contains DOM/style pointers or mutable layout nodes.

The existing dependency is `layout` → `text`, so the new transformer cannot
import `layout.WhiteSpace`. Recommended resolution: move the single shared mode
type to `text` and update layout and its current library integrations directly.
Keep its semantics and one definition; add neither a reverse import nor an alias
kept solely for compatibility. Settle this package ownership in BOX-WS-01.

Run modes alone are insufficient: boundary wrapping can depend on the nearest
common ancestor. Preserve enough normalized source structure to derive that
policy before detachment; do not reconstruct ancestry from BoxID ordering.
Atomic interiors remain separate groups and routing boundaries remain fences.

The processing result needs:

- Processed UTF-8 bytes and mappings for every contributing or omitted decoded
  source byte, including many-to-one transformations across nodes.
- Mode/policy ranges and resolved wrapping-boundary facts.
- Typed occurrences for preserved breaks and tabs, distinct from atomic markers
  and from owning-link/page-break events.
- The source/style context needed to assemble a line even when it has no glyphs.

Collapse across adjacent nodes where required, including differently painted
runs. Preserve first-contributor styling for collapsed bytes and all contributors
in mappings. Do not trim each run independently. Separate preprocessing from
line-dependent trimming, tab positioning and hanging. Keep `NormalizeNormal`
only if it remains a useful entry point into the same implementation; do not
maintain a parallel compatibility algorithm.

Extend `content.GroupInput` with detached whitespace data rather than encoding
policy in paint or overloading `AtomicOccurrence`/`GroupEvent`. Update every
copy, validation, extraction and inspection path together. An immutable prepared
group owns its copied plan; per-width tab advances and selected line edges belong
to execution/frozen results. A tab interval must not become a cache of advances
from an earlier frame.

### Typography operations

Keep elasticity, discardability and break eligibility independent. Fixed-width
glue is not sufficient to preserve indentation. Extend neutral input beyond the
current atom-only boundary overrides, with validated preservation and
allow/prohibit/force operations where necessary. Specify precedence between
mandatory breaks, no-wrap ranges, discretionary hyphenation and atomic fences.
Never split an inseparable shaping cluster to honor a contradictory override.

Explicit controls must survive even if a shaper emits no glyph. Conversely, do
not let a newline or tab become a visible missing-glyph box. Boundary processing,
bidi and shaping need a common source coordinate system; do not repair mismatches
by injecting characters. Preserve the existing style boundary and keep neutral
whitespace policy separate from font/feature and paint identity.

For `tab-size`, the CSS default is 8; it is inherited and computes to a
nonnegative number or absolute length. A number uses the nearest block
container's space advance. See
[tab sizing](https://www.w3.org/TR/css-text-3/#tab-size-property).
The checked DOM value must retain number versus length. Resolve source-relative
lengths before detachment and font-dependent intervals through explicit metrics
services later. Use the source block's context, never the receiving template's
font or a convenient adjacent inline run.

One neutral candidate-line evaluator must account for position-dependent tabs
in breaking, intrinsic sizing and freezing. Bind it to the actual inline origin,
direction and receiver geometry for each execution. Expanding a tab to a fixed
count of spaces, or repeatedly laying out from an adapter to guess widths, is
outside the proposed contract.

Line results must distinguish occupied/allocated width, fitting width and hanging
extent where these differ. Source whitespace need not have glyph ink. Carry
these facts to core fitting and paint; do not conceal overfull text by reporting
only the receiver width, or reject valid hanging solely because its advance
exceeds that width. Section 7 separates this from ordinary overflow policy.

## 4. Pagelayout-specific invariants

### Positions, line assembly and page progress

Decoded source ranges, processed bytes, control occurrences and exact continuation
state remain distinct. A logical byte offset cannot resume layout by itself.
Leading, repeated and terminal breaks must have unambiguous consumption and line
semantics, including when a frame ends beside a break or has no room for its next
line. Preserve exact checkpoints through a change in receiver width.

Distinguish empty text with no line, a break-produced blank line, preserved
space/tab content and atomic content. Use explicit line facts and owner defaults
for struts and margin-collapse permission. Do not count lines with `strings.Split`
or infer their existence from glyph count. Existing nonempty-whitespace assembly
is a starting point, not proof of all these cases.

Consumed source controls can constitute material progress without visible ink;
out-of-band events alone still cannot produce a page. A fitting failure or
cancelled enumeration consumes nothing. Preserve the existing progress rules for
zero-height material and prove that repeated empty choices cannot loop.

A preserved text newline is a line break, **not** `break-before:page` and not a
pagespan synchronization point. Existing forced page breaks and structural stops
retain their own provenance. Owning links on or beside omitted/preserved
whitespace need explicit coverage and affinity: activate only on actual placement,
not because a provisional trial passed their byte offset. Do not reorder channels.

### Preparation reuse and lifetime

Validate ranges, occurrences and supported policies for the whole document
before font/shaping work. Preserve all-or-nothing publication, reverse cleanup,
original error causes, copied inputs and matching preparation/session identities.
New errors need source ranges and the existing stage context, not parsed prose.

Reuse base preparation for measurement and fitting. At a new width, resolve
unconsumed tabs and suffix lines afresh while retaining consumed atomics and
exact discretionary carry. A frozen fragment must contain its selected advances,
line facts, coverage and paint joins; rendering after session close cannot query
the transformer, shaper or tab resolver. Borrowed fonts retain their existing
lifetime requirement.

### Constrained pagination

The content-height enumerator currently admits a bounded flat ASCII family.
Its text check alone will not exclude preserved newlines or tabs, which are also
ASCII. Before opening any content profile gate, add an explicit effective
whitespace/policy guard to `constrainedEnumeration.validateMaterial`.

Recommended scope: support the new modes first in direct layout/fitting and
ordinary fixed-template pagination. Keep dynamic content-height exploration on
its proven normal profile until a separate extension updates ceiling coverage,
the independent scalar/exhaustive reference, final refitting, activation proofs
and work counts. Do not assume ASCII or a single source paragraph makes the old
enumeration proof sufficient. Rejection must occur before exploratory backend
work, with an unsupported-family error rather than a misleading `NoFit`.

## 5. Work packages and delivery gates

All packages below are **pending**. Each includes implementation, focused tests
and the affected API documentation. Sibling changes are part of the relevant
package, not an assumption that they will appear independently.

### WS-00 — Contract fixtures and decisions

Prerequisites: none.

Settle the blocking decisions in section 7. Add small HTML fixtures and reviewed
expected results under `content/testdata/whitespace/`, with corresponding neutral
cases in sibling test suites. Pin processing maps, policy boundaries, line
existence, control consumption and overflow outcomes independently of the
implementation. Record font-free metric expectations separately from pinned-font
geometry. Preserve existing normal snapshots as regressions.

Acceptance: each requested mode has positive, boundary and rejection cases; the
delivery gates have named tests. Tests do not generate their own expectations.
This package does not broaden the loader profile.

### DOM-WS-01 — Checked source properties

Prerequisite: WS-00's property decisions.

In `w3c-dom`, add checked `tab-size` grammar and a detached tagged value to the
shared text-style resolver, including defaults, inheritance, `initial` and
`unset`. Reuse checked dimension parsing and source font contexts. Inherited
lengths copy the parent's computed value; numbers remain numbers. Check finite
ranges and conversions. Keep unsupported CSS units explicit in the consumer
profile rather than hiding them in an unchecked conversion.

Acceptance: numbers, zero, fractions, supported lengths, inherited relative
lengths, invalid values and HTML `pre` overrides have direct resolver tests.
No font discovery occurs. Pagelayout's property gate remains closed.

### BOX-WS-01 — Pure processing and structural input

Prerequisite: WS-00's representation decisions.

In `css-box-layout/text`, implement the source-aware processing model in section
3. Relocate the existing whitespace mode domain as agreed to preserve the
`layout` → `text` dependency direction; update affected library references.
Retain normalized ancestry, atomic fences and complete transformation maps.
Verify the builder's existing
mode-dependent suppression and owner defaults against preserved-only groups.
Add only the shared layout values actually needed by core clients; a speculative
`layout.TabSize` duplicate of the DOM/neutral values is not required.

Acceptance: mixed nodes/modes, spaces around breaks and atomics, valid UTF-8,
CR/LF cases and omitted contributors have independent scalar expectations.
Distinguish HTML input preprocessing from decoded text processing so a newline
is not normalized or stripped twice. Existing normal behavior remains covered.

### KHIPU-WS-01 — Preservation and boundary operations

Prerequisite: WS-00's neutral control contract; coordinate with BOX-WS-01.

Extend prepared input with preservation, wrapping and mandatory-break facts.
Represent leading and repeated glyphless breaks explicitly; extend existing
mandatory-break handling rather than building a second paragraph engine. Validate
byte/cluster/atomic boundaries and policy precedence. Apply the same rules in
FirstFit, Knuth–Plass, intrinsic measurement and freezing, including discretionary
break suppression in no-wrap ranges.

Acceptance: preserved spaces survive selection/freezing; no-wrap suppresses
optional breaks; mandatory controls retain identity at paragraph edges and in
sequences. Exact checkpoints distinguish consumed controls even without glyphs.
Both breakers agree on permitted boundaries, without requiring identical choices.

### TYPE-WS-01 — Paragraph integration and blank lines

Prerequisite: KHIPU-WS-01.

Carry neutral operations through typography preparation and measurement. Handle
source controls before they can become missing glyphs. Audit bidi paragraph
boundaries and isolate ranges spanning preserved breaks; use `uax` changes only
if its current contracts are insufficient. Retain the existing explicit
rejection of unsupported coincident nested isolate boundaries.

Complete line-level content accounting in CSS line-height assembly, prefix
enumeration, coverage and freezing. Preserve struts for the appropriate blank
lines and distinguish them from empty suppressed groups. Extend core inline
facts only where existing extent/margin-collapse fields cannot express this.

Acceptance: leading, repeated and terminal breaks pass with real fonts and a
glyphless-control shaper. Whole layout and finite prefix/resumption agree across
widths and heights. Empty lines affect box height and margin collapse correctly.
This must finish before `pre-line` is enabled.

### WS-01 — Content projection and neutral preparation

Prerequisites: BOX-WS-01, KHIPU-WS-01 and TYPE-WS-01; DOM-WS-01 for tab metadata.

Replace hard-coded normal projection and extraction with explicit computed-mode
mapping and the shared transformer. Extend `GroupInput`, preflight, owned copies,
inspection and the typography bridge together. Keep authored/effective profile
gates closed while testing unsupported modes through private fixtures; do not
add temporary public bypass options.

Update source/processed mappings, source events, isolate spans, atomic joins and
all `extension` extraction/filling paths. Validate source-qualified diagnostics
and effect-free rejection. Add the constrained-pagination guard from section 4
before any public admission.

Acceptance: loading/extraction/preparation identity, source conservation,
cross-node style attribution, event affinity and cleanup tests pass. No DOM,
mutable tree or execution state leaks into detached policy values.

### WS-02 — Enable `nowrap` and `pre-line`

Prerequisites: WS-01 and the overflow/mixed-mode decisions in section 7.

Open authored and effective content checks and typography preflight together for
these modes. Exercise direct measurement/layout, finite fitting, extension fill,
ordinary fixed-template `PageAttempt`, search and delivery. Keep pagelayout's
explicit FirstFit choice; sibling tests still cover both breakers.

Acceptance: no-wrap overfull cases follow the agreed policy; blank lines split
across receivers without loss/duplication; ownership anchors and forced pagespan
boundaries retain their meanings. Unsupported modes and constrained families
still fail explicitly. Update the profile tables and client examples only now.

### KHIPU-WS-02 / TYPE-WS-02 — Position-dependent tabs

Prerequisites: DOM-WS-01, KHIPU-WS-01 and TYPE-WS-01.

Implement neutral tab occurrences and the shared candidate-line advance evaluator.
Typography supplies checked font-dependent intervals through existing explicit
services, adding a narrow metric interface only if necessary. Carry the block
context needed for numeric tab sizing even when adjacent inline fonts differ.
Share evaluated advances among breaking, intrinsic sizing and freezing; retain
the measure/bind/break lifecycle and exact continuation identity.

Acceptance: start/near/exact stops, consecutive tabs, zero/fractional intervals,
mixed fonts, RTL, nested auto-width atomics and resumed suffixes at another width
pass. Check per-candidate tab origins, finite arithmetic and source coverage.
The tab/line-start dependency must not be approximated by a constant glyph width.

### WS-03 — Enable `pre`

Prerequisites: WS-02 and both tab packages.

Admit the HTML `pre` hint and explicit `white-space:pre`; admit the agreed
`tab-size` profile through the shared checked resolver. Exercise indentation,
preserved trailing space, blank lines and unwrapped long lines in the complete
pagelayout pipeline, including exact frame-to-frame resumption.

Acceptance: a small code-listing example loads, measures and paginates at two
frame widths with explicit fonts. Narrow frames follow the stated overflow
outcome rather than wrapping, clipping or deleting source. Author overrides of
the HTML hint still follow the ordinary cascade.

### KHIPU-WS-03 / TYPE-WS-03 / BOX-WS-02 — Hanging and wrapping spaces

Prerequisites: preservation, blank-line assembly and tab packages.

Complete `pre-wrap` and `break-spaces` boundary, line-edge and width rules. Extend
neutral frozen metrics and typography assembly where fitting width differs from
actual advance. In core structural fitting/composition, distinguish the permitted
hanging extent from ordinary overflow; retain physical acceptance checks for
everything else. Feed final selected facts to paint and diagnostics.

Acceptance: whitespace-only lines, sequences wider than a receiver, trailing
spaces/tabs, opportunities inside preserved space sequences, mixed modes and
intrinsic min/max widths have reviewed expectations. Width differences cannot
be hidden from composition, constrained-family guards or exported frozen output.

### WS-04 — Enable `pre-wrap` and `break-spaces`

Prerequisites: the three preceding sibling packages and WS-03.

Open the remaining mode gates together with their complete cross-layer tests.
Exercise the approved mixed-mode matrix, atomics, line-height/margin effects,
paint joins and resize/resumption behavior. Add small client examples showing
the difference between hanging and wrapping preserved spaces.

Acceptance: extraction, intrinsic measurement, both sibling breakers, ordinary
page fitting and frozen rendering agree. The new behavior does not add other
CSS Text properties or broaden the constrained enumeration family.

### WS-05 — Isolation, pagination and documentation proofs

Prerequisite: WS-04. Run relevant subsets at every earlier release gate too.

Add pinned-font and lifetime proofs across preparation reuse, alternate receivers,
rejected page attempts, search branches and session closure. Extend source
conservation checks to controls and lines without glyphs. Exercise cancellation,
cleanup failures, deterministic retry and finite work exhaustion; no provisional
choice may escape on an interrupted enumeration.

Acceptance: relevant module tests, race tests, vet and builds pass using local
sibling wiring and offline fixtures. Frozen output releases execution resources
while intentionally retained continuations and borrowed fonts have documented
lifetimes. Update package READMEs/godoc, CONTENT-LOADING, PREPARATION, SHIPOUT and
working guidance to describe only modes actually delivered. Review numerical
work observations explicitly; do not add timing thresholds or auto-refresh them.

## 6. Cross-layer evidence matrix

Use small independent expected results for transformation and boundary policy,
then pinned font metrics for actual layout. Browser/WPT comparisons supplement
the numeric proofs and help resolve standard edge cases; screenshots alone are
not the oracle. Record the selected tests, browser/specification versions and
font inputs. Do not require a network connection during ordinary tests.

| Area | Required cases and assertions |
| --- | --- |
| Source/cascade | Each mode inherited/overridden; `pre` hint; losing/nonmatching declarations; suppressed sources; additional sheets; checked tab values. |
| Transformation | Empty, space-only, tab-only, leading/repeated/terminal breaks; CRLF/CR/LF after HTML decoding; node boundaries; omitted ranges; NBSP and other Unicode separators. |
| Structure | Nested normal/preserved/no-wrap runs; common-ancestor boundaries; atomics and their separate interiors; anonymous owner defaults; route fences. |
| Typography | Glyphless controls, combining/ligature clusters, Latin/RTL mixtures, isolates across breaks, manual hyphens, first/last empty lines, space preservation independent of elasticity. |
| Geometry | Wide/narrow/zero measures at APIs that admit them; min/max intrinsic widths; tab stops; auto-width atomics; hanging versus overflow; struts and margin collapse. |
| Continuations | Stop immediately before/after a break or tab; change receiver width; split repeated blank lines; retained manual carry; consumed versus unconsumed atomics. |
| Ownership/search | Anchors adjacent to preserved/omitted text; source line break versus page break; main/secondary fixed-frame chains; factual activation; no event-only pages; deterministic ties and no-fit. |
| Resources | Whole-document preflight; copied slices; failure cleanup; fresh/reused results; session close; frozen painting without shaping or live policy callbacks. |
| Constraints | New mode rejection before exploration; unchanged normal-family exhaustive reference, ceiling coverage and pinned work counts. |

Fixture manifests should state processed bytes, mappings, control occurrences,
admissible boundaries, line existence, numeric widths/heights, selected source
coverage and remainder identity as appropriate. Keep expected policy facts
independent of the production transformer/breaker rather than asking either to
generate its own oracle. No routing fuzz target is proposed.

## 7. Remaining decisions and recommendations

These are **open**; recommendations are not adopted behavior. Resolve the
contract questions in WS-00 and the detailed algorithm questions before their
dependent package. CSS-defined semantics themselves are not discretionary.

| Decision | Recommendation | Needed before |
| --- | --- | --- |
| Delivery scope | Keep all six modes as the target and use the three release gates above. Each admitted mode must work through finite fitting, not just extraction/preview. | WS-00 |
| Neutral input shape and ownership | Shared CSS-aware processing in core `text`; move the existing whitespace enum there to avoid a `layout`/`text` import cycle. Use compact policy/occurrence data in `GroupInput` and separate CSS-free operations in khipu. Prefer value slices with checked ranges. Final names and which facts can be reduced to boundary constraints remain to be designed. | BOX-WS-01 / KHIPU-WS-01 |
| Control representation | Retain canonical break/tab bytes in processed text plus typed occurrences; consume them through explicit control handling rather than glyph presence. Validate this against shaping and bidi before fixing the API. If filtering is necessary, require an exact reversible coordinate map; no synthetic marker characters. | KHIPU-WS-01 / TYPE-WS-01 |
| Mixed modes | Support mixtures of the modes admitted at each gate, preserving ancestry. If a necessary combination is not yet representable, reject it in whole-document preflight with a source range; never choose one paragraph-wide mode silently. Pin the exact admitted combinations. | WS-02 and every later gate |
| `tab-size` profile and metric service | Accept finite nonnegative numbers and checked absolute/em/rem lengths; reject percentages, expressions and unsupported font-metric units. Use existing font services for the source block's space advance; specify a narrow additional operation only if required. Test zero intervals and missing metrics explicitly. | DOM-WS-01 / TYPE-WS-02 |
| Ordinary horizontal overflow | Preserve current separation: whole/complete layout can expose finite overfull output; bounded page fitting rejects material that exceeds its physical bounds. Do not add clipping, forced wrapping or a new loss penalty for `pre`/`nowrap`. A too-wide unbreakable line can therefore produce no fitting page. Permitted CSS hanging needs separate explicit metrics. | WS-02 / BOX-WS-02 |
| Bidi and non-ASCII separators | Specify processing for NEL, U+2028/U+2029 and CR/form-feed, plus isolate scope across preserved breaks, using existing Unicode/CSS responsibilities. Keep current normal expectations unless explicitly corrected. Audit `uax` before deciding on a sibling API change. | WS-00 / TYPE-WS-01 |
| Source event affinity at controls | Extend existing following/preceding affinity and coverage with named fixtures for leading, consecutive and terminal controls. Select an exact consumption convention shared by prefix fitting and event placement; source newline never closes a pagespan. | TYPE-WS-01 / WS-01 |
| Dynamic content-height admission | Defer it. Guard explicitly now; later use a separate work package with independent ceiling/exhaustive proofs, especially for blank lines, tabs and hanging. | WS-01 |
| `<br>` and other text features | Keep `<br>`, decoration, additional line-height/wrapping policies and browser UA defaults outside this work. Reuse the new control machinery if they are separately adopted. | WS-00 |
| Work limits | Charge added control/tab/candidate work through existing preparation and fitting/search budgets where applicable. Any new caps are working hypotheses to measure with fixtures, not a reason to truncate lines or return an unproven best result. | KHIPU-WS-02 / WS-05 |

The next implementation step is WS-00. This document does not enable any new
mode or authorize the deferred constrained-pagination extension.
