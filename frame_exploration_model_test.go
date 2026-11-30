package pagelayout

// FC-05 is an executable exploration model, not a production PageAttempt path.
// It uses the real preparation/fitting, composition, geometry and final-state
// services. The separate reference enumerates scalar choices without these seams.

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc05Work struct {
	Explore, Fit, Measure, Paragraph, Alternatives, Compose, Geometry uint64
}

func (w fc05Work) total() uint64 {
	return w.Explore + w.Fit + w.Measure + w.Paragraph + w.Alternatives + w.Compose + w.Geometry
}

type fc05Report struct {
	Complete bool
	Choices  []*Candidate
	Best     *Candidate
	Work     fc05Work
}

type fc05Part struct {
	head   content.Box
	choice content.FitAlternative
}

type fc05Model struct {
	ctx         context.Context
	r           *Pagination
	input       State
	t           *template.Template
	work        fc05Work
	budget      workBudget
	frames      []template.FrameInfo
	main, notes int
	ceilings    [2]float32
	queue       map[string][]content.Box
	possible    map[BranchID]bool
	report      fc05Report
	bestRank    LocalRank
	ordinal     uint64
}

// Page containment allows y >= -t and y+h <= H+t. Its axis-aware tolerance
// satisfies t <= H/2, so every published border height is <= 2H. Subtract fixed
// edges, intersect an explicit content maximum, and round upward once. This
// conservative bound needs neither preferred heights nor solver sampling.
func fc05Ceiling(page template.PageInfo, f template.FrameInfo, s template.FrameSizing) (float32, error) {
	// Match the resolver's edge grouping and subtraction order, so monotone
	// float64 operations preserve the upper bound even near cancellation.
	top := float64(f.Border.Top) + float64(f.Padding.Top)
	bottom := float64(f.Border.Bottom) + float64(f.Padding.Bottom)
	bound := 2*float64(page.Height) - top - bottom
	if s.MaxHeight.Present {
		bound = min(bound, float64(s.MaxHeight.Value))
	}
	h := float32(bound)
	if float64(h) < bound {
		h = math.Nextafter32(h, float32(math.Inf(1)))
	}
	if bound <= 0 || !finiteNumber(bound) || !finiteNumber(float64(h)) {
		return 0, fmt.Errorf("%w: no finite positive exploration ceiling", ErrUnsupported)
	}
	return h, nil
}

func fc05Explore(ctx context.Context, r *Pagination, input State, t *template.Template, limit uint64) (fc05Report, error) {
	m := &fc05Model{ctx: ctx, r: r, input: input, t: t, budget: workBudget{limit: limit}}
	if err := m.validate(); err != nil {
		return fc05Report{}, err
	}
	err := m.reachMain()
	if err == nil {
		err = m.notesPrefixes(0, nil)
	}
	if err == nil {
		err = m.budget.after(ctx)
	}
	if err != nil {
		// Even a fully checked provisional best cannot claim complete enumeration.
		return fc05Report{Work: m.work}, err
	}
	m.report.Complete, m.report.Work = true, m.work
	return m.report, nil
}

func (m *fc05Model) validate() error {
	unsupported := func() error {
		return fmt.Errorf("%w: FC-05 requires two receivers, one span, direct main-owned notes and one flat paragraph per branch", ErrUnsupported)
	}
	if m.ctx == nil || m.t == nil {
		return ErrInvalidRequest
	}
	if err := m.r.Validate(m.input); err != nil {
		return err
	}
	if err := m.ctx.Err(); err != nil {
		return err
	}
	m.frames = m.t.Frames()
	sizing := m.t.Sizing()
	if len(m.frames) != 2 || len(sizing) != 2 || len(m.r.context.plan.spans) != 1 || !slices.Equal(m.r.context.channels, []string{"main", "notes"}) {
		return unsupported()
	}
	m.main, m.notes = -1, -1
	for i, f := range m.frames {
		switch f.Flow {
		case "main":
			if m.main >= 0 || sizing[i].ContentHeight {
				return unsupported()
			}
			m.main = i
		case "notes":
			if m.notes >= 0 || !sizing[i].ContentHeight {
				return unsupported()
			}
			m.notes = i
		default:
			return unsupported()
		}
		var err error
		m.ceilings[i], err = fc05Ceiling(m.t.Page(), f, sizing[i])
		if err != nil {
			return err
		}
	}
	if m.main < 0 || m.notes < 0 {
		return unsupported()
	}
	for _, a := range m.r.context.plan.anchors {
		if m.r.context.plan.branches[int(a.OwnerBranch)-1].Channel != "main" || m.r.context.plan.branches[int(a.Target)-1].Channel != "notes" {
			return unsupported()
		}
	}
	doc := m.r.prepared.Document()
	for _, b := range m.r.context.plan.branches {
		groups := doc.Groups(b.Material.Tree)
		if len(groups) != 1 || groups[0].Owner != b.Material.Root || len(groups[0].Atomics) != 0 {
			return unsupported()
		}
		input, ok := m.r.prepared.Input(groups[0].Group)
		if !ok {
			return content.ErrPreparationProtocol
		}
		if input.Text == "" {
			return unsupported()
		}
		for _, ch := range input.Text {
			if ch > 127 {
				return unsupported()
			}
		}
		info, _ := b.Material.Root.Info()
		style := info.Constraints
		if style.Fixed != nil || style.Position != layout.PositionStatic || style.Width.Kind != layout.LenAuto {
			return unsupported()
		}
		for _, e := range []layout.EdgeLengths{style.Margin, style.Padding, style.Border} {
			for _, l := range []layout.Length{e.Top, e.Right, e.Bottom, e.Left} {
				if l.Kind != layout.LenPx || l.Value < 0 || !finiteNumber(float64(l.Value)) {
					return unsupported()
				}
			}
			if e.Left.Value != 0 || e.Right.Value != 0 || b.Channel == "main" && (e.Top.Value != 0 || e.Bottom.Value != 0) {
				return unsupported()
			}
		}
	}
	x := newPageEnumeration(m.ctx, m.r, m.input, m.t)
	m.queue = x.queues
	m.possible = maps.Clone(m.input.data.activated)
	if m.possible == nil {
		m.possible = map[BranchID]bool{}
	}
	return nil
}

