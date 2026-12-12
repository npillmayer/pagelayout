package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestPrepareGroupIndependentInputsAndLifetime(t *testing.T) {
	d := loaded(t, `<p>A <b>B</b><span style="color:red">C</span></p>`, LoadOptions{})
	doc, original := prepared(t, d, &mockPreparer{})
	g := doc.Groups()[0]
	input, _ := doc.Input(g.Group)
	want, _ := doc.Input(g.Group)
	if !doc.Covers(d.Residual().Root) || doc.Document() == nil || len(input.Styles) < 2 {
		t.Fatal("expected whole-document coverage and mixed styles")
	}
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}
	m := &mockPreparer{}
	m.preflight = func(in []GroupInput) error {
		if len(in) != 1 || !reflect.DeepEqual(in[0], want) {
			t.Fatal("preflight received different material")
		}
		in[0].Styles[0].Style.Weight++
		in[0].Whitespace.Runs[0].InputRun++
		return nil
	}
	m.prepare = func(in GroupInput, _ int) (GroupPreparation, error) {
		if !reflect.DeepEqual(in, want) {
			t.Fatal("preflight mutated preparation input")
		}
		in.Paint[0].Color.R++
		in.TextSources[0].Range.End++
		return m.result(in), nil
	}
	p, s, err := PrepareGroup(input, m)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if m.preflights != 1 || !slices.Equal(m.calls, []Box{g.Group}) || !reflect.DeepEqual(input, want) {
		t.Fatal("wrong backend calls or mutable caller input")
	}
	if p.Document() != nil || p.Covers(d.Residual().Root) || !p.ID().Valid() || p.ID() == doc.ID() {
		t.Fatal("single-group preparation inherited document coverage or identity")
	}
	input.Styles[0].Style.Weight++
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil || !slices.Equal(m.released, []Box{g.Group}) || m.borrowedCloses != 0 {
		t.Fatal("wrong release ownership", err)
	}
	if got, ok := p.Input(g.Group); !ok || !reflect.DeepEqual(got, want) || !errors.Is(s.Check(p), ErrClosedSession) {
		t.Fatal("closed session changed immutable input or remained executable")
	}
}

func TestPrepareGroupCoverage(t *testing.T) {
	const source = `<p>AB</p><p>AB</p><aside style="flow-into:notes">AB</aside>`
	d := loaded(t, source, LoadOptions{})
	doc, original := prepared(t, d, &mockPreparer{})
	groups := doc.Groups()
	g, _ := doc.Input(groups[1].Group)
	m := &mockPreparer{}
	p, s, err := PrepareGroup(g, m)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !p.Covers(g.Owner) || !p.Covers(g.Group) || !reflect.DeepEqual(p.Groups(), groups[1:2]) ||
		len(m.inputs) != 1 || m.inputs[0].Group != g.Group || !slices.Equal(m.calls, []Box{g.Group}) {
		t.Fatal("expected only the selected paragraph")
	}
	if got, err := p.Children(g.Owner, FitContinuation{}); err != nil || len(got) != 1 || got[0].Box != g.Group {
		t.Fatal("owner children", got, err)
	}
	foreign := extractAllGroups(t, loaded(t, source, LoadOptions{}))[1]
	for _, other := range []GroupInfo{groups[0], groups[2], foreign.GroupInfo} {
		if _, ok := p.Input(other.Group); ok || p.Covers(other.Group) || p.Covers(other.Owner) {
			t.Fatal("covered a sibling, another tree or a foreign source")
		}
		if err := s.WithGroup(p, other.Group, other.Owner, func(GroupHandle) error {
			t.Fatal("borrowed an unprepared handle")
			return nil
		}); !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("group access", err)
		}
		if got, err := p.ParagraphChild(g.Owner, FitContinuation{}, other.Group); got.Valid() || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("foreign child", err)
		}
	}
	for _, root := range []Box{d.Residual().Root, groups[0].Owner, groups[2].Owner, foreign.Owner} {
		if got, err := p.Children(root, FitContinuation{}); got != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("uncovered children", err)
		}
		if got, err := NewFitter(p, s, root); got != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("uncovered fitter", err)
		}
		if got, err := MeasureIntrinsic(p, s, root, layout.ResolveContext{}, testLayouter{}); got != (layout.IntrinsicWidths{}) || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("uncovered measurement", got, err)
		}
		if got, err := Layout(p, s, root, 40, testLayouter{}); got != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("uncovered layout", err)
		}
	}
	if got, err := p.BlockChild(d.Residual().Root, FitContinuation{}, g.Owner); got.Valid() || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("uncovered parent granted a scope", err)
	}
	if !errors.Is(original.Check(p), ErrInvalidPreparation) || !errors.Is(s.Check(doc), ErrInvalidPreparation) {
		t.Fatal("interchanged document and paragraph sessions")
	}
	if _, err := NewFitter(doc, original, d.Residual().Root); err != nil {
		t.Fatal("document preparation was affected", err)
	}
}

