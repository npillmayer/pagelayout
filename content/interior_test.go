package content

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func interiorInput(t *testing.T, p *PreparedSnapshot, root Box, from FitContinuation) PreparedInput {
	t.Helper()
	in, err := NewPreparedInput(p, root, from)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func interiorChildren(t *testing.T, p *PreparedSnapshot, root Box) []PreparedInput {
	t.Helper()
	children, err := p.Children(root, FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]PreparedInput, len(children))
	for i, child := range children {
		out[i] = interiorInput(t, p, child.Box, FitContinuation{})
	}
	return out
}

func TestPreparedInteriorAuthoredSequence(t *testing.T) {
	d := loaded(t, `<body><p id="a">Before</p><section>
	    <p id="first">Save <strong>catalogue.db</strong>.</p>
	    <p style="display:none">Hidden</p>
	    <aside style="flow-into:notes">Note</aside>
	    <p id="second">Verify the copy.</p>
	    <p id="third">Store it.</p>
	</section><p id="b">After</p></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	main := d.Residual()
	groups := checkGroups(t, d, main.Tree, "a", "first", "second", "third", "b")
	host := interiorChildren(t, p, main.Root)[1]
	children := interiorChildren(t, p, host.Root())
	if len(children) != 3 {
		t.Fatalf("got %d participating blocks, want 3", len(children))
	}
	before, err := p.Children(host.Root(), FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	// Binding needs only immutable preparation data, even after release.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	bound, err := BindSequence(host, children...)
	if err != nil || !bound.Valid() || bound.preparation != p.ID() || bound.host != host.Root() {
		t.Fatalf("wrong host or preparation: %v", err)
	}
	// Suppressed and routed elements have no ordinal. Bind after session
	// closure and release both caller-owned slices before inspection.
	keeps := []layout.ParagraphKeep{{Start: 0, End: 2}, {Start: 2, End: 3}}
	kept, err := BindSequenceWithKeeps(host, keeps, children...)
	if err != nil || !kept.Valid() || kept.preparation != p.ID() || kept.host != host.Root() {
		t.Fatalf("binding with keeps after session closure: %v", err)
	}
	clear(keeps)
	clear(children)
	if !slices.Equal(kept.children, bound.children) || !slices.Equal(kept.keeps, []layout.ParagraphKeep{{Start: 0, End: 2}, {Start: 2, End: 3}}) {
		t.Fatal("binding lost participating children or keep ranges")
	}
	if len(bound.children) != 3 || &bound.children[0] == &host.Root().node().Children[0] {
		t.Fatal("expected a private slice of three children")
	}
	for i, node := range bound.children {
		if node != groups[i+1].Owner.node() {
			t.Fatalf("child %d lost its original paragraph owner", i)
		}
	}
	after, err := p.Children(host.Root(), FitContinuation{})
	if err != nil || !slices.Equal(after, before) {
		t.Fatalf("host changed after binding: %v, %v", after, err)
	}
}

func checkInteriorFailure(t *testing.T, host PreparedInput, children []PreparedInput, ordinal int, cause error) {
	t.Helper()
	got, err := BindSequence(host, children...)
	checkInteriorError(t, host, got, err, ordinal, cause)
	// An invalid declaration must still report the first source error.
	got, err = BindSequenceWithKeeps(host, []layout.ParagraphKeep{{Start: 0, End: 1}}, children...)
	checkInteriorError(t, host, got, err, ordinal, cause)
}

func checkInteriorError(t *testing.T, host PreparedInput, got PreparedInterior, err error, ordinal int, cause error) {
	t.Helper()
	if got.Valid() || got.preparation.Valid() || got.host.Valid() || got.panel != (Box{}) || got.prefix != (Box{}) || got.children != nil || got.keeps != nil || got.arrangement != nil {
		t.Fatal("failed binding published a partial result")
	}
	checkInteriorCause(t, host, err, ordinal, cause)
}

func checkInteriorCause(t *testing.T, host PreparedInput, err error, ordinal int, cause error) {
	t.Helper()
	var detail *PreparationError
	if !errors.Is(err, cause) || !errors.As(err, &detail) || detail.Stage != StageAccess || detail.Owner != host.Root() {
		t.Fatalf("expected a located %v, got %v", cause, err)
	}
	if info, ok := host.Root().Info(); ok && info.Source.NodeID != 0 && detail.Source != info.Source {
		t.Fatalf("error at %v, want host %v", detail.Source, info.Source)
	}
	var child *InteriorChildError
	if errors.As(err, &child) != (ordinal >= 0) || child != nil && child.Ordinal != ordinal {
		t.Fatalf("expected child ordinal %d (-1 for host), got %v", ordinal, err)
	}
}

func TestPreparedInteriorInvalidKeeps(t *testing.T) {
	d := loaded(t, interiorFitSource("456"), LoadOptions{SourceName: "warning.html"})
	p, s := prepared(t, d, &mockPreparer{})
	host := interiorChildren(t, p, d.Residual().Root)[1]
	children := interiorChildren(t, p, host.Root())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		keeps []layout.ParagraphKeep
	}{
		{"negative", []layout.ParagraphKeep{{Start: -1, End: 1}}},
		{"reversed", []layout.ParagraphKeep{{Start: 2, End: 1}}},
		{"empty", []layout.ParagraphKeep{{Start: 1, End: 1}}},
		{"overlap", []layout.ParagraphKeep{{Start: 0, End: 2}, {Start: 1, End: 3}}},
		{"unordered", []layout.ParagraphKeep{{Start: 2, End: 3}, {Start: 0, End: 1}}},
		{"outside host", []layout.ParagraphKeep{{Start: 2, End: 4}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindSequenceWithKeeps(host, tc.keeps, children...)
			checkInteriorError(t, host, got, err, -1, ErrInvalidPreparation)
			if !errors.Is(err, layout.ErrInvalidGeneratedContent) {
				t.Fatalf("lost the cause from ValidateParagraphKeeps: %v", err)
			}
		})
	}
	if in, err := BindSequenceWithKeeps(host, nil, children...); err != nil || !in.Valid() || len(in.keeps) != 0 {
		t.Fatalf("could not rebind the original sequence without keeps: %v", err)
	}
}

func TestPreparedInteriorCoverage(t *testing.T) {
	const section = `<section><p>AB</p><p>AB</p><p>AB</p></section>`
	const source = `<body>` + section + section + `</body>`
	d := loaded(t, source, LoadOptions{SourceName: "warnings.html"})
	p, _ := prepared(t, d, &mockPreparer{})
	hosts := interiorChildren(t, p, d.Residual().Root)
	host := hosts[0]
	args := interiorChildren(t, p, host.Root())
	a, b, c := args[0], args[1], args[2]
	sibling := interiorChildren(t, p, hosts[1].Root())
	if _, err := BindSequence(hosts[1], sibling...); err != nil {
		t.Fatal(err)
	}
	// Same document and identical box handles, but a separate preparation.
	other, _ := prepared(t, d, &mockPreparer{})
	reprepared := interiorInput(t, other, b.Root(), FitContinuation{})
	reloaded, _ := prepared(t, loaded(t, source, LoadOptions{SourceName: "warnings.html"}), &mockPreparer{})
	foreign := interiorInput(t, reloaded, reloaded.Groups()[1].Owner, FitContinuation{})
	group := p.Groups()[1].Group
	input, ok := p.Input(group)
	if !ok {
		t.Fatal("missing second paragraph")
	}
	single, session, err := PrepareGroup(input, &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	isolated := interiorInput(t, single, b.Root(), FitContinuation{})
	from, err := p.ParagraphChild(b.Root(), FitContinuation{}, group)
	if err != nil {
		t.Fatal(err)
	}
	paragraph := interiorInput(t, p, group, from)
	for _, tc := range []struct {
		name string
		args []PreparedInput
		at   int
	}{
		{"absent", nil, 0},
		{"missing middle", []PreparedInput{a, c}, 1},
		{"missing end", []PreparedInput{a, b}, 2},
		{"extra", []PreparedInput{a, b, c, a}, 3},
		{"zero", []PreparedInput{a, {}, c}, 1},
		{"duplicate", []PreparedInput{a, a, c}, 1},
		{"reversed", []PreparedInput{c, b, a}, 0},
		{"other host", []PreparedInput{a, sibling[1], c}, 1},
		{"other document", []PreparedInput{a, foreign, c}, 1},
		{"other preparation", []PreparedInput{a, reprepared, c}, 1},
		{"individually prepared owner", []PreparedInput{a, isolated, c}, 1},
		{"detached paragraph", []PreparedInput{a, paragraph, c}, 1},
		{"generated paragraph", []PreparedInput{a, generatedInput(t), c}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkInteriorFailure(t, host, tc.args, tc.at, ErrInvalidPreparation)
		})
	}
	if _, err := BindSequence(host, args...); err != nil {
		t.Fatalf("failed attempts consumed the inputs: %v", err)
	}
}

func TestPreparedInteriorRequiresWholeBlocks(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><section><p>AB</p></section></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	host := interiorChildren(t, p, d.Residual().Root)[0]
	args := interiorChildren(t, p, host.Root())
	f, err := NewFitter(p, s, host.Root())
	if err != nil {
		t.Fatal(err)
	}
	// Fit only A. Both remainders still refer to the original source boxes.
	choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Height: 10}, neutralFitter{})
	if err != nil || len(choices) != 1 || !choices[0].Progress() || choices[0].Complete() {
		t.Fatalf("expected a single partial fit: %v, %v", choices, err)
	}
	from := choices[0].Continuation()
	childFrom, err := p.BlockChild(host.Root(), from, args[0].Root())
	if err != nil || !childFrom.Valid() {
		t.Fatalf("expected the paragraph block's remainder: %v", err)
	}
	hostRest := interiorInput(t, p, host.Root(), from)
	childRest := interiorInput(t, p, args[0].Root(), childFrom)
	checkInteriorFailure(t, hostRest, args, -1, ErrInvalidPreparation)
	checkInteriorFailure(t, host, []PreparedInput{childRest}, 0, ErrInvalidPreparation)
	done, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Height: 10, Continuation: from}, neutralFitter{})
	if err != nil || len(done) != 1 || !done[0].Complete() {
		t.Fatalf("expected the remaining B to fit: %v, %v", done, err)
	}
	exhausted := interiorInput(t, p, host.Root(), done[0].Continuation())
	checkInteriorFailure(t, exhausted, args, -1, ErrInvalidPreparation)
	if _, err := BindSequence(host, args...); err != nil {
		t.Fatalf("whole singleton sequence: %v", err)
	}
}

func TestPreparedInteriorEmptyParagraphIsRequired(t *testing.T) {
	d := loaded(t, `<body><article><div>AB</div><div></div></article></body>`, LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	host := interiorChildren(t, p, d.Residual().Root)[0]
	args := interiorChildren(t, p, host.Root())
	checkInteriorFailure(t, host, args[:1], 1, ErrInvalidPreparation)
	if bound, err := BindSequence(host, args...); err != nil || len(bound.children) != 2 {
		t.Fatalf("expected both authored paragraph owners: %v", err)
	}
}

func TestPreparedInteriorHostScope(t *testing.T) {
	d := loaded(t, `<body><main><section><p>A</p></section></main>
		<aside style="flow-into:notes"><p>B</p></aside></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	body := interiorInput(t, p, d.Residual().Root, FitContinuation{})
	outer := interiorChildren(t, p, body.Root())[0]
	nested := interiorChildren(t, p, outer.Root())[0]
	named := interiorInput(t, p, d.Branches("notes")[0].Root, FitContinuation{})
	checkInteriorFailure(t, PreparedInput{}, nil, -1, ErrInvalidPreparation)
	checkInteriorFailure(t, generatedInput(t), nil, -1, ErrInvalidPreparation)
	for _, host := range []PreparedInput{body, named} {
		checkInteriorFailure(t, host, interiorChildren(t, p, host.Root()), -1, layout.ErrUnsupportedCapability)
	}
	checkInteriorFailure(t, outer, []PreparedInput{nested}, 0, layout.ErrUnsupportedCapability)
	in := bindTestInterior(t, p, nested)
	if f, err := NewFitterWithInteriors(p, s, outer.Root(), in); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("document bindings require the residual root", err)
	}
	f := wrappedFitter(t, p, s, in)
	all := selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})
	if !all[0].Complete() || len(all[0].Fragment().Paragraphs()) != 1 || all[0].Fragment().Paragraphs()[0].Owner != p.Groups()[0].Owner {
		t.Fatal("nested sequence lost its authored paragraph")
	}
}

