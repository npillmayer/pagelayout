package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// BlockChild derives the exact available part of an immediate normal-flow block
// child. It validates source/preparation/root association and availability before
// projecting any checkpoint. A zero from returns zero for an untouched child;
// use NewFitter at child. A nonzero from returns a new child-qualified program
// and checkpoint. Use NewFitterFrom to bind it. The program retains all
// bindings within that subtree and ends at the child's own closing edge.
//
// This operation uses immutable data only and needs no live session or backend.
// It does not consume parent material. Use ParagraphChild for paragraph groups.
func (p *PreparedSnapshot) BlockChild(parent Box, from FitContinuation, child Box) (FitContinuation, error) {
	slot, err := p.availableChild(parent, from, child)
	if err != nil {
		return FitContinuation{}, err
	}
	if !layout.IsBlockLevel(child.node().Box) {
		return FitContinuation{}, fitFailure(child, fmt.Errorf("%w: block child required", layout.ErrUnsupportedFit))
	}
	if !from.Valid() {
		return FitContinuation{}, nil
	}
	checkpoint, err := from.core.BlockChild(child.id)
	if err != nil {
		return FitContinuation{}, fitFailure(child, err)
	}
	id := &fitIdentity{preparation: p.ID(), root: child, bound: from.id.bound.project(slot)}
	return FitContinuation{id, checkpoint}, nil
}

// ParagraphChild derives the exact available immediate paragraph group of a
// block. Zero from selects the whole group; a nonzero from preserves its exact
// checkpoint. Both return a paragraph-rooted continuation for NewFitterFrom.
// The group's source owner remains unchanged, but its layout decoration and
// width do not apply. Filling uses the receiving width as the line measure.
// Extraction needs no live session, performs no backend work and changes no input.
func (p *PreparedSnapshot) ParagraphChild(parent Box, from FitContinuation, child Box) (FitContinuation, error) {
	if _, err := p.availableChild(parent, from, child); err != nil {
		return FitContinuation{}, err
	}
	if child.node().Box != layout.BoxAnonymousInline {
		return FitContinuation{}, fitFailure(child, fmt.Errorf("%w: paragraph child required", layout.ErrUnsupportedFit))
	}
	var checkpoint layout.FitContinuation
	var err error
	if from.Valid() {
		checkpoint, err = from.core.ParagraphChild(child.id)
	} else {
		checkpoint, err = layout.NewParagraphContinuation(parent.node())
	}
	if err != nil {
		return FitContinuation{}, fitFailure(child, err)
	}
	return FitContinuation{&fitIdentity{preparation: p.ID(), root: child}, checkpoint}, nil
}

func (p *PreparedSnapshot) availableChild(parent Box, from FitContinuation, child Box) (ChildInfo, error) {
	children, err := p.Children(parent, from)
	if err != nil {
		return ChildInfo{}, err
	}
	for _, c := range children {
		if c.Box == child {
			return c, nil
		}
	}
	return ChildInfo{}, fitFailure(parent, fmt.Errorf("%w: unavailable child", ErrInvalidPreparation))
}
