package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func arrangementKey(t *testing.T) layout.Capability {
	t.Helper()
	key, err := layout.NewCapability("columns")
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func bindTestArrangement(t *testing.T, host PreparedInput, key layout.Capability) PreparedInterior {
	t.Helper()
	args := interiorChildren(t, host.Prepared(), host.Root())
	in, err := BindArrangement(host, key, args...)
	if err != nil || !in.Valid() || in.arrangement == nil {
		t.Fatalf("expected a bound arrangement: %v", err)
	}
	return in
}

func TestArrangementBinding(t *testing.T) {
	// Indentation, a hidden child and a routed note take no ordinal.
	// Keep the empty paragraph and the complete subtree of each argument.
	d := loaded(t, `<body><p>Before</p><article style="padding:5px;border:1px solid red">
		<div><p>Save <strong>the original</strong>.</p><p>Check it.</p></div>
		<div style="display:none">Hidden</div>
		<aside style="flow-into:notes">Note</aside>
		<p></p>
		<section><div><p>Verify the copy.</p></div></section>
	</article><p>After</p></body>`, LoadOptions{SourceName: "columns.html"})
	m := &mockPreparer{}
	p, s := prepared(t, d, m)
	root := d.Residual().Root
	before := cloneTrialTree(root.node())
	host := interiorChildren(t, p, root)[1]
	children := interiorChildren(t, p, host.Root())
	if len(children) != 3 || len(d.Branches("notes")) != 1 {
		t.Fatal("expected three participating blocks and a separate note")
	}
	groups := d.Groups(d.Residual().Tree)
	empty, ok := p.Input(groups[3].Group)
	if !ok || empty.Text != "" || empty.Owner != children[1].Root() {
		t.Fatal("second block must own the empty paragraph")
	}
	key := arrangementKey(t)
	roots := []Box{children[0].Root(), children[1].Root(), children[2].Root()}
	refs := []layout.BoxSourceRef{roots[0].SourceIdentity(), roots[1].SourceIdentity(), roots[2].SourceIdentity()}
	got, err := BindArrangement(host, key, children[0], children[2])
	checkInteriorError(t, host, got, err, 1, ErrInvalidPreparation)

	// A bare declaration must remain possible after releasing every handle.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	in, err := BindArrangement(host, key, children...)
	if err != nil || !in.Valid() || in.host != host.Root() || in.preparation != p.ID() ||
		in.arrangement == nil || in.children != nil || in.keeps != nil || in.prefix != (Box{}) {
		t.Fatalf("expected an arrangement at the original host: %v", err)
	}
	clear(children)
	a := in.arrangement
	clear(a.block.Children())
	if a.block.Capability() != key || a.block.Fixed().Valid() || !slices.Equal(a.block.Children(), refs) ||
		!slices.EqualFunc(a.children, roots, func(c arrangementChild, root Box) bool {
			return c.root == root && c.sequence == nil
		}) || !reflect.DeepEqual(root.node(), before) {
		t.Fatal("lost the original ordered subtrees or changed the source")
	}
	if m.preflights != 1 || len(m.calls) != len(p.Groups()) || len(m.released) != len(m.calls) {
		t.Fatal("binding performed preparation work or retained a handle")
	}
}

func TestArrangementBindingCoverage(t *testing.T) {
	const panel = `<div><div><p>Same</p></div><div><p>Same</p></div></div>`
	const markup = `<body>` + panel + panel + `<aside style="flow-into:notes"><p>Note</p></aside></body>`
	d := loaded(t, markup, LoadOptions{SourceName: "columns.html"})
	p, _ := prepared(t, d, &mockPreparer{})
	body := interiorInput(t, p, d.Residual().Root, FitContinuation{})
	hosts := interiorChildren(t, p, body.Root())
	host := hosts[0]
	args := interiorChildren(t, p, host.Root())
	left, right := args[0], args[1]
	nested := interiorChildren(t, p, right.Root())[0]
	sibling := interiorChildren(t, p, hosts[1].Root())[1]
	note := interiorInput(t, p, d.Branches("notes")[0].Root, FitContinuation{})
	other, _ := prepared(t, d, &mockPreparer{})
	reprepared := interiorInput(t, other, right.Root(), FitContinuation{})
	reloaded, _ := prepared(t, loaded(t, markup, LoadOptions{}), &mockPreparer{})
	foreignHost := interiorChildren(t, reloaded, reloaded.Document().Residual().Root)[0]
	foreign := interiorChildren(t, reloaded, foreignHost.Root())[1]
	key := arrangementKey(t)
	for _, tc := range []struct {
		name string
		list []PreparedInput
		at   int
	}{
		{"empty", nil, 0},
		{"missing first", []PreparedInput{right}, 0},
		{"missing last", []PreparedInput{left}, 1},
		{"extra", []PreparedInput{left, right, left}, 2},
		{"duplicate", []PreparedInput{left, left}, 1},
		{"reversed", []PreparedInput{right, left}, 0},
		{"zero", []PreparedInput{left, {}}, 1},
		{"descendant", []PreparedInput{left, nested}, 1},
		{"sibling", []PreparedInput{left, sibling}, 1},
		{"same tree different preparation", []PreparedInput{left, reprepared}, 1},
		{"same markup different document", []PreparedInput{left, foreign}, 1},
		{"routed", []PreparedInput{left, note}, 1},
		{"generated", []PreparedInput{left, generatedInput(t)}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BindArrangement(host, key, tc.list...)
			checkInteriorError(t, host, got, err, tc.at, ErrInvalidPreparation)
		})
	}
	for _, h := range []PreparedInput{{}, generatedInput(t)} {
		got, err := BindArrangement(h, key, args...)
		checkInteriorError(t, h, got, err, -1, ErrInvalidPreparation)
	}
	for _, h := range []PreparedInput{body, note} {
		got, err := BindArrangement(h, key, interiorChildren(t, p, h.Root())...)
		checkInteriorError(t, h, got, err, -1, layout.ErrUnsupportedCapability)
	}
	bindTestArrangement(t, left, key)
	got, err := BindArrangement(host, layout.Capability{}, args...)
	checkInteriorError(t, host, got, err, -1, layout.ErrInvalidCapability)
	// Admitting the divs here must not widen the paragraph sequence profile.
	checkInteriorFailure(t, host, args, 0, layout.ErrUnsupportedCapability)
	bindTestArrangement(t, host, key)
}

