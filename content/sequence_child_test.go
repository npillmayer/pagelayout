package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// The two sections and headings look alike. Neither a DOM index nor text
// equality identifies a prepared child or paragraph owner.
const sequencePanel = `<body style="hyphens:none"><article id="panel">
  <section id="left"><p>A</p><p>B</p><p>B</p></section>
  <div style="display:none">Hidden</div>
  <aside style="flow-into:notes">Note</aside>
  <section id="right"><p>A</p><p>B</p><p>B</p></section>
</article><article><section><p>A</p></section></article></body>`

func sequencePanelInputs(t *testing.T, p *PreparedSnapshot) (panel, left, right PreparedInput) {
	t.Helper()
	panel = interiorChildren(t, p, p.Document().Residual().Root)[0]
	slots := interiorChildren(t, p, panel.Root())
	if len(slots) != 2 {
		t.Fatalf("got %d slots, want two", len(slots))
	}
	return panel, slots[0], slots[1]
}

func TestSequenceChildBinding(t *testing.T) {
	d := loaded(t, sequencePanel, LoadOptions{})
	before := cloneTrialTree(d.Residual().Root.node())
	m := &mockPreparer{}
	p, s := preparePrefixes(t, d, m, childPrefixFor(t, d, "panel", "right", "H"))
	panel, left, right := sequencePanelInputs(t, p)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for i, child := range []PreparedInput{left, right} {
		h, prefixed := p.Prefix(child.Root())
		leaves := interiorChildren(t, p, child.Root())
		if len(leaves) != 3 || prefixed != (i == 1) {
			t.Fatal("expected three paragraphs and a heading only on the right")
		}
		if prefixed {
			leaves = slices.Insert(leaves, 0, h)
		} else {
			plain, err := BindSequenceChild(panel, child, nil, leaves...)
			if err != nil || plain.sequence == nil || len(plain.sequence.interior.keeps) != 0 {
				t.Fatal("authored sequence without keeps", err)
			}
		}

		keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
		bound, err := BindSequenceChild(panel, child, keeps, leaves...)
		if err != nil || !bound.Valid() || bound.Root() != child.Root() || bound.Continuation().Valid() ||
			bound.Prepared().ID() != p.ID() || child.sequence != nil || panel.sequence != nil {
			t.Fatal("binding changed the original scope or inputs", err)
		}
		copied := bound
		again, err := BindSequenceChild(panel, child, keeps, leaves...)
		if err != nil || copied.sequence == nil || copied.sequence != bound.sequence || again.sequence == copied.sequence {
			t.Fatal("copies must preserve identity and independent bindings must differ", err)
		}
		clear(leaves)
		clear(keeps)
		seq := copied.sequence
		in := seq.interior
		if seq.parent != panel.Root() || seq.ordinal != i || !in.Valid() || in.arrangement != nil ||
			in.host != child.Root() || in.preparation != p.ID() || in.prefix != h.Root() ||
			!slices.Equal(in.keeps, []layout.ParagraphKeep{{Start: 0, End: 2}}) ||
			!slices.Equal(in.children, child.Root().node().Children) || &in.children[0] == &child.Root().node().Children[0] {
			t.Fatalf("lost slot %d, authored owners, heading or keep", i)
		}
		body, err := p.Children(copied.Root(), copied.Continuation())
		if err != nil || len(body) != 3 {
			t.Fatal("original child list changed", err)
		}
		for j, item := range body {
			if item.Ordinal != j || item.Continued || item.Box.node() != in.children[j] {
				t.Fatalf("source paragraph %d changed", j)
			}
		}
	}
	if !reflect.DeepEqual(before, d.Residual().Root.node()) || m.preflights != 1 || len(m.calls) != len(p.Groups()) || len(m.released) != len(m.calls) {
		t.Fatal("binding changed the document or needed live handles")
	}
}

func checkSequenceChildError(t *testing.T, host PreparedInput, got PreparedInput, err error, ordinal int, cause error) {
	t.Helper()
	if !reflect.DeepEqual(got, PreparedInput{}) {
		t.Fatal("failed binding published a partial child")
	}
	checkInteriorCause(t, host, err, ordinal, cause)
	if h, ok := host.Prepared().Prefix(host.Root()); ok {
		info, _ := h.Root().Info()
		var detail *PreparationError
		if !errors.As(err, &detail) || detail.Generated != info.Generated {
			t.Fatal("lost the expected heading origin", err)
		}
	}
}

func TestSequenceChildCoverage(t *testing.T) {
	d := loaded(t, sequencePanel, LoadOptions{})
	l, r := childPrefixFor(t, d, "panel", "left", "H"), childPrefixFor(t, d, "panel", "right", "H")
	p, _ := preparePrefixes(t, d, &mockPreparer{}, l, r)
	panel, left, right := sequencePanelInputs(t, p)
	h, _ := p.Prefix(right.Root())
	other, _ := p.Prefix(left.Root())
	body := interiorChildren(t, p, right.Root())
	a, b, c := body[0], body[1], body[2]
	sibling := interiorChildren(t, p, left.Root())[1]
	q, _ := preparePrefixes(t, d, &mockPreparer{}, r)
	foreign, _ := q.Prefix(right.Root())
	reprepared := interiorChildren(t, q, right.Root())[1]
	opening := []layout.ParagraphKeep{{Start: 0, End: 2}}
	for _, tc := range []struct {
		name string
		list []PreparedInput
		at   int
	}{
		{"empty", nil, 0},
		{"missing H", body, 0},
		{"sibling H", []PreparedInput{other, a, b, c}, 0},
		{"reprepared H", []PreparedInput{foreign, a, b, c}, 0},
		{"repeated H", []PreparedInput{h, h, a, b, c}, 1},
		{"only H", []PreparedInput{h}, 1},
		{"zero", []PreparedInput{h, a, {}, c}, 2},
		{"sibling P2", []PreparedInput{h, a, sibling, c}, 2},
		{"reprepared P2", []PreparedInput{h, a, reprepared, c}, 2},
		{"reordered", []PreparedInput{h, a, c, b}, 2},
		{"duplicate", []PreparedInput{h, a, b, b}, 3},
		{"missing last", []PreparedInput{h, a, b}, 3},
		{"extra", []PreparedInput{h, a, b, c, h}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindSequenceChild(panel, right, opening, tc.list...)
			checkSequenceChildError(t, right, got, err, tc.at, ErrInvalidPreparation)
		})
	}
	list := []PreparedInput{h, a, b, c}
	for _, keeps := range [][]layout.ParagraphKeep{nil, {{Start: 0, End: 1}}, {{Start: 1, End: 3}}} {
		got, err := BindSequenceChild(panel, right, keeps, list...)
		checkSequenceChildError(t, right, got, err, 0, ErrInvalidPreparation)
	}
	for _, keeps := range [][]layout.ParagraphKeep{
		{{Start: 0, End: 5}}, {{Start: 0, End: 2}, {Start: 1, End: 3}},
	} {
		got, err := BindSequenceChild(panel, right, keeps, list...)
		checkSequenceChildError(t, right, got, err, -1, ErrInvalidPreparation)
		if !errors.Is(err, layout.ErrInvalidGeneratedContent) {
			t.Fatal("lost range validation cause", err)
		}
	}
	if _, err := BindSequenceChild(panel, right, opening, list...); err != nil {
		t.Fatal("failed attempts changed the original inputs", err)
	}
}
