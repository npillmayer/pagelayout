package pagelayout

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

type pageContainerProbe struct {
	calls  int
	cancel context.CancelFunc
}

func (p *pageContainerProbe) MeasureContainer(context.Context, layout.Capability, layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	p.calls++
	return layout.IntrinsicWidths{MinContent: 1, MaxContent: 2}, nil
}
func (p *pageContainerProbe) ComposeContainer(_ context.Context, _ layout.Capability, q layout.ContainerRequest) (layout.Box, error) {
	p.calls++
	if p.cancel != nil {
		p.cancel()
	}
	return layout.EmptyBox(q.Width, 1)
}

func TestPageContainersShareAttemptBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probe := &pageContainerProbe{}
	budget := &workBudget{limit: 2}
	adapter := pageContainers{probe, budget}
	key, _ := layout.NewCapability("probe")
	req := layout.ContainerRequest{Width: 100}
	if _, err := adapter.MeasureContainer(ctx, key, req); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.ComposeContainer(ctx, key, req); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.MeasureContainer(ctx, key, req); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if _, err := adapter.ComposeContainer(ctx, key, req); !errors.Is(err, ErrLimit) || probe.calls != 2 {
		t.Fatal(probe.calls, err)
	}
	probe.cancel = cancel
	adapter.budget = &workBudget{limit: 2}
	if _, err := adapter.ComposeContainer(ctx, key, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestContentHeightRejectsResponsiveHostBeforeFitting(t *testing.T) {
	b := new(pageBackend)
	p, s, err := content.PrepareText(content.TextRequest{Text: "backup", Style: textstyle.Initial(), Origin: content.GeneratedOrigin{Name: "warning"}}, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g := p.Groups()[0]
	from, err := p.ParagraphChild(g.Owner, content.FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	item, err := content.NewPreparedInput(p, g.Group, from)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := layout.NewCapability("backup")
	decl, err := content.NewContainerDeclaration(key, item)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none"><p style="margin:0">A<a href="#a" data-flow-anchor>B</a></p><div></div><aside id="a" style="flow-into:notes">ab</aside></body>`), content.LoadOptions{ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
		return decl, src.Name == "div", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	probe := new(pageContainerProbe)
	run, err := NewPagination(PaginationConfig{Plan: plan, Catalog: fc05Catalog(t, fc06Fixture(t, "newly-reachable")), Prepared: prepared, Session: session, Fitter: b, Containers: probe})
	if err != nil {
		t.Fatal(err)
	}
	out, err := run.PageAttempt(t.Context(), run.InitialState(), "dynamic")
	if !errors.Is(err, ErrUnsupported) || out.Candidate() != nil || probe.calls != 0 || b.calls != 0 {
		t.Fatal(out, err, probe.calls, b.calls)
	}
}

func TestPageArrangementBudget(t *testing.T) {
	b := new(pageBackend)
	cfg, _ := arrangementPageConfig(t, pageRow, channelCatalog(t, []channelFrame{{"main", 80, 20}}), b)
	r := structuredRun(t, cfg)
	input := r.InitialState()
	tpl, _ := cfg.Catalog.Lookup("t0")
	ctx := t.Context()
	main := r.fitters[cfg.Plan.Document().Residual().Root]

	// Isolate the delegated costs from the surrounding frame enumeration.
	x := newPageEnumeration(ctx, r, input, tpl)
	w, err := main.MeasureIntrinsic(ctx, r.prepared, r.session, content.IntrinsicRequest{Containers: x.containers, Width: 80}, x.backend)
	if err != nil || w != (layout.IntrinsicWidths{MinContent: 20, MaxContent: 200}) || x.budget.used != 3 || b.calls != 0 {
		t.Fatal("expected one measurement and two child calls", w, x.budget.used, err)
	}
	start := x.budget.used
	all, err := content.Fit(ctx, r.prepared, r.session, main, content.FitRequest{Containers: x.containers, Width: 80, Height: 20, DeferVerticalBounds: true}, x.backend)
	// R offers a partial alternative as well as a complete one. Both count.
	if err != nil || len(all) != 1 || !all[0].Complete() || x.budget.used-start != 1+2+3 || b.calls != 2 {
		t.Fatal("expected one composition, two child fits and three yields", len(all), x.budget.used-start, err)
	}

	x = newPageEnumeration(ctx, r, input, tpl)
	if err := x.channels(0); err != nil || x.best == nil || !x.best.Successor().DocumentComplete() {
		t.Fatal("reference attempt", err)
	}
	cost := x.budget.used
	t.Logf("successful static page attempt used %d local steps", cost)
	limits := DefaultWorkLimits()
	cfg.Limits = &limits
	limits.LocalSteps = cost - 1
	limited := structuredRun(t, cfg)
	out, err := limited.PageAttempt(ctx, limited.InitialState(), "t0")
	var detail *PaginationError
	if !errors.Is(err, ErrLimit) || !errors.As(err, &detail) || detail.Kind != LimitReached || detail.Location.Template != "t0" ||
		out.Outcome() != 0 || out.Candidate() != nil {
		t.Fatal("incomplete enumeration published a result or lost the limit", out.Outcome(), err)
	}
	limits.LocalSteps = cost
	exact := structuredRun(t, cfg)
	if !attempt(t, exact, exact.InitialState(), "t0").Successor().DocumentComplete() || b.prepared != 2 {
		t.Fatal("exact budget failed or changed the preparation")
	}
}

func TestPageArrangementSequenceBudget(t *testing.T) {
	const body = `<article><section><p>1</p><p>23</p><p>4</p></section><div>R</div></article>`
	b := new(pageBackend)
	cfg := preparePagePrefix(t, body, channelCatalog(t, []channelFrame{{"main", 80, 50}}), b, true)
	probe := bindPageColumns(t, &cfg, 0)
	cfg.Containers = probe
	r := structuredRun(t, cfg)
	tpl, _ := cfg.Catalog.Lookup("t0")
	x := newPageEnumeration(t.Context(), r, r.InitialState(), tpl)
	main := r.fitters[cfg.Plan.Document().Residual().Root]
	_, err := main.MeasureIntrinsic(t.Context(), cfg.Prepared, cfg.Session, content.IntrinsicRequest{Containers: x.containers, Width: 80}, x.backend)
	if err != nil || x.budget.used != 1+5 || b.calls != 0 {
		t.Fatal("expected a measurement plus H, P1, P2, P3 and R", x.budget.used, err)
	}
	start := x.budget.used
	q := content.FitRequest{Containers: x.containers, Width: 80, Height: 50}
	all, err := content.Fit(t.Context(), cfg.Prepared, cfg.Session, main, q, x.backend)
	// Each character yields a choice, including the unselected split of P2.
	if err != nil || len(all) != 1 || !all[0].Complete() || x.budget.used-start != 1+5+6 || b.calls != 5 {
		t.Fatal("expected one composition, five child fits and six yields", x.budget.used-start, err)
	}
	t.Logf("page budget charged %d for the five groups and their formatter, %d for composition, fits and yields", start, x.budget.used-start)

	// Allow just the measured composition cost for the entire page.
	// Page setup and dispatch leave too few steps to traverse W.
	limits := DefaultWorkLimits()
	limits.LocalSteps = x.budget.used - start
	cfg.Limits = &limits
	limited := structuredRun(t, cfg)
	input := limited.InitialState()
	out, err := limited.PageAttempt(t.Context(), input, "t0")
	var ext *layout.ExtensionError
	if !errors.Is(err, ErrLimit) || !errors.Is(err, layout.ErrFitLimit) || !errors.As(err, &ext) ||
		ext.Capability != probe.key || out.Candidate() != nil || out.Outcome() != 0 {
		t.Fatal("expected a work limit inside the row and no page", err)
	}
	result, err := limited.Paginate(t.Context(), input)
	if !errors.Is(err, ErrLimit) || result.LastSearch().Outcome() != SearchLimited || result.State() != input ||
		result.LastSearch().Selected() != nil || result.LastSearch().Incumbent() != nil || len(result.Spans()) != 0 {
		t.Fatal("limited search consumed the row or reported infeasibility", err)
	}
	if !attempt(t, r, r.InitialState(), "t0").Successor().DocumentComplete() || b.prepared != 5 {
		t.Fatal("retry with the original budget failed or repeated preparation")
	}
}

// Record the cap received by the native view without relying on a particular
// number of traversal steps in the CSS fitter.
type cappedPageChildren struct {
	content.ChildLayouts
	steps []uint64
}

func (c *cappedPageChildren) Layout(_ context.Context, _ int, _ float32, steps uint64) (layout.Box, error) {
	c.steps = append(c.steps, steps)
	return layout.EmptyBox(40, 10)
}

type pageCapProbe struct {
	pageContainerProbe
	budget *workBudget
}

func (p *pageCapProbe) ComposeArrangement(ctx context.Context, _ layout.Capability, _ layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	// Charge the last remaining work between trials and deliberately ignore
	// the failed final request. It must still invalidate the composition.
	for _, maxSteps := range []uint64{0, 1, 100, 0} {
		_, _ = v.Layout(ctx, 0, 40, maxSteps)
		if p.budget.used < p.budget.limit {
			if err := p.budget.before(ctx); err != nil {
				return layout.Box{}, err
			}
		}
	}
	return layout.EmptyBox(80, 10)
}

func (p *pageCapProbe) MeasureArrangement(context.Context, layout.Capability, layout.ContainerRequest, content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	p.cancel()
	return layout.IntrinsicWidths{MaxContent: 100}, nil
}

func TestPageArrangementDispatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	budget := &workBudget{limit: 4}
	probe := &pageCapProbe{budget: budget}
	probe.cancel = cancel
	adapter := pageContainers{probe, budget}
	key, _ := layout.NewCapability("probe")
	req := layout.ContainerRequest{Width: 80}
	children := new(cappedPageChildren)
	box, err := adapter.ComposeArrangement(ctx, key, req, children)
	if box.Valid() || !errors.Is(err, ErrLimit) || !slices.Equal(children.steps, []uint64{3, 1, 1}) {
		t.Fatal("unexpected child limits or ignored exhaustion", children.steps, err)
	}
	if _, err := adapter.MeasureArrangement(ctx, key, req, nil); !errors.Is(err, ErrLimit) || ctx.Err() != nil {
		t.Fatal("exhausted measurement was dispatched", err)
	}
	budget.used = 0
	adapter.executor = &probe.pageContainerProbe
	var ext *layout.ExtensionError
	if _, err := adapter.MeasureArrangement(ctx, key, req, nil); !errors.Is(err, layout.ErrUnsupportedCapability) ||
		!errors.As(err, &ext) || ext.Capability != key || ext.Op != "measure" || probe.calls != 0 {
		t.Fatal("measurement fell through to generated execution", err)
	}
	adapter.executor = probe
	if w, err := adapter.MeasureArrangement(ctx, key, req, nil); !errors.Is(err, context.Canceled) || w != (layout.IntrinsicWidths{}) {
		t.Fatal("published a cancelled measurement", w, err)
	}
}
