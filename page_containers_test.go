package pagelayout

import (
	"context"
	"errors"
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
