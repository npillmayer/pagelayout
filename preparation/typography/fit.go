package typography

import (
	"context"
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
	retainedlayout "github.com/npillmayer/typography/layout"
	typolayout "github.com/npillmayer/typography/layout"
)

// FitRequest supplies CSS-pixel receiver dimensions and explicit FirstFit.
// Continuations/stops belong to the reusable content.Fitter, not a width.
type FitRequest struct {
	content.FitRequest
	Breaker paragraph.Breaker
}

// FittingAdapter supplies the neutral page-fitting backend. It uses explicit
// FirstFit and the retained group's source hyphenation policy. It owns no session.
func FittingAdapter() content.GroupFitter { return fitInvocation{breaker: paragraph.FirstFit} }

// InspectFragment recovers typed rendering data from a neutral frozen fragment,
// for example a frame returned by pagelayout.Pagination.PageAttempt. It needs no live session.
func InspectFragment(f *content.FitFragment) (*Fragment, error) {
	if f == nil {
		return nil, content.ErrPreparationProtocol
	}
	bundle := &Fragment{css: f, groups: map[content.FragmentID]FragmentGroup{}}
	for _, g := range f.Paragraphs() {
		payload, ok := g.Output.(*fitOutput)
		if !ok || payload == nil || payload.input.Group != g.Group || payload.input.Owner != g.Owner {
			return nil, content.ErrPreparationProtocol
		}
		bundle.groups[g.ID] = FragmentGroup{g.ID, payload.input, g.X, g.Y, payload.info, payload.fragment, payload.coverage, payload.events}
		bundle.order = append(bundle.order, g.ID)
	}
	return bundle, nil
}

// FragmentGroup is one occurrence of a source group. X/Y use receiver-relative
// CSS pixels; Paragraph uses local big points. Input retains source paint and
// processed/original correspondence. All returned slices are independent.
type FragmentGroup struct {
	ID        content.FragmentID
	Input     content.GroupInput
	X, Y      float32
	Info      paragraph.PrefixInfo
	Paragraph *typolayout.Fragment
	Coverage  []FragmentSource
	Events    []FragmentEvent
}

// Fragment is a frozen render bundle. It retains neither checkpoints nor working
// preparations, collectors or execution services. Keep borrowed font resources
// valid. Multiple bundles can contain different occurrences of the same group.
type Fragment struct {
	css    *content.FitFragment
	groups map[content.FragmentID]FragmentGroup
	order  []content.FragmentID
}

// Root returns the source block or detached paragraph group represented by this frozen fragment.
func (f *Fragment) Root() content.Box {
	if f == nil {
		return content.Box{}
	}
	return f.css.Root()
}

// Extent returns the standalone fragment allocation in CSS pixels.
func (f *Fragment) Extent() layout.InlineExtent {
	if f == nil {
		return layout.InlineExtent{}
	}
	return f.css.Extent()
}

// Geometry returns copied CSS-pixel boxes using parent-content RelativeTo coordinates.
func (f *Fragment) Geometry() map[content.Box]layout.LayoutGeometry {
	if f == nil {
		return nil
	}
	return f.css.Geometry()
}

// UsedValues returns copied widths and edges resolved for this fragment.
func (f *Fragment) UsedValues() map[content.Box]layout.UsedValues {
	if f == nil {
		return nil
	}
	return f.css.UsedValues()
}

// Containers returns copied container paint and first/last fragment edges.
func (f *Fragment) Containers() []content.FitContainer {
	if f == nil {
		return nil
	}
	return f.css.Containers()
}

// Groups returns paragraph occurrence IDs in placement order, including atomic interiors.
func (f *Fragment) Groups() []content.FragmentID {
	if f == nil {
		return nil
	}
	return slices.Clone(f.order)
}

// Group returns one occurrence with copied source/paint/coverage/event slices and a
// shared immutable paragraph fragment. A missing ID returns false.
func (f *Fragment) Group(id content.FragmentID) (FragmentGroup, bool) {
	if f == nil {
		return FragmentGroup{}, false
	}
	g, ok := f.groups[id]
	if !ok {
		return FragmentGroup{}, false
	}
	g.Input = copyInput(g.Input)
	g.Coverage = slices.Clone(g.Coverage)
	g.Events = slices.Clone(g.Events)
	return g, true
}

// FitAlternative pairs one frozen bundle with its exact opaque remainder.
// Retain Fragment separately when resumption is no longer needed.
type FitAlternative struct {
	css      content.FitAlternative
	fragment *Fragment
}

