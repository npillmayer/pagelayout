package extension

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Item is an immutable inspection handle to an immediate layout item still
// available in a Content value. It retains that exact parent value, including
// any private remainder checkpoint, but no execution service. The zero value
// is invalid. Inspection does not extract material or advance its parent.
type Item struct {
	parent *contentData
	info   ItemInfo
}

// ItemKind distinguishes normalized blocks from prepared paragraph groups.
// It does not describe CSS flex item generation or individual DOM children.
type ItemKind uint8

const (
	// BlockItem is a normal-flow block, including an anonymous block wrapper.
	BlockItem ItemKind = iota + 1
	// ParagraphItem is one normalized inline group. Its spans, text and inline
	// atomics are part of paragraph layout, not separate items in this view.
	ParagraphItem
)

// ItemInfo describes original source identity and remaining availability.
// Box.Info supplies copied source styles and paint; it describes the whole
// source box, not the shape or an executable version of the remaining suffix.
type ItemInfo struct {
	Box       content.Box
	Ordinal   int // zero-based child index in the original normalized container
	Kind      ItemKind
	Continued bool // this item's own material or opening edges have been consumed
}

// Items returns a fresh slice of immutable handles in normalized structural
// order. Blocks expose immediate blocks or a paragraph group. Consumed children
// are omitted; surviving children retain their original ordinals. A continued
// descendant keeps its enclosing immediate item in the list without flattening.
// An untouched child of a continued parent has Continued false.
//
// Invalid content returns an error; exhausted content returns no items and no
// error. Empty-looking children remain until their obligations are consumed.
// Inspection performs no backend work and remains usable after service/session
// closure. Neither the result nor Box.Info authorizes child-scoped layout.
func (c Content) Items() ([]Item, error) {
	if !c.Valid() {
		return nil, failure("items", content.Box{}, ErrInvalidContent)
	}
	if c.Empty() {
		return nil, nil
	}
	children, err := c.data.prepared.Children(c.data.root, c.data.continuation)
	if err != nil {
		return nil, failure("items", c.data.root, err)
	}
	var out []Item
	for _, child := range children {
		box, ok := child.Box.Info()
		if !ok {
			return nil, failure("items", c.data.root, content.ErrPreparationProtocol)
		}
		kind := BlockItem
		if box.Kind == layout.BoxAnonymousInline {
			kind = ParagraphItem
		}
		out = append(out, Item{parent: c.data, info: ItemInfo{
			Box: child.Box, Ordinal: child.Ordinal, Kind: kind, Continued: child.Continued,
		}})
	}
	return out, nil
}

// Valid reports whether this handle identifies an available item in its retained
// parent Content. It does not depend on execution resources remaining open.
func (i Item) Valid() bool { return i.parent != nil }

// Info returns copied inspection data, including after execution closes. Invalid
// items return a zero ItemInfo and false. Different parent remainders can expose
// the same source Box and ordinal; these fields are not a remainder identity.
func (i Item) Info() (ItemInfo, bool) {
	if !i.Valid() {
		return ItemInfo{}, false
	}
	return i.info, true
}