func TestArrangementBindingWholeInputs(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><article><div><p>AB</p></div><div><p>C</p></div></article></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	host := interiorChildren(t, p, d.Residual().Root)[0]
	args := interiorChildren(t, p, host.Root())
	key := arrangementKey(t)
	f, err := NewFitter(p, s, host.Root())
	if err != nil {
		t.Fatal(err)
	}
	// The first child has consumed A. The second still has all its text,
	// but its projected checkpoint also belongs to this particular program.
	choices := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 10}, neutralFitter{})
	if len(choices) != 1 || !choices[0].Progress() || choices[0].Complete() {
		t.Fatal("expected just A to fit")
	}
	from := choices[0].Continuation()
	rest := interiorInput(t, p, host.Root(), from)
	got, err := BindArrangement(rest, key, args...)
	checkInteriorError(t, rest, got, err, -1, ErrInvalidPreparation)
	for i, arg := range args {
		child, err := p.BlockChild(host.Root(), from, arg.Root())
		if err != nil || !child.Valid() {
			t.Fatalf("project child %d: %v", i, err)
		}
		list := slices.Clone(args)
		list[i] = interiorInput(t, p, arg.Root(), child)
		got, err := BindArrangement(host, key, list...)
		checkInteriorError(t, host, got, err, i, ErrInvalidPreparation)
	}
	bindTestArrangement(t, host, key)
}

