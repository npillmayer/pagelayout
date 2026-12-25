package content

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/pagelayout/internal/generatedstyle"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// GeneratedOrigin names a generated paragraph. Template optionally associates it
// with an existing source identity, without retaining its document or claiming
// its source bytes. Name is descriptive, not a content-deduplication key.
type GeneratedOrigin struct {
	Name     string
	Template layout.BoxSourceRef
}

// Valid reports whether Name is nonblank UTF-8 and Template is absent or valid.
func (o GeneratedOrigin) Valid() bool {
	return strings.TrimSpace(o.Name) != "" && utf8.ValidString(o.Name) && (o.Template == (layout.BoxSourceRef{}) || o.Template.Valid())
}

// TextRequest supplies concrete decoded UTF-8 and a resolved paragraph style.
// Set Origin.Name even for empty text. Markup, placeholders and U+FFFC are
// literal text. WhiteSpace "pre" preserves the initial LF and expands each tab
// to four spaces. WhiteSpace "normal" collapses spaces across run boundaries.
//
// Start with textstyle.Initial and supply a matching Foreground when changing
// Color. Use normal line height, normal or isolate bidi and none or manual
// hyphenation. The typography backend requires a hyphenator for manual mode.
type TextRequest struct {
	Text   string
	Style  textstyle.Style
	Origin GeneratedOrigin
}

// GeneratedRun supplies a resolved style for a nonempty half-open range of
// UTF-8 bytes in the original TextRequest.Text, before whitespace processing.
type GeneratedRun struct {
	Start, End uint64
	Style      textstyle.Style
}

type generatedSource struct {
	TextRequest
	host   SourceRef                        // Optional HTML context outside this paragraph's own source tree.
	styles map[layout.BoxID]textstyle.Style // Optional leaf overrides for styled runs.
}

func (r *generatedSource) styleFor(id layout.BoxID) textstyle.Style {
	if style, ok := r.styles[id]; ok {
		return style
	}
	return r.Style
}

// Each occurrence has its own record even when origin, style and text recur.
func (b Box) generatedSource() *generatedSource {
	if b.node() == nil {
		return nil
	}
	return b.owner.trees[b.tree].generated[b.id]
}

// GeneratedText returns the original decoded string before whitespace
// processing for a covered generated owner, group or text leaf. Source
// ranges address this string. In particular, a [ParagraphPrefix] has
// text IDs local to its own source scope, independent of [Document.TextSource].
func (p *PreparedSnapshot) GeneratedText(b Box) (string, bool) {
	if p.Covers(b) {
		if r := b.generatedSource(); r != nil {
			return r.Text, true
		}
	}
	return "", false
}

// NewGeneratedGroup constructs a fresh paragraph without a backend. The request
// style supplies the owner defaults, even if the first run differs or all text
// disappears. Nil runs apply that style throughout. A non-nil slice must cover
// the entire string in order with contiguous, nonempty runs at UTF-8 boundaries.
// Each run must match the owner's direction, bidi, whitespace and hyphenation.
//
// The result has fresh source identities and owns its slices. Its [TextSourceSpan]
// records preserve every contributor to a collapsed space. Pass the result
// unchanged to [AdmitGroup] or [PrepareGroup]. On failure the result is zero
// and a [PreparationError] identifies the origin and any valid source range.
func NewGeneratedGroup(request TextRequest, runs []GeneratedRun) (GroupInput, error) {
	if err := validateGeneratedRuns(request, runs); err != nil {
		return GroupInput{}, err
	}
	return generatedGroup(request, runs, 1, SourceRef{})
}

// generatedGroup extracts a validated declaration. The caller reserves
// consecutive IDs for the owner, group and one leaf per run.
func generatedGroup(request TextRequest, runs []GeneratedRun, first layout.BoxID, host SourceRef) (GroupInput, error) {
	if runs == nil && len(request.Text) != 0 {
		runs = []GeneratedRun{{End: uint64(len(request.Text)), Style: request.Style}}
	}
	s := newGeneratedSource(request, runs, first, host)
	g, err := s.extractGroup(1, 0)
	if err != nil {
		return GroupInput{}, extractionFailure(err)
	}
	if err := validateGroupInput(*g); err != nil {
		return GroupInput{}, preparationFailure(StagePreflight, g.GroupInfo, err)
	}
	return *g, nil
}

// PrepareText prepares a single-style paragraph, including its generated text
// boxes. [PreparedSnapshot.Document] returns nil. Inspect the origin through
// [PreparedSnapshot.Groups] or [PreparedSnapshot.Input]. Close the returned
// session after execution. Failure releases acquired handles and returns nil
// results. For multiple styles use [NewGeneratedGroup] and [PrepareGroup].
func PrepareText(request TextRequest, backend Preparer) (*PreparedSnapshot, *PreparationSession, error) {
	g, err := NewGeneratedGroup(request, nil)
	if err != nil {
		return nil, nil, err
	}
	if nilInterface(backend) {
		return nil, nil, preparationFailure(StagePreflight, g.GroupInfo,
			fmt.Errorf("%w: explicit preparer required", ErrInvalidPreparation))
	}
	return prepareGroups(preparedData{source: g.Group.owner, inputs: []GroupInput{g}}, backend)
}

