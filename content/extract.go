package content

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// Preparation reports extraction failures in the original source coordinates.
// No partial group input accompanies an error.
type extractionError struct {
	Group, Owner Box
	Source       SourceRef
	Generated    GeneratedOrigin
	Range        boxtext.TextRange
	HasRange     bool
	Err          error
}

func (e *extractionError) Error() string { return fmt.Sprintf("content extraction: %v", e.Err) }
func (e *extractionError) Unwrap() error { return e.Err }

// An extractionPiece relates a run in the unprocessed paragraph to its source.
// nodeStart counts bytes in that source, which can span several generated runs.
type extractionPiece struct {
	start, end uint64
	box        Box
	source     SourceRef
	style      textstyle.Style
	nodeStart  uint64
	atomic     bool
}

type extractionScope struct {
	start, end uint64
	source     SourceRef
	direction  textstyle.Direction
}

// groupExtraction collects one paragraph. HTML contributes decoded text from
// several nodes, while generated runs already share a single source string.
// Both paths process whitespace once, across all run boundaries.
type groupExtraction struct {
	info     GroupInfo
	input    boxtext.InlineInput
	raw      strings.Builder
	pieces   []extractionPiece
	isolates []extractionScope
}

func (x *groupExtraction) failure(source SourceRef, ref *boxtext.TextRange, err error) error {
	if x.info.Generated.Valid() {
		source = x.info.Source
	}
	e := &extractionError{Group: x.info.Group, Owner: x.info.Owner, Source: source, Generated: x.info.Generated, Err: err}
	if ref != nil {
		e.Range, e.HasRange = *ref, true
	}
	return e
}

// extractGroup follows normalized InlineGroups order, including empty groups.
func (s *snapshot) extractGroup(tree TreeID, index int) (*GroupInput, error) {
	if s == nil || tree == 0 || uint64(tree) >= uint64(len(s.trees)) || index < 0 || index >= len(s.trees[tree].groups) {
		return nil, &extractionError{Err: fmt.Errorf("unknown normalized group")}
	}
	info := s.trees[tree].groups[index]
	info.Atomics = slices.Clone(info.Atomics)
	info.Markers = slices.Clone(info.Markers)
	x := groupExtraction{info: info}
	root := info.Group.node()
	if root == nil || root.Box != layout.BoxAnonymousInline {
		return nil, x.failure(info.Source, nil, fmt.Errorf("missing normalized group"))
	}
	owner := info.Owner.node()
	x.input.Tabs = boxtext.ExpandTabsToFourSpaces
	x.input.Scopes = []boxtext.InlineScope{{Parent: -1, WhiteSpace: owner.Style.WhiteSpace}}
	if r := info.Group.generatedSource(); r != nil {
		x.collectGenerated(r, root)
	} else {
		for _, child := range root.Children {
			if err := x.walk(child, 0); err != nil {
				return nil, err
			}
		}
		x.input.Source = x.raw.String()
	}
	plan, err := boxtext.PrepareInline(x.input)
	if err != nil {
		return nil, x.processingFailure(err)
	}
	g := &GroupInput{
		GroupInfo: info, Text: plan.Text, AllowTextOverflow: owner.AllowTextOverflow,
		Whitespace: WhitespaceLayout{Scopes: plan.Scopes, Runs: plan.Runs, Boundaries: plan.Boundaries},
	}
	if err := x.project(g, plan.Spans); err != nil {
		return nil, err
	}
	return g, nil
}

func (x *groupExtraction) collectGenerated(r *generatedSource, root *layout.LayoutNode) {
	// A style boundary adds no markup. All runs share the owner's scope.
	x.input.Source = r.Text
	group := x.info.Group
	for _, child := range root.Children {
		span := child.Text.Range
		x.addPiece(extractionPiece{
			start: span.Start, end: span.End, nodeStart: span.Start,
			box: Box{group.owner, group.tree, child.BoxID}, style: r.styleFor(child.BoxID),
		}, 0)
	}
}

