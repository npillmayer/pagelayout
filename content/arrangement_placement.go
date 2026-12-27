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
	// Detached boxes keep their source scope. Recover an original handle
	// only when the full identity and the bound subtree both agree.
	original := func(b Box) Box {
		box := Box{in.host.owner, in.host.tree, b.id}
		if box.SourceIdentity() != b.SourceIdentity() || !f.insideHost(box, in.host) {
			return Box{}
		}
		return box
	}
	return layout.WalkBox(row, func(v layout.BoxVisit) error {
		part, err := BoxFragment(v.Box)
		if err != nil || part == nil {
			return err
		}
		if !slices.Contains(in.arrangement.children, original(part.root)) {
			return fmt.Errorf("%w: unexpected arranged child", ErrPreparationProtocol)
		}
		for _, c := range part.containers {
			if !c.First || !c.Last || !original(c.Box).Valid() {
				return fmt.Errorf("%w: incomplete or foreign arranged block", ErrPreparationProtocol)
			}
			if a.blocks == nil {
				a.blocks = make(map[layout.BoxSourceRef]bool)
			}
			a.blocks[c.Box.SourceIdentity()] = true
		}
		for _, para := range part.paragraphs {
			para.Group, para.Owner = original(para.Group), original(para.Owner)
			a.events, err = p.appendPlacedEvents(a.events, para)
			if err != nil {
				return err
			}
		}
		return nil
	})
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
