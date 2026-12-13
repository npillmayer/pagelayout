package content

import (
	"image/color"
	"slices"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// GroupInput describes one normalized paragraph before measurement or fitting.
// Text contains processed UTF-8. Span Start and End fields are half-open byte
// offsets in Text. A Range on a source record instead addresses a decoded HTML
// text node or the original generated string. See [TextSourceSpan].
//
// TextStyle comes from the owner, including for an empty paragraph. Paint is
// separate so a color change need not interrupt shaping. The slices belong to
// the recipient. The [Box] handles retain the immutable source for [AdmitGroup]
// and [PrepareGroup], which expect the input unchanged.
type GroupInput struct {
	// Events maps source annotations to processed bytes without inserting material.
	Events []GroupEvent
	// Whitespace retains processed layout facts and normalized ancestry, independently of paint.
	Whitespace        WhitespaceLayout
	AllowTextOverflow bool // exact normalized owner, never inherited from an enclosing block
	GroupInfo
	Text        string
	Styles      []TextStyleSpan
	Paint       []TextPaintSpan
	Hyphens     []HyphenationSpan // Contributing text only, never atomic markers.
	Isolates    []IsolateSpan     // Structural postorder, including equal nested ranges.
	TextSources []TextSourceSpan
	Occurrences []AtomicOccurrence
}

// TextStyleSpan describes source typography and text policy in processed bytes.
type TextStyleSpan struct {
	Start, End uint64
	Style      textstyle.Style
}

// TextPaintSpan supplies foreground paint separately from shaping input.
type TextPaintSpan struct {
	Start, End uint64
	Color      color.NRGBA
}

// HyphenationSpan retains the first contributing source range, even for a space
// collapsed across several sources. Omitted source policies remain in TextSources.
type HyphenationSpan struct {
	Start, End uint64
	Policy     string
	Box        Box
	Source     SourceRef
	Range      boxtext.TextRange
}

// IsolateSpan describes a nonempty structural bidi scope in processed bytes.
type IsolateSpan struct {
	Start, End uint64
	Direction  textstyle.Direction
	Source     SourceRef
}

// TextSourceSpan maps Text[Start:End] to Range in the original UTF-8 source.
// Kind is empty for unchanged text. Several "collapsed" spans can share one
// output space, each preserving its own Style. An "omitted" span has Start == End.
// An "expanded" span maps four spaces to one preserved tab. For generated text,
// Source is zero and Box identifies the original run.
type TextSourceSpan struct {
	Start, End uint64
	Box        Box
	Source     SourceRef
	Range      boxtext.TextRange
	Kind       string
	Style      textstyle.Style
}

// AtomicOccurrence identifies an inserted marker. ID is one-based occurrence
// order within this group, independent of BoxID.
// Authored U+FFFC is ordinary text and never creates an occurrence.
type AtomicOccurrence struct {
	ID         uint64
	Start, End uint64
	Box        Box
	Source     SourceRef
}

func cloneGroupInput(g GroupInput) GroupInput {
	g.Whitespace = g.Whitespace.Clone()
	g.Events = slices.Clone(g.Events)
	g.Atomics = slices.Clone(g.Atomics)
	g.Markers = slices.Clone(g.Markers)
	g.Styles = slices.Clone(g.Styles)
	g.Paint = slices.Clone(g.Paint)
	g.Hyphens = slices.Clone(g.Hyphens)
	g.Isolates = slices.Clone(g.Isolates)
	g.TextSources = slices.Clone(g.TextSources)
	g.Occurrences = slices.Clone(g.Occurrences)
	return g
}
