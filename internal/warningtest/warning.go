// Package warningtest provides a two-paragraph warning for the content,
// pagination and paint tests. All three use the same source identities,
// line heights and frame widths within a trial.
package warningtest

import (
	"context"
	"fmt"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

const (
	Heading = "Keep a backup"
	Body    = "Save a copy of the original catalogue before you replace it."
	Host    = `<div data-tyse-box="backup" style="padding:6px;border:1px solid #975510"></div>`
)

// Output lets the tests check text order and line counts without glyphs.
type Output struct {
	Text  string
	Lines uint64
}

func (p Output) Clone() layout.FitPayload           { return p }
func (p Output) LineCount() uint64                  { return p.Lines }
func (p Output) PlacedEvents() []content.GroupEvent { return nil }

type handle struct{ text string }

func (h *handle) Release() error { h.text = ""; return nil }

// Backend counts work on the document and on the two generated paragraphs.
type Backend struct{ Fits, Measures int }

func (*Backend) Preflight([]content.GroupInput) error { return nil }
func (*Backend) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &handle{g.Text}}, nil
}
func (b *Backend) MeasureGroup(context.Context, content.GroupHandle, content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	b.Measures++
	return layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}, nil
}

// A and B take one 10 px line each. The warning body wraps at 200 px.
func (b *Backend) FitGroup(_ context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.Fits++
	text := h.(*handle).text
	lines, height := uint64(1), float32(10)
	switch text {
	case Heading:
		height = 12
	case Body:
		lines = 2
		if r.Width < 200 {
			lines = 4
		}
		height = 10 * float32(lines)
	}
	if !yield(layout.ParagraphAlternative{
		End: layout.ParagraphPosition{Offset: uint64(len(text))}, Complete: true,
		Extent: layout.InlineExtent{W: r.Width, H: height},
		Output: Output{Text: text, Lines: lines},
	}) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

// Call records a request to the neutral container executor.
type Call struct {
	Key   layout.Capability
	Op    string
	Width float32
}

// Formatter keeps the original prepared paragraphs across all speculative trials.
type Formatter struct {
	Outputs []layout.Box
	Backend
	declaration content.ContainerDeclaration
	Block       layout.CustomBlock
	Calls       []Call
	sessions    []*content.PreparationSession
	parts       []func(context.Context, float32) (layout.Box, error)
}

// New prepares a heading and a body on separate sessions.
func New(t testing.TB) *Formatter {
	t.Helper()
	w := new(Formatter)
	var refs []layout.BoxSourceRef
	var inputs []content.PreparedInput
	for _, text := range []string{Heading, Body} {
		p, s, err := content.PrepareText(content.TextRequest{Text: text, Style: textstyle.Initial(), Origin: content.GeneratedOrigin{Name: text}}, &w.Backend)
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
		input, err := content.NewPreparedInput(p, g.Group, from)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, input)
		f, err := content.NewFitterFrom(p, s, from)
		if err != nil {
			t.Fatal(err)
		}
		w.parts = append(w.parts, func(ctx context.Context, width float32) (layout.Box, error) {
			choices, err := content.Fit(ctx, p, s, f, content.FitRequest{Width: width, Complete: true, Continuation: from}, &w.Backend)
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
	w.Block, err = layout.FormattedBlock(key, refs...)
	if err != nil {
		t.Fatal(err)
	}
	w.declaration, err = content.NewContainerDeclaration(key, inputs...)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *Formatter) MeasureContainer(_ context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	w.Calls = append(w.Calls, Call{key, "measure", q.Width})
	return layout.IntrinsicWidths{MinContent: 120, MaxContent: 200}, nil
}

func (w *Formatter) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.Box, error) {
	w.Calls = append(w.Calls, Call{key, "compose", q.Width})
	if len(w.parts) != 2 {
		return layout.Box{}, fmt.Errorf("warning formatter closed")
	}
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
	box, err := layout.VBox(heading, gap, body)
	if err == nil {
		w.Outputs = append(w.Outputs, box)
	}
	return box, err
}

// Close releases generated sessions before replay and disables further composition.
func (w *Formatter) Close(t testing.TB) {
	t.Helper()
	for _, s := range w.sessions {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	w.parts = nil
}

// Options binds the single empty div in a warning story.
func (w *Formatter) Options() content.LoadOptions {
	return content.LoadOptions{ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
		return w.declaration, src.Name == "div", nil
	}}
}

// Alter injects a fault after normal composition.
func (w *Formatter) Alter(change func(layout.Box) (layout.Box, error)) layout.ContainerExecutor {
	return altered{w, change}
}

type altered struct {
	*Formatter
	change func(layout.Box) (layout.Box, error)
}

func (w altered) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.Box, error) {
	b, err := w.Formatter.ComposeContainer(ctx, key, q)
	if err != nil {
		return layout.Box{}, err
	}
	return w.change(b)
}

// StripGeometry preserves both paragraph payloads in one-pixel boxes.
func StripGeometry(b layout.Box) (layout.Box, error) {
	var tiny []layout.Box
	for _, child := range b.Children() {
		a, err := child.Box.Attachment()
		if err != nil {
			return layout.Box{}, err
		}
		if a.Payload == nil {
			continue // omit the gap
		}
		a.Paragraphs, a.Allocations = nil, nil
		info, _ := child.Box.Info()
		box, err := layout.NewRetainedBox(layout.CompositionSpec{Width: info.Width, Height: 1}, a)
		if err != nil {
			return layout.Box{}, err
		}
		tiny = append(tiny, box)
	}
	return layout.VBox(tiny...)
}
