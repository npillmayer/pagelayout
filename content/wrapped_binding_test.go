package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Either the outer panel or the two inner sections can own this material.
// The intervening div is ordinary. It must not hide a second claim.
func TestWrappedInteriorClaims(t *testing.T) {
	const html = `<style>body,p{margin:0;hyphens:none}</style><body><main><article>
   <div><div><section><p>A</p><p>B</p></section></div>
        <section><p>C</p><p>D</p></section></div>
   <section id="w"><p>E</p></section>
 </article></main></body>`
	d := loaded(t, html, LoadOptions{SourceName: "claims.html"})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "w", "H"))
	root := d.Residual().Root
	before := cloneTrialTree(root.node())
	main := interiorChildren(t, p, root)[0].Root()
	article := interiorChildren(t, p, main)[0].Root()
	items := interiorChildren(t, p, article)
	panel := items[0]
	slots := interiorChildren(t, p, panel.Root())
	inner := interiorChildren(t, p, slots[0].Root())[0]
	exec := &nativeColumns{}
	outer := exec.bind(t, p, panel)
	columns := exec.bind(t, p, inner)
	first := bindTestInterior(t, p, inner)
	second := bindTestInterior(t, p, slots[1])
	warning := wrappedSequence(t, p, items[1])

	// An unrelated declaration between the two claims shares their article.
	// The location always identifies the later conflicting declaration.
	for _, descendant := range []PreparedInterior{first, second, columns} {
		for _, order := range [][]PreparedInterior{{outer, warning, descendant}, {descendant, warning, outer}} {
			err := rejectInteriorBatch(t, p, s, order[2].host, ErrInvalidPreparation, order...)
			info, _ := order[0].host.Info()
			if !strings.Contains(err.Error(), info.Source.Path) {
				t.Fatalf("missing earlier claim: %v", err)
			}
		}
	}
	rejectInteriorBatch(t, p, s, first.host, ErrInvalidPreparation, first, warning, first)
	missing := warning
	missing.prefix = Box{}
	var child *InteriorChildError
	if err := rejectInteriorBatch(t, p, s, warning.host, ErrInvalidPreparation, outer, missing); !errors.As(err, &child) || child.Ordinal != 0 {
		t.Fatal("lost the missing heading's slot", err)
	}
	sameKey := bindTestArrangement(t, slots[1], columns.arrangement.block.Capability())
	rejectInteriorBatch(t, p, s, second.host, layout.ErrInvalidCapability, columns, sameKey)
	if len(exec.measured)+len(exec.composed) != 0 || !reflect.DeepEqual(before, root.node()) {
		t.Fatal("failed batch changed the source or tried a formatter")
	}

	// Both legal partitions still work in either order. The panel hides its
	// source children only in the program which actually installs it.
	x := wrappedTrial{p: p, s: s, exec: exec}
	panels := []PreparedInterior{outer, warning}
	flat := []PreparedInterior{first, second, warning}
	for range 2 {
		f := wrappedFitter(t, p, s, panels...)
		a := x.fit(t, f, FitRequest{Complete: true}, "HE")
		if host, ok := a.Fragment().Selected(panel.Root()); !ok || !host.Interior().Valid() || f.Contains(inner.Root()) {
			t.Fatal("wrong arrangement after rejected overlap")
		}
		g := wrappedFitter(t, p, s, flat...)
		from := x.fit(t, g, FitRequest{Height: 10}, "A").Continuation()
		for _, child := range []Box{main, article, panel.Root(), slots[0].Root(), inner.Root()} {
			from = projectWrapped(t, p, from, child)
		}
		part, err := NewFitterFrom(p, s, from)
		if err != nil || from.id.bound != nil {
			t.Fatal("flat sequence inherited other bindings", err)
		}
		if !x.fit(t, part, FitRequest{Height: 10, Continuation: from}, "B").Complete() {
			t.Fatal("incomplete flat sequence")
		}
		x.fit(t, g, FitRequest{Complete: true}, "ABCDHE")
		slices.Reverse(panels)
		slices.Reverse(flat)
	}
	if !reflect.DeepEqual(before, root.node()) {
		t.Fatal("fitting changed the original document")
	}
}