func (m *fc05Model) tick(counter *uint64) error {
	if err := m.budget.before(m.ctx); err != nil {
		return err
	}
	(*counter)++
	return nil
}

// Only execution services, never candidate data, carry the accounting wrapper.
type fc05Backend struct{ model *fc05Model }

func (b fc05Backend) MeasureGroup(h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if err := b.model.tick(&b.model.work.Measure); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	w, err := b.model.r.backend.MeasureGroup(h, r)
	if err != nil {
		return w, err
	}
	return w, b.model.budget.after(b.model.ctx)
}
func (b fc05Backend) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	m := b.model
	if err := m.tick(&m.work.Paragraph); err != nil {
		return layout.FitFailed, err
	}
	var stopped error
	status, err := m.r.backend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		if stopped != nil {
			return false
		}
		stopped = m.tick(&m.work.Alternatives)
		return stopped == nil && yield(a)
	})
	if stopped != nil {
		return layout.FitFailed, stopped
	}
	if err != nil {
		return status, err
	}
	return status, m.budget.after(ctx)
}

func (m *fc05Model) fit(head content.Box, channel string, cursor fitCursor, height float32) ([]content.FitAlternative, error) {
	if err := m.tick(&m.work.Fit); err != nil {
		return nil, err
	}
	f := m.r.fitters[head]
	if f == nil {
		var err error
		f, err = content.NewFitter(m.r.prepared, m.r.session, head)
		if err != nil {
			return nil, err
		}
		m.r.fitters[head] = f
	}
	var stop content.FitBoundary
	index := m.notes
	if channel == "main" {
		index = m.main
		var err error
		stop, err = f.BoundaryAt(m.r.context.plan.spans[m.input.data.span-1].End)
		if err != nil {
			return nil, err
		}
	}
	remaining := m.budget.limit - m.budget.used
	if remaining == 0 {
		return nil, ErrLimit
	}
	choices, err := content.Fit(m.ctx, m.r.prepared, m.r.session, f, content.FitRequest{
		Width: m.frames[index].ContentBox.W, Height: height, Continuation: cursor.continuation,
		Stop: stop, DeferVerticalBounds: true, MaxSteps: remaining}, fc05Backend{m})
	if err != nil {
		return nil, err
	}
	return choices, m.budget.after(m.ctx)
}

func (m *fc05Model) reachMain() error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	if !m.input.mainRemaining() {
		return nil
	}
	head := m.queue["main"][0]
	choices, err := m.fit(head, "main", m.input.data.fits["main"], m.ceilings[m.main])
	if err != nil {
		return err
	}
	for _, a := range choices {
		if !a.Progress() {
			continue
		}
		hits, err := m.r.fragmentAnchors(m.input, head, a.Fragment())
		if err != nil {
			return err
		}
		for _, src := range hits {
			for _, owner := range m.r.context.plan.anchors {
				if src == owner.Source {
					m.possible[owner.Target] = true
				}
			}
		}
	}
	return nil
}

func (m *fc05Model) notesPrefixes(index int, parts []fc05Part) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	queue := m.queue["notes"]
	if index < len(queue) {
		head := queue[index]
		branch := m.r.context.branches[head]
		if branch.Span == m.input.data.span && m.possible[branch.ID] {
			var cursor fitCursor
			if index == 0 {
				cursor = m.input.data.fits["notes"]
			}
			choices, err := m.fit(head, "notes", cursor, m.ceilings[m.notes])
			if err != nil {
				return err
			}
			for _, a := range choices {
				if !a.Progress() {
					continue
				}
				next := append(slices.Clone(parts), fc05Part{head, a})
				if a.Complete() {
					err = m.notesPrefixes(index+1, next)
				} else {
					err = m.resolve(next)
				}
				if err != nil {
					return err
				}
			}
		}
	}
	// Do not bypass an unactivated head. Extend complete items before offering
	// the shorter FIFO prefix; the empty selection is offered last.
	return m.resolve(parts)
}