func TestArrangementBindingProfile(t *testing.T) {
	fixed, err := layout.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	custom := LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
		return fixed, src.Name == "section", nil
	}}
	warning := structuredWarning(t)
	structured := LoadOptions{ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
		return warning, src.Name == "section", nil
	}}
	key := arrangementKey(t)
	for _, tc := range []struct {
		name, body string
		opts       LoadOptions
		at         int
	}{
		{"direct text", "Text", LoadOptions{}, 0},
		{"mixed text", "<p>A</p>Text<p>B</p>", LoadOptions{}, 1},
		{"nested mixed text", "<p>A</p><div>Text<p>B</p></div>", LoadOptions{}, 1},
		{"different source parent", "<span><div><p>A</p></div></span>", LoadOptions{}, 0},
		{"visible marker", `<div><div style="display:list-item;list-style:disc">A</div></div>`, LoadOptions{}, 0},
		{"inline atomic", `<p>A</p><div><p><span style="display:inline-block">B</span></p></div>`, LoadOptions{}, 1},
		{"atomic anchor coverage", `<p>A</p><div><p><a href="#n" data-flow-anchor><span style="display:inline-block">B</span></a></p></div>`, LoadOptions{}, 1},
		{"fixed custom leaf", "<div><section></section></div>", custom, 0},
		{"generated subtree", "<p>A</p><div><section></section></div>", structured, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, "<body><article>"+tc.body+"</article></body>", tc.opts)
			p, _ := prepared(t, d, &mockPreparer{})
			host := interiorChildren(t, p, d.Residual().Root)[0]
			got, err := BindArrangement(host, key, interiorChildren(t, p, host.Root())...)
			checkInteriorError(t, host, got, err, tc.at, layout.ErrUnsupportedCapability)
		})
	}

	// All body paragraphs would qualify in isolation. Binding the whole
	// host must still preserve the prepared heading and its required keep.
	d := loaded(t, prefixWarning, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	host := interiorChildren(t, p, d.Residual().Root)[1]
	got, err := BindArrangement(host, key, interiorChildren(t, p, host.Root())...)
	checkInteriorError(t, host, got, err, -1, layout.ErrUnsupportedCapability)
	var detail *PreparationError
	if !errors.As(err, &detail) || detail.Generated.Name == "" {
		t.Fatal("lost the prefix origin", err)
	}
	sequence := bindTestPrefix(t, p, host, layout.ParagraphKeep{Start: 0, End: 2})
	bad := sequence
	bad.children = slices.Clone(sequence.children)
	bad.children[0] = bad.children[1]
	err = rejectInteriorBatch(t, p, s, host.Root(), ErrInvalidPreparation, bad)
	var child *InteriorChildError
	if !errors.As(err, &child) || child.Ordinal != 1 {
		t.Fatal("first authored paragraph must follow the heading in diagnostics", err)
	}
	if _, err := NewFitterWithInteriors(p, s, d.Residual().Root, sequence); err != nil {
		t.Fatal("lost the original prefixed sequence", err)
	}
}

