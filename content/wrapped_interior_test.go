package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func wrappedFitter(t *testing.T, p *PreparedSnapshot, s *PreparationSession, interiors ...PreparedInterior) *Fitter {
	t.Helper()
	f, err := NewFitterWithInteriors(p, s, p.Document().Residual().Root, interiors...)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func wrappedSequence(t *testing.T, p *PreparedSnapshot, host PreparedInput) PreparedInterior {
	t.Helper()
	children := interiorChildren(t, p, host.Root())
	if h, ok := p.Prefix(host.Root()); ok {
		children = append([]PreparedInput{h}, children...)
	}
	in, err := BindSequenceWithKeeps(host, []layout.ParagraphKeep{{Start: 0, End: 2}}, children...)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// The first article can stop after A, H1, H12 or H123 before its panel.
// The second article uses independent bindings.
const wrappedFitSource = `<style>body,p{margin:0;hyphens:none}</style><body><main>
 <article><p>A</p>
  <section id="w"><p>1</p><p>2<strong>3</strong></p></section>
  <div style="padding:2px;border:1px solid red"><p>L</p><p>R</p></div>
  <p>B</p>
 </article>
 <article><section id="other"><p>C</p></section><div><p>M</p><p>N</p></div></article>
</main></body>`

type wrappedTrial struct {
	p                        *PreparedSnapshot
	s                        *PreparationSession
	exec                     *nativeColumns
	root, main, article      Box
	warning, panel           PreparedInterior
	otherWarning, otherPanel PreparedInterior
}

func newWrappedTrial(t *testing.T) wrappedTrial {
	t.Helper()
	d := loaded(t, wrappedFitSource, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "w", "H"), prefixFor(t, d, "other", "X"))
	root := d.Residual().Root
	main := interiorChildren(t, p, root)[0].Root()
	articles := interiorChildren(t, p, main)
	first := interiorChildren(t, p, articles[0].Root())
	second := interiorChildren(t, p, articles[1].Root())
	exec := &nativeColumns{inputs: make(map[layout.Capability][]PreparedInput)}
	panel := func(host PreparedInput) PreparedInterior {
		t.Helper()
		key := arrangementKey(t)
		children := interiorChildren(t, p, host.Root())
		exec.inputs[key] = children
		in, err := BindArrangement(host, key, children...)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	return wrappedTrial{
		p: p, s: s, exec: exec, root: root, main: main, article: articles[0].Root(),
		warning: wrappedSequence(t, p, first[1]), panel: panel(first[2]),
		otherWarning: wrappedSequence(t, p, second[0]), otherPanel: panel(second[1]),
	}
}

func (x wrappedTrial) fit(t *testing.T, f *Fitter, req FitRequest, want string) FitAlternative {
	t.Helper()
	req.Containers = x.exec
	req.Width = 212
	a := selectedFit(t, x.p, x.s, f, req, neutralFitter{})[0]
	var text strings.Builder
	for _, part := range a.Fragment().Paragraphs() {
		text.Write(part.Output.(*neutralFitPayload).text)
	}
	if text.String() != want {
		t.Fatalf("got %q at %v, want %q", text.String(), a.End().Info(), want)
	}
	return a
}

func TestWrappedInteriorInstallation(t *testing.T) {
	x := newWrappedTrial(t)
	original := x.root.node()
	before := cloneTrialTree(original)
	plain, err := NewFitter(x.p, x.s, x.root)
	if err != nil {
		t.Fatal(err)
	}
	req := FitRequest{Complete: true}
	x.fit(t, plain, req, "A123LRBCMN")
	only := wrappedFitter(t, x.p, x.s, x.warning)
	x.fit(t, only, req, "AH123LRBCMN")
	batch := []PreparedInterior{x.warning, x.panel, x.otherWarning, x.otherPanel}
	for range 2 {
		f := wrappedFitter(t, x.p, x.s, batch...)
		tree := f.id.bound
		main := tree.root.Children[0]
		article := main.Children[0]
		for box, n := range map[Box]*layout.LayoutNode{x.root: tree.root, x.main: main, x.article: article} {
			src := box.node()
			if n == src || n.BoxID != box.id || n.Style != src.Style || &n.Children[0] == &src.Children[0] || tree.hosts[box] != nil {
				t.Fatal("ordinary ancestor lost its identity, shared its child slice or became a host")
			}
		}
		slots := article.Children
		if len(tree.hosts) != 4 || len(tree.extra) != 2*prefixBoxCount || len(tree.arrangements) != 2 ||
			slots[0] != x.article.node().Children[0] || slots[3] != x.article.node().Children[3] ||
			slots[1] != tree.hosts[x.warning.host] || slots[1].Children[0] != x.warning.prefix.node() ||
			slots[2] != tree.hosts[x.panel.host] || len(slots[2].Children) != 0 || slots[2].Style != x.panel.host.node().Style {
			t.Fatal("lost a binding, a shared sibling or the original panel style")
		}
		x.fit(t, f, req, "AH123BXC")
		slices.Reverse(batch)
	}
	x.fit(t, only, req, "AH123LRBCMN")
	x.fit(t, plain, req, "A123LRBCMN")
	if !reflect.DeepEqual(before, original) {
		t.Fatal("installation changed the document")
	}
}

// Count shared path records and retained ancestor copies for one batch.
// The individual BindArrangement calls precede this batch and have their
// own validation scope. This test makes no timing or allocation assumptions.
func TestWrappedInteriorSharedPath(t *testing.T) {
	const depth, panels = 48, 64
	const panel = "<section><p>L</p><p>R</p></section>"
	html := "<body>" + strings.Repeat("<div>", depth) +
		"<p>Before</p>" + strings.Repeat(panel, panels) + "<p>After</p>" +
		strings.Repeat("</div>", depth) + "</body>"
	d := loaded(t, html, LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	parent := root
	for range depth {
		parent = interiorChildren(t, p, parent)[0].Root()
	}
	children := interiorChildren(t, p, parent)
	exec := &nativeColumns{}
	batch := make([]PreparedInterior, panels)
	for i := range batch {
		batch[i] = exec.bind(t, p, children[i+1])
	}
	bindings, err := p.interiorBindings(root, batch)
	if err != nil {
		t.Fatal(err)
	}
	common := bindings[0].path.parent
	for i, b := range bindings {
		if b.path.parent != common || b.path.ordinal != i+1 {
			t.Fatalf("panel %d lost the shared path or its slot", i)
		}
	}
	tree, err := p.installInteriors(root, bindings)
	if err != nil {
		t.Fatal(err)
	}
	// Each outer level has one child. The innermost level has two
	// ordinary paragraphs flanking the panels. All panels must survive.
	src, dst := root.node(), tree.root
	copies, slots := 0, 0
	for {
		if src == dst || src.BoxID != dst.BoxID || len(src.Children) != len(dst.Children) ||
			&src.Children[0] == &dst.Children[0] {
			t.Fatalf("expected a private ancestor and child slice at level %d", copies)
		}
		copies++
		slots += len(dst.Children)
		if src == parent.node() {
			break
		}
		src, dst = src.Children[0], dst.Children[0]
	}
	if copies != depth+1 || slots != depth+panels+2 || len(tree.hosts) != panels {
		t.Fatalf("retained %d ancestors, %d child slots, %d hosts", copies, slots, len(tree.hosts))
	}
	if dst.Children[0] != src.Children[0] || dst.Children[panels+1] != src.Children[panels+1] {
		t.Fatal("unaffected paragraphs should still share their source nodes")
	}
	for i, in := range batch {
		if dst.Children[i+1] != tree.hosts[in.host] || src.Children[i+1] != in.host.node() {
			t.Fatalf("panel %d misplaced or changed in the source", i)
		}
	}
}

func projectWrapped(t *testing.T, p *PreparedSnapshot, from FitContinuation, child Box) FitContinuation {
	t.Helper()
	next, err := p.BlockChild(from.id.root, from, child)
	if err != nil || !next.Valid() || next.id.root != child {
		t.Fatalf("project child %d: %v", child.id, err)
	}
	return next
}

func TestWrappedInteriorProjection(t *testing.T) {
	x := newWrappedTrial(t)
	f := wrappedFitter(t, x.p, x.s, x.otherPanel, x.panel, x.otherWarning, x.warning)
	stop, err := f.Boundary(x.article, layout.BoundaryAfter)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		height      float32
		start, rest string
		ordinal     int
	}{
		{"pending warning", 10, "A", "H123B", 1},
		{"inside P2", 40, "AH12", "3B", 1},
		{"pending panel", 50, "AH123", "B", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from := x.fit(t, f, FitRequest{Height: tc.height}, tc.start).Continuation()
			before := from.core.Info()
			parentReq := FitRequest{Continuation: from, Height: 100, Stop: stop}
			parent := x.fit(t, f, parentReq, tc.rest)
			main := projectWrapped(t, x.p, from, x.main)
			article := projectWrapped(t, x.p, main, x.article)
			tree := article.id.bound
			if tree == nil || len(tree.hosts) != 2 || len(tree.arrangements) != 1 || len(tree.extra) != prefixBoxCount ||
				tree.hosts[x.warning.host] == nil || tree.hosts[x.panel.host] == nil || tree.hosts[x.otherWarning.host] != nil {
				t.Fatal("projected article lost local bindings or retained sibling records")
			}
			items, err := x.p.Children(x.article, article)
			if err != nil || len(items) != 4-tc.ordinal || items[0].Ordinal != tc.ordinal || items[0].Continued != (tc.start == "AH12") {
				t.Fatalf("wrong article cursor: %+v, %v", items, err)
			}
			rebound, err := NewFitterFrom(x.p, x.s, article)
			if err != nil || !rebound.Owns(article) || rebound.Contains(x.otherWarning.prefix) || rebound.Contains(x.otherPanel.host) {
				t.Fatal("wrong article program", err)
			}
			got := x.fit(t, rebound, FitRequest{Continuation: article, Height: 100}, tc.rest)
			if !parent.StopReached() || !got.Complete() || !reflect.DeepEqual(got.Fragment().Paragraphs(), parent.Fragment().Paragraphs()) {
				t.Fatal("article and parent disagree on remaining paragraphs")
			}
			selected := got.Fragment()
			blocks := selected.SelectedRoot().Children()
			if len(blocks) != len(items) {
				t.Fatal("wrong number of selected article children")
			}
			for i, item := range items {
				if blocks[i].Box() != item.Box {
					t.Fatalf("wrong selection at article slot %d", item.Ordinal)
				}
			}
			if tc.ordinal == 1 {
				x.checkWarning(t, article, selected, strings.TrimSuffix(tc.rest, "B"))
			} else if _, err := x.p.BlockChild(x.article, article, x.warning.host); !errors.Is(err, ErrInvalidPreparation) {
				t.Fatal("projected a consumed warning", err)
			}
			x.checkPanel(t, article, selected)
			retry := x.fit(t, f, parentReq, tc.rest)
			checkInteriorChoices(t, []FitAlternative{parent}, []FitAlternative{retry})
			if !reflect.DeepEqual(before, from.core.Info()) {
				t.Fatal("projection advanced the parent checkpoint")
			}
		})
	}
}

func (x wrappedTrial) checkWarning(t *testing.T, article FitContinuation, frag *FitFragment, rest string) {
	t.Helper()
	warning := projectWrapped(t, x.p, article, x.warning.host)
	children, err := x.p.Children(x.warning.host, warning)
	if err != nil {
		t.Fatal(err)
	}
	groups := x.p.Groups()
	want := []ChildInfo{{x.warning.prefix, 0, false}, {groups[1].Owner, 1, false}, {groups[2].Owner, 2, false}}
	if rest == "3" {
		want = []ChildInfo{{groups[2].Owner, 2, true}}
	}
	selected, ok := frag.Selected(x.warning.host)
	owners := selected.Children()
	if !ok || !slices.Equal(children, want) || len(owners) != len(want) {
		t.Fatalf("wrong remaining warning children: %+v", children)
	}
	for i, item := range want {
		if owners[i].Box() != item.Box {
			t.Fatalf("wrong selected warning owner at ordinal %d", item.Ordinal)
		}
	}
	if _, ok := frag.Selected(x.warning.prefix); ok != (rest == "H123") {
		t.Fatal("lost or repeated heading")
	}
	w, err := NewFitterFrom(x.p, x.s, warning)
	if err != nil {
		t.Fatal(err)
	}
	x.fit(t, w, FitRequest{Continuation: warning, Height: 100}, rest)
	// The projected program can still be started afresh.
	x.fit(t, w, FitRequest{Complete: true}, "H123")
}

func (x wrappedTrial) checkPanel(t *testing.T, article FitContinuation, frag *FitFragment) {
	t.Helper()
	panel, ok := frag.Selected(x.panel.host)
	if !ok || !panel.Interior().Valid() || len(panel.Children()) != 0 {
		t.Fatal("expected one formatted leaf in the article")
	}
	leaf := projectWrapped(t, x.p, article, x.panel.host)
	children, err := x.p.Children(x.panel.host, leaf)
	if err != nil || len(children) != 0 || leaf.id.bound == nil || len(leaf.id.bound.extra) != 0 {
		t.Fatal("formatted leaf exposed children or an unrelated heading", err)
	}
	row, err := NewFitterFrom(x.p, x.s, leaf)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range x.panel.arrangement.children {
		if _, ok := frag.Selected(slot.root); ok || row.Contains(slot.root) {
			t.Fatal("formatter child leaked into the CSS program")
		}
		if _, err := x.p.BlockChild(x.panel.host, leaf, slot.root); !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("projected a hidden panel child", err)
		}
	}
	// The row uses 10px of content, 2px padding and 1px border per side.
	result := x.fit(t, row, FitRequest{Continuation: leaf, Height: 16}, "")
	if !result.Complete() || !result.Fragment().SelectedRoot().Interior().Valid() {
		t.Fatal("pending panel did not compose")
	}
}

