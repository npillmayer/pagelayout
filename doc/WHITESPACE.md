# Whitespace, line breaks and overflow

A paragraph has two related policies. Each inline scope controls preservation
and soft wrapping. The normalized block that owns the paragraph controls
whether its text can exceed the allocated width. This distinction matters
when `normal` and `pre` appear together.

| Effective `white-space` | Spaces and tabs | Segment breaks | Soft wrapping |
| --- | --- | --- | --- |
| `normal` | Collapse eligible runs, including across inline boundaries | Collapse with adjacent whitespace | Allowed at legal opportunities |
| `pre` | Preserve spaces including trailing ones. Expand each tab to four spaces. | Retain LF as a mandatory break | Suppressed inside the preformatted run |

Both modes require normal line height. HTML `<pre>` supplies a hint which
author CSS can override. It adds no implicit monospace font or margins.
The [content profile](CONTENT-LOADING.md#supported-html-and-css) excludes
`nowrap`, `pre-line`, `pre-wrap`, `break-spaces`, authored `tab-size`,
`overflow` and its axis variants, even on losing declarations.
[Content-height pagination](FRAME-CONSTRAINTS.md#supported-scope) accepts
only normal whitespace throughout the input.

## From decoded text to paragraph bytes

Consider the literal HTML string `"<pre>\n\té  \n\nB\n</pre>"`, using
Go escapes to make spaces and line feeds visible.

| Observation | Value |
| --- | --- |
| Decoded node text after HTML parsing | `"\té  \n\nB\n"` |
| Prepared text | `"    é  \n\nB\n"` |
| Tab mapping | Processed bytes `[0,4)` refer to decoded bytes `[0,1)`. |
| First character after the tab | `é` occupies two UTF-8 bytes at `[4,6)` in the group. |
| Lines at completion | Three lines. The second LF ends a blank line. The final LF terminates B without another trailing line. |

HTML parsing normalizes literal CRLF and removes one immediate newline
after the pre start tag. That happens once, before extraction. A supplied
string passed to `content.PrepareText` bypasses HTML parsing and retains
an initial LF. Unsupported preserved separators such as a CR from `&#13;`
produce a located preparation error. Compare the
[HTML decoding test](../content/pre_processing_test.go) and
[generated text tests](../content/text_test.go).

`css-box-layout/text.PrepareInline` processes a whole normalized group with
its inline ancestry. It uses the core collapsible set. Splitting on Unicode
whitespace would lose nonbreaking spaces, ownership and omitted ranges.
A collapsed space takes style, paint and policy from its first contributor.
`GroupInput.TextSources` retains all contributors, omitted ranges and
expansions. Atomic placeholders refer to actual inline objects. An authored
U+FFFC remains ordinary text.

[`GroupInput.Whitespace`](../content/whitespace.go) carries independent copies
of three kinds of facts.

- `Scopes` form a parent-before-child tree of effective modes, including empty
  scopes. The root is the paragraph owner.
- `Runs` cover the processed bytes contiguously, preserving input run and
  scope identities, including atomic placeholders.
- `Boundaries` identify the owning scope for a join and whether a soft break
  is permitted there. Permission alone creates no break opportunity.

Validation checks scope ancestry, byte coverage and ordered boundaries
before backend work. The [typography adapter](../preparation/typography/whitespace.go)
maps these facts to `khipu.WhitespacePolicy`. A color change alone need not
split shaping.

## Who owns wrapping and overflow?

| Block owner | Inline content | Effect |
| --- | --- | --- |
| `normal` | `pre` span | The span preserves spaces and suppresses soft wrapping. An oversized line can fail finite fitting. |
| `pre` | `normal` span | The span can collapse and wrap. The paragraph still permits horizontal text overflow. |
| `pre` ancestor | Nested `normal` block or atomic interior | The new owner has its own policy and strict text width. |
| `pre` with anonymous block groups | Text on either side of a nested block | Each anonymous owner receives its source context from the enclosing block. |

`AllowTextOverflow` applies only to the exact owner's horizontal text.
It never permits clipping, scrolling, excess vertical extent or oversized
boxes, markers or atomic objects. An inside marker uses its paragraph owner's
gap policy. `Leading.NoWrapAfter` suppresses a soft break after the marker
under `pre` while preserving mandatory LF. A marker can advance an exact
checkpoint without consuming text bytes.

Preformatted lines start at the physical left, including RTL lines. The
adapter keeps bidi glyph order, uses zero paragraph fill and zero left skip,
and supplies a right skip of zero natural width and minimum with `fil`
stretch. The skip absorbs slack even around a normal inline span. Frozen
line widths include that space. Text bounds exclude it. Painting uses the
retained positions without a second alignment adjustment.

## Fitting, events and composition

A preserved LF belongs to the line it ends. Consecutive LFs can produce
lines with height but no glyphs. A source event on a consumed space or LF
belongs to that actual fragment. A blank-line `FragmentEvent` has a `Line`
even when `HasCoverage` is false. No synthetic glyph is needed. With no
room for a line, fitting cannot consume its break.

The exact continuation resumes at the next unconsumed material, including
pending bidi or discretionary state. Width can change between receivers.
[The retained-output test](../preparation/typography/pre_admission_test.go)
fits four explicit lines at 500 and 80 px, resumes the last three at 65 px
and renders after service closure.

Use `AllocationBounds()` for allocated boxes, `ContentBounds()` for the
extent including text and `ParagraphBounds()` for individual owners.
Complete layout can expose overflow. Finite fitting and composition check
each owner's allocation and enforce text width wherever required, including
completed atomic interiors. Translation rebuilds bounds from retained
placements and the applicable standalone margin envelope before outward
rounding. Reusing an already rounded rectangle or adding margins again can
produce a false overflow at a fractional boundary.

See [explicit break inputs](../content/testdata/whitespace/explicit-lines.html),
[expected source maps](../content/testdata/whitespace/expected.json),
[mixed-scope alignment](../preparation/typography/pre_alignment_test.go) and
[marker and RTL cases](../preparation/typography/pre_hardening_test.go).
