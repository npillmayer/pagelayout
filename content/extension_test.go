package content

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestNativePreparedInputOwnership(t *testing.T) {
	p, s, err := PrepareText(textRequest("A", "normal"), &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g := p.Groups()[0]
	from, err := p.ParagraphChild(g.Owner, FitContinuation{}, g.Group)
	if err != nil {
		t.Fatal(err)
	}
	input, err := NewPreparedInput(p, g.Group, from)
	if err != nil {
		t.Fatal(err)
	}
	*p = PreparedSnapshot{}
	view := input.Prepared()
	*view = PreparedSnapshot{}
	if !input.Valid() || !input.Prepared().Covers(g.Group) || input.Root() != g.Group || !input.Continuation().Valid() {
		t.Fatal("native input aliased wrapper")
	}
	if i, err := NewPreparedInput(nil, g.Group, from); i.Valid() || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal(i, err)
	}
	other, os, err := PrepareText(textRequest("B", "normal"), &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Close()
	if i, err := NewPreparedInput(other, g.Group, from); i.Valid() || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign native scope", i, err)
	}
}

func TestCompositionOccurrenceMatching(t *testing.T) {
	x, _ := layout.EmptyBox(1, 1)
	y, _ := layout.EmptyBox(2, 2)
	out, _ := layout.HBox(x, y)
	if err := ValidateComposition(out, [][]layout.Box{{x, y}, {x}}, nil); err != nil {
		t.Fatal("alternative matching", err)
	}
	if err := ValidateComposition(x, [][]layout.Box{{x}, {x}}, nil); !errors.Is(err, ErrIncompleteComposition) {
		t.Fatal("single occurrence discharged two inputs", err)
	}
	if err := ValidateComposition(layout.Box{}, nil, nil); err == nil {
		t.Fatal("invalid output admitted")
	}
}
