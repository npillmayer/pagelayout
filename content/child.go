package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// BlockChild derives the exact available part of an immediate normal-flow block
// child. It validates source/preparation/root association and availability before
// projecting any checkpoint. A zero from returns zero for an untouched child;
// use NewFitter at child. A nonzero from returns a new child-qualified program
// and checkpoint; use NewFitterFrom to bind it. Geometry then contains only the
// child subtree and completion means its own end, not the parent's end.
//
// This operation uses immutable data only and needs no live session or backend.
// It does not consume parent material. Use ParagraphChild for paragraph groups.
func (p *PreparedSnapshot) BlockChild(parent Box, from FitContinuation, child Box) (FitContinuation, error) {
	if err := p.checkChild(parent, from, child); err != nil {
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
	id := &fitIdentity{preparation: p.ID(), root: child, bound: from.id.bound.project(child)}
	return FitContinuation{id, checkpoint}, nil
}

// ParagraphChild derives the exact available immediate paragraph group of a
// block. Zero from selects the whole group; a nonzero from preserves its exact
// checkpoint. Both return a paragraph-rooted continuation for NewFitterFrom.
// The group's source owner remains unchanged, but its layout decoration and
// width do not apply. Filling uses the receiving width as the line measure.
// Extraction needs no live session, performs no backend work and changes no input.
func (p *PreparedSnapshot) ParagraphChild(parent Box, from FitContinuation, child Box) (FitContinuation, error) {
	if err := p.checkChild(parent, from, child); err != nil {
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

func (p *PreparedSnapshot) checkChild(parent Box, from FitContinuation, child Box) error {
	children, err := p.Children(parent, from)
	if err != nil {
		return err
	}
	found := false
	for _, c := range children {
		if c.Box == child {
			found = true
			break
		}
	}
	if !found {
		return fitFailure(parent, fmt.Errorf("%w: unavailable child", ErrInvalidPreparation))
	}
	return nil
}
