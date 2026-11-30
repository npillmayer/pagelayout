package pagelayout

// Constrained enumeration fits each FIFO notes prefix at a proven finite ceiling,
// resolves its geometry once, and refits main at the resolved height. Reachability
// is provisional; only final fragments establish activation and advancement.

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

type constrainedWork struct {
	Explore, Fit, Measure, Paragraph, Alternatives, Compose, Geometry uint64
}

func (w constrainedWork) total() uint64 {
	return w.Explore + w.Fit + w.Measure + w.Paragraph + w.Alternatives + w.Compose + w.Geometry
}

type constrainedPart struct {
	head   content.Box
	choice content.FitAlternative
}

type constrainedEnumeration struct {
	ctx      context.Context
	r        *Pagination
	input    State
	t        *template.Template
	work     constrainedWork
	budget   workBudget
	frames   []template.FrameInfo
	main     []int // source-ordered main receiver indexes
	notes    int
	ceilings []float32
	queue    map[string][]content.Box
	possible map[BranchID]bool
	best     *Candidate
	// visit is an optional internal observer of provisional, fully assessed choices.
	// Callers must discard observations if enumeration fails. It never runs delivery.
	visit    func(*Candidate)
	backend  *pageFitter
	bestRank LocalRank
	ordinal  uint64
}