// Fragment returns frozen output independent of resumption and execution lifetimes.
func (a FitAlternative) Fragment() *Fragment { return a.fragment }

// Continuation returns the exact checkpoint for resuming with the same content.Fitter.
func (a FitAlternative) Continuation() content.FitContinuation { return a.css.Continuation() }

// End returns a source-qualified endpoint for inspection, not a resumable cursor.
func (a FitAlternative) End() content.FitPosition { return a.css.End() }

// Progress reports logical material advancement, including zero-height material.
func (a FitAlternative) Progress() bool { return a.css.Progress() }

// Complete reports exhaustion of the fitted source root.
func (a FitAlternative) Complete() bool { return a.css.Complete() }

// StopReached reports reaching the requested structural stop.
func (a FitAlternative) StopReached() bool { return a.css.StopReached() }

// Fit uses existing preparations to enumerate complete whole-line/block choices.
// Failed or interrupted calls return nil, never a partial bundle. Later trials,
// rejections and session closure cannot change accepted fragments. Only fitting
// needs the matching live preparation/session; rendering does not.
func Fit(ctx context.Context, p *content.PreparedSnapshot, s *content.PreparationSession, f *content.Fitter, r FitRequest) ([]FitAlternative, error) {
	fail := func(err error) ([]FitAlternative, error) {
		info, _ := f.Root().Info()
		return nil, &content.PreparationError{Stage: content.StageFitting, Owner: f.Root(), Source: info.Context, Err: err}
	}
	if _, err := cssToDU(r.Width, false, dimen.Floor); err != nil {
		return fail(err)
	}
	if _, err := cssToDU(r.Height, false, dimen.Nearest); err != nil {
		return fail(err)
	}
	if r.Breaker != paragraph.FirstFit {
		return fail(unsupported("fragment fitting requires explicit FirstFit"))
	}
	choices, err := content.Fit(ctx, p, s, f, r.FitRequest, fitInvocation{breaker: r.Breaker})
	if err != nil {
		return nil, err
	}
	var out []FitAlternative
	for _, a := range choices {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		bundle, err := InspectFragment(a.Fragment())
		if err != nil {
			return fail(err)
		}
		out = append(out, FitAlternative{a, bundle})
	}
	return out, nil
}

type fitCheckpoint struct {
	group      content.Box
	position   layout.ParagraphPosition
	checkpoint *paragraph.TrialCheckpoint
	events     []eventKey
	markers    []layout.BoxID
}

// All fields are private immutable snapshots; no checkpoint chain is retained.
func (c *fitCheckpoint) Clone() layout.FitPayload { return c }

type fitOutput struct {
	input    content.GroupInput
	info     paragraph.PrefixInfo
	fragment *typolayout.Fragment
	coverage []FragmentSource
	events   []FragmentEvent
}

func (o *fitOutput) Clone() layout.FitPayload { return o }

// RetainBoxOutput preserves frozen typography/paint/source correspondence while
// replacing every source handle with detached inspection facts. No shaping,
// paragraph trial, preparation access or resource lookup is performed.
func (o *fitOutput) RetainBoxOutput(retain func(content.Box) content.Box) (layout.FitPayload, error) {
	if o == nil || retain == nil {
		return nil, content.ErrPreparationProtocol
	}
	copy := *o
	g := copyInput(o.input)
	g.Group, g.Owner, g.ParentAtomic = retain(g.Group), retain(g.Owner), retain(g.ParentAtomic)
	for i, b := range g.Atomics {
		g.Atomics[i] = retain(b)
	}
	for i := range g.Markers {
		g.Markers[i].Item, g.Markers[i].Group = retain(g.Markers[i].Item), retain(g.Markers[i].Group)
	}
	for i := range g.Hyphens {
		g.Hyphens[i].Box = retain(g.Hyphens[i].Box)
	}
	for i := range g.TextSources {
		g.TextSources[i].Box = retain(g.TextSources[i].Box)
	}
	for i := range g.Occurrences {
		g.Occurrences[i].Box = retain(g.Occurrences[i].Box)
	}
	copy.input, copy.coverage, copy.events = g, slices.Clone(o.coverage), slices.Clone(o.events)
	for i := range copy.coverage {
		copy.coverage[i].Box = retain(copy.coverage[i].Box)
	}
	return &copy, nil
}
func (o *fitOutput) LineCount() uint64 { return uint64(o.info.Lines) }
func (o *fitOutput) PlacedEvents() []content.GroupEvent {
	events := make([]content.GroupEvent, len(o.events))
	for i, e := range o.events {
		events[i] = e.Event
	}
	return events
}