// Each article has a lookalike warning. In the first article the routed
// note leaves the two warnings in adjacent normalized slots.
func TestWrappedInteriorPanelSlots(t *testing.T) {
	const html = `<style>body,p{margin:0;hyphens:none}</style><body><main>
  <article><p>A</p><div id="panel">
   <section id="left"><p>B</p><p>C</p></section>
   <aside style="flow-into:notes"><p>N</p></aside>
   <section id="right"><p>B</p><p>C</p></section>
  </div></article>
  <article><section id="other"><p>B</p><p>C</p></section></article>
 </main></body>`
	d := loaded(t, html, LoadOptions{SourceName: "slots.html"})
	qs := []ParagraphPrefix{prefixFor(t, d, "other", "L"), childPrefixFor(t, d, "panel", "right", "R"), childPrefixFor(t, d, "panel", "left", "L")}
	p, s := preparePrefixes(t, d, &mockPreparer{}, qs...)
	main := interiorChildren(t, p, d.Residual().Root)[0].Root()
	articles := interiorChildren(t, p, main)
	panel := interiorChildren(t, p, articles[0].Root())[1]
	slots := interiorChildren(t, p, panel.Root())
	other := interiorChildren(t, p, articles[1].Root())[0]
	keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
	var bound []PreparedInput
	for _, slot := range slots {
		h, _ := p.Prefix(slot.Root())
		args := append([]PreparedInput{h}, interiorChildren(t, p, slot.Root())...)
		child, err := BindSequenceChild(panel, slot, keeps, args...)
		if err != nil {
			t.Fatal(err)
		}
		bound = append(bound, child)
		// The declared heading belongs to this panel. Neither the raw
		// sequence nor a checked child is a document binding.
		in, err := BindSequenceWithKeeps(slot, keeps, args...)
		checkInteriorError(t, slot, in, err, 0, ErrInvalidPreparation)
		rejectInteriorBatch(t, p, s, slot.Root(), ErrInvalidPreparation, child.sequence.interior)
	}
	wrong, _ := p.Prefix(other.Root())
	leaves := append([]PreparedInput{wrong}, interiorChildren(t, p, slots[0].Root())...)
	got, err := BindSequenceChild(panel, slots[0], keeps, leaves...)
	checkSequenceChildError(t, slots[0], got, err, 0, ErrInvalidPreparation)

	// The left warning can be fitted on its own. Its continuation is
	// scoped to that program and cannot replace a whole panel argument.
	f, err := NewFitterForInput(bound[0], s)
	if err != nil {
		t.Fatal(err)
	}
	x := wrappedTrial{p: p, s: s}
	start := x.fit(t, f, FitRequest{Height: 20}, "LB")
	partial := interiorInput(t, p, slots[0].Root(), start.Continuation())
	x.fit(t, f, FitRequest{Height: 10, Continuation: start.Continuation()}, "C")
	stale, _ := preparePrefixes(t, d, &mockPreparer{}, qs...)
	foreign := interiorInput(t, stale, slots[1].Root(), FitContinuation{})
	forged := bound[0]
	seq := *forged.sequence
	seq.ordinal = 1
	forged.sequence = &seq
	broken := bound[1]
	broken.from.id = start.Continuation().id
	key := arrangementKey(t)
	for _, tc := range []struct {
		name    string
		args    []PreparedInput
		ordinal int
	}{
		{"swapped", []PreparedInput{bound[1], bound[0]}, 0},
		{"duplicate", []PreparedInput{bound[0], bound[0]}, 1},
		{"missing", bound[:1], 1},
		{"unbound", []PreparedInput{bound[0], slots[1]}, 1},
		{"stale", []PreparedInput{bound[0], foreign}, 1},
		{"partial", []PreparedInput{partial, bound[1]}, 0},
		{"incomplete checkpoint", []PreparedInput{bound[0], broken}, 1},
		{"forged slot", []PreparedInput{forged, bound[1]}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := BindArrangement(panel, key, tc.args...)
			checkInteriorError(t, panel, in, err, tc.ordinal, ErrInvalidPreparation)
		})
	}

	in, err := BindArrangement(panel, key, bound...)
	if err != nil {
		t.Fatal(err)
	}
	x.exec = &nativeColumns{inputs: map[layout.Capability][]PreparedInput{key: bound}}
	doc := wrappedFitter(t, p, s, in, wrappedSequence(t, p, other))
	from := x.fit(t, doc, FitRequest{Height: 10}, "A").Continuation()
	for _, child := range []Box{main, articles[0].Root(), panel.Root()} {
		from = projectWrapped(t, p, from, child)
	}
	projected, err := NewFitterFrom(p, s, from)
	if err != nil {
		t.Fatal(err)
	}
	row := x.fit(t, projected, FitRequest{Height: 30, Continuation: from}, "")
	selected := row.Fragment().SelectedRoot()
	if !row.Complete() || !selected.Interior().Valid() || len(selected.Children()) != 0 {
		t.Fatal("expected one complete panel")
	}
	for i, slot := range slots {
		h, _ := p.Prefix(slot.Root())
		child := arrangedPart(t, selected.Interior(), i)
		parts := child.Paragraphs()
		if len(parts) != 3 || child.Root().SourceIdentity() != slot.Root().SourceIdentity() ||
			parts[0].Owner.SourceIdentity() != h.Root().SourceIdentity() || projected.Contains(slot.Root()) || doc.Contains(h.Root()) {
			t.Fatalf("wrong warning or heading in slot %d", i)
		}
	}
	x.fit(t, doc, FitRequest{Complete: true}, "ALBC")
}

// Corrupt the private fixture after a successful binding. The same source
// IDs and child ordinals cannot authorize a different normalized occurrence.
func TestWrappedInteriorRecheck(t *testing.T) {
	x := newWrappedTrial(t)
	panel := interiorInput(t, x.p, x.panel.host, FitContinuation{})
	args := interiorChildren(t, x.p, panel.Root())
	nodes := panel.Root().node().Children
	copyOfLeft := *nodes[0]
	nodes[0] = &copyOfLeft
	got, err := BindSequenceChild(panel, args[0], nil)
	checkSequenceChildError(t, panel, got, err, 0, ErrInvalidPreparation)
	in, err := BindArrangement(panel, arrangementKey(t), args...)
	checkInteriorError(t, panel, in, err, 0, ErrInvalidPreparation)
	rejectInteriorBatch(t, x.p, x.s, panel.Root(), ErrInvalidPreparation, x.panel)
	nodes[0] = args[0].Root().node()

	// Both binding and installation must also recheck ordinary ancestors.
	main := x.main.node()
	main.Children = append(main.Children, x.article.node())
	in, err = BindArrangement(panel, arrangementKey(t), args...)
	checkInteriorError(t, panel, in, err, -1, ErrInvalidPreparation)
	f, err := NewFitterWithInteriors(x.p, x.s, x.root, x.panel)
	var detail *PreparationError
	if f != nil || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &detail) ||
		detail.Stage != StageFitting || detail.Owner != x.main || detail.Source.NodeID != x.article.node().NodeID {
		t.Fatal("expected an ambiguous article at installation", err)
	}
}
