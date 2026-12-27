package content

import (
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// The original normalization order covers the whole source tree, including
// the descendants omitted from this program. Look up qualified boxes before
// comparing enter/exit ordinals, also for a program projected onto one host.
func (f *Fitter) insideHost(box, host Box) bool {
	b, ok := f.before[box]
	return ok && f.before[host].Order < b.Order && b.Order < f.after[host].Order
}

func (f *Fitter) hiddenByArrangement(box Box) bool {
	if f == nil || f.id == nil || f.id.bound == nil {
		return false
	}
	for _, in := range f.id.bound.arrangements {
		if f.insideHost(box, in.host) {
			return true
		}
	}
	return false
}

// Only the selected row contributes placement facts. Keep them separate
// from the outer paragraph and container lists used for scoring and paint.
type arrangementPlacement struct {
	blocks map[layout.BoxSourceRef]bool
	events []GroupEvent
}

// ValidateComposition has already checked that each whole child occurs
// exactly once. Walk this particular selection, skipping source-free wrappers.
// A trial returned to the formatter but left out of the row has no effect.
func (a *arrangementPlacement) collect(f *Fitter, p *preparedData, in PreparedInterior, row layout.Box) error {
	return layout.WalkBox(row, func(v layout.BoxVisit) error {
		part, err := BoxFragment(v.Box)
		if err != nil || part == nil {
			return err
		}
		root := part.root.SourceIdentity()
		for _, child := range in.arrangement.children {
			if child.root.SourceIdentity() == root {
				return a.collectChild(f, p, child, part)
			}
		}
		return fmt.Errorf("%w: unexpected arranged child", ErrPreparationProtocol)
	})
}

// Detached authored boxes must belong to this particular child. A sibling
// in the same row shares the document's source scope and is still foreign.
func (c arrangementChild) original(f *Fitter, detached Box) Box {
	box := Box{c.root.owner, c.root.tree, detached.id}
	if box.SourceIdentity() != detached.SourceIdentity() || box != c.root && !f.insideHost(box, c.root) {
		return Box{}
	}
	return box
}

func (a *arrangementPlacement) collectChild(f *Fitter, p *preparedData, child arrangementChild, part *FitFragment) error {
	var prefix Box
	if child.sequence != nil {
		prefix = child.sequence.interior.prefix
	}
	heading := prefix.SourceIdentity()
	var ownerSeen, groupSeen bool
	for _, c := range part.containers {
		if !c.First || !c.Last {
			return fmt.Errorf("%w: partial arranged block", ErrPreparationProtocol)
		}
		if heading.Valid() && c.Box.SourceIdentity() == heading {
			if ownerSeen {
				return fmt.Errorf("%w: repeated heading", ErrPreparationProtocol)
			}
			ownerSeen = true
			continue // generated owners have no authored structural edges
		}
		if !child.original(f, c.Box).Valid() {
			return fmt.Errorf("%w: foreign arranged block", ErrPreparationProtocol)
		}
		if a.blocks == nil {
			a.blocks = make(map[layout.BoxSourceRef]bool)
		}
		a.blocks[c.Box.SourceIdentity()] = true
	}
	for _, para := range part.paragraphs {
		if heading.Valid() && para.Owner.SourceIdentity() == heading {
			// The ID locates a candidate only. Match its full source and
			// let appendPlacedEvents check the prepared group/owner pair.
			group, ok := p.prefixes.boxes[para.Group.id]
			if !ok || groupSeen || group.SourceIdentity() != para.Group.SourceIdentity() {
				return fmt.Errorf("%w: foreign or repeated heading group", ErrPreparationProtocol)
			}
			para.Group, para.Owner = group, prefix
			groupSeen = true
		} else {
			para.Group, para.Owner = child.original(f, para.Group), child.original(f, para.Owner)
		}
		var err error
		a.events, err = p.appendPlacedEvents(a.events, para)
		if err != nil {
			return err
		}
	}
	if heading.Valid() && (!ownerSeen || !groupSeen) {
		return fmt.Errorf("%w: missing arranged heading", ErrPreparationProtocol)
	}
	return nil
}

// PlacedEvents returns a copy of the paragraph events reported by selected
// output, including whole children of authored arrangements. Each event must
// belong to its original prepared group. One source can have several coverage
// records. Use the source plan for ordering and [FitFragment.ContainsBoundary]
// for anchors attached to a structural edge.
func (p *PreparedSnapshot) PlacedEvents(f *FitFragment) ([]GroupEvent, error) {
	if f == nil || !p.Covers(f.root) {
		return nil, ErrInvalidPreparation
	}
	out := slices.Clone(f.arranged.events)
	for _, para := range f.paragraphs {
		var err error
		out, err = p.data.appendPlacedEvents(out, para)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p *preparedData) appendPlacedEvents(out []GroupEvent, para FitParagraph) ([]GroupEvent, error) {
	i, ok := p.index[para.Group]
	if !ok || p.inputs[i].Owner != para.Owner {
		return nil, ErrPreparationProtocol
	}
	expected := p.inputs[i].Events
	payload, ok := para.Output.(ParagraphEvents)
	if !ok {
		if len(expected) > 0 {
			return nil, fmt.Errorf("%w: rendered anchor events required", ErrPreparationProtocol)
		}
		return out, nil
	}
	for _, event := range payload.PlacedEvents() {
		if !slices.Contains(expected, event) {
			return nil, fmt.Errorf("%w: foreign rendered event", ErrPreparationProtocol)
		}
		out = append(out, event)
	}
	return out, nil
}
