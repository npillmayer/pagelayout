package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// The two article wrappers have different paths to their headings. The
// named flow contributes an original group but occupies no panel slot.
const wrappedPrefixSource = `<style>body,p{margin:0}</style><body style="hyphens:none">
 <main>
   <section id="intro"><p>A</p></section>
   <article><p>B</p><div id="panel">
     <section id="left"><p>C</p></section>
     <aside style="flow-into:notes"><p>N</p></aside>
     <section id="right"><p>D</p></section>
   </div></article>
   <article><div><section id="last"><p>E</p><p>F</p></section></div></article>
 </main></body>`

func wrappedPrefixes(t *testing.T, d *Document) []ParagraphPrefix {
	t.Helper()
	return []ParagraphPrefix{
		prefixFor(t, d, "intro", "H"),
		childPrefixFor(t, d, "panel", "left", "H"),
		childPrefixFor(t, d, "panel", "right", "H"),
		prefixFor(t, d, "last", "H"),
	}
}

func TestWrappedPrefixOrder(t *testing.T) {
	d := loaded(t, wrappedPrefixSource, LoadOptions{SourceName: "guide.html"})
	root := d.Residual().Root
	before := cloneTrialTree(root.node())
	ordinary, session := prepared(t, d, &mockPreparer{})
	original := ordinary.Groups()
	if len(original) != 7 {
		t.Fatalf("expected six main paragraphs and one note, got %d", len(original))
	}
	qs := wrappedPrefixes(t, d)
	reverse := slices.Clone(qs)
	slices.Reverse(reverse)
	m := &mockPreparer{}
	p, s := preparePrefixes(t, d, m, reverse...)
	other, _ := preparePrefixes(t, d, &mockPreparer{}, qs...)
	groups := p.Groups()
	if len(groups) != len(original)+len(qs) || !reflect.DeepEqual(groups[:len(original)], original) ||
		m.preflights != 1 || len(m.inputs) != len(groups) || len(m.calls) != len(groups) {
		t.Fatal("expected one preparation with all original paragraphs before the headings")
	}
	for i, g := range groups {
		if m.inputs[i].Group != g.Group || m.calls[i] != g.Group {
			t.Fatalf("group %d prepared out of order", i)
		}
	}

	// Use the ordinary document's child slots as an independent control.
	main := interiorChildren(t, ordinary, root)[0].Root()
	items := interiorChildren(t, ordinary, main)
	panel := interiorChildren(t, ordinary, items[1].Root())[1].Root()
	slots := interiorChildren(t, ordinary, panel)
	wrapper := interiorChildren(t, ordinary, items[2].Root())[0].Root()
	hosts := []Box{items[0].Root(), slots[0].Root(), slots[1].Root(), interiorChildren(t, ordinary, wrapper)[0].Root()}
	seen := map[layout.BoxID]bool{}
	for i, host := range hosts {
		group := groups[len(original)+i]
		heading, ok := p.Prefix(host)
		again, found := other.Prefix(host)
		if !ok || !found || heading.Root() != group.Owner || group.Source != qs[i].Host ||
			group.Generated.Template != host.SourceIdentity() || again.Root().id != heading.Root().id || again.Root() == heading.Root() {
			t.Fatalf("heading %d lost its host, order or identity", i)
		}
		input, ok := p.Input(group.Group)
		if !ok || input.Text != "H" || len(input.TextSources) != 1 {
			t.Fatalf("heading %d: missing text", i)
		}
		for _, box := range []Box{group.Owner, group.Group, input.TextSources[0].Box} {
			if seen[box.id] || d.material.trees[root.tree].nodes[box.id] != nil || !p.Covers(box) || other.Covers(box) {
				t.Fatalf("heading %d: duplicate or foreign box %d", i, box.id)
			}
			seen[box.id] = true
		}
		want, err := ordinary.Children(host, FitContinuation{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Children(host, FitContinuation{})
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("heading %d displaced authored children: %v", i, err)
		}
	}
	if _, ok := p.Prefix(panel); ok || !reflect.DeepEqual(before, root.node()) {
		t.Fatal("preparation changed the panel or the source tree")
	}

	// The additional groups do not enter the ordinary fitting program.
	fit := func(p *PreparedSnapshot, s *PreparationSession) []FitAlternative {
		t.Helper()
		f, err := NewFitter(p, s, root)
		if err != nil {
			t.Fatal(err)
		}
		return selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 60}, neutralFitter{})
	}
	want, got := fit(ordinary, session), fit(p, s)
	checkInteriorChoices(t, want, got)
	if !got[0].Complete() || len(got[0].Fragment().Paragraphs()) != 6 {
		t.Fatal("expected all six authored main paragraphs")
	}
	for i, a := range got {
		if !reflect.DeepEqual(a.Fragment().Paragraphs(), want[i].Fragment().Paragraphs()) {
			t.Fatalf("changed unbound fit at alternative %d", i)
		}
	}
}

