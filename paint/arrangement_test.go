package paint_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
)

// This fixture contains only ordinary HTML blocks. The selected article
// supplies the only indication that its two children have been arranged.
type paintColumns struct {
	layout.ContainerExecutor
	inputs []content.PreparedInput
}

func (c paintColumns) MeasureArrangement(context.Context, layout.Capability, layout.ContainerRequest, content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	return layout.IntrinsicWidths{}, errors.New("unexpected measurement")
}

func (c paintColumns) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, v content.ChildLayouts) (layout.Box, error) {
	if err := v.Check(key, c.inputs...); err != nil {
		return layout.Box{}, err
	}
	var row [2]layout.Box
	for i := range row {
		child, err := v.Layout(ctx, i, q.Width/2, 0)
		if err != nil {
			return layout.Box{}, err
		}
		row[i] = child
	}
	return layout.HBox(row[0], row[1])
}

func paintChildren(t *testing.T, p *content.PreparedSnapshot, b content.Box) []content.PreparedInput {
	t.Helper()
	blocks, err := p.Children(b, content.FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]content.PreparedInput, len(blocks))
	for i, block := range blocks {
		out[i], err = content.NewPreparedInput(p, block.Box, content.FitContinuation{})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestArrangementReplay(t *testing.T) {
	// Exercise both a coordinate parent outside the wrapper and a nonzero
	// wrapper content origin. Neither offset belongs to the child fragments.
	const source = `<body style="margin:0;padding:3px"><article style="padding:5px"><div>L</div><div>R</div></article></body>`
	cfg := paintConfig(t, source, frame("main", 10, 20, 120, 100), content.LoadOptions{})
	root := cfg.Plan.Document().Residual().Root
	host := paintChildren(t, cfg.Prepared, root)[0]
	inputs := paintChildren(t, cfg.Prepared, host.Root())
	key, err := layout.NewCapability("paint columns")
	if err != nil {
		t.Fatal(err)
	}
	in, err := content.BindArrangement(host, key, inputs...)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Interiors, cfg.Containers = []content.PreparedInterior{in}, paintColumns{inputs: inputs}
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := run.PageAttempt(t.Context(), run.InitialState(), "test")
	if err != nil || attempt.Candidate() == nil || !attempt.Candidate().Successor().DocumentComplete() {
		t.Fatal("expected a complete page", err)
	}
	page := attempt.Candidate().Page()
	rect := page.Frames()[0].Frame.ContentBox

	// Detach the enclosing body so WalkBox has to rediscover the selected
	// interior from the retained native fragment.
	fitter, err := content.NewFitterWithInteriors(cfg.Prepared, cfg.Session, root, in)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := content.Fit(t.Context(), cfg.Prepared, cfg.Session, fitter, content.FitRequest{Width: rect.W, Complete: true, Containers: cfg.Containers}, cfg.Fitter)
	if err != nil || len(choices) != 1 {
		t.Fatal("expected one enclosing box", err)
	}
	box, err := choices[0].Box()
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Session.Close(); err != nil {
		t.Fatal(err)
	}

	for _, detached := range []bool{false, true} {
		name, x, y := "page", rect.X, rect.Y
		if detached {
			name, x, y = "box", 1.25, 2.5
		}
		t.Run(name, func(t *testing.T) {
			var order []string
			d := quiet()
			d.Box = func(c content.FitContainer, r layout.Rect) error {
				if !c.First || !c.Last {
					t.Fatal("incomplete decoration")
				}
				switch c.Box.SourceIdentity() {
				case root.SourceIdentity():
					order = append(order, "body")
				case host.Root().SourceIdentity():
					order = append(order, "article")
					if r.X != x+3 || r.Y != y+3 || r.W != rect.W-6 {
						t.Fatal("article", r)
					}
				case inputs[0].Root().SourceIdentity(), inputs[1].Root().SourceIdentity():
					order = append(order, "div")
				default:
					t.Fatal("unexpected decoration", c.Box)
				}
				return nil
			}
			paragraph := func(p paint.Paragraph, _ func(content.Box) error) error {
				text := string(p.Info.Output.(*payload).text)
				order = append(order, text)
				left := x + 8
				if text == "R" {
					left += (rect.W - 16) / 2
				}
				if p.PageX != left || p.PageY != y+8 || !p.Occurrence.Valid() {
					t.Fatalf("%s at (%g,%g)", text, p.PageX, p.PageY)
				}
				return nil
			}
			var err error
			if detached {
				err = paint.WalkBox(t.Context(), box, x, y, d, paragraph)
			} else {
				err = paint.WalkPage(t.Context(), page, d, paragraph)
			}
			if err != nil || !slices.Equal(order, []string{"body", "article", "div", "L", "div", "R"}) {
				t.Fatal(order, err)
			}
		})
	}
}
