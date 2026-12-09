package content

import (
	"fmt"
	"slices"

	boxtext "github.com/npillmayer/css-box-layout/text"
)

// WhitespaceLayout contains detached, processed-byte layout facts. Scopes retain
// computed ancestry, including empty scopes; Runs cover surviving text and atomic
// markers. Boundaries resolve join permissions without creating break opportunities.
// This data does not grant document admission or change shaping/paint styles.
type WhitespaceLayout struct {
	Scopes     []boxtext.InlineScope
	Runs       []boxtext.ProcessedRun
	Boundaries []boxtext.WrapBoundary
}

// Clone returns independent slices suitable for retained input and inspection.
func (w WhitespaceLayout) Clone() WhitespaceLayout {
	w.Scopes = slices.Clone(w.Scopes)
	w.Runs = slices.Clone(w.Runs)
	w.Boundaries = slices.Clone(w.Boundaries)
	return w
}

// NormalOnly reports whether the effective processed policy stays within the
// constrained dynamic-height experiment's normal-whitespace family.
func (w WhitespaceLayout) NormalOnly() bool {
	for _, s := range w.Scopes {
		if s.WhiteSpace != boxtext.WhiteSpaceNormal {
			return false
		}
	}
	for _, r := range w.Runs {
		if r.Preserve || !r.Wrap {
			return false
		}
	}
	for _, b := range w.Boundaries {
		if !b.Wrap {
			return false
		}
	}
	return true
}

func projectedWhitespace(value string) boxtext.WhiteSpace {
	switch value {
	case "normal":
		return boxtext.WhiteSpaceNormal
	case "pre":
		return boxtext.WhiteSpacePre
	case "nowrap":
		return boxtext.WhiteSpaceNowrap
	case "pre-wrap":
		return boxtext.WhiteSpacePreWrap
	case "pre-line":
		return boxtext.WhiteSpacePreLine
	case "break-spaces":
		return boxtext.WhiteSpaceBreakSpaces
	}
	return boxtext.WhiteSpace(255) // resolved source grammar rejects unknown values
}

// Validate checks processed-coordinate coverage and the detached normal/pre
// scope policy without source/font access. It never grants profile admission.
func (w WhitespaceLayout) Validate(text string) error {
	bad := func() error { return fmt.Errorf("%w: invalid whitespace layout", ErrInvalidPreparation) }
	if len(w.Scopes) == 0 {
		return bad()
	}
	for i, s := range w.Scopes {
		if i == 0 && s.Parent != -1 || i > 0 && (s.Parent < 0 || s.Parent >= i) || s.WhiteSpace != boxtext.WhiteSpaceNormal && s.WhiteSpace != boxtext.WhiteSpacePre {
			return bad()
		}
	}
	var end uint64
	previous := -1
	for _, r := range w.Runs {
		if !validByteRange(text, r.Range.Start, r.Range.End) || r.Range.Start != end || r.Range.Start == r.Range.End || r.Scope < 0 || r.Scope >= len(w.Scopes) || r.InputRun < 0 || r.InputRun < previous {
			return bad()
		}
		pre := w.Scopes[r.Scope].WhiteSpace == boxtext.WhiteSpacePre
		if r.Preserve != pre || r.Wrap == pre {
			return bad()
		}
		previous, end = r.InputRun, r.Range.End
	}
	if end != uint64(len(text)) {
		return bad()
	}
	end = 0
	for _, b := range w.Boundaries {
		if !validByteRange(text, b.Offset, b.Offset) || b.Offset <= end || b.Offset >= uint64(len(text)) || b.Scope < 0 || b.Scope >= len(w.Scopes) || b.Wrap != (w.Scopes[b.Scope].WhiteSpace == boxtext.WhiteSpaceNormal) {
			return bad()
		}
		end = b.Offset
	}
	return nil
}