func (m *fc05Model) compose(frame template.FrameInfo, parts []fc05Part, height float32) (content.FrameComposition, error) {
	if err := m.tick(&m.work.Compose); err != nil {
		return content.FrameComposition{}, err
	}
	fragments := make([]*content.FitFragment, len(parts))
	for i, p := range parts {
		fragments[i] = p.choice.Fragment()
	}
	c, err := content.ComposeFragments(frame.ContentBox.W, height, fragments)
	if err != nil {
		return c, err
	}
	return c, m.budget.after(m.ctx)
}

func (m *fc05Model) resolve(notes []fc05Part) error {
	measured, err := m.compose(m.frames[m.notes], notes, m.ceilings[m.notes])
	if err != nil || !measured.Fits {
		return err
	}
	if err := m.tick(&m.work.Geometry); err != nil {
		return err
	}
	g, err := m.t.ResolveHeights(m.ctx, []template.HeightRequirement{{Frame: m.frames[m.notes].ID, Occupied: measured.Extent.H}})
	if err != nil {
		return err
	}
	if err := m.budget.after(m.ctx); err != nil {
		return err
	}
	if g.Outcome() == template.GeometryRejected {
		return nil
	}
	frames := g.Frames()
	finalNotes, err := m.compose(frames[m.notes], notes, frames[m.notes].ContentBox.H)
	if err != nil || !finalNotes.Fits {
		return err
	}
	if m.input.mainRemaining() {
		head := m.queue["main"][0]
		choices, err := m.fit(head, "main", m.input.data.fits["main"], frames[m.main].ContentBox.H)
		if err != nil {
			return err
		}
		for _, a := range choices {
			if a.Progress() {
				if err := m.assess(frames, []fc05Part{{head, a}}, notes, finalNotes); err != nil {
					return err
				}
			}
		}
	}
	return m.assess(frames, nil, notes, finalNotes)
}

func (m *fc05Model) assess(frames []template.FrameInfo, main, notes []fc05Part, finalNotes content.FrameComposition) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	finalMain, err := m.compose(frames[m.main], main, frames[m.main].ContentBox.H)
	if err != nil || !finalMain.Fits {
		return err
	}
	x := newPageEnumeration(m.ctx, m.r, m.input, m.t)
	x.enumeration = m.ordinal
	m.ordinal++
	for i, f := range frames {
		x.frames[i].Frame = f
		x.facts.Frames[i].Width, x.facts.Frames[i].Height = float64(f.ContentBox.W), float64(f.ContentBox.H)
	}
	for _, v := range []struct {
		index    int
		parts    []fc05Part
		composed content.FrameComposition
	}{{m.main, main, finalMain}, {m.notes, notes, finalNotes}} {
		channel := frames[v.index].Flow
		x.frames[v.index].fragments, x.frames[v.index].extent = v.composed.Fragments, v.composed.Extent
		x.facts.Frames[v.index].Occupied = float64(v.composed.Extent.H)
		for _, p := range v.parts {
			a := p.choice
			hits, err := m.r.fragmentAnchors(m.input, p.head, a.Fragment())
			if err != nil {
				return err
			}
			for _, src := range hits {
				x.hits[src] = true
			}
			x.placed[m.r.context.branches[p.head].ID] = true
			x.steps = append(x.steps, headAdvance{channel, p.head, a.Complete(), a.End().Logical()})
			if a.Complete() {
				delete(x.cursors, channel)
			} else {
				x.cursors[channel] = fitCursor{a.Continuation(), a.End()}
			}
			if channel == "main" && (a.Complete() || a.StopReached()) {
				x.facts.MainFinishes, x.facts.MainFinishingFrame = true, v.index
			}
			for _, g := range a.Fragment().Paragraphs() {
				output, ok := g.Output.(content.ParagraphOutput)
				if !ok {
					return content.ErrPreparationProtocol
				}
				x.facts.Fragments = append(x.facts.Fragments, ParagraphFragment{g.Group, v.index, output.LineCount(), !g.Complete || g.From != (layout.ParagraphPosition{})})
			}
		}
	}
	// Reuse factual activation, immutable advancement, scoring and local ranking;
	// provisional reachability never enters x.hits or its successor state.
	if err := x.assess(); err != nil {
		return err
	}
	if x.best == nil {
		return nil
	}
	m.report.Choices = append(m.report.Choices, x.best)
	prefer := m.report.Best == nil
	if !prefer {
		order, err := CompareLocal(x.bestRank, m.bestRank)
		if err != nil {
			return err
		}
		prefer = order < 0
	}
	if prefer {
		m.report.Best, m.bestRank = x.best, x.bestRank
	}
	return nil
}
