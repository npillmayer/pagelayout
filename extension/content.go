package extension

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Content is an immutable handle to prepared material still available. The zero
// value is invalid. Whole material, exact suffixes and exhausted values support
// the same operations. Copies do not advance when another copy is filled.
// Handle equality is not a semantic comparison of remaining material.
type Content struct{ data *contentData }

type contentData struct {
	prepared content.PreparedSnapshot
	root     content.Box
	empty    bool
	// An identity token, never a pointer back to mutable execution state.
	service      *serviceIdentity
	continuation content.FitContinuation
	scope        *contentScope
}

// Each extraction has its own execution scope; copies and remainders retain it.
// The original parent association remains available for future composition.
// It never retains mutable execution services.
type contentScope struct {
	parent  *contentData
	ordinal int
}

// ContentInfo identifies the original prepared source subtree. Root does not
// describe the shape of the remaining suffix; different suffixes have the same
// source information. All fields are independent value handles.
type ContentInfo struct {
	Root        content.Box
	Preparation content.PreparationID
}

// NewContent returns the whole covered normal-flow block subtree. It checks
// coverage and root kind without backend work or a live session. More detailed
// execution-profile checks occur on Layout or Fill. Empty text does not imply exhaustion.
// Reobtaining a root creates whole material, never reconstructs a remainder.
func NewContent(prepared *content.PreparedSnapshot, root content.Box) (Content, error) {
	if !prepared.Covers(root) {
		return Content{}, failure("new content", root, fmt.Errorf("%w: root is not covered by preparation", ErrInvalidContent))
	}
	info, ok := root.Info()
	if !ok || !layout.IsBlockLevel(info.Kind) {
		return Content{}, failure("new content", root, fmt.Errorf("%w: normal-flow block root required", ErrInvalidContent))
	}
	// Copy the public wrapper so overwriting the caller's wrapper cannot change
	// this value. The backing preparation/source snapshot is immutable.
	return Content{&contentData{prepared: *prepared, root: root}}, nil
}

// Valid reports whether this value was constructed successfully. It does not
// promise that its execution resources remain available.
func (c Content) Valid() bool { return c.data != nil }

// Info returns original source information, including after execution closes.
func (c Content) Info() (ContentInfo, bool) {
	if !c.Valid() {
		return ContentInfo{}, false
	}
	return ContentInfo{c.data.root, c.data.prepared.ID()}, true
}

// Empty reports a valid, exhausted value, not visually empty source material.
// It returns false for invalid values. Only execution establishes exhaustion.
func (c Content) Empty() bool { return c.Valid() && c.data.empty }

// Selection preserves the exact input, frozen output and remaining material
// association. Its zero value is invalid; only a service can publish selections.
type Selection struct{ data *selectionData }

type selectionData struct {
	input, rest Content
	fragment    *content.FitFragment
	progress    bool
}

// Valid reports whether this is a successful selection, including no fit.
func (s Selection) Valid() bool { return s.data != nil }

// Fragment returns an independent handle to frozen output, or nil for invalid
// selections, no fit, or already exhausted input. Its inspection methods return
// copies. Retain the fragment alone when resumption is no longer needed: the
// Selection also retains its input and remainder checkpoints.
func (s Selection) Fragment() *content.FitFragment {
	if !s.Valid() || s.data.fragment == nil {
		return nil
	}
	f := *s.data.fragment
	return &f
}

// Rest returns the exact unconsumed Content, or invalid Content on an invalid
// selection. No fit returns the unchanged input. Complete consumption returns
// valid exhausted Content, for which Empty reports true.
func (s Selection) Rest() Content {
	if !s.Valid() {
		return Content{}
	}
	return s.data.rest
}

// Progress reports logical consumption, including completing zero-height
// material. It is false for invalid selections, no fit and exhausted input.
func (s Selection) Progress() bool { return s.Valid() && s.data.progress }
