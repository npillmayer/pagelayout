package pagelayout_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	page "github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/extension"
)

func flowContent(t *testing.T, w, h float32, options extension.BlockOptions) extension.Content {
	t.Helper()
	box, err := extension.EmptyBox(w, h)
	if err != nil {
		t.Fatal(err)
	}
	c, err := extension.NewBoxContent(box, options)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func flowState(t *testing.T, cs ...extension.Content) page.BlockFlow {
	t.Helper()
	var queue registers.Register[content.Block]
	for _, c := range cs {
		b, err := c.FlowBlock()
		if err != nil {
			t.Fatal(err)
		}
		queue = queue.Append(b)
	}
	s, err := page.NewBlockFlow(queue)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBlockFlowDirectEquivalenceRetryAndAcceptance(t *testing.T) {
	ex, err := extension.NewExecution(extension.ExecutionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	style := layout.DefaultComputedStyle()
	style.Padding = layout.EdgeLengths{Top: layout.Length{Value: 2}, Bottom: layout.Length{Value: 3}}
	style.Border.Left = layout.Length{Value: 1}
	c := flowContent(t, 20, 10, extension.BlockOptions{Style: &style})
	style.Padding.Top.Value = 100
	original := flowState(t, c)
	for _, tc := range []struct {
		w, h float32
		fit  bool
	}{{21, 15, true}, {21, 14, false}, {20, 15, false}, {31, 15, true}} {
		direct, err := ex.Fill(t.Context(), c, extension.FillRequest{Width: tc.w, Height: tc.h, Policy: extension.MostProgress})
		if err != nil {
			t.Fatal(err)
		}
		flow, err := page.FillBlockFlow(t.Context(), original, content.BlockRequest{Width: tc.w, Height: tc.h}, ex)
		if err != nil {
			t.Fatal(err)
		}
		if direct.Progress() != tc.fit || (flow.Count() == 1) != tc.fit {
			t.Fatal(tc, direct.Progress(), flow.Count())
		}
		if original.Register().Len() != 1 || c.Empty() {
			t.Fatal("trial consumed input")
		}
		if tc.fit {
			a, _ := direct.Box().Info()
			b, _ := flow.Box().Info()
			if a != b {
				t.Fatal("direct/flow geometry", a, b)
			}
			next, err := flow.Accept(original)
			if err != nil || next.Register().Len() != 0 {
				t.Fatal(err)
			}
			if _, err := flow.Accept(next); !errors.Is(err, page.ErrBlockFlowSelection) {
				t.Fatal("accepted twice against advanced state", err)
			}
			if !direct.Rest().Empty() {
				t.Fatal("custom rest")
			}
			if _, err := direct.Rest().FlowBlock(); !errors.Is(err, extension.ErrInvalidContent) {
				t.Fatal("exhausted scope re-admitted")
			}
		} else if direct.Rest() != c || flow.Box().Valid() {
			t.Fatal("rejected scope changed")
		}
	}
}

func TestBlockFlowPriorBudgetMarginsAndZeroHeight(t *testing.T) {
	style := layout.DefaultComputedStyle()
	style.Margin.Bottom = layout.Length{Value: 7}
	a := flowContent(t, 20, 10, extension.BlockOptions{Style: &style})
	style.Margin.Bottom = layout.Length{}
	style.Margin.Top = layout.Length{Value: 5}
	style.Padding.Top = layout.Length{Value: 2}
	b := flowContent(t, 20, 10, extension.BlockOptions{Style: &style})
	state := flowState(t, a, b)
	for _, tc := range []struct {
		height float32
		count  int
	}{{29, 2}, {28, 1}, {16, 0}, {17, 1}} {
		trial, err := page.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 100, Height: tc.height}, nil)
		if err != nil || trial.Count() != tc.count {
			t.Fatal(tc, trial.Count(), err)
		}
		if state.Register().Len() != 2 {
			t.Fatal("mutated register")
		}
	}
	zero := flowState(t, flowContent(t, 0, 0, extension.BlockOptions{}))
	s, err := page.FillBlockFlow(t.Context(), zero, content.BlockRequest{}, nil)
	if err != nil || s.Count() != 1 {
		t.Fatal(s.Count(), err)
	}
	next, err := s.Accept(zero)
	if err != nil || next.Register().Len() != 0 {
		t.Fatal(err)
	}
	end, err := page.FillBlockFlow(t.Context(), next, content.BlockRequest{}, nil)
	if err != nil || end.Count() != 0 {
		t.Fatal(err)
	}
}

func TestBlockFlowResponsiveWidthFailureAndNestedContent(t *testing.T) {
	leaf := flowContent(t, 10, 10, extension.BlockOptions{})
	container, err := extension.NewContainer("responsive", leaf)
	if err != nil {
		t.Fatal(err)
	}
	var widths []float32
	var cause error
	callback := extension.FormatterFunc(func(r extension.ComposeRequest) (extension.Box, error) {
		widths = append(widths, r.ContentWidth)
		if cause != nil {
			return extension.Box{}, cause
		}
		box, err := r.Services.Layout(r.Items[0], extension.LayoutRequest{Width: r.ContentWidth})
		if err != nil {
			return extension.Box{}, err
		}
		return extension.Compose(extension.CompositionSpec{Width: r.ContentWidth, Height: 10, Children: []extension.Placement{{Box: box}}})
	})
	ex, err := extension.NewExecution(extension.ExecutionConfig{Formatters: []extension.FormatterBinding{{Container: container, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	style := layout.DefaultComputedStyle()
	style.Padding.Left = layout.Length{Value: 3}
	style.Padding.Right = layout.Length{Value: 7}
	input, err := extension.NewContainerContent(container, extension.BlockOptions{Style: &style})
	if err != nil {
		t.Fatal(err)
	}
	items, err := input.Items()
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	child, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = child.FlowBlock(); err != nil {
		t.Fatal(err)
	}
	state := flowState(t, input)
	for _, w := range []float32{100, 150} {
		trial, err := page.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: w, Height: 10}, ex)
		if err != nil || trial.Count() != 1 {
			t.Fatal(trial.Count(), err)
		}
	}
	if !reflect.DeepEqual(widths, []float32{90, 140}) {
		t.Fatal(widths)
	}
	cause = errors.New("formatter failed")
	trial, err := page.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 100, Height: 10}, ex)
	if !errors.Is(err, cause) || trial.Valid() || state.Register().Len() != 1 {
		t.Fatal(trial, err)
	}
	cause = nil
	trial, err = page.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 100, Height: 10, MaxSteps: 1}, ex)
	if !errors.Is(err, layout.ErrWorkLimit) || trial.Valid() {
		t.Fatal(trial, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if trial, err = page.FillBlockFlow(ctx, state, content.BlockRequest{Width: 100, Height: 10}, ex); !errors.Is(err, context.Canceled) || trial.Valid() {
		t.Fatal(err)
	}
	if err := ex.Close(); err != nil {
		t.Fatal(err)
	}
}