// newGeneratedSource gives one paragraph the same owner/group structure used
// by extracted HTML. Box IDs are local to this fresh scope. Every text leaf
// addresses its own range of a single decoded string, with no DOM node ID.
func newGeneratedSource(request TextRequest, runs []GeneratedRun, first layout.BoxID, host SourceRef) *snapshot {
	ownerID, groupID, firstLeafID := first, first+1, first+2
	const sourceID boxtext.TextSourceID = 1
	cs := layout.DefaultComputedStyle()
	cs.FontSizePx = float32(request.Style.FontSize.CSSPixels())
	cs.WhiteSpace = projectedWhitespace(request.Style.WhiteSpace)
	owner := &layout.LayoutNode{
		BoxID: ownerID, Box: layout.BoxAnonymousBlock, FC: layout.FCBlock, Style: &cs,
		AllowTextOverflow: request.Style.WhiteSpace == "pre",
	}
	group := &layout.LayoutNode{BoxID: groupID, Box: layout.BoxAnonymousInline, FC: layout.FCInline, Style: &cs}
	owner.Children = []*layout.LayoutNode{group}
	r := &generatedSource{TextRequest: request, host: host, styles: make(map[layout.BoxID]textstyle.Style, len(runs))}
	nodes := map[layout.BoxID]*layout.LayoutNode{ownerID: owner, groupID: group}
	for i, run := range runs {
		id := firstLeafID + layout.BoxID(i)
		leaf := cs
		leaf.FontSizePx = float32(run.Style.FontSize.CSSPixels())
		ref := boxtext.TextRef{Source: sourceID, Range: boxtext.TextRange{Start: run.Start, End: run.End}}
		nodes[id] = &layout.LayoutNode{BoxID: id, Box: layout.BoxText, Style: &leaf, Text: ref, GeneratedText: true}
		group.Children = append(group.Children, nodes[id])
		r.styles[id] = run.Style
	}
	s := &snapshot{
		standalone: true, sources: make([]SourceInfo, 1), paint: make([]Paint, 1),
		trees: make([]materialTree, 2),
		texts: map[boxtext.TextSourceID]TextInfo{sourceID: {ID: sourceID, Text: request.Text}},
	}
	generated := make(map[layout.BoxID]*generatedSource, len(nodes))
	for id := range nodes {
		generated[id] = r
	}
	s.trees[1] = materialTree{scope: layout.NewBoxSourceScope(), root: owner, nodes: nodes, generated: generated}
	s.trees[1].groups = []GroupInfo{{
		Group: Box{s, 1, groupID}, Owner: Box{s, 1, ownerID}, Source: host, TextStyle: request.Style, Generated: request.Origin,
	}}
	return s
}

func validateGeneratedRuns(r TextRequest, runs []GeneratedRun) error {
	fail := func(err error) *PreparationError {
		return &PreparationError{Stage: StagePreflight, Generated: r.Origin, Err: err}
	}
	if !utf8.ValidString(r.Text) || !r.Origin.Valid() {
		return fail(fmt.Errorf("%w: valid UTF-8 and a named generated origin required", ErrInvalidPreparation))
	}
	if err := validateGeneratedStyle(r.Style); err != nil {
		return fail(err)
	}
	if runs == nil {
		return nil
	}
	locate := func(start, end uint64, err error) error {
		e := fail(err)
		e.Range, e.HasRange = boxtext.TextRange{Start: start, End: end}, true
		return e
	}
	var next uint64
	for i, run := range runs {
		if !validByteRange(r.Text, run.Start, run.End) {
			// Keep invalid offsets out of the sliceable diagnostic range.
			return fail(fmt.Errorf("%w: run %d [%d,%d) is not a valid UTF-8 range", ErrInvalidPreparation, i, run.Start, run.End))
		}
		if run.Start != next || run.Start == run.End {
			return locate(run.Start, run.End, fmt.Errorf("%w: expected a nonempty run %d starting at byte %d", ErrInvalidPreparation, i, next))
		}
		s := run.Style
		err := validateGeneratedStyle(s)
		if err == nil && (s.Direction != r.Style.Direction || s.UnicodeBidi != r.Style.UnicodeBidi ||
			s.WhiteSpace != r.Style.WhiteSpace || s.Hyphens != r.Style.Hyphens) {
			err = fmt.Errorf("%w: direction, bidi, whitespace and hyphenation must match the paragraph owner", ErrInvalidPreparation)
		}
		if err != nil {
			return locate(run.Start, run.End, fmt.Errorf("run %d: %w", i, err))
		}
		next = run.End
	}
	if next != uint64(len(r.Text)) {
		return locate(next, uint64(len(r.Text)), fmt.Errorf("%w: missing generated styles from byte %d", ErrInvalidPreparation, next))
	}
	return nil
}

func validateGeneratedStyle(s textstyle.Style) error {
	resolved, err := generatedstyle.Resolve(s)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPreparation, err)
	}
	if resolved.Foreground != s.Foreground {
		return fmt.Errorf("%w: resolved foreground color correspondence required", ErrInvalidPreparation)
	}
	return nil
}