// A keep changes legal cuts without changing any source membership. Exercise
// both a keep-only document and a keep-only branch beside a bound heading.
func TestWrappedInteriorKeepProjection(t *testing.T) {
	const html = `<style>body,p{margin:0;hyphens:none}</style><body><main>
  <article><p>A</p><section><p>1</p><p>2</p></section></article>
  <section id="w"><p>B</p></section>
 </main></body>`
	d := loaded(t, html, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "w", "H"))
	root := d.Residual().Root
	main := interiorChildren(t, p, root)[0].Root()
	items := interiorChildren(t, p, main)
	article := items[0].Root()
	section := interiorChildren(t, p, article)[1]
	kept, warning := wrappedSequence(t, p, section), wrappedSequence(t, p, items[1])
	for _, batch := range [][]PreparedInterior{{kept}, {warning, kept}} {
		f := wrappedFitter(t, p, s, batch...)
		first := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 20}, neutralFitter{})
		if len(first) != 1 || len(first[0].Fragment().Paragraphs()) != 1 {
			t.Fatal("expected only A before the kept pair")
		}
		start := projectWrapped(t, p, first[0].Continuation(), main)
		part := projectWrapped(t, p, start, article)
		for _, from := range []FitContinuation{part, projectWrapped(t, p, part, section.Root())} {
			if from.id.bound != nil {
				t.Fatal("keep-only projection retained unrelated membership changes")
			}
			g, err := NewFitterFrom(p, s, from)
			if err != nil {
				t.Fatal(err)
			}
			choices := selectedFit(t, p, s, g, FitRequest{Width: 100, Height: 20, Continuation: from}, neutralFitter{})
			if len(choices) != 1 || !choices[0].Complete() || len(choices[0].Fragment().Paragraphs()) != 2 {
				t.Fatal("projected checkpoint split the kept pair")
			}
		}
	}
}

func TestWrappedInteriorEmptyRange(t *testing.T) {
	const html = `<style>body,p{margin:0;hyphens:none}</style><body><main>
  <article><p></p><section id="w"><p></p></section></article>
 </main></body>`
	d := loaded(t, html, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "w", "H"))
	root := d.Residual().Root
	main := interiorChildren(t, p, root)[0].Root()
	article := interiorChildren(t, p, main)[0].Root()
	host := interiorChildren(t, p, article)[1]
	f := wrappedFitter(t, p, s, wrappedSequence(t, p, host))
	start, end := d.TreeBounds(root.tree)
	opening := root.owner.logical(root.tree, f.before[host.Root()], SourceRef{})
	if !p.EmptyRange(root, start, end) || !f.EmptyRange(p, start, opening) || f.EmptyRange(p, opening, end) {
		t.Fatal("only the heading at the section opening requires a page")
	}
}