func TestPreparedInteriorSourceParent(t *testing.T) {
	// Splitting an inline element around a block can leave the block as
	// a direct layout child while its source parent is still the span.
	for _, tc := range []struct {
		name, markup string
		at           int
	}{
		{"host", "<span><section><p>A</p></section></span>", -1},
		{"paragraph", "<section><span><p>A</p></span></section>", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, "<body>"+tc.markup+"</body>", LoadOptions{})
			p, _ := prepared(t, d, &mockPreparer{})
			hosts := interiorChildren(t, p, d.Residual().Root)
			if len(hosts) != 1 || hosts[0].Root().node().Box != layout.BoxBlock {
				t.Fatal("expected a single block under the main root")
			}
			args := interiorChildren(t, p, hosts[0].Root())
			if len(args) != 1 || args[0].Root() != p.Groups()[0].Owner {
				t.Fatal("expected a single paragraph block under the section")
			}
			checkInteriorFailure(t, hosts[0], args, tc.at, layout.ErrUnsupportedCapability)
		})
	}
}

func TestPreparedInteriorUnsupportedChildren(t *testing.T) {
	fixed, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	custom := LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		return fixed, src.Name == "div", nil
	}}
	warning := structuredWarning(t)
	structured := LoadOptions{ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
		return warning, src.Name == "section", nil
	}}
	for _, tc := range []struct {
		name, body string
		opts       LoadOptions
		at         int
	}{
		{"direct text", "Text", LoadOptions{}, 0},
		{"mixed anonymous block", "<p>A</p>Text<p>B</p>", LoadOptions{}, 1},
		{"list marker", `<div style="display:list-item;list-style:disc">Item</div>`, LoadOptions{}, 0},
		{"custom leaf", "<div></div>", custom, 0},
		{"generated owners", "", structured, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, "<body><section>"+tc.body+"</section></body>", tc.opts)
			p, _ := prepared(t, d, &mockPreparer{})
			host := interiorChildren(t, p, d.Residual().Root)[0]
			args := interiorChildren(t, p, host.Root())
			checkInteriorFailure(t, host, args, tc.at, layout.ErrUnsupportedCapability)
		})
	}
}
