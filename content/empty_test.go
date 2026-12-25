package content

import (
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestPreparedEmptyRange(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		empty      bool
	}{
		{"body", `<body></body>`, true},
		{"inside marker", `<body><ul style="list-style-position:inside"><li></li></ul></body>`, false},
		{"outside marker", `<body><ul><li></li></ul></body>`, false},
		{"markerless item", `<body><ul style="list-style:none"><li></li></ul></body>`, true},
		{"whitespace", "<body><p> \n </p><!-- ignored --></body>", true},
		{"annotation", `<body><p><a href="#n" data-flow-anchor></a></p><aside id="n" style="flow-into:notes">note</aside></body>`, true},
		{"text", `<body><p>X</p></body>`, false},
		{"nbsp", `<body><p>&nbsp;</p></body>`, false},
		{"atomic", `<body><span style="display:inline-block"></span></body>`, false},
		{"background", `<body><p style="background:red"></p></body>`, false},
		{"border", `<body style="border:1px solid black"></body>`, false},
		{"padding", `<body style="padding:1px"></body>`, false},
		{"margin", `<body><p style="margin-bottom:1px"></p></body>`, false},
		{"width", `<body style="width:10px"></body>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, tc.html, LoadOptions{})
			p, s := prepared(t, d, &mockPreparer{})
			root := d.Residual().Root
			info, _ := root.Info()
			from, to := d.TreeBounds(info.Tree)
			// Certification uses only immutable source/preparation, after close too.
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if got := p.EmptyRange(root, from, to); got != tc.empty {
				t.Fatalf("empty = %t, want %t", got, tc.empty)
			}
			if p.EmptyRange(root, to, from) || p.EmptyRange(root, from, from) || p.EmptyRange(Box{}, from, to) || (*PreparedSnapshot)(nil).EmptyRange(root, from, to) {
				t.Fatal("accepted invalid interval")
			}
			foreign := loaded(t, tc.html, LoadOptions{})
			ff, ft := foreign.TreeBounds(info.Tree)
			if p.EmptyRange(root, ff, ft) {
				t.Fatal("accepted foreign positions")
			}
		})
	}
}

func TestEmptyRangeStopsAtSourceBoundary(t *testing.T) {
	d := loaded(t, `<body><section></section><p style="break-before:page">Future text</p></body>`, LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	info, _ := root.Info()
	from, to := d.TreeBounds(info.Tree)
	events, err := d.EventPositions()
	if err != nil || len(events) != 1 {
		t.Fatal(events, err)
	}
	if !p.EmptyRange(root, from, events[0].Position) || p.EmptyRange(root, from, to) || p.EmptyRange(root, events[0].Position, to) {
		t.Fatal("future text changed empty-prefix certification")
	}
	// Bounds belonging to the same tree can still lie outside a supplied subtree.
	var section Box
	for _, n := range root.node().Children {
		if n.Box == layout.BoxBlock {
			section = Box{root.owner, root.tree, n.BoxID}
			break
		}
	}
	if !section.Valid() || p.EmptyRange(section, from, to) {
		t.Fatal("accepted interval outside subtree")
	}
}

func TestInteriorPrefixEmptyRange(t *testing.T) {
	// All authored paragraphs are empty. Only the second host is bound.
	const source = `<style>body,p{margin:0;hyphens:none}</style><body>
		<section id="first"><p></p></section>
		<section id="second" style="break-before:page"><p></p><p style="break-before:page"></p></section></body>`
	d := loaded(t, source, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "first", "U"), prefixFor(t, d, "second", "H"))
	tree := d.Residual()
	start, end := d.TreeBounds(tree.Tree)
	events, err := d.EventPositions()
	if err != nil || len(events) != 2 || !p.EmptyRange(tree.Root, start, end) {
		t.Fatal("expected an empty source with two forced stops", err)
	}
	opening, p2 := events[0].Position, events[1].Position
	host := interiorChildren(t, p, tree.Root)[1]
	in := bindTestPrefix(t, p, host, layout.ParagraphKeep{Start: 0, End: 2})
	f, err := NewFitterWithInteriors(p, s, tree.Root, in)
	if err != nil {
		t.Fatal(err)
	}
	if !f.EmptyRange(p, start, opening) || f.EmptyRange(p, opening, p2) || !f.EmptyRange(p, p2, end) ||
		f.EmptyRange(p, start, end) {
		t.Fatal("only ranges containing the bound opening should require a page")
	}
	ordinary, err := NewFitter(p, s, tree.Root)
	if err != nil || !ordinary.EmptyRange(p, start, end) {
		t.Fatal("unbound headings changed the source program", err)
	}
	other, _ := preparePrefixes(t, d, &mockPreparer{})
	if f.EmptyRange(other, start, opening) || f.EmptyRange(p, end, start) || (*Fitter)(nil).EmptyRange(p, start, end) {
		t.Fatal("certified an unrelated preparation, invalid range or missing program")
	}
}

func TestEmptyRangeCustomInterior(t *testing.T) {
	// Only the middle span has material. Its CSS wrapper has no children,
	// text, decoration or spacing of its own.
	const source = `<body><section></section><div style="break-before:page"></div>` +
		`<section style="break-before:page"></section></body>`
	d := loaded(t, source, LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		if src.Name != "div" {
			return layout.Box{}, false, nil
		}
		box, err := layout.EmptyBox(40, 20)
		return box, true, err
	}})
	p, _ := prepared(t, d, &mockPreparer{})
	tree := d.Residual()
	from, to := d.TreeBounds(tree.Tree)
	events, err := d.EventPositions()
	if err != nil || len(events) != 2 {
		t.Fatal(events, err)
	}
	start, end := events[0].Position, events[1].Position
	if p.EmptyRange(tree.Root, from, to) || p.EmptyRange(tree.Root, start, end) {
		t.Fatal("certified a range containing a custom interior as empty")
	}
	if !p.EmptyRange(tree.Root, from, start) || !p.EmptyRange(tree.Root, end, to) {
		t.Fatal("custom interior prevented certification of an adjacent empty span")
	}
}
