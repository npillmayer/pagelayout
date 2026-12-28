package content

import (
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// Each binding has its own identity, even when two declarations use the
// same source and ranges. Copies of the input share this immutable record.
type childSequence struct {
	ordinal  int
	interior PreparedInterior
}

// BindSequenceChild checks a paragraph sequence for one direct child of a
// document arrangement host. Supply whole, unbound inputs from one document
// preparation. The child's authored subtree must satisfy [BindArrangement].
// Supply every paragraph owner and any prepared prefix in the order required
// by [BindSequenceWithKeeps]. Any prefix must name this panel in
// [ParagraphPrefix.Parent]. The binding copies the owners and keeps.
//
// The returned [PreparedInput] retains the child's original root, its slot
// under parent and the checked sequence. Its continuation is zero. Binding
// needs no live session and leaves the document and all inputs unchanged.
// Use [NewFitterForInput] to fit this child independently or supply it
// in this slot to [BindArrangement]. Only the parent arrangement can be
// installed as a document interior.
//
// Failure returns a zero input and a [PreparationError]. Membership errors
// identify parent and, when known, the child's slot. Sequence errors identify
// child and use the submitted paragraph ordinals, including the prefix.
// Inspect [InteriorChildError] for an ordinal. Invalid inputs wrap
// [ErrInvalidPreparation] and unsupported shapes wrap [layout.ErrUnsupportedCapability].
func BindSequenceChild(parent, child PreparedInput, keeps []layout.ParagraphKeep, leaves ...PreparedInput) (PreparedInput, error) {
	if err := parent.checkInteriorHost(); err != nil {
		return PreparedInput{}, err
	}
	if err := parent.checkArrangementProfile(); err != nil {
		return PreparedInput{}, err
	}
	ordinal, err := parent.sequenceChildSlot(child)
	if err != nil {
		return PreparedInput{}, err
	}
	in, err := child.bindSequence(parent.root, keeps, leaves)
	if err != nil {
		return PreparedInput{}, err
	}
	child.sequence = &childSequence{ordinal: ordinal, interior: in}
	return child, nil
}

// Only the normalized list assigns slots. Indentation, suppressed elements
// and routed blocks can make a DOM child index differ from that ordinal.
func (parent PreparedInput) sequenceChildSlot(child PreparedInput) (int, error) {
	p := &parent.prepared
	children, err := p.Children(parent.root, FitContinuation{})
	if err != nil {
		return -1, err
	}
	ordinal := -1
	for _, c := range children {
		if c.Box != child.root {
			continue
		}
		if ordinal >= 0 {
			return -1, parent.interiorError(c.Ordinal, ErrInvalidPreparation, "ambiguous child slot")
		}
		ordinal = c.Ordinal
	}
	if ordinal < 0 || !child.unboundWhole() || child.prepared.ID() != p.ID() ||
		parent.root.node().Children[ordinal] != child.root.node() {
		return -1, parent.interiorError(ordinal, ErrInvalidPreparation, "expected a whole unbound child of this parent in the same preparation")
	}
	if !p.ownsArrangementBlock(child.root, parent.root) {
		return -1, parent.interiorError(ordinal, layout.ErrUnsupportedCapability, "unsupported authored child subtree")
	}
	return ordinal, nil
}

// A slot must still name this preparation's exact host and paragraph
// owners, whether opened independently or through a parent arrangement.
func (seq *childSequence) check(p *PreparedSnapshot, root Box) error {
	in := seq.interior
	prefix := p.data.prefixes.byHost[root]
	if !in.Valid() || in.arrangement != nil || in.preparation != p.ID() || in.host != root ||
		in.prefix != prefix.owner || (in.prefix.Valid() && prefix.panel != in.panel) ||
		!p.Covers(in.panel) || !authoredBlockUnder(root, in.panel) {
		return ErrInvalidPreparation
	}
	slots := in.panel.node().Children
	if seq.ordinal < 0 || seq.ordinal >= len(slots) || slots[seq.ordinal] != root.node() ||
		!slices.Equal(in.children, root.node().Children) {
		return ErrInvalidPreparation
	}
	return nil
}

// A child sequence starts at its own host. Its parent establishes the
// original slot but contributes no node or geometry to this program.
func (p *PreparedSnapshot) sequenceRoot(root Box, seq *childSequence) (*fitTree, error) {
	if err := seq.check(p, root); err != nil {
		return nil, fitFailure(root, err)
	}
	tree := &fitTree{}
	node, err := tree.installSequence(p, seq.interior)
	if err != nil {
		return nil, err
	}
	tree.root = node
	return tree, nil
}