func TestWrappedPrefixScopes(t *testing.T) {
	d := loaded(t, wrappedPrefixSource, LoadOptions{})
	qs := wrappedPrefixes(t, d)
	left, right := qs[1], qs[2]
	unqualified := prefixFor(t, d, "right", "H")
	rejectPrefixes(t, d, layout.ErrUnsupportedCapability, left, unqualified)
	rejectPrefixes(t, d, ErrInvalidPreparation, left, left)
	rejectPrefixes(t, d, ErrInvalidPreparation, left, prefixFor(t, d, "panel", "H"))
	rejectPrefixes(t, d, ErrInvalidPreparation, right, childPrefixFor(t, d, "panel", "last", "H"))
	// A panel declared later still governs its other slot.
	m := &mockPreparer{}
	p, s, err := PrepareWithPrefixes(d, m, unqualified, left)
	var detail *PreparationError
	if p != nil || s != nil || !errors.Is(err, layout.ErrUnsupportedCapability) || !errors.As(err, &detail) ||
		detail.Source != unqualified.Host || m.preflights != 0 || len(m.calls) != 0 {
		t.Fatalf("late panel declaration admitted an unqualified sibling: %v", err)
	}

	const markup = `<body id="body"><section id="top"><p>A</p></section>
 <div id="outer"><section id="w"><p>B</p></section>
 <div id="inner"><section id="nested"><p>C</p></section></div></div></body>`
	d = loaded(t, markup, LoadOptions{})
	outer := childPrefixFor(t, d, "outer", "w", "H")
	rejectPrefixes(t, d, layout.ErrUnsupportedCapability, childPrefixFor(t, d, "body", "top", "H"))
	rejectPrefixes(t, d, ErrInvalidPreparation, childPrefixFor(t, d, "outer", "nested", "H"))
	rejectPrefixes(t, d, layout.ErrUnsupportedCapability, outer, prefixFor(t, d, "nested", "H"))
	rejectPrefixes(t, d, layout.ErrUnsupportedCapability, outer, childPrefixFor(t, d, "inner", "nested", "H"))
}

func TestWrappedPrefixChildBinding(t *testing.T) {
	// No declaration identifies the div as a panel. A heading prepared
	// for a standalone section cannot later claim a panel slot.
	d := loaded(t, prefixPanel, LoadOptions{})
	p, _ := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "w", "H"))
	panel, child, _ := sequencePanelInputs(t, p)
	heading, ok := p.Prefix(child.Root())
	if !ok {
		t.Fatal("missing standalone heading")
	}
	leaves := append([]PreparedInput{heading}, interiorChildren(t, p, child.Root())...)
	got, err := BindSequenceChild(panel, child, []layout.ParagraphKeep{{Start: 0, End: 2}}, leaves...)
	checkSequenceChildError(t, child, got, err, 0, ErrInvalidPreparation)
}

func TestWrappedPrefixAmbiguousAncestor(t *testing.T) {
	d := loaded(t, wrappedPrefixSource, LoadOptions{})
	q := wrappedPrefixes(t, d)[2]
	// A repeated article leaves the panel and both of its slots intact.
	main := d.Residual().Root.node().Children[0]
	article := main.Children[1]
	main.Children = append(main.Children, article)
	m := &mockPreparer{}
	p, s, err := PrepareWithPrefixes(d, m, q)
	var heading, ancestor *PreparationError
	if p != nil || s != nil || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &heading) ||
		heading.Source != q.Host || heading.Generated != q.Text.Origin || !errors.As(heading.Err, &ancestor) ||
		ancestor.Source.NodeID != article.NodeID || ancestor.Owner.node() != main || m.preflights != 0 || len(m.calls) != 0 {
		t.Fatalf("expected the heading and the ambiguous article before preflight, got %v", err)
	}
}

func TestWrappedPrefixRollback(t *testing.T) {
	d := loaded(t, wrappedPrefixSource, LoadOptions{})
	qs := wrappedPrefixes(t, d)
	last := qs[len(qs)-1]
	bad := last
	bad.Text.Text = " "
	rejectPrefixes(t, d, ErrInvalidPreparation, qs[0], qs[1], qs[2], bad)

	failure := errors.New("final heading failed")
	cleanup := errors.New("earlier heading release failed")
	m := &mockPreparer{releaseErrors: map[Box]error{}}
	m.prepare = func(g GroupInput, _ int) (GroupPreparation, error) {
		if g.Source == last.Host {
			return GroupPreparation{}, failure
		}
		if g.Source == qs[1].Host {
			m.releaseErrors[g.Group] = cleanup
		}
		return m.result(g), nil
	}
	p, s, err := PrepareWithPrefixes(d, m, qs...)
	var detail *PreparationError
	if p != nil || s != nil || !errors.Is(err, failure) || !errors.Is(err, cleanup) || !errors.As(err, &detail) ||
		detail.Stage != StagePreparation || detail.Source != last.Host || len(m.calls) != 11 {
		t.Fatalf("expected failure on the fourth heading: %v", err)
	}
	want := slices.Clone(m.calls[:len(m.calls)-1])
	slices.Reverse(want)
	if !slices.Equal(m.released, want) {
		t.Fatal("earlier headings and document groups were not released in reverse order")
	}
	preparePrefixes(t, d, &mockPreparer{}, qs...)
}
