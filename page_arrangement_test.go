package pagelayout

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

// The page backend puts each character on its own 10px line. The row
// occupies 20px while the same two ordinary blocks occupy 30px.
const pageRow = "<article><div>L</div><div>RR</div></article>"

type pageColumns struct {
	pageContainerProbe
	key       layout.Capability
	host      content.Box
	inputs    []content.PreparedInput
	widths    []float32
	saved     content.ChildLayouts
	afterLeft func(float32) error
	steps     uint64
	invalid   bool
}

func arrangementPageConfig(t *testing.T, body string, catalog *template.Catalog, backend *pageBackend) (PaginationConfig, *pageColumns) {
	t.Helper()
	cfg := interiorPageConfig(t, body, catalog, backend)
	probe := bindPageColumns(t, &cfg, 0)
	cfg.Containers = probe
	return cfg, probe
}

func bindPageColumns(t *testing.T, cfg *PaginationConfig, index int) *pageColumns {
	t.Helper()
	host := preparedPageChildren(t, cfg.Prepared, cfg.Plan.Document().Residual().Root)[index]
	key, err := layout.NewCapability("page columns")
	if err != nil {
		t.Fatal(err)
	}
	probe := &pageColumns{key: key, host: host.Root(), inputs: preparedPageChildren(t, cfg.Prepared, host.Root())}
	// A prefixed section uses the same opening keep as prefixPageConfig.
	// Only the article receives a main-flow binding.
	for i, child := range probe.inputs {
		if h, ok := cfg.Prepared.Prefix(child.Root()); ok {
			leaves := append([]content.PreparedInput{h}, preparedPageChildren(t, cfg.Prepared, child.Root())...)
			probe.inputs[i], err = content.BindSequenceChild(host, child, []layout.ParagraphKeep{{Start: 0, End: 2}}, leaves...)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	in, err := content.BindArrangement(host, key, probe.inputs...)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Interiors = append(cfg.Interiors, in)
	return probe
}

// Inspect the original wrapper without walking the interior for paint.
func selectedPageRow(t *testing.T, c *Candidate, host content.Box) *content.FitFragment {
	t.Helper()
	var result *content.FitFragment
	for _, frame := range c.Page().Frames() {
		for _, f := range frame.Fragments() {
			if box, ok := f.Selected(host); ok {
				wrapper, placed := box.Container()
				if result != nil || !placed || !wrapper.First || !wrapper.Last ||
					!box.Interior().Valid() || len(box.Children()) != 0 {
					t.Fatal("expected a single complete interior at the original host")
				}
				result = f
			}
		}
	}
	if result == nil {
		t.Fatal("missing row")
	}
	return result
}

func (p *pageColumns) MeasureArrangement(ctx context.Context, key layout.Capability, req layout.ContainerRequest, v content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	if _, ok := v.(content.ChildLayouts); ok {
		return layout.IntrinsicWidths{}, errors.New("measurement exposed layout")
	}
	if err := v.Check(key, p.inputs...); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	var sum layout.IntrinsicWidths
	for i := range p.inputs {
		w, err := v.Measure(ctx, i, req.Width/2)
		if err != nil {
			return layout.IntrinsicWidths{}, err
		}
		sum.MinContent += w.MinContent
		sum.MaxContent += w.MaxContent
	}
	return sum, nil
}

func (p *pageColumns) ComposeArrangement(ctx context.Context, key layout.Capability, req layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	p.widths = append(p.widths, req.Width)
	p.saved = v
	if err := v.Check(key, p.inputs...); err != nil {
		return layout.Box{}, err
	}
	l, err := v.Layout(ctx, 0, req.Width/2, p.steps)
	if err != nil {
		return layout.Box{}, err
	}
	if p.afterLeft != nil {
		if err := p.afterLeft(req.Width); err != nil {
			return layout.Box{}, err
		}
	}
	r, err := v.Layout(ctx, 1, req.Width/2, p.steps)
	if err != nil {
		return layout.Box{}, err
	}
	if p.invalid {
		return l, nil // wrong allocation width
	}
	return layout.HBox(l, r)
}

func TestPageArrangement(t *testing.T) {
	b := new(pageBackend)
	short, narrow := channelFrame{"main", 100, 19}, channelFrame{"main", 80, 20}
	cfg, probe := arrangementPageConfig(t, pageRow, channelCatalog(t, []channelFrame{short}, []channelFrame{narrow}, []channelFrame{short, narrow}), b)
	r := structuredRun(t, cfg)
	root := cfg.Plan.Document().Residual().Root
	main := r.fitters[root]
	input := r.InitialState()
	before := input.Info()
	cfg.Interiors, cfg.Containers = nil, nil
	ordinary := structuredRun(t, cfg)
	checkInteriorNoFit(t, r, input, "t0")
	for i, id := range []string{"t1", "t2"} {
		c := attempt(t, r, input, id)
		frames := c.Page().Frames()
		if !c.Successor().DocumentComplete() || len(frames) != i+1 || len(frames[i].Fragments()) != 1 || frames[i].Extent().H != 20 ||
			i == 1 && (len(frames[0].Fragments()) != 0 || frames[0].Extent() != (layout.InlineExtent{})) {
			t.Fatalf("%s: expected one row in the narrow receiver", id)
		}
		if _, ok := frames[i].Fragments()[0].Selected(probe.host); !ok {
			t.Fatal("lost the original host")
		}
		if _, err := probe.saved.Layout(t.Context(), 0, 40, 0); !errors.Is(err, content.ErrExpiredChildAccess) {
			t.Fatal("retained child access", err)
		}
		control := attempt(t, ordinary, ordinary.InitialState(), "t1")
		if pageText(control.Page()) != "LR" || control.Successor().DocumentComplete() {
			t.Fatal("the ordinary program must still split R")
		}
	}
	if !main.Contains(probe.host) || main.Contains(probe.inputs[1].Root()) || !ordinary.fitters[root].Contains(probe.inputs[1].Root()) {
		t.Fatal("only the ordinary main program should contain R directly")
	}
	if !slices.Equal(probe.widths, []float32{100, 80, 100, 80}) || probe.calls != 0 ||
		r.fitters[root] != main || b.prepared != 2 || !reflect.DeepEqual(before, input.Info()) {
		t.Fatal("unexpected trials, preparation or input mutation", probe.widths, b.prepared)
	}
}

func TestPageArrangementBounds(t *testing.T) {
	// The 20px row alone fits both receivers. The host shifts its
	// content down by one pixel, visible only after placement.
	const padded = `<article style="padding-top:1px"><div>L</div><div>RR</div></article>`
	cfg, probe := arrangementPageConfig(t, padded, channelCatalog(t,
		[]channelFrame{{"main", 80, 20}}, []channelFrame{{"main", 80, 21}}), new(pageBackend))
	r := structuredRun(t, cfg)
	input := r.InitialState()
	main := r.fitters[cfg.Plan.Document().Residual().Root]
	q := content.FitRequest{Containers: probe, Width: 80, Height: 20, DeferVerticalBounds: true}
	all, err := content.Fit(t.Context(), r.prepared, r.session, main, q, r.backend)
	if err != nil || len(all) != 1 || !all[0].Complete() {
		t.Fatal("expected a provisional vertical fit", len(all), err)
	}
	placed, err := content.ComposeFragments(80, 20, []*content.FitFragment{all[0].Fragment()})
	if err != nil || placed.Fits {
		t.Fatal("deferred overflow must fail final frame composition", err)
	}
	checkInteriorNoFit(t, r, input, "t0")
	if !attempt(t, r, input, "t1").Successor().DocumentComplete() {
		t.Fatal("the taller receiver should fit")
	}
}

func TestPageArrangementFailures(t *testing.T) {
	failure := errors.New("failed after left")
	for _, tc := range []struct {
		name  string
		kind  ErrorKind
		cause error
		calls int
	}{
		{"cancel between children", Cancelled, context.Canceled, 1},
		{"callback", ExecutionFailure, failure, 1},
		{"backend", ExecutionFailure, failure, 2},
		{"invalid allocation", ExecutionFailure, layout.ErrInvalidBox, 2},
		{"child cap", LimitReached, layout.ErrFitLimit, 0},
		{"missing executor", ExecutionFailure, layout.ErrUnsupportedCapability, 0},
		{"generated only", ExecutionFailure, layout.ErrUnsupportedCapability, 0},
		{"later receiver", ExecutionFailure, failure, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			b := new(pageBackend)
			cfg, probe := arrangementPageConfig(t, pageRow, channelCatalog(t, []channelFrame{{"main", 100, 20}, {"main", 80, 20}}), b)
			frame := template.FrameID(1)
			switch tc.name {
			case "cancel between children":
				probe.afterLeft = func(float32) error { cancel(); return nil }
			case "callback":
				probe.afterLeft = func(float32) error { return failure }
			case "backend":
				b.before = func(content.GroupFitRequest) error {
					if b.calls == 2 {
						return failure
					}
					return nil
				}
			case "invalid allocation":
				probe.invalid = true
			case "child cap":
				probe.steps = 1
			case "missing executor":
				cfg.Containers = nil
			case "generated only":
				cfg.Containers = &probe.pageContainerProbe
			case "later receiver":
				// The first receiver already produced a complete candidate.
				frame = 2
				probe.afterLeft = func(width float32) error {
					if width == 80 {
						return failure
					}
					return nil
				}
			}
			r := structuredRun(t, cfg)
			input := r.InitialState()
			before := input.Info()
			out, err := r.PageAttempt(ctx, input, "t0")
			var page *PaginationError
			var prep *content.PreparationError
			var ext *layout.ExtensionError
			if out.Candidate() != nil || out.Outcome() != 0 || !errors.Is(err, tc.cause) || !errors.As(err, &page) ||
				page.Kind != tc.kind || page.Location.Template != "t0" || page.Location.Frame != frame || page.Location.Channel != "main" ||
				page.Location.Box != cfg.Plan.Document().Residual().Root || !errors.As(err, &prep) || prep.Owner != probe.host ||
				!errors.As(err, &ext) || ext.Capability != probe.key || ext.Op != "compose" {
				t.Fatalf("outcome %v, error %v, location %+v, extension %+v", out.Outcome(), err, page, ext)
			}
			if !reflect.DeepEqual(before, input.Info()) || b.calls != tc.calls || probe.calls != 0 {
				t.Fatalf("input changed or unexpected calls: %d fits, %d generated", b.calls, probe.calls)
			}
			probe.afterLeft, probe.steps, probe.invalid, b.before = nil, 0, false, nil
			if cfg.Containers != probe {
				// A different execution binding requires its own pagination run.
				cfg.Containers = probe
				r = structuredRun(t, cfg)
				input = r.InitialState()
			}
			if !attempt(t, r, input, "t0").Successor().DocumentComplete() || b.prepared != 2 {
				t.Fatal("retry failed or re-prepared the document")
			}
		})
	}
}
