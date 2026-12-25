package content

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Give the binder only public inputs, then overwrite the caller's slices
// before constructing a fitter. Neither slice may be needed after binding.
func bindTestPrefix(t *testing.T, p *PreparedSnapshot, host PreparedInput, keeps ...layout.ParagraphKeep) PreparedInterior {
	t.Helper()
	h, ok := p.Prefix(host.Root())
	if !ok {
		t.Fatal("missing prepared prefix")
	}
	children := append([]PreparedInput{h}, interiorChildren(t, p, host.Root())...)
	in, err := BindSequenceWithKeeps(host, keeps, children...)
	if err != nil {
		t.Fatal(err)
	}
	clear(children)
	clear(keeps)
	return in
}

func TestPreparedInteriorPrefixCoverage(t *testing.T) {
	x := newPrefixTrial(t)
	host := interiorInput(t, x.p, x.host, FitContinuation{})
	h, _ := x.p.Prefix(x.host)
	body := interiorChildren(t, x.p, x.host)
	a, b, c := body[0], body[1], body[2]
	g := interiorInput(t, x.p, x.h.Group, FitContinuation{})
	other, _ := preparePrefixes(t, x.p.Document(), &mockPreparer{}, prefixFor(t, x.p.Document(), "warning", "H"))
	foreign, _ := other.Prefix(x.host)
	otherBody := interiorChildren(t, other, x.host)
	same := textRequest("H", "normal")
	same.Origin = x.h.Generated
	standalone, session, err := PrepareText(same, &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	fresh := interiorInput(t, standalone, standalone.Groups()[0].Owner, FitContinuation{})

	// A projected but untouched owner still belongs to a specific program.
	// P2 has already consumed a byte in the second checkpoint.
	choices := x.fit(t, x.f, FitContinuation{}, 43, "AH12", "AH1", "A")
	project := func(choice FitAlternative, child Box) PreparedInput {
		t.Helper()
		parent, err := x.p.BlockChild(x.root, choice.Continuation(), x.host)
		if err != nil {
			t.Fatal(err)
		}
		from, err := x.p.BlockChild(x.host, parent, child)
		if err != nil {
			t.Fatal(err)
		}
		return interiorInput(t, x.p, child, from)
	}
	pendingH := project(choices[2], x.h.Owner)
	restP2 := project(choices[0], x.p2.Owner)
	for _, tc := range []struct {
		name string
		list []PreparedInput
		at   int
	}{
		{"empty", nil, 0},
		{"missing H", body, 0},
		{"H after P1", []PreparedInput{a, h, b, c}, 0},
		{"H twice", []PreparedInput{h, h, a, b, c}, 1},
		{"trailing H", []PreparedInput{h, a, b, c, h}, 4},
		{"heading group", []PreparedInput{g, a, b, c}, 0},
		{"projected H", []PreparedInput{pendingH, a, b, c}, 0},
		{"foreign preparation", []PreparedInput{foreign, a, b, c}, 0},
		{"identical new text", []PreparedInput{fresh, a, b, c}, 0},
		{"only H", []PreparedInput{h}, 1},
		{"missing P1", []PreparedInput{h, b, c}, 1},
		{"missing P3", []PreparedInput{h, a, b}, 3},
		{"duplicate P1", []PreparedInput{h, a, a, c}, 2},
		{"reordered body", []PreparedInput{h, a, c, b}, 2},
		{"foreign P2", []PreparedInput{h, a, otherBody[1], c}, 2},
		{"continued P2", []PreparedInput{h, a, restP2, c}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindSequenceWithKeeps(host, []layout.ParagraphKeep{{Start: 0, End: 2}}, tc.list...)
			checkInteriorError(t, host, got, err, tc.at, ErrInvalidPreparation)
			var detail *PreparationError
			if !errors.As(err, &detail) || detail.Generated != x.h.Generated {
				t.Fatal("lost the expected generated origin", err)
			}
		})
	}
}

func TestPreparedInteriorPrefixRanges(t *testing.T) {
	x := newPrefixTrial(t)
	host := interiorInput(t, x.p, x.host, FitContinuation{})
	h, _ := x.p.Prefix(x.host)
	body := interiorChildren(t, x.p, x.host)
	list := append([]PreparedInput{h}, body...)
	if err := x.s.Close(); err != nil {
		t.Fatal(err)
	}
	// A registered prefix is obligatory even when no ranges are supplied.
	for _, children := range [][]PreparedInput{body, list} {
		in, err := BindSequence(host, children...)
		checkInteriorError(t, host, in, err, 0, ErrInvalidPreparation)
	}
	for _, keeps := range [][]layout.ParagraphKeep{
		nil, {{Start: 1, End: 3}}, {{Start: 0, End: 1}}, {{Start: 0, End: 1}, {Start: 1, End: 4}},
	} {
		in, err := BindSequenceWithKeeps(host, keeps, list...)
		checkInteriorError(t, host, in, err, 0, ErrInvalidPreparation)
	}
	for _, keeps := range [][]layout.ParagraphKeep{
		{{Start: -1, End: 2}}, {{Start: 0, End: 5}},
		{{Start: 0, End: 2}, {Start: 1, End: 4}}, {{Start: 0, End: 2}, {Start: 3, End: 3}},
	} {
		in, err := BindSequenceWithKeeps(host, keeps, list...)
		checkInteriorError(t, host, in, err, -1, ErrInvalidPreparation)
		if !errors.Is(err, layout.ErrInvalidGeneratedContent) {
			t.Fatal("lost range validation cause", err)
		}
	}
	// The range ending at 4 covers the complete combined list. Both an
	// enclosing range and adjacent ranges are valid after session closure.
	for _, keeps := range [][]layout.ParagraphKeep{
		{{Start: 0, End: 4}}, {{Start: 0, End: 2}, {Start: 2, End: 4}},
	} {
		in, err := BindSequenceWithKeeps(host, keeps, list...)
		if err != nil || !in.Valid() || in.prefix != h.Root() || !slices.Equal(in.children, x.host.node().Children) || !slices.Equal(in.keeps, keeps) {
			t.Fatal("binding lost the prefix, body or combined ranges", err)
		}
	}
}