func TestPrepareGroupParagraphContinuation(t *testing.T) {
	d := loaded(t, `<p style="padding:5px">AB</p><p>other</p>`, LoadOptions{})
	g := *extractAllGroups(t, d)[0]
	m := &mockPreparer{}
	p, s, err := PrepareGroup(g, m)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start, err := p.ParagraphChild(g.Owner, FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFitterFrom(p, s, start)
	if err != nil {
		t.Fatal(err)
	}
	backend := neutralFitter{}
	got, err := f.MeasureIntrinsic(t.Context(), p, s, IntrinsicRequest{Width: 40, Continuation: start}, backend)
	if err != nil || got != (layout.IntrinsicWidths{MinContent: 1, MaxContent: 20}) {
		t.Fatal("detached paragraph measurement", got, err)
	}
	choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 40, Height: 10, Continuation: start}, backend)
	if err != nil || len(choices) != 1 || choices[0].Complete() || choices[0].Fragment().Root() != g.Group {
		t.Fatal("expected the first half of the paragraph", err)
	}
	from := choices[0].Continuation()
	other, second, err := PrepareGroup(g, &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if got, err := NewFitterFrom(other, second, from); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("rebound another preparation's checkpoint", err)
	}
	if got, err := other.Children(g.Group, from); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("inspected another preparation's checkpoint", err)
	}
	if got, err := f.MeasureIntrinsic(t.Context(), other, second, IntrinsicRequest{Width: 40, Continuation: from}, backend); got != (layout.IntrinsicWidths{}) || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign measurement", got, err)
	}
	req := FitRequest{Width: 30, Height: 10, Continuation: from}
	if got, err := Fit(t.Context(), p, second, f, req, backend); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign session", err)
	}
	rest, err := Fit(t.Context(), p, s, f, req, backend)
	if err != nil || len(rest) != 1 || !rest[0].Complete() || rest[0].Fragment().Paragraphs()[0].From.Offset != 1 ||
		m.preflights != 1 || len(m.calls) != 1 {
		t.Fatal("failed to resume the original paragraph exactly once", err)
	}
}

func TestPrepareGroupRejectsBeforeBackend(t *testing.T) {
	d := loaded(t, `<p>AB</p><p><a data-flow-anchor href="#note">note</a></p>`, LoadOptions{})
	doc, _ := prepared(t, d, &mockPreparer{})
	g, _ := doc.Input(doc.Groups()[0].Group)
	event, _ := doc.Input(doc.Groups()[1].Group)
	edited := g
	edited.Text = "CD"
	event.Events = nil
	m := &mockPreparer{}
	for _, invalid := range []GroupInput{{}, edited, event} {
		p, s, err := PrepareGroup(invalid, m)
		var detail *PreparationError
		if p != nil || s != nil || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &detail) ||
			detail.Group != invalid.Group || detail.Stage != StagePreflight || m.preflights != 0 || len(m.calls) != 0 {
			t.Fatal("invalid input reached backend or lost diagnostics", err)
		}
	}
	var missing *mockPreparer
	if p, s, err := PrepareGroup(g, missing); p != nil || s != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("missing backend", err)
	}
}

func TestPrepareGroupFailureOwnershipAndOrigins(t *testing.T) {
	doc := loaded(t, `<p>é</p>`, LoadOptions{SourceName: "label.html"})
	html := *extractAllGroups(t, doc)[0]
	text, session, err := PrepareText(textRequest("é", "normal"), &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	generated, _ := text.Input(text.Groups()[0].Group)
	for _, g := range []GroupInput{html, generated} {
		m := &mockPreparer{}
		old, live, err := PrepareGroup(g, m)
		if err != nil {
			t.Fatal(err)
		}
		defer live.Close()
		if got, ok := old.Input(g.Group); !ok || !reflect.DeepEqual(got, g) {
			t.Fatal("source facts changed")
		}
		cause, cleanup := errors.New("backend failed"), errors.New("cleanup failed")
		m.preflight = func([]GroupInput) error { return cause }
		p, s, err := PrepareGroup(g, m)
		var detail *PreparationError
		if p != nil || s != nil || !errors.Is(err, cause) || !errors.As(err, &detail) ||
			detail.Stage != StagePreflight || detail.Group != g.Group || detail.Owner != g.Owner ||
			detail.Generated != g.Generated || detail.Source != g.Source || len(m.calls) != 1 {
			t.Fatal("preflight failed without paragraph context", err)
		}
		m.preflight = nil
		m.releaseErrors = map[Box]error{g.Group: cleanup}
		span := g.TextSources[0]
		m.prepare = func(in GroupInput, _ int) (GroupPreparation, error) {
			return m.result(in), &PreparationError{Group: in.Group, Owner: in.Owner, Generated: in.Generated,
				Source: span.Source, Range: span.Range, HasRange: true, Err: cause}
		}
		p, s, err = PrepareGroup(g, m)
		if p != nil || s != nil || !errors.Is(err, cause) || !errors.Is(err, cleanup) || !errors.As(err, &detail) ||
			detail.Stage != StagePreparation || detail.Generated != g.Generated || detail.Source != span.Source ||
			!detail.HasRange || detail.Range != span.Range || m.handles[1].releases != 1 {
			t.Fatal("lost range, cause or cleanup", err)
		}
		m.prepare = func(in GroupInput, _ int) (GroupPreparation, error) {
			result := m.result(in)
			result.Owner = in.Group
			return result, nil
		}
		p, s, err = PrepareGroup(g, m)
		if p != nil || s != nil || !errors.Is(err, ErrPreparationProtocol) || !errors.Is(err, cleanup) ||
			m.handles[2].releases != 1 || m.borrowedCloses != 0 {
			t.Fatal("misqualified result or leaked handle", err)
		}
		m.releaseErrors = nil
		if err := live.WithGroup(old, g.Group, g.Owner, func(h GroupHandle) error {
			if h != m.handles[0] || m.handles[0].releases != 0 {
				t.Fatal("earlier preparation lost its handle")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}
