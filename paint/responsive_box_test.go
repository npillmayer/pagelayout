package paint_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

const (
	warningHeading = "Keep a backup"
	warningBody    = "Save a copy of the original catalogue before you replace it."
	warningHost    = `<div data-tyse-box="backup" style="padding:6px;border:1px solid #975510"></div>`
)

// Keep the generated paragraphs' identities across trials. Only their line
// counts and geometry change. The surrounding A and B use the normal fixture.
type warningBackend struct{ backend }

func (warningBackend) FitGroup(_ context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	text := h.(*handle).input.Text
	lines, height := uint64(1), float32(12)
	if text == warningBody {
		lines = 2
		if r.Width < 200 {
			lines = 4
		}
		height = 10 * float32(lines)
	}
	if !yield(layout.ParagraphAlternative{
		End: layout.ParagraphPosition{Offset: uint64(len(text))}, Complete: true,
		Extent: layout.InlineExtent{W: r.Width, H: height},
		Output: &payload{text: []byte(text), lines: lines},
	}) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

type warningCall struct {
	key   layout.Capability
	op    string
	width float32
}

type warningFormatter struct {
	block    layout.CustomBlock
	calls    []warningCall
	sessions []*content.PreparationSession
	parts    []func(context.Context, float32) (layout.Box, error)
}

func newWarning(t *testing.T) *warningFormatter {
	t.Helper()
	w := new(warningFormatter)
	var refs []layout.BoxSourceRef
	for _, text := range []string{warningHeading, warningBody} {
		p, s, err := content.PrepareText(content.TextRequest{Text: text, Style: textstyle.Initial(), Origin: content.GeneratedOrigin{Name: text}}, backend{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		w.sessions = append(w.sessions, s)
		g := p.Groups()[0]
		refs = append(refs, g.Group.SourceIdentity())
		from, err := p.ParagraphChild(g.Owner, content.FitContinuation{}, g.Group)
		if err != nil {
			t.Fatal(err)
		}
		f, err := content.NewFitterFrom(p, s, from)
		if err != nil {
			t.Fatal(err)
		}
		w.parts = append(w.parts, func(ctx context.Context, width float32) (layout.Box, error) {
			choices, err := content.Fit(ctx, p, s, f, content.FitRequest{Width: width, Complete: true, Continuation: from}, warningBackend{})
			if err != nil {
				return layout.Box{}, err
			}
			for _, a := range choices {
				if a.Complete() {
					return a.Box()
				}
			}
			return layout.Box{}, fmt.Errorf("incomplete warning paragraph %q", text)
		})
	}
	key, err := layout.NewCapability("backup")
	if err != nil {
		t.Fatal(err)
	}
	w.block, err = layout.FormattedBlock(key, refs...)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *warningFormatter) MeasureContainer(_ context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	w.calls = append(w.calls, warningCall{key, "measure", q.Width})
	return layout.IntrinsicWidths{MinContent: 120, MaxContent: 200}, nil
}

func (w *warningFormatter) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.Box, error) {
	w.calls = append(w.calls, warningCall{key, "compose", q.Width})
	heading, err := w.parts[0](ctx, q.Width)
	if err != nil {
		return layout.Box{}, err
	}
	body, err := w.parts[1](ctx, q.Width)
	if err != nil {
		return layout.Box{}, err
	}
	gap, err := layout.VSpace(4)
	if err != nil {
		return layout.Box{}, err
	}
	return layout.VBox(heading, gap, body)
}

func TestResponsiveWarningCore(t *testing.T) {
	w := newWarning(t)
	style := layout.DefaultComputedStyle()
	edges := func(px float32) layout.EdgeLengths {
		v := layout.Length{Value: px}
		return layout.EdgeLengths{Top: v, Right: v, Bottom: v, Left: v}
	}
	style.Padding, style.Border = edges(6), edges(1)
	node := &layout.LayoutNode{BoxID: 1, Box: layout.BoxCustom, FC: layout.FCBlock, EstablishesBFC: true, Style: &style, Custom: w.block}
	f, err := layout.NewStructuralFitterWithOptions(node, nil, layout.StructuralFitOptions{Containers: w})
	if err != nil {
		t.Fatal(err)
	}
	widths, err := f.MeasureIntrinsic(t.Context(), layout.IntrinsicRequest{Width: 214}, nil)
	if err != nil || widths != (layout.IntrinsicWidths{MinContent: 134, MaxContent: 214}) || !slices.Equal(w.calls, []warningCall{{w.block.Capability(), "measure", 214}}) {
		t.Fatal(widths, w.calls, err)
	}
	// Retry from the same unconsumed input after a one-pixel miss and a width change.
	for _, tc := range []struct{ width, height, wantHeight float32 }{
		{214, 49, 0}, {214, 50, 36}, {134, 69, 0}, {134, 70, 56}, {214, 50, 36},
	} {
		w.calls = nil
		var got []layout.FitAlternative
		status, err := f.Enumerate(t.Context(), layout.FitRequest{Width: tc.width, Height: tc.height}, func(a layout.FitAlternative) bool { got = append(got, a); return true })
		if err != nil || status != layout.FitExhausted || !slices.Contains(w.calls, warningCall{w.block.Capability(), "compose", tc.width - 14}) {
			t.Fatal(tc, status, w.calls, err)
		}
		if tc.wantHeight == 0 {
			if len(got) != 0 {
				t.Fatal("partial warning", tc, got)
			}
			continue
		}
		if len(got) != 1 || !got[0].Complete() || !got[0].Progress() {
			t.Fatal(tc, got)
		}
		sel := got[0].CustomSelections()[1]
		info, ok := sel.Box().Info()
		if !ok || !sel.Matches(w.block) || !sel.First() || !sel.Last() || sel.Rest().Valid() || info.Width != tc.width-14 || info.Height != tc.wantHeight {
			t.Fatal(tc, info, sel)
		}
	}
}

// Until the document accepts a formatter, bind each finished result through
// ResolveBox. The narrow control deliberately reuses the wide allocation.
func TestFixedWarningPaginationAndPaint(t *testing.T) {
	const story = `<body style="margin:0"><p style="margin:0">A</p>` + warningHost + `<p style="margin:0">B</p></body>`
	w := newWarning(t)
	finish := func(width float32) layout.Box {
		b, err := w.ComposeContainer(t.Context(), w.block.Capability(), layout.ContainerRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	wide, narrow := finish(200), finish(120)
	for _, s := range w.sessions {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name          string
		box           layout.Box
		width, height int
		lines         uint64
	}{
		{"wide", wide, 214, 70, 2},
		{"narrow", narrow, 134, 90, 4},
		{"wide_in_narrow_frame", wide, 134, 90, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.calls = nil
			opts := content.LoadOptions{ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
				return tc.box, src.Name == "div", nil
			}}
			source := story
			if tc.lines == 0 {
				source = warningHost
			}
			_, run, session := preparePages(t, source, frame("main", 10, 20, tc.width, tc.height), opts)
			if tc.lines == 0 {
				attempt, err := run.PageAttempt(t.Context(), run.InitialState(), "test")
				if err != nil || attempt.Outcome() != pagelayout.NoFit || len(w.calls) != 0 {
					t.Fatal(attempt.Outcome(), w.calls, err)
				}
				return
			}
			result, err := run.Paginate(t.Context(), run.InitialState())
			if err != nil || !result.Complete() || len(result.Spans()) != 1 {
				t.Fatal(result, err)
			}
			if err := session.Close(); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				report, err := result.Spans()[0].Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
					checkWarningPage(t, page, float32(tc.width), tc.lines)
					return nil
				})
				if err != nil || !report.Complete() || len(result.Spans()[0].Selected().Pages()) != 1 || len(w.calls) != 0 {
					t.Fatal(report, w.calls, err)
				}
			}
		})
	}
}

func checkWarningPage(t *testing.T, page *pagelayout.Page, width float32, lines uint64) {
	t.Helper()
	height := float32(30 + 10*lines)
	type paragraph struct {
		text  string
		lines uint64
		x, y  float32
	}
	want := []paragraph{{"A", 1, 13, 23}, {warningHeading, 1, 20, 40}, {warningBody, lines, 20, 56}, {"B", 1, 13, 33 + height}}
	var got []paragraph
	var wrappers []layout.Rect
	d := quiet()
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		if info, _ := c.Box.Info(); info.Kind == layout.BoxCustom {
			wrappers = append(wrappers, r)
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, enter func(content.Box) error) error {
		out := p.Info.Output.(*payload)
		got = append(got, paragraph{string(out.text), out.lines, p.PageX, p.PageY})
		return enterAll(p, enter)
	})
	if err != nil || !slices.Equal(got, want) || !slices.Equal(wrappers, []layout.Rect{{X: 13, Y: 33, W: width, H: height}}) {
		t.Fatalf("paragraphs %+v, want %+v, wrappers %+v, error %v", got, want, wrappers, err)
	}
}
