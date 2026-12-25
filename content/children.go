package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ChildInfo describes an immediate normalized layout child still available at
// an exact fitting checkpoint. Box identifies the original source material, not
// a new subtree or an executable remainder. Ordinal is its zero-based index in
// the inspected child list and does not change when earlier children disappear.
type ChildInfo struct {
	Box       Box
	Ordinal   int
	Continued bool // this child's own material or opening edges have been consumed
}

// Children returns copied descriptors in normalized structural order. A block
// exposes its immediate blocks (including anonymous wrappers) or its paragraph
// group. A paragraph group is a leaf: inline spans, text and atomic interiors
// are not separate children in this view.
//
// A zero from inspects the original source children. A nonzero from inspects
// the program's child order and must belong to this preparation with root
// as its fitted root. Consumed children are omitted and the
// first remaining child may be continued. A continued ancestor alone does not
// make an untouched child continued. Empty or zero-height children remain until
// their structural obligations are consumed.
//
// Inspection performs no preparation, measurement or layout, borrows no session,
// and remains available after execution closes. The result is inspection only;
// it cannot reconstruct a checkpoint or authorize child-scoped execution. Invalid,
// foreign or unsupported roots/checkpoints return a PreparationError and no items.
func (p *PreparedSnapshot) Children(root Box, from FitContinuation) ([]ChildInfo, error) {
	fail := func(cause error, message string) ([]ChildInfo, error) {
		info, _ := root.Info()
		return nil, &PreparationError{Stage: StageAccess, Owner: root, Source: info.Context,
			Err: fmt.Errorf("%w: %s", cause, message)}
	}
	if !p.Covers(root) {
		return fail(ErrInvalidPreparation, "child inspection requires a covered root")
	}
	n := root.node()
	if !layout.IsBlockLevel(n.Box) && n.Box != layout.BoxAnonymousInline {
		return fail(ErrInvalidPreparation, "child inspection requires a block or paragraph group")
	}
	var cursor layout.FitCursorInfo
	hasCursor := from.id != nil || from.core.Valid()
	if hasCursor {
		if !from.Valid() || from.id.preparation != p.ID() || from.id.root != root {
			return fail(ErrInvalidPreparation, "foreign child-inspection checkpoint")
		}
		cursor = from.core.Info()
		if cursor.Complete {
			return nil, nil
		}
		if from.id.bound != nil {
			n = from.id.bound.root
		}
	}
	if n.Box == layout.BoxAnonymousInline {
		return nil, nil
	}
	first := 0
	if hasCursor {
		found := false
		for _, open := range cursor.Open {
			if open.Box == root.id {
				first, found = open.NextChild, true
				break
			}
		}
		// A stop immediately before the root can have no open containers yet.
		if !found && cursor.Next != root.id {
			return fail(ErrPreparationProtocol, "checkpoint has no inspected root")
		}
	}
	if first < 0 || first > len(n.Children) {
		return fail(ErrPreparationProtocol, "checkpoint child index outside container")
	}
	var out []ChildInfo
	for ordinal := first; ordinal < len(n.Children); ordinal++ {
		child := n.Children[ordinal]
		if !layout.IsBlockLevel(child.Box) && child.Box != layout.BoxAnonymousInline {
			return fail(ErrPreparationProtocol, "unexpected normalized layout child")
		}
		continued := false
		if hasCursor && ordinal == first {
			if child.Box == layout.BoxAnonymousInline {
				// Step can advance without advancing the processed-text offset.
				continued = cursor.Next == child.BoxID && cursor.Paragraph != (layout.ParagraphPosition{})
			} else {
				for _, open := range cursor.Open {
					if open.Box == child.BoxID {
						continued = !open.OpeningPending
						break
					}
				}
			}
		}
		box := Box{root.owner, root.tree, child.BoxID}
		if hasCursor {
			box = from.id.box(child.BoxID)
		}
		out = append(out, ChildInfo{box, ordinal, continued})
	}
	return out, nil
}