func TestArrangementBindingBatch(t *testing.T) {
	const panel = `<article><p>A</p><p>B</p></article>`
	d := loaded(t, "<body>"+panel+panel+"<section><p>C</p></section></body>", LoadOptions{SourceName: "siblings.html"})
	m := &mockPreparer{}
	p, s := prepared(t, d, m)
	root := d.Residual().Root
	hosts := interiorChildren(t, p, root)
	a := bindTestArrangement(t, hosts[0], arrangementKey(t))
	b := bindTestArrangement(t, hosts[1], arrangementKey(t))
	sequence := bindTestInterior(t, p, hosts[2])
	before := cloneTrialTree(root.node())

	// Equal-looking hosts and equal capability names are independent.
	for _, order := range [][]PreparedInterior{{a, b, sequence}, {sequence, b, a}} {
		bindings, err := p.interiorBindings(root, order)
		if err != nil || len(bindings) != len(order) {
			t.Fatalf("lost or substituted an interior: %v", err)
		}
		for i, in := range order {
			b := bindings[i]
			if b.path.box != in.host || b.host != in.host || b.arrangement != in.arrangement || !slices.Equal(b.children, in.children) {
				t.Fatalf("interior %d lost its host, arrangement or children", i)
			}
		}
		f, err := NewFitterWithInteriors(p, s, root, order...)
		if err != nil || len(f.groups) != 1 || len(f.id.bound.arrangements) != 2 {
			t.Fatalf("expected the sequence and both arrangements in one program: %v", err)
		}
	}

	sameKey := bindTestArrangement(t, hosts[1], a.arrangement.block.Capability())
	sameHost := bindTestInterior(t, p, hosts[0])
	// Probe the batch check with internal copies that public construction
	// cannot issue. One claims a sibling's second subtree, one mixes forms.
	claim := b
	changed := *b.arrangement
	changed.children = slices.Clone(changed.children)
	changed.children[1] = a.arrangement.children[1]
	claim.arrangement = &changed
	mixed := sameHost
	mixed.arrangement = a.arrangement
	if mixed.Valid() {
		t.Fatal("mixed sequence and arrangement reported valid")
	}
	rejectInteriorBatch(t, p, s, a.host, ErrInvalidPreparation, mixed)
	for _, order := range [][]PreparedInterior{{a, sameHost}, {sameHost, a}, {a, a}} {
		rejectInteriorBatch(t, p, s, a.host, ErrInvalidPreparation, order...)
	}
	for _, order := range [][]PreparedInterior{{a, sameKey}, {sameKey, a}} {
		err := rejectInteriorBatch(t, p, s, order[1].host, layout.ErrInvalidCapability, order...)
		var key *layout.ExtensionError
		if !errors.As(err, &key) || key.Capability != a.arrangement.block.Capability() {
			t.Fatalf("lost the duplicate capability: %v", err)
		}
	}
	for _, order := range [][]PreparedInterior{{a, claim}, {claim, a}} {
		err := rejectInteriorBatch(t, p, s, b.host, ErrInvalidPreparation, order...)
		var child *InteriorChildError
		if !errors.As(err, &child) || child.Ordinal != 1 {
			t.Fatalf("expected a conflict at the second subtree: %v", err)
		}
	}
	other, _ := prepared(t, d, &mockPreparer{})
	foreign := bindTestArrangement(t, interiorChildren(t, other, root)[1], arrangementKey(t))
	rejectInteriorBatch(t, p, s, b.host, ErrInvalidPreparation, a, foreign)
	if !reflect.DeepEqual(root.node(), before) || m.preflights != 1 || len(m.calls) != 5 || len(m.released) != 0 {
		t.Fatal("a batch changed the source or preparation")
	}
	// The same capability and the original ordinary sequence still work.
	if bindings, err := p.interiorBindings(root, []PreparedInterior{b, sequence, a}); err != nil || len(bindings) != 3 {
		t.Fatalf("failed batch reserved a capability: %v", err)
	}
	f, err := NewFitterWithInteriors(p, s, root, sequence, sameHost)
	if err != nil {
		t.Fatal(err)
	}
	all := selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})
	if len(all) != 1 || !all[0].Complete() || len(all[0].Fragment().Paragraphs()) != 5 {
		t.Fatal("lost original paragraphs after a rejected batch")
	}
}

func rejectInteriorBatch(t *testing.T, p *PreparedSnapshot, s *PreparationSession, host Box, cause error, bindings ...PreparedInterior) error {
	t.Helper()
	root := p.Document().Residual().Root
	f, err := NewFitterWithInteriors(p, s, root, bindings...)
	info, _ := host.Info()
	var detail *PreparationError
	if f != nil || !errors.Is(err, cause) || !errors.As(err, &detail) || detail.Stage != StageFitting ||
		detail.Owner != host || detail.Source != info.Source {
		t.Fatalf("expected no fitter and %v at %s, got %v", cause, info.Source.Path, err)
	}
	return err
}

func TestArrangementBindingLoadTimeCapability(t *testing.T) {
	decl := warningDeclaration(t)
	d := loaded(t, `<body><section></section><article><p>A</p></article></body>`, LoadOptions{
		ResolveContainer: func(src SourceInfo) (ContainerDeclaration, bool, error) {
			return decl, src.Name == "section", nil
		},
	})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	hosts := interiorChildren(t, p, root)
	conflict := bindTestArrangement(t, hosts[1], decl.block.Capability())
	rejectInteriorBatch(t, p, s, hosts[1].Root(), layout.ErrInvalidCapability, conflict)
	key, err := layout.NewCapability(decl.block.Capability().Name())
	if err != nil {
		t.Fatal(err)
	}
	distinct := bindTestArrangement(t, hosts[1], key)
	if _, err := p.interiorBindings(root, []PreparedInterior{distinct}); err != nil {
		t.Fatal("same name with a distinct key", err)
	}
	if hosts[0].Root().node().Custom != decl.block {
		t.Fatal("batch replaced the load-time declaration")
	}
}
