package content

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style"
	"github.com/npillmayer/w3c-dom/style/textstyle"
	"golang.org/x/text/language"
)

// GeneratedOrigin names a generated paragraph. Template optionally associates it
// with an existing source identity, without retaining its document or claiming
// its source bytes. Name is descriptive, not a content-deduplication key.
type GeneratedOrigin struct {
	Name     string
	Template layout.BoxSourceRef
}

// Valid distinguishes generated origin from absent source information.
func (o GeneratedOrigin) Valid() bool {
	return strings.TrimSpace(o.Name) != "" && utf8.ValidString(o.Name) && (o.Template == (layout.BoxSourceRef{}) || o.Template.Valid())
}

// TextRequest supplies concrete decoded UTF-8 and a resolved paragraph style.
// Text is plain text, never markup or a template. The shared normal/pre whitespace
// processor runs before typography; pre tabs expand to four spaces. No HTML parser
// preprocessing (such as stripping a pre element's initial LF) occurs here.
// Fonts and shaping services belong to the injected Preparer, not the request.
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
	styles map[layout.BoxID]textstyle.Style // Original style of each text leaf.
}

// NewGeneratedGroup constructs a fresh paragraph without a backend. The request
// style is the paragraph owner style. Nil runs use it throughout. Explicit runs
// must cover the string exactly once, in order, and agree with the owner on
// direction, bidi policy, whitespace and hyphenation. Empty text needs no runs.
//
// The result owns its slices and retains immutable source identities. Pass it
// unchanged to AdmitGroup or PrepareGroup. Failure returns a zero GroupInput
// and a PreparationError.
func NewGeneratedGroup(request TextRequest, runs []GeneratedRun) (GroupInput, error) {
	if err := validateGeneratedRuns(request, runs); err != nil {
		return GroupInput{}, err
	}
	if runs == nil && len(request.Text) != 0 {
		runs = []GeneratedRun{{End: uint64(len(request.Text)), Style: request.Style}}
	}
	cs := layout.DefaultComputedStyle()
	cs.FontSizePx = float32(request.Style.FontSize.CSSPixels())
	cs.WhiteSpace = projectedWhitespace(request.Style.WhiteSpace)
	owner := &layout.LayoutNode{
		BoxID: 1, Box: layout.BoxAnonymousBlock, FC: layout.FCBlock, Style: &cs,
		AllowTextOverflow: request.Style.WhiteSpace == "pre",
	}
	group := &layout.LayoutNode{BoxID: 2, Box: layout.BoxAnonymousInline, FC: layout.FCInline, Style: &cs}
	owner.Children = []*layout.LayoutNode{group}
	// The native paragraph has one decoded source and a distinct text box
	// per authored run. Every NodeID and HTML SourceRef remains zero.
	r := &generatedSource{TextRequest: request, styles: make(map[layout.BoxID]textstyle.Style, len(runs))}
	nodes := map[layout.BoxID]*layout.LayoutNode{1: owner, 2: group}
	for i, run := range runs {
		id := layout.BoxID(i) + 3
		leaf := cs
		leaf.FontSizePx = float32(run.Style.FontSize.CSSPixels())
		ref := boxtext.TextRef{Source: 1, Range: boxtext.TextRange{Start: run.Start, End: run.End}}
		nodes[id] = &layout.LayoutNode{BoxID: id, Box: layout.BoxText, Style: &leaf, Text: ref}
		group.Children = append(group.Children, nodes[id])
		r.styles[id] = run.Style
	}
	s := &snapshot{
		generated: r, sources: make([]SourceInfo, 1), paint: make([]Paint, 1),
		trees: make([]materialTree, 2),
		texts: map[boxtext.TextSourceID]TextInfo{1: {ID: 1, Text: request.Text}},
	}
	s.trees[1] = materialTree{scope: layout.NewBoxSourceScope(), root: owner, nodes: nodes}
	s.trees[1].groups = []GroupInfo{{
		Group: Box{s, 1, 2}, Owner: Box{s, 1, 1}, TextStyle: request.Style, Generated: request.Origin,
	}}
	g, err := s.extractGroup(1, 0)
	if err != nil {
		failure := extractionFailure(err)
		failure.Generated = request.Origin
		return GroupInput{}, failure
	}
	if err := validateGroupInput(*g); err != nil {
		return GroupInput{}, preparationFailure(StagePreflight, g.GroupInfo, err)
	}
	return *g, nil
}

// PrepareText prepares one generated paragraph through the ordinary Preparer
// lifecycle. Failure publishes neither result and releases completed handles.
// Generated paragraphs use native paragraph structure with no DOM nodes or HTML
// source IDs. Snapshot.Document returns nil. Groups/Input expose their origin.
// The session owns preparation, while configured fonts/services stay borrowed.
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
	bad := func(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidPreparation, reason) }
	px := s.FontSize.CSSPixels()
	if s.FontSize <= 0 || math.IsNaN(px) || math.IsInf(px, 0) || math.IsInf(float64(float32(px)), 0) || float32(px) <= 0 {
		return bad("positive finite resolved font size required")
	}
	if style.DeclarationKeyword(s.Family) != "" {
		return bad("font family must be resolved")
	}
	if err := textstyle.ValidateDeclaration("font-family", s.Family); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPreparation, err)
	}
	if s.Weight < 1 || s.Weight > 1000 || s.Slant != "normal" && s.Slant != "italic" && s.Slant != "oblique" {
		return bad("invalid resolved font weight/style")
	}
	if _, err := language.Parse(s.Language); err != nil || s.Language == "" {
		return bad("explicit valid language required")
	}
	if s.Direction > textstyle.RightToLeft || s.UnicodeBidi != "normal" && s.UnicodeBidi != "isolate" {
		return bad("unsupported paragraph direction/bidi policy")
	}
	if s.WhiteSpace != "normal" && s.WhiteSpace != "pre" || s.LineHeight.Kind != textstyle.NormalLineHeight || s.LineHeight.Factor != 0 || s.LineHeight.Length != 0 {
		return bad("text requires normal/pre whitespace and normal line height")
	}
	if s.Hyphens != "none" && s.Hyphens != "manual" {
		return bad("text requires none/manual hyphenation")
	}
	c, err := style.ParseColorValue(s.Color)
	if err != nil || c.Current || c.Color != s.Foreground {
		return bad("resolved foreground color correspondence required")
	}
	return nil
}