type fitInvocation struct {
	groupMeasurer
	breaker paragraph.Breaker
}

var _ content.GroupFitter = fitInvocation{}

func (i fitInvocation) FitGroup(ctx context.Context, handle content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	h, ok := handle.(*preparedGroup)
	if !ok || h == nil || h.paragraph == nil || h.input.Group != r.Group || h.input.Owner != r.Owner {
		return layout.FitFailed, content.ErrInvalidPreparation
	}
	fail := func(err error) (layout.FitEnumeration, error) {
		return layout.FitFailed, groupError(h.input, content.StageFitting, err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// A rounded-up target would turn an otherwise fitting fractional CSS width
	// into horizontal overflow. Quantize the receiving constraint inward.
	width, err := cssToDU(r.Width, false, dimen.Floor)
	if err != nil {
		return fail(err)
	}
	height := 0.0
	if !r.Complete {
		height = float64(r.Height) * .75
		if _, err := cssToDU(r.Height, false, dimen.Nearest); err != nil {
			return fail(err)
		}
	}
	atoms, err := fitAtomicBoxes(h.input, r)
	if err != nil {
		return fail(err)
	}
	var checkpoint *paragraph.TrialCheckpoint
	var seen []eventKey
	var consumed []layout.BoxID
	if r.Checkpoint != nil {
		cp, ok := r.Checkpoint.(*fitCheckpoint)
		if !ok || cp == nil || cp.group != r.Group || cp.position != r.From || cp.checkpoint == nil {
			return fail(content.ErrPreparationProtocol)
		}
		checkpoint, seen, consumed = cp.checkpoint, cp.events, cp.markers
	} else if r.From != (layout.ParagraphPosition{}) {
		return fail(content.ErrPreparationProtocol)
	}
	if err := validateMarkers(h.input, r.Markers, r.ConsumedMarkers, consumed); err != nil {
		return fail(err)
	}
	minimum, err := firstLineMinimum(r.FirstLine)
	if err != nil {
		return fail(err)
	}
	trial, err := h.paragraph.Trial(paragraph.TrialRequest{Prefix: checkpoint, Layout: paragraph.LayoutRequest{FirstLine: minimum,
		Params:     paragraph.Params{Constraints: paragraph.Constraints{Width: width}, Breaker: i.breaker, Assembly: paragraph.Options{Policy: paragraph.CSSLineHeight}, LineLayout: &h.lineLayout},
		Horizontal: paragraphHorizontal(h.input), Atomics: atoms,
	}})
	if err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	prefixes, err := trial.FitPrefixes(height)
	if err != nil {
		return fail(err)
	}
	if r.Complete {
		// FitPrefixes assembles the entire exact suffix even at height zero.
		// Use its actual line bounds to select completion, without a guessed
		// ceiling, another breaking trial, or replaying the accepted prefix.
		tail := prefixes.Remainder()
		height = max(0, tail.Box().Extent)
		for _, line := range tail.Lines() {
			height = max(height, line.Top+line.Height)
		}
		// Empty paragraphs are already complete at zero height.
		if len(tail.Lines()) != 0 {
			prefixes, err = prefixes.Refit(0, height)
			if err != nil {
				return fail(err)
			}
		}
	}
	for _, info := range prefixes.Prefixes() {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if info.Status == paragraph.FitNoProgress {
			continue
		}
		if paragraphPoint(info.From) != r.From {
			return fail(content.ErrPreparationProtocol)
		}
		selected, err := prefixes.Select(info.Lines)
		if err != nil {
			return fail(err)
		}
		w, err := widthToCSS(info.Width)
		if err != nil {
			return fail(err)
		}
		ht, err := pointsToCSS(info.Height, false)
		if err != nil {
			return fail(err)
		}
		placements, err := fitPlacements(h.input, r, selected)
		if err != nil {
			return fail(err)
		}
		markers, err := markerPlacements(h.input, selected.Fragment().GeneratedPlacements(), consumed)
		if err != nil {
			return fail(err)
		}
		coverage, err := mapFragmentSources(h.input, selected.Coverage())
		if err != nil {
			return fail(err)
		}
		events := mapFragmentEvents(h.input, info, selected.Coverage(), seen, selected.Fragment())
		end := paragraphPoint(info.To)
		a := layout.ParagraphAlternative{End: end, Complete: info.Status == paragraph.FitComplete, Extent: layout.InlineExtent{W: w, H: ht}, Atomics: placements, Markers: markers,
			Output: &fitOutput{copyInput(h.input), info, selected.Fragment(), coverage, events}, AllowsMarginCollapse: len(selected.Fragment().Lines()) == 0 && ht == 0 && len(placements) == 0}
		if r.AllowTextOverflow {
			lines := selected.Fragment().Lines()
			placements := make([]retainedlayout.Line, len(lines))
			for j, l := range lines {
				placements[j] = l.Line
			}
			a.TextBounds, err = retainedTextBounds(selected.Fragment().Frozen(), placements, ht)
			if err != nil {
				return fail(err)
			}
			a.Extent.W = r.Width
		}
		containMarkers(h.input, a.Markers, &a.Extent)
		if a.Complete && len(consumed)+len(markers) != len(h.input.Markers) {
			return fail(content.ErrPreparationProtocol)
		}
		if r.FirstLine.Active {
			lines := selected.Fragment().Lines()
			if len(lines) == 0 {
				return fail(content.ErrPreparationProtocol)
			}
			l := lines[0]
			a.FirstLine, err = firstLineAnchor(r.FirstLine, l.Top, l.Baseline, l.Top+l.Height)
			if err != nil {
				return fail(err)
			}
			a.AllowsMarginCollapse = false
		}
		if !a.Complete {
			accepted := slices.Clone(seen)
			for _, e := range events {
				key := eventKey{e.Event.Source, e.Event.Kind}
				if !slices.Contains(accepted, key) {
					accepted = append(accepted, key)
				}
			}
			ids := slices.Clone(consumed)
			for _, m := range markers {
				ids = append(ids, m.Marker)
			}
			a.Checkpoint = &fitCheckpoint{group: r.Group, position: end, checkpoint: selected.Checkpoint(), events: accepted, markers: ids}
		}
		if !yield(a) {
			return layout.FitStopped, nil
		}
	}
	return layout.FitExhausted, nil
}

func paragraphPoint(p paragraph.LogicalPosition) layout.ParagraphPosition {
	return layout.ParagraphPosition{Offset: p.Offset, Step: uint64(p.NextKnot)}
}

type fitAtomicView map[layout.BoxID]layout.RealizedAtomic

func (v fitAtomicView) Lookup(id layout.BoxID) (layout.RealizedAtomic, bool) {
	a, ok := v[id]
	return a, ok
}
func fitAtomicBoxes(g content.GroupInput, r content.GroupFitRequest) ([]paragraph.AtomicBox, error) {
	if nilService(r.Used) || len(r.Atomics) != len(g.Occurrences) {
		return nil, invalidMeasurement("missing fitting atomic values")
	}
	view := fitAtomicView{}
	for j, a := range r.Atomics {
		info, _ := g.Occurrences[j].Box.Info()
		if a.BoxID != info.ID {
			return nil, invalidMeasurement("atomic occurrence order/identity")
		}
		u, ok := r.Used.Lookup(info.ID)
		if !ok || u.Margin != a.Margin {
			return nil, invalidMeasurement("atomic margin association")
		}
		view[a.BoxID] = a.RealizedAtomic
	}
	return atomicBoxes(g, content.InlineLayoutRequest{Group: r.Group, Owner: r.Owner, Width: r.Width, Used: r.Used, Atomics: view})
}

func fitPlacements(g content.GroupInput, r content.GroupFitRequest, p *paragraph.FittedPrefix) ([]layout.AtomicPlacement, error) {
	var out []layout.AtomicPlacement
	for _, a := range p.Atomics() {
		index := int(a.Box.ID) - 1
		if index < 0 || index >= len(g.Occurrences) || r.Atomics[index].Consumed {
			return nil, fmt.Errorf("%w: foreign or repeated fitted atomic", content.ErrPreparationProtocol)
		}
		x, err := pointsToCSS(a.Placement.X, true)
		if err != nil {
			return nil, err
		}
		y, err := pointsToCSS(a.Placement.Y, true)
		if err != nil {
			return nil, err
		}
		if a.Placement.ID != contracts.AtomicID(g.Occurrences[index].ID) {
			return nil, content.ErrPreparationProtocol
		}
		out = append(out, layout.AtomicPlacement{BoxID: r.Atomics[index].BoxID, X: x, Y: y})
	}
	return out, nil
}

// AllocationBounds returns the retained structural/allocated bounds in CSS pixels.
func (f *Fragment) AllocationBounds() layout.Rect {
	if f == nil {
		return layout.Rect{}
	}
	return f.css.AllocationBounds()
}

// ContentBounds includes permitted text overflow in receiver coordinates.
func (f *Fragment) ContentBounds() layout.Rect {
	if f == nil {
		return layout.Rect{}
	}
	return f.css.ContentBounds()
}
