package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

const prefixWarning = `<body style="hyphens:none"><p>A</p>
	<section id="warning"><p>1</p><p style="break-before:page">2<strong>3</strong></p><p>456</p></section>
	<p>B</p></body>`

func prefixFor(t *testing.T, d *Document, id, text string) ParagraphPrefix {
	t.Helper()
	return ParagraphPrefix{Document: d.SourceID(), Host: materialSource(t, d, id).Source, Text: textRequest(text, "normal")}
}

func childPrefixFor(t *testing.T, d *Document, parent, id, text string) ParagraphPrefix {
	t.Helper()
	q := prefixFor(t, d, id, text)
	q.Parent = materialSource(t, d, parent).Source
	return q
}

func preparePrefixes(t *testing.T, d *Document, m Preparer, qs ...ParagraphPrefix) (*PreparedSnapshot, *PreparationSession) {
	t.Helper()
	p, s, err := PrepareWithPrefixes(d, m, qs...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return p, s
}

func TestPreparedPrefixDocument(t *testing.T) {
	d := loaded(t, prefixWarning, LoadOptions{})
	main := d.Residual()
	before := cloneTrialTree(main.Root.node())
	groups := d.Groups(main.Tree)
	events, err := d.EventPositions()
	if err != nil || len(events) == 0 || len(groups) != 5 {
		t.Fatal("expected five groups and a forced break", err)
	}
	ordinary, _ := preparePrefixes(t, d, &mockPreparer{})
	const raw = "  Héllo \t 世界  "
	q := prefixFor(t, d, "warning", raw)
	q.Text.Style.Weight = 700
	m := &mockPreparer{}
	p, s := preparePrefixes(t, d, m, q)
	got := p.Groups()
	if m.preflights != 1 || len(m.inputs) != 6 || len(m.calls) != 6 || len(got) != 6 ||
		!reflect.DeepEqual(got[:5], groups) || p.Document().SourceID() != d.SourceID() {
		t.Fatal("expected one document preparation with the prefix last")
	}
	for i, g := range got {
		input, ok := p.Input(g.Group)
		if !ok || !reflect.DeepEqual(m.inputs[i], input) || m.calls[i] != g.Group {
			t.Fatalf("group %d: different preflight, preparation or published group", i)
		}
		if i < len(groups) {
			want, _ := ordinary.Input(g.Group)
			if !reflect.DeepEqual(input, want) {
				t.Fatal("document input changed", i)
			}
		}
	}
	after, err := d.EventPositions()
	first, ok := d.Bank().First("main")
	if err != nil || !reflect.DeepEqual(after, events) || !reflect.DeepEqual(groups, d.Groups(main.Tree)) ||
		!reflect.DeepEqual(before, main.Root.node()) || !ok || first != main.Root {
		t.Fatal("source tree, bank, events or groups changed", err)
	}
	host := interiorChildren(t, p, main.Root)[1].Root()
	body := interiorChildren(t, p, host)
	if len(body) != 3 || body[0].Root() != groups[1].Owner {
		t.Fatal("prefix appeared among the source children")
	}
	h := got[5]
	in, ok := p.Prefix(host)
	if !ok || !in.Valid() || in.Root() != h.Owner || in.Prepared().ID() != p.ID() || in.Continuation().Valid() {
		t.Fatal("expected the whole prefix in this preparation")
	}
	if v, ok := ordinary.Prefix(host); ok || v.Valid() {
		t.Fatal("ordinary preparation gained a prefix")
	}
	for _, b := range []Box{{}, main.Root, h.Owner, h.Group, groups[1].Owner} {
		if v, ok := p.Prefix(b); ok || v.Valid() {
			t.Fatal("non-host yielded a prefix", b)
		}
	}
	if _, ok := p.GeneratedText(host); ok {
		t.Fatal("host acquired generated text")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if again, ok := p.Prefix(host); !ok || again.Root() != h.Owner {
		t.Fatal("prefix lookup changed after close")
	}
	input, _ := p.Input(h.Group)
	if input.Text != "Héllo 世界" || input.Source != q.Host || input.TextStyle != q.Text.Style ||
		input.Generated.Name != q.Text.Origin.Name || input.Generated.Template != host.SourceIdentity() ||
		len(input.Events) != 0 || len(input.TextSources) == 0 {
		t.Fatal("prefix lost source or style", input)
	}
	leaf := input.TextSources[0].Box
	kinds := []layout.BoxKind{layout.BoxAnonymousBlock, layout.BoxAnonymousInline, layout.BoxText}
	for i, b := range []Box{h.Owner, h.Group, leaf} {
		info, ok := b.Info()
		text, found := p.GeneratedText(b)
		if !ok || !found || text != raw || !p.Covers(b) || ordinary.Covers(b) ||
			info.Source != (SourceRef{}) || info.Context != q.Host || info.Generated != h.Generated ||
			info.TextStyle != q.Text.Style || info.Kind != kinds[i] {
			t.Fatal("wrong prefix box or provenance", i, info)
		}
	}
	if !leaf.node().GeneratedText || len(h.Owner.node().Children) != 1 || len(h.Group.node().Children) != 1 {
		t.Fatal("expected one generated text leaf")
	}
	// The same standalone text must have exactly the same decoded ranges,
	// including contributors collapsed into a single processed space.
	want, err := NewGeneratedGroup(q.Text, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want.TextSources {
		want.TextSources[i].Box = leaf
	}
	if !slices.Equal(input.TextSources, want.TextSources) {
		t.Fatal("decoded ranges changed", input.TextSources)
	}
	if _, err := AdmitGroup(input); err != nil {
		t.Fatal("prefix could not be checked against its own source", err)
	}
}

func TestPreparedPrefixOccurrences(t *testing.T) {
	structure := structuredWarning(t)
	d := loaded(t, `<body><section id="one"><p>A</p></section><aside></aside>
		<div id="panel"><section id="left"><p>A</p></section><section id="right"><p>A</p></section></div>
		<section id="two"><p>A</p></section><div style="flow-into:notes">Note</div></body>`,
		LoadOptions{ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
			return structure, src.Name == "aside", nil
		}})
	a, b := prefixFor(t, d, "one", "H"), prefixFor(t, d, "two", "H")
	left, right := childPrefixFor(t, d, "panel", "left", "H"), childPrefixFor(t, d, "panel", "right", "H")
	// Declaration order and identical titles must not affect host order.
	m := &mockPreparer{}
	p, s := preparePrefixes(t, d, m, b, right, left, a)
	q, other := preparePrefixes(t, d, &mockPreparer{}, a, left, right, b)
	if p.ID() == q.ID() {
		t.Fatal("preparations share identity")
	}
	main := d.Residual().Root
	hosts := interiorChildren(t, p, main)
	panel := hosts[2].Root()
	children := interiorChildren(t, p, panel)
	if _, ok := p.Prefix(panel); ok || len(children) != 2 {
		t.Fatal("declaring child prefixes changed the parent")
	}
	order := []Box{hosts[0].Root(), children[0].Root(), children[1].Root(), hosts[3].Root()}
	base := append(d.Groups(main.tree), d.Groups(d.Branches("notes")[0].Tree)...)
	groups := p.Groups()
	if len(groups) != len(base)+len(order) || !reflect.DeepEqual(groups[:len(base)], base) {
		t.Fatal("changed the original structure or named flow")
	}
	if m.preflights != 1 || len(m.inputs) != len(groups) || len(m.calls) != len(groups) {
		t.Fatal("expected a single preparation including all headings")
	}
	for i, g := range groups {
		if m.inputs[i].Group != g.Group || m.calls[i] != g.Group {
			t.Fatalf("group %d: different preflight, preparation or publication order", i)
		}
	}
	seen := map[layout.BoxID]bool{}
	for id := range d.material.trees[main.tree].nodes {
		seen[id] = true
	}
	for i, host := range order {
		g := groups[len(base)+i]
		h, ok := p.Prefix(host)
		k, found := q.Prefix(host)
		info, _ := host.Info()
		if !ok || !found || h.Root() != g.Owner || g.Source != info.Source || g.Generated.Template != host.SourceIdentity() ||
			h.Root().id != k.Root().id || h.Root().SourceIdentity() == k.Root().SourceIdentity() {
			t.Fatal("wrong host order or source qualification", i)
		}
		input, _ := p.Input(g.Group)
		for _, box := range []Box{g.Owner, g.Group, input.TextSources[0].Box} {
			if box.id == 0 || seen[box.id] || !p.Covers(box) || q.Covers(box) {
				t.Fatal("box ID collision or foreign coverage", box.id)
			}
			seen[box.id] = true
			if _, ok := q.GeneratedText(box); ok {
				t.Fatal("foreign text lookup succeeded")
			}
		}
		if _, ok := q.Input(g.Group); ok {
			t.Fatal("foreign group admitted")
		}
		use := func(GroupHandle) error { t.Fatal("wrong session, group or owner admitted"); return nil }
		if !errors.Is(other.WithGroup(p, g.Group, g.Owner, use), ErrInvalidPreparation) ||
			!errors.Is(other.WithGroup(q, g.Group, g.Owner, use), ErrInvalidPreparation) ||
			!errors.Is(s.WithGroup(p, g.Group, host, use), ErrInvalidPreparation) {
			t.Fatal("missing invalid preparation error")
		}
	}
}

func TestPreparedPrefixIDReservation(t *testing.T) {
	nodes := map[layout.BoxID]*layout.LayoutNode{1: {}, 3: {}, 6: {}, 11: {}}
	first, err := nextPrefixID(nodes, 0)
	if err != nil || first != 7 {
		t.Fatal("expected first free triple at 7", first, err)
	}
	second, err := nextPrefixID(nodes, first+2)
	if err != nil || second != 12 {
		t.Fatal("expected second free triple at 12", second, err)
	}
	if id, err := nextPrefixID(nodes, ^layout.BoxID(0)-2); id != 0 || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("allocator wrapped", id, err)
	}
}
