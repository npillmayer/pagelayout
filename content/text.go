package content

import (
	"errors"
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

// TextRequest supplies concrete decoded UTF-8 and one resolved text style.
// Text is plain text, never markup or a template. The shared normal/pre whitespace
// processor runs before typography; pre tabs expand to four spaces. No HTML parser
// preprocessing (such as stripping a pre element's initial LF) occurs here.
// Fonts and shaping services belong to the injected Preparer, not the request.
type TextRequest struct {
	Text   string
	Style  textstyle.Style
	Origin GeneratedOrigin
}

// PrepareText prepares one generated paragraph through the ordinary Preparer
// lifecycle. Failure publishes neither result and releases completed handles.
// Generated paragraphs use native paragraph structure with no DOM nodes or HTML
// source IDs. Snapshot.Document returns nil; Groups/Input expose their origin.
// The session owns preparation, while configured fonts/services stay borrowed.
func PrepareText(request TextRequest, backend Preparer) (*PreparedSnapshot, *PreparationSession, error) {
	if err := validateTextRequest(request); err != nil {
		return nil, nil, &PreparationError{Stage: StagePreflight, Generated: request.Origin, Err: err}
	}
	cs := layout.DefaultComputedStyle()
	cs.FontSizePx = float32(request.Style.FontSize.CSSPixels())
	cs.WhiteSpace = projectedWhitespace(request.Style.WhiteSpace)
	owner := &layout.LayoutNode{BoxID: 1, Box: layout.BoxAnonymousBlock, FC: layout.FCBlock, Style: &cs, AllowTextOverflow: request.Style.WhiteSpace == "pre"}
	group := &layout.LayoutNode{BoxID: 2, Box: layout.BoxAnonymousInline, FC: layout.FCInline, Style: &cs}
	ref := boxtext.TextRef{Source: 1, Range: boxtext.TextRange{End: uint64(len(request.Text))}}
	text := &layout.LayoutNode{BoxID: 3, Box: layout.BoxText, Style: &cs, Text: ref}
	owner.Children = []*layout.LayoutNode{group}
	group.Children = []*layout.LayoutNode{text}
	// This native scaffold supplies paragraph ownership and exact continuation;
	// every NodeID and SourceRef remains zero. It is not a fabricated document.
	s := &snapshot{generated: &request, sources: make([]SourceInfo, 1), paint: make([]Paint, 1), trees: make([]materialTree, 2), texts: map[boxtext.TextSourceID]TextInfo{1: {ID: 1, Text: request.Text}}}
	s.trees[1] = materialTree{scope: layout.NewBoxSourceScope(), root: owner, nodes: map[layout.BoxID]*layout.LayoutNode{1: owner, 2: group, 3: text}}
	s.trees[1].groups = []GroupInfo{{Group: Box{s, 1, 2}, Owner: Box{s, 1, 1}, TextStyle: request.Style, Generated: request.Origin}}
	p, session, err := Prepare(&Document{material: s}, backend)
	if err != nil {
		located := &PreparationError{Stage: StagePreparation, Generated: request.Origin, Err: err}
		var detail *PreparationError
		if errors.As(err, &detail) {
			*located = *detail
			located.Generated = request.Origin
			located.Err = err
		}
		return nil, nil, located
	}
	return p, session, nil
}

func validateTextRequest(r TextRequest) error {
	bad := func(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidPreparation, reason) }
	if !utf8.ValidString(r.Text) || !r.Origin.Valid() {
		return bad("valid UTF-8 and a named generated origin required")
	}
	s := r.Style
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

func (s *snapshot) generatedGroup() (*GroupInput, error) {
	r := s.generated
	processing := boxtext.InlineInput{Source: r.Text, Scopes: []boxtext.InlineScope{{Parent: -1, WhiteSpace: projectedWhitespace(r.Style.WhiteSpace)}}, Tabs: boxtext.ExpandTabsToFourSpaces}
	if len(r.Text) > 0 {
		processing.Runs = []boxtext.InlineRun{{Range: boxtext.TextRange{End: uint64(len(r.Text))}, Scope: 0}}
	}
	plan, err := boxtext.PrepareInline(processing)
	if err != nil {
		return nil, err
	}
	g := &GroupInput{GroupInfo: s.trees[1].groups[0], Text: plan.Text, AllowTextOverflow: r.Style.WhiteSpace == "pre", Whitespace: WhitespaceLayout{Scopes: plan.Scopes, Runs: plan.Runs, Boundaries: plan.Boundaries}}
	box := Box{s, 1, 3}
	for _, tr := range plan.Spans {
		span := boxtext.TextRange{Start: tr.SourceStart, End: tr.SourceEnd}
		g.appendTextSource(TextSourceSpan{Start: tr.Start, End: tr.End, Box: box, Range: span, Kind: tr.Kind, Style: r.Style})
		if tr.Start < tr.End {
			g.appendStyle(tr.Start, tr.End, r.Style)
			g.Hyphens = append(g.Hyphens, HyphenationSpan{Start: tr.Start, End: tr.End, Policy: r.Style.Hyphens, Box: box, Range: span})
		}
	}
	return g, nil
}