// Page containment allows y >= -t and y+h <= H+t. Its axis-aware tolerance
// satisfies t <= H/2, so every published border height is <= 2H. Subtract fixed
// edges, intersect an explicit content maximum, and round upward once. This
// conservative bound needs neither preferred heights nor solver sampling.
func receivingCeiling(page template.PageInfo, f template.FrameInfo, s template.FrameSizing) (float32, error) {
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

func newConstrainedEnumeration(ctx context.Context, r *Pagination, input State, t *template.Template) (*constrainedEnumeration, error) {
	m := &constrainedEnumeration{ctx: ctx, r: r, input: input, t: t, budget: workBudget{limit: r.context.limits.LocalSteps}}
	if err := m.validate(); err != nil {
		return nil, err
	}
	m.backend = &pageFitter{backend: r.backend, budget: &m.budget, ctx: ctx, work: &m.work}
	return m, nil
}

func (m *constrainedEnumeration) enumerate() error {
	err := m.reachMain()
	if err == nil {
		err = m.notesPrefixes(0, nil)
	}
	if err == nil {
		err = m.budget.after(m.ctx)
	}
	if err != nil {
		// A checked provisional best cannot stand in for complete enumeration.
		m.best = nil
	}
	return err
}

func (m *constrainedEnumeration) validate() error {
	unsupported := func(reason string) error {
		return fmt.Errorf("%w: content-height fitting %s", ErrUnsupported, reason)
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
	if (len(m.frames) < 2 || len(m.frames) > 3) || len(sizing) != len(m.frames) || len(m.r.context.plan.spans) != 1 || !slices.Equal(m.r.context.channels, []string{"main", "notes"}) {
		return unsupported("requires one or two main receivers, one notes receiver, one span and exactly main/notes channels")
	}
	m.notes = -1
	m.ceilings = make([]float32, len(m.frames))
	for i, f := range m.frames {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		switch f.Flow {
		case "main":
			if len(m.main) == 2 || sizing[i].ContentHeight {
				return unsupported("requires one or two unmarked main receivers")
			}
			m.main = append(m.main, i)
		case "notes":
			if m.notes >= 0 || !sizing[i].ContentHeight {
				return unsupported("requires one content-height notes receiver")
			}
			m.notes = i
		default:
			return unsupported("only supports main/notes receivers")
		}
		var err error
		m.ceilings[i], err = receivingCeiling(m.t.Page(), f, sizing[i])
		if err != nil {
			return err
		}
	}
	if len(m.main) == 0 || m.notes < 0 {
		return unsupported("requires both a main and a notes receiver")
	}
	for _, a := range m.r.context.plan.anchors {
		if m.r.context.plan.branches[int(a.OwnerBranch)-1].Channel != "main" || m.r.context.plan.branches[int(a.Target)-1].Channel != "notes" {
			return unsupported("requires directly main-owned notes")
		}
	}
	doc := m.r.prepared.Document()
	for _, b := range m.r.context.plan.branches {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		groups := doc.Groups(b.Material.Tree)
		if len(groups) != 1 || groups[0].Owner != b.Material.Root || len(groups[0].Atomics) != 0 {
			return unsupported("requires one root-owned paragraph per branch without atomics or nested block groups")
		}
		input, ok := m.r.prepared.Input(groups[0].Group)
		if !ok {
			return content.ErrPreparationProtocol
		}
		if input.Text == "" {
			return unsupported("does not support empty source paragraphs")
		}
		for _, ch := range input.Text {
			if ch > 127 {
				return unsupported("currently requires ASCII paragraph text")
			}
		}
		info, _ := b.Material.Root.Info()
		style := info.Constraints
		if style.Fixed != nil || style.Position != layout.PositionStatic || style.Width.Kind != layout.LenAuto {
			return unsupported("requires static, auto-width content roots")
		}
		for _, e := range []layout.EdgeLengths{style.Margin, style.Padding, style.Border} {
			for _, l := range []layout.Length{e.Top, e.Right, e.Bottom, e.Left} {
				if l.Kind != layout.LenPx || l.Value < 0 || !finiteNumber(float64(l.Value)) {
					return unsupported("requires nonnegative absolute content-root edges")
				}
			}
			if e.Left.Value != 0 || e.Right.Value != 0 || b.Channel == "main" && (e.Top.Value != 0 || e.Bottom.Value != 0) {
				return unsupported("requires zero horizontal content-root edges and zero main vertical edges")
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

func (m *constrainedEnumeration) tick(counter *uint64) error {
	if err := m.budget.before(m.ctx); err != nil {
		return err
	}
	(*counter)++
	return nil
}

func (m *constrainedEnumeration) fit(head content.Box, index int, cursor fitCursor, height float32) (choices []content.FitAlternative, err error) {
	channel := m.frames[index].Flow
	defer func() {
		if err != nil {
			err = pageExecutionError(DiagnosticLocation{Template: m.t.ID(), Frame: m.frames[index].ID, Channel: channel, Box: head, Position: cursor.end.Logical()}, err)
		}
	}()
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
	if channel == "main" {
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
	choices, err = content.Fit(m.ctx, m.r.prepared, m.r.session, f, content.FitRequest{
		Width: m.frames[index].ContentBox.W, Height: height, Continuation: cursor.continuation,
		Stop: stop, DeferVerticalBounds: true, MaxSteps: remaining}, m.backend)
	if err != nil {
		return nil, err
	}
	return choices, m.budget.after(m.ctx)
}

func (m *constrainedEnumeration) reachMain() error {
	return m.reachMainFrame(0, m.input.data.fits["main"])
}

// Explore all exact paths, including skipping a receiver. Events are accumulated
// only as a reachability overestimate; no provisional fragments advance state.
func (m *constrainedEnumeration) reachMainFrame(chainIndex int, cursor fitCursor) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	if !m.input.mainRemaining() {
		return nil
	}
	index := m.main[chainIndex]
	head := m.queue["main"][0]
	choices, err := m.fit(head, index, cursor, m.ceilings[index])
	if err != nil {
		return err
	}
	for _, a := range choices {
		if !a.Progress() {
			continue
		}
		hits, err := m.r.fragmentAnchors(m.input, head, a.Fragment())
		if err != nil {
			return pageExecutionError(DiagnosticLocation{Template: m.t.ID(), Frame: m.frames[index].ID, Channel: "main", Box: head}, err)
		}
		for _, src := range hits {
			for _, owner := range m.r.context.plan.anchors {
				if src == owner.Source {
					m.possible[owner.Target] = true
				}
			}
		}
		if chainIndex+1 < len(m.main) && !a.Complete() && !a.StopReached() {
			if err := m.reachMainFrame(chainIndex+1, fitCursor{a.Continuation(), a.End()}); err != nil {
				return err
			}
		}
	}
	if chainIndex+1 < len(m.main) {
		return m.reachMainFrame(chainIndex+1, cursor)
	}
	return nil
}

func (m *constrainedEnumeration) notesPrefixes(index int, parts []constrainedPart) error {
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
			choices, err := m.fit(head, m.notes, cursor, m.ceilings[m.notes])
			if err != nil {
				return err
			}
			for _, a := range choices {
				if !a.Progress() {
					continue
				}
				next := append(slices.Clone(parts), constrainedPart{head, a})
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

func (m *constrainedEnumeration) compose(frame template.FrameInfo, parts []constrainedPart, height float32) (out content.FrameComposition, err error) {
	defer func() {
		if err != nil {
			err = pageExecutionError(DiagnosticLocation{Template: m.t.ID(), Frame: frame.ID, Channel: frame.Flow}, err)
		}
	}()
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

func (m *constrainedEnumeration) resolve(notes []constrainedPart) (err error) {
	defer func() {
		if err != nil {
			err = pageExecutionError(DiagnosticLocation{Template: m.t.ID(), Frame: m.frames[m.notes].ID, Channel: "notes"}, err)
		}
	}()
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
	return m.mainPrefixes(frames, 0, m.input.data.fits["main"], !m.input.mainRemaining(), make([][]constrainedPart, len(m.main)), notes, finalNotes)
}

// Enumerate at the final dimensions from the original input cursor. Each partial
// prefix carries its own checkpoint into the next receiver at that receiver's
// width. Empty placement keeps the cursor; completion leaves later frames empty.
func (m *constrainedEnumeration) mainPrefixes(frames []template.FrameInfo, chainIndex int, cursor fitCursor, done bool, parts [][]constrainedPart, notes []constrainedPart, finalNotes content.FrameComposition) error {
	// Leaf assessments already count final-pair visits. Charge interior chain
	// visits separately, preserving the single-receiver accounting contract.
	if chainIndex+1 < len(m.main) {
		if err := m.tick(&m.work.Explore); err != nil {
			return err
		}
	}
	if chainIndex == len(m.main) || done {
		return m.assess(frames, parts, notes, finalNotes)
	}
	index := m.main[chainIndex]
	head := m.queue["main"][0]
	choices, err := m.fit(head, index, cursor, frames[index].ContentBox.H)
	if err != nil {
		return err
	}
	for _, a := range choices {
		if !a.Progress() {
			continue
		}
		parts[chainIndex] = []constrainedPart{{head, a}}
		err := m.mainPrefixes(frames, chainIndex+1, fitCursor{a.Continuation(), a.End()}, a.Complete() || a.StopReached(), parts, notes, finalNotes)
		parts[chainIndex] = nil
		if err != nil {
			return err
		}
	}
	return m.mainPrefixes(frames, chainIndex+1, cursor, false, parts, notes, finalNotes)
}

func (m *constrainedEnumeration) assess(frames []template.FrameInfo, main [][]constrainedPart, notes []constrainedPart, finalNotes content.FrameComposition) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	type selection struct {
		index    int
		parts    []constrainedPart
		composed content.FrameComposition
	}
	selected := make([]selection, 0, len(m.main)+1)
	for ci, index := range m.main {
		composed, err := m.compose(frames[index], main[ci], frames[index].ContentBox.H)
		if err != nil || !composed.Fits {
			return err
		}
		selected = append(selected, selection{index, main[ci], composed})
	}
	selected = append(selected, selection{m.notes, notes, finalNotes})
	x := newPageEnumeration(m.ctx, m.r, m.input, m.t)
	x.enumeration = m.ordinal
	m.ordinal++
	for i, f := range frames {
		x.frames[i].Frame = f
		x.facts.Frames[i].Width, x.facts.Frames[i].Height = float64(f.ContentBox.W), float64(f.ContentBox.H)
	}
	for _, v := range selected {
		x.frames[v.index].fragments, x.frames[v.index].extent = v.composed.Fragments, v.composed.Extent
		x.facts.Frames[v.index].Occupied = float64(v.composed.Extent.H)
		for _, p := range v.parts {
			if err := x.recordChoice(v.index, p.head, p.choice); err != nil {
				return pageExecutionError(DiagnosticLocation{Template: m.t.ID(), Frame: frames[v.index].ID, Channel: frames[v.index].Flow, Box: p.head}, err)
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
	if m.visit != nil {
		m.visit(x.best)
	}
	prefer := m.best == nil
	if !prefer {
		order, err := CompareLocal(x.bestRank, m.bestRank)
		if err != nil {
			return err
		}
		prefer = order < 0
	}
	if prefer {
		m.best, m.bestRank = x.best, x.bestRank
	}
	return nil
}
