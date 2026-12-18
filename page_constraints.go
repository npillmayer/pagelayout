package pagelayout

// Constrained enumeration fits FIFO secondary prefixes at proven finite ceilings,
// resolves their height vector once, and refits main at the resolved geometry.
// Reachability is provisional; only final fragments establish activation.

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"golang.org/x/net/html"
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
	ctx       context.Context
	r         *Pagination
	input     State
	t         *template.Template
	work      constrainedWork
	budget    workBudget
	frames    []template.FrameInfo
	main      []int // source-ordered main receiver indexes
	secondary []int // source-ordered receivers, one per secondary channel
	sizing    []template.FrameSizing
	ceilings  []float32
	queue     map[string][]content.Box
	possible  map[BranchID]bool
	best      *Candidate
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
		err = m.reachSecondary()
	}
	if err == nil {
		err = m.secondaryPrefixes(0, 0, nil, make([][]constrainedPart, len(m.secondary)))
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
	m.sizing = m.t.Sizing()
	if len(m.frames) < 2 || len(m.frames) > 4 || len(m.sizing) != len(m.frames) || len(m.r.context.channels) < 2 || len(m.r.context.channels) > 3 {
		return unsupported("requires one or two main receivers and one receiver for each of one or two secondary channels")
	}
	seen := map[string]bool{}
	marked := false
	m.ceilings = make([]float32, len(m.frames))
	for i, f := range m.frames {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		switch f.Flow {
		case "main":
			if len(m.main) == 2 || m.sizing[i].ContentHeight {
				return unsupported("requires one or two unmarked main receivers")
			}
			m.main = append(m.main, i)
		default:
			if seen[f.Flow] || !slices.Contains(m.r.context.channels, f.Flow) {
				return unsupported("requires one receiver per document secondary channel")
			}
			seen[f.Flow] = true
			marked = marked || m.sizing[i].ContentHeight
			m.secondary = append(m.secondary, i)
		}
		var err error
		m.ceilings[i], err = receivingCeiling(m.t.Page(), f, m.sizing[i])
		if err != nil {
			return err
		}
	}
	if len(m.main) == 0 || len(m.secondary) != len(m.r.context.channels)-1 || !marked {
		return unsupported("requires main and every secondary receiver, with at least one content-height secondary")
	}
	doc := m.r.prepared.Document()
	for _, b := range m.r.context.plan.branches {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		if err := m.validateMaterial(doc, b); err != nil {
			return err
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

// Secondary branches have one root paragraph. Main may instead contain a flat
// sequence of direct P children, enabling source span stops without admitting
// arbitrary nested block geometry. Source records identify those authored owners;
// groups and their styles still come from the normalized projection.
func (m *constrainedEnumeration) validateMaterial(doc *content.Document, b PlanBranch) error {
	unsupported := func(reason string) error { return fmt.Errorf("%w: content-height fitting %s", ErrUnsupported, reason) }
	checkStyle := func(box content.Box) error {
		info, _ := box.Info()
		s := info.Constraints
		if s.Fixed != nil || s.Position != layout.PositionStatic || s.Width.Kind != layout.LenAuto {
			return unsupported("requires static, auto-width content blocks")
		}
		for _, e := range []layout.EdgeLengths{s.Margin, s.Padding, s.Border} {
			for _, l := range []layout.Length{e.Top, e.Right, e.Bottom, e.Left} {
				if l.Kind != layout.LenPx || l.Value < 0 || !finiteNumber(float64(l.Value)) {
					return unsupported("requires nonnegative absolute content edges")
				}
			}
			if e.Left.Value != 0 || e.Right.Value != 0 || b.Channel == "main" && (e.Top.Value != 0 || e.Bottom.Value != 0) {
				return unsupported("requires zero horizontal content edges and zero main vertical edges")
			}
		}
		return nil
	}
	if err := checkStyle(b.Material.Root); err != nil {
		return err
	}
	groups := doc.Groups(b.Material.Tree)
	flat := len(groups) == 1 && groups[0].Owner == b.Material.Root
	if len(groups) == 0 || !flat && b.Channel != "main" {
		return unsupported("requires one root paragraph per secondary branch")
	}
	owners := map[layout.NodeID]bool{}
	for _, g := range groups {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		if len(g.Atomics) != 0 {
			return unsupported("does not support atomics")
		}
		// Even a single paragraph supplied on body has an anonymous
		// owner inside the host, outside the flat authored profile.
		if g.Generated.Valid() {
			return unsupported("does not support structured paragraph hosts")
		}
		if !flat {
			info, _ := g.Owner.Info()
			source, ok := doc.NodeSource(info.Source.NodeID)
			if !ok || source.Name != "p" || source.Parent != b.Material.Source.NodeID || owners[source.Source.NodeID] {
				return unsupported("requires a root paragraph or direct, non-nested main P paragraphs")
			}
			owners[source.Source.NodeID] = true
			if err := checkStyle(g.Owner); err != nil {
				return err
			}
		}
		input, ok := m.r.prepared.Input(g.Group)
		if !ok {
			return content.ErrPreparationProtocol
		}
		if err := validateDynamicWhitespace(input); err != nil {
			return err
		}
		if input.Text == "" {
			return unsupported("does not support empty source paragraphs")
		}
		for _, ch := range input.Text {
			if ch > 127 {
				return unsupported("currently requires ASCII paragraph text")
			}
		}
	}
	if !flat {
		root, _ := doc.NodeSource(b.Material.Source.NodeID)
		for _, id := range root.Children {
			s, _ := doc.NodeSource(id)
			// A retained element outside the paragraph owners would introduce an
			// unexamined block (including an empty one). Text whitespace can vanish
			// during normalization; any nonempty root group was rejected above.
			if s.Tree == b.Material.Tree && s.Kind == html.ElementNode && !owners[id] {
				return unsupported("requires only direct main P paragraphs")
			}
		}
	}
	return nil
}

// Secondary ownership extends the ceiling event union conservatively. It does
// not assert that an owner can fit or bypass a FIFO head. Final assessment uses
// actual fragment events and rejects every placed target without a reached owner.
func (m *constrainedEnumeration) reachSecondary() error {
	for changed := true; changed; {
		changed = false
		for _, a := range m.r.context.plan.anchors {
			owner := m.r.context.plan.branches[int(a.OwnerBranch)-1]
			if owner.Channel == "main" {
				continue
			}
			if err := m.tick(&m.work.Explore); err != nil {
				return err
			}
			if a.Span == m.input.data.span && m.possible[owner.ID] && !m.possible[a.Target] {
				m.possible[a.Target] = true
				changed = true
			}
		}
	}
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

func (m *constrainedEnumeration) secondaryPrefixes(receiver, index int, parts []constrainedPart, selected [][]constrainedPart) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	frame := m.secondary[receiver]
	channel := m.frames[frame].Flow
	queue := m.queue[channel]
	choose := func(parts []constrainedPart) error {
		selected[receiver] = parts
		defer func() { selected[receiver] = nil }()
		if receiver+1 == len(m.secondary) {
			return m.resolve(selected)
		}
		return m.secondaryPrefixes(receiver+1, 0, nil, selected)
	}
	if index < len(queue) {
		head := queue[index]
		branch := m.r.context.branches[head]
		if branch.Span == m.input.data.span && m.possible[branch.ID] {
			var cursor fitCursor
			if index == 0 {
				cursor = m.input.data.fits[channel]
			}
			choices, err := m.fit(head, frame, cursor, m.ceilings[frame])
			if err != nil {
				return err
			}
			for _, a := range choices {
				if !a.Progress() {
					continue
				}
				next := append(slices.Clone(parts), constrainedPart{head, a})
				if a.Complete() {
					err = m.secondaryPrefixes(receiver, index+1, next, selected)
				} else {
					err = choose(next)
				}
				if err != nil {
					return err
				}
			}
		}
	}
	// Do not bypass an unactivated head. Extend complete items before offering
	// the shorter FIFO prefix; the empty selection is offered last.
	return choose(parts)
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

func (m *constrainedEnumeration) resolve(secondary [][]constrainedPart) (err error) {
	where := DiagnosticLocation{Template: m.t.ID()}
	if len(m.secondary) == 1 {
		f := m.frames[m.secondary[0]]
		where.Frame, where.Channel = f.ID, f.Flow
	}
	defer func() {
		if err != nil {
			err = pageExecutionError(where, err)
		}
	}()
	var requirements []template.HeightRequirement
	for si, index := range m.secondary {
		measured, err := m.compose(m.frames[index], secondary[si], m.ceilings[index])
		if err != nil || !measured.Fits {
			return err
		}
		if m.sizing[index].ContentHeight {
			requirements = append(requirements, template.HeightRequirement{Frame: m.frames[index].ID, Occupied: measured.Extent.H})
		}
	}
	if err := m.tick(&m.work.Geometry); err != nil {
		return err
	}
	g, err := m.t.ResolveHeights(m.ctx, requirements)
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
	composed := make([]content.FrameComposition, len(m.secondary))
	for si, index := range m.secondary {
		composed[si], err = m.compose(frames[index], secondary[si], frames[index].ContentBox.H)
		if err != nil || !composed[si].Fits {
			return err
		}
	}
	return m.mainPrefixes(frames, 0, m.input.data.fits["main"], !m.input.mainRemaining(), make([][]constrainedPart, len(m.main)), secondary, composed)
}

// Enumerate at the final dimensions from the original input cursor. Each partial
// prefix carries its own checkpoint into the next receiver at that receiver's
// width. Empty placement keeps the cursor; completion leaves later frames empty.
func (m *constrainedEnumeration) mainPrefixes(frames []template.FrameInfo, chainIndex int, cursor fitCursor, done bool, parts, secondary [][]constrainedPart, composed []content.FrameComposition) error {
	// Leaf assessments already count final-pair visits. Charge interior chain
	// visits separately, preserving the single-receiver accounting contract.
	if chainIndex+1 < len(m.main) {
		if err := m.tick(&m.work.Explore); err != nil {
			return err
		}
	}
	if chainIndex == len(m.main) || done {
		return m.assess(frames, parts, secondary, composed)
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
		err := m.mainPrefixes(frames, chainIndex+1, fitCursor{a.Continuation(), a.End()}, a.Complete() || a.StopReached(), parts, secondary, composed)
		parts[chainIndex] = nil
		if err != nil {
			return err
		}
	}
	return m.mainPrefixes(frames, chainIndex+1, cursor, false, parts, secondary, composed)
}

func (m *constrainedEnumeration) assess(frames []template.FrameInfo, main, secondary [][]constrainedPart, secondaryComposed []content.FrameComposition) error {
	if err := m.tick(&m.work.Explore); err != nil {
		return err
	}
	type selection struct {
		index    int
		parts    []constrainedPart
		composed content.FrameComposition
	}
	selected := make([]selection, 0, len(frames))
	for ci, index := range m.main {
		composed, err := m.compose(frames[index], main[ci], frames[index].ContentBox.H)
		if err != nil || !composed.Fits {
			return err
		}
		selected = append(selected, selection{index, main[ci], composed})
	}
	for si, index := range m.secondary {
		selected = append(selected, selection{index, secondary[si], secondaryComposed[si]})
	}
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

// Keep the dynamic-height family's ceiling/exhaustive proof on normal policy.
// This guard precedes all exploratory fitting, including empty pre scopes.
func validateDynamicWhitespace(input content.GroupInput) error {
	unsupported := func() error {
		return fmt.Errorf("%w: content-height fitting requires normal whitespace without text overflow", ErrUnsupported)
	}
	if input.AllowTextOverflow || input.TextStyle.WhiteSpace != "normal" || !input.Whitespace.NormalOnly() {
		return unsupported()
	}
	for _, s := range input.Styles {
		if s.Style.WhiteSpace != "normal" {
			return unsupported()
		}
	}
	return nil
}
