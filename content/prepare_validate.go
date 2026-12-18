package content

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// Validate identities before dereferencing any source, then check coverage in
// processed UTF-8 bytes. Backend service and policy checks belong to Preflight.
func validateGroupInput(g GroupInput) error {
	if err := g.validateContext(); err != nil {
		return err
	}
	if err := g.validateStyleAndPaint(); err != nil {
		return err
	}
	// Each processed byte must belong to an atomic or have both text and
	// hyphenation coverage. Multiple sources can share a collapsed space.
	coverage := make([]byteCoverage, len(g.Text))
	if err := g.validateAtomics(coverage); err != nil {
		return err
	}
	if err := g.validateTextSources(coverage); err != nil {
		return err
	}
	if err := g.validateHyphens(coverage); err != nil {
		return err
	}
	return g.validateIsolates()
}

type byteCoverage byte

const (
	uncoveredByte byteCoverage = iota
	textByte
	collapsedByte
	atomicByte
	policyByte
)

func invalidGroup(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidPreparation, message)
}

func (g *GroupInput) sameTree(b Box) bool {
	return b.owner == g.Group.owner && b.tree == g.Group.tree && b.Valid()
}

// Equal generated names, styles and bytes do not establish ownership.
func (g *GroupInput) sameParagraphSource(b Box) bool {
	return g.sameTree(b) && b.generatedSource() == g.Group.generatedSource()
}

func (g *GroupInput) hasSource(ref SourceRef) bool {
	sources := g.Group.owner.sources
	return ref.NodeID > 0 && uint64(ref.NodeID) < uint64(len(sources)) &&
		sources[ref.NodeID].Source == ref && sources[ref.NodeID].Tree == g.Group.tree
}

func (g *GroupInput) validateContext() error {
	s := g.Group.owner
	group, gok := g.Group.Info()
	owner, ook := g.Owner.Info()
	if !gok || !ook || !g.sameParagraphSource(g.Owner) || group.Kind != layout.BoxAnonymousInline ||
		!layout.IsBlockContainer(owner.Kind) ||
		g.Source != owner.Context || g.Generated != owner.Generated || g.TextStyle != owner.TextStyle || !utf8.ValidString(g.Text) {
		return invalidGroup("invalid group/owner/text context")
	}
	if err := g.Whitespace.Validate(g.Text); err != nil {
		return err
	}
	ownerNode := g.Owner.node()
	if ownerNode == nil || ownerNode.Style == nil || g.AllowTextOverflow != ownerNode.AllowTextOverflow ||
		g.AllowTextOverflow != (g.TextStyle.WhiteSpace == "pre") ||
		g.Whitespace.Scopes[0].WhiteSpace != ownerNode.Style.WhiteSpace {
		return invalidGroup("whitespace owner correspondence")
	}
	if g.ParentAtomic != (Box{}) {
		p, ok := g.ParentAtomic.Info()
		if !ok || !g.sameTree(g.ParentAtomic) || p.Kind != layout.BoxInlineBlock {
			return invalidGroup("invalid parent atomic")
		}
	}
	var expected []MarkerInfo
	for _, v := range s.trees[g.Group.tree].groups {
		if v.Group == g.Group {
			expected = v.Markers
			break
		}
	}
	if !slices.Equal(g.Markers, expected) || len(g.Markers) > 1 {
		return invalidGroup("invalid generated marker correspondence")
	}
	return nil
}

func (g *GroupInput) validateStyleAndPaint() error {
	end := uint64(0)
	for _, span := range g.Styles {
		if span.Start != end || span.Start == span.End || !validByteRange(g.Text, span.Start, span.End) {
			return invalidGroup("incomplete style coverage")
		}
		end = span.End
	}
	if end != uint64(len(g.Text)) {
		return invalidGroup("missing styles")
	}
	end = 0
	for _, span := range g.Paint {
		if span.Start != end || span.Start == span.End || !validByteRange(g.Text, span.Start, span.End) {
			return invalidGroup("incomplete paint coverage")
		}
		end = span.End
	}
	if end != uint64(len(g.Text)) {
		return invalidGroup("missing paint")
	}
	return nil
}

func (g *GroupInput) validateAtomics(coverage []byteCoverage) error {
	if len(g.Atomics) != len(g.Occurrences) {
		return invalidGroup("incomplete atomic coverage")
	}
	var end uint64
	for i, atom := range g.Occurrences {
		info, ok := atom.Box.Info()
		if !ok || !g.sameTree(atom.Box) || info.Kind != layout.BoxInlineBlock || atom.Box != g.Atomics[i] ||
			atom.Source != info.Source || atom.ID != uint64(i+1) ||
			!validByteRange(g.Text, atom.Start, atom.End) || atom.Start < end || g.Text[atom.Start:atom.End] != "\uFFFC" {
			return invalidGroup("invalid atomic occurrence")
		}
		for k := atom.Start; k < atom.End; k++ {
			coverage[k] = atomicByte
		}
		end = atom.End
	}
	return nil
}