func (x *groupExtraction) addPiece(p extractionPiece, scope int) {
	x.pieces = append(x.pieces, p)
	if p.start < p.end {
		x.input.Runs = append(x.input.Runs, boxtext.InlineRun{
			Range: boxtext.TextRange{Start: p.start, End: p.end}, Scope: scope,
		})
	}
}

// walk stops at each inline-block. Its interior has independent paragraphs.
func (x *groupExtraction) walk(n *layout.LayoutNode, parent int) error {
	group := x.info.Group
	s, tree := group.owner, group.tree
	if n != nil && n.Box == layout.BoxMarker {
		// A leading marker has no decoded bytes or text style of its own.
		m, ok := s.trees[tree].markers[n.BoxID]
		if !ok || m.Group != group || n.Marker == nil || m.ID != n.Marker.ID ||
			n.NodeID != 0 || n.Style != nil || len(n.Children) != 0 || x.raw.Len() != 0 {
			return x.failure(x.info.Source, nil, fmt.Errorf("invalid leading marker correspondence"))
		}
		return nil
	}
	if n == nil || n.NodeID == 0 || uint64(n.NodeID) >= uint64(len(s.sources)) || s.trees[tree].nodes[n.BoxID] != n {
		return x.failure(x.info.Source, nil, fmt.Errorf("invalid normalized inline source"))
	}
	source := s.sources[n.NodeID]
	if source.Tree != tree || !source.HasTextStyle {
		return x.failure(source.Source, nil, fmt.Errorf("missing source text context"))
	}
	start := uint64(x.raw.Len())
	piece := extractionPiece{start: start, box: Box{s, tree, n.BoxID}, source: source.Source, style: source.TextStyle}
	if n.Box == layout.BoxText {
		// Text inherits its parent's scope and cannot introduce another isolate.
		return x.collectText(n, piece, parent)
	}
	scope := len(x.input.Scopes)
	x.input.Scopes = append(x.input.Scopes, boxtext.InlineScope{Parent: parent, WhiteSpace: n.Style.WhiteSpace})
	switch n.Box {
	case layout.BoxInlineBlock:
		x.input.Atomics = append(x.input.Atomics, start)
		x.raw.WriteRune('\uFFFC')
		piece.atomic, piece.end = true, uint64(x.raw.Len())
		x.addPiece(piece, scope)
	case layout.BoxInline:
		for _, child := range n.Children {
			if err := x.walk(child, scope); err != nil {
				return err
			}
		}
	default:
		return x.failure(source.Source, nil, fmt.Errorf("non-inline child in normalized group"))
	}
	if source.TextStyle.UnicodeBidi == "isolate" {
		x.isolates = append(x.isolates, extractionScope{start, uint64(x.raw.Len()), source.Source, source.TextStyle.Direction})
	}
	return nil
}

func (x *groupExtraction) collectText(n *layout.LayoutNode, p extractionPiece, scope int) error {
	if layout.NodeID(n.Text.Source) != n.NodeID {
		return x.failure(p.source, &n.Text.Range, fmt.Errorf("text reference belongs to another source"))
	}
	text, err := p.box.owner.readText(n.Text)
	if err != nil {
		return x.failure(p.source, &n.Text.Range, err)
	}
	if !utf8.ValidString(text) {
		return x.failure(p.source, &n.Text.Range, fmt.Errorf("invalid UTF-8 text source"))
	}
	x.raw.WriteString(text)
	p.nodeStart, p.end = n.Text.Range.Start, uint64(x.raw.Len())
	x.addPiece(p, scope)
	return nil
}

func (x *groupExtraction) processingFailure(err error) error {
	var detail *boxtext.ProcessingError
	if errors.As(err, &detail) && detail.Range.Start < detail.Range.End {
		for _, p := range x.pieces {
			if !p.atomic && detail.Range.Start >= p.start && detail.Range.Start < p.end {
				span := p.sourceRange(detail.Range.Start, min(detail.Range.End, p.end))
				return x.failure(p.source, &span, err)
			}
		}
	}
	return x.failure(x.info.Source, nil, err)
}
