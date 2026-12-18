package content

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func textRequest(text, whitespace string) TextRequest {
	s := textstyle.Initial()
	s.Hyphens = "none"
	s.WhiteSpace = whitespace
	return TextRequest{Text: text, Style: s, Origin: GeneratedOrigin{Name: "label"}}
}

func TestPrepareTextSourceAndWhitespace(t *testing.T) {
	for _, tc := range []struct{ text, policy, want string }{{" A\t B\nC ", "normal", "A B C"}, {"\nA\t B\n\nC\n", "pre", "\nA     B\n\nC\n"}, {"", "normal", ""}, {"Page {pageNumber} & <x> \ufffc", "normal", "Page {pageNumber} & <x> \ufffc"}} {
		m := &mockPreparer{}
		p, s, err := PrepareText(textRequest(tc.text, tc.policy), m)
		if err != nil {
			t.Fatal(err)
		}
		if p.Document() != nil || m.preflights != 1 || len(m.calls) != 1 {
			t.Fatal("wrong preparation entry")
		}
		g := p.Groups()[0]
		in, ok := p.Input(g.Group)
		if !ok || in.Text != tc.want || !in.Generated.Valid() || in.Source != (SourceRef{}) || len(in.Atomics) != 0 {
			t.Fatal("generated input", in)
		}
		for _, node := range p.data.source.trees[1].nodes {
			if node.NodeID != 0 {
				t.Fatal("fabricated DOM identity")
			}
		}
		for _, b := range []Box{g.Group, g.Owner, in.Group.owner.trees[1].groups[0].Group} {
			i, _ := b.Info()
			if i.Generated != in.Generated || i.Source != (SourceRef{}) || i.Context != (SourceRef{}) {
				t.Fatal("generated source facts", i)
			}
		}
		if err := validateGroupInput(in); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil || len(m.released) != 1 {
			t.Fatal("owned preparation", err)
		}
		if again, _ := p.Input(g.Group); again.Text != tc.want {
			t.Fatal("closure changed input")
		}
	}
}

func TestPrepareTextRejectsBeforeBackendAndPreservesCauses(t *testing.T) {
	for _, change := range []func(*TextRequest){
		func(r *TextRequest) { r.Text = string([]byte{0xff}) }, func(r *TextRequest) { r.Origin = GeneratedOrigin{} },
		func(r *TextRequest) { r.Style.FontSize = dimen.Fil },
		func(r *TextRequest) { r.Style.FontSize = 0 }, func(r *TextRequest) { r.Style.Family = "inherit" }, func(r *TextRequest) { r.Style.Family = "" },
		func(r *TextRequest) { r.Style.Weight = 1001 }, func(r *TextRequest) { r.Style.Language = "bad_!" }, func(r *TextRequest) { r.Style.Direction = 10 },
		func(r *TextRequest) { r.Style.WhiteSpace = "pre-wrap" }, func(r *TextRequest) { r.Style.LineHeight.Kind = textstyle.FactorLineHeight },
		func(r *TextRequest) { r.Style.Hyphens = "auto" }, func(r *TextRequest) { r.Style.Color = "currentcolor" }, func(r *TextRequest) { r.Style.Foreground.R = 19 },
	} {
		r := textRequest("Page 7", "normal")
		change(&r)
		m := &mockPreparer{}
		p, s, err := PrepareText(r, m)
		if p != nil || s != nil || !errors.Is(err, ErrInvalidPreparation) || m.preflights != 0 || len(m.calls) != 0 {
			t.Fatal("invalid request escaped", r, err)
		}
	}
	m := &mockPreparer{}
	cause := errors.New("prepare failed")
	cleanup := errors.New("release failed")
	m.prepare = func(g GroupInput, _ int) (GroupPreparation, error) {
		r := m.result(g)
		m.releaseErrors = map[Box]error{g.Group: cleanup}
		return r, cause
	}
	p, s, err := PrepareText(textRequest("Page 7", "normal"), m)
	var located *PreparationError
	if p != nil || s != nil || !errors.Is(err, cause) || !errors.Is(err, cleanup) || !errors.As(err, &located) || !located.Generated.Valid() || len(m.released) != 1 {
		t.Fatal("transaction/diagnostic", p, s, err)
	}
}

func TestPreparedTextUsesNativeFittingAndDetachedRetention(t *testing.T) {
	p, s, err := PrepareText(textRequest("AB", "normal"), &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	g := p.Groups()[0]
	from, err := p.ParagraphChild(g.Owner, FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFitterFrom(p, s, from)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Complete: true, Continuation: from}, neutralFitter{})
	if err != nil {
		t.Fatal(err)
	}
	var box layout.Box
	for _, a := range choices {
		if a.Complete() {
			box, err = a.Box()
			break
		}
	}
	if err != nil || !box.Valid() {
		t.Fatal(box, err)
	}
	fragment, err := BoxFragment(box)
	if err != nil {
		t.Fatal(err)
	}
	i, _ := fragment.Root().Info()
	if i.Generated != g.Generated || fragment.Root().owner.standalone || fragment.Root().generatedSource() != nil || p.Covers(fragment.Root()) {
		t.Fatal("retention kept input", i)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if string(fragment.Paragraphs()[0].Output.(*neutralFitPayload).text) != "AB" {
		t.Fatal("output changed")
	}
}