func (g *GroupInput) validateTextSources(coverage []byteCoverage) error {
	for _, span := range g.TextSources {
		info, ok := span.Box.Info()
		if !ok || !g.sameParagraphSource(span.Box) || info.Kind != layout.BoxText || span.Source != info.Source ||
			span.Style != info.TextStyle ||
			!validByteRange(g.Text, span.Start, span.End) || span.Range.Start < info.Text.Range.Start || span.Range.End > info.Text.Range.End {
			return invalidGroup("invalid text-source correspondence")
		}
		raw := g.Group.owner.texts[info.Text.Source].Text
		if !validByteRange(raw, span.Range.Start, span.Range.End) || span.Range.Start == span.Range.End {
			return invalidGroup("invalid decoded text range")
		}
		if err := checkTextTransform(span.Kind, raw[span.Range.Start:span.Range.End], g.Text[span.Start:span.End]); err != nil {
			return err
		}
		kind := textByte
		if span.Kind == "collapsed" {
			kind = collapsedByte
		}
		for k := span.Start; k < span.End; k++ {
			if coverage[k] != uncoveredByte && !(coverage[k] == collapsedByte && kind == collapsedByte) {
				return invalidGroup("overlapping source/atomic mapping")
			}
			coverage[k] = kind
		}
	}
	return nil
}

func checkTextTransform(kind, part, out string) error {
	switch kind {
	case "":
		if part != out {
			return invalidGroup("identity source mapping")
		}
	case "expanded":
		if part != "\t" || out != "    " {
			return invalidGroup("expanded tab source mapping")
		}
	case "collapsed", "omitted":
		if strings.Trim(part, " \t\r\n\f") != "" ||
			kind == "collapsed" && out != " " ||
			kind == "omitted" && out != "" {
			return invalidGroup("whitespace source mapping")
		}
	default:
		return invalidGroup("unknown source transform")
	}
	return nil
}

func (g *GroupInput) validateHyphens(coverage []byteCoverage) error {
	var end uint64
	for _, span := range g.Hyphens {
		info, ok := span.Box.Info()
		if !ok || !g.sameParagraphSource(span.Box) || info.Kind != layout.BoxText || span.Source != info.Source ||
			span.Policy != info.TextStyle.Hyphens ||
			!validByteRange(g.Text, span.Start, span.End) || span.Start == span.End || span.Start < end ||
			span.Range.Start < info.Text.Range.Start || span.Range.End > info.Text.Range.End {
			return invalidGroup("invalid policy correspondence")
		}
		raw := g.Group.owner.texts[info.Text.Source].Text
		if !validByteRange(raw, span.Range.Start, span.Range.End) || span.Range.Start == span.Range.End {
			return invalidGroup("invalid policy source range")
		}
		for k := span.Start; k < span.End; k++ {
			if coverage[k] != textByte && coverage[k] != collapsedByte {
				return invalidGroup("policy outside contributing text")
			}
			coverage[k] = policyByte
		}
		end = span.End
	}
	for _, c := range coverage {
		if c != atomicByte && c != policyByte {
			return invalidGroup("missing source or policy coverage")
		}
	}
	return nil
}

func (g *GroupInput) validateIsolates() error {
	// For a shared start, visit the outer scope first. Pop completed siblings
	// before checking that the next scope ends inside its enclosing scope.
	isolates := slices.Clone(g.Isolates)
	slices.SortStableFunc(isolates, func(a, b IsolateSpan) int {
		if a.Start < b.Start || a.Start == b.Start && a.End > b.End {
			return -1
		}
		if a.Start == b.Start && a.End == b.End {
			return 0
		}
		return 1
	})
	var stack []uint64
	for _, scope := range isolates {
		if !g.hasSource(scope.Source) || !validByteRange(g.Text, scope.Start, scope.End) || scope.Start == scope.End || scope.Direction > textstyle.RightToLeft {
			return invalidGroup("invalid isolate range")
		}
		for len(stack) > 0 && scope.Start >= stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 && scope.End > stack[len(stack)-1] {
			return invalidGroup("crossing isolate scopes")
		}
		stack = append(stack, scope.End)
	}
	return nil
}

func validByteRange(text string, start, end uint64) bool {
	boundary := func(i uint64) bool { return i == uint64(len(text)) || utf8.RuneStart(text[i]) }
	return start <= end && end <= uint64(len(text)) && boundary(start) && boundary(end)
}

// Validate source-event coordinates separately from shaping/style coverage.
func validateGroupEvents(g GroupInput) error {
	for _, event := range g.Events {
		if !g.hasSource(event.Source) ||
			!validByteRange(g.Text, event.Start, event.End) || event.Kind != SourceFlowAnchor {
			return fmt.Errorf("%w: invalid source-event coordinates", ErrInvalidPreparation)
		}
		if r := g.Group.generatedSource(); r != nil {
			if event.Atomic || event.CoverageSource != (SourceRef{}) || !validByteRange(r.Text, event.Range.Start, event.Range.End) {
				return fmt.Errorf("%w: invalid generated event source range", ErrInvalidPreparation)
			}
		} else if !g.hasSource(event.CoverageSource) {
			return fmt.Errorf("%w: invalid event coverage source", ErrInvalidPreparation)
		} else if !event.Atomic && event.Affinity != AffinityStructural {
			raw, ok := g.Group.owner.texts[boxtext.TextSourceID(event.CoverageSource.NodeID)]
			if !ok || !validByteRange(raw.Text, event.Range.Start, event.Range.End) {
				return fmt.Errorf("%w: invalid event source range", ErrInvalidPreparation)
			}
		}
		switch event.Affinity {
		case AffinityVisible:
			if event.Start == event.End {
				return fmt.Errorf("%w: empty visible event coverage", ErrInvalidPreparation)
			}
		case AffinityFollowing, AffinityPreceding, AffinityStructural:
			if event.Start != event.End {
				return fmt.Errorf("%w: nonempty boundary event", ErrInvalidPreparation)
			}
		default:
			return fmt.Errorf("%w: invalid event affinity", ErrInvalidPreparation)
		}
	}
	return nil
}
