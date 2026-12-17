package content

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestFinishedBoxDetachesSourceAndNativeOutput(t *testing.T) {
	doc := loaded(t, `<body style="hyphens:none"><p style="padding:2px;border:1px solid red">AB</p></body>`, LoadOptions{})
	prepared, session := prepared(t, doc, &mockPreparer{})
	root := doc.Residual().Root
	fitter, err := NewFitter(prepared, session, root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := Fit(t.Context(), prepared, session, fitter, FitRequest{Width: 100, Complete: true}, neutralFitter{})
	if err != nil || len(choices) == 0 {
		t.Fatal(choices, err)
	}
	var native *FitFragment
	var box layout.Box
	for _, a := range choices {
		if a.Complete() {
			native = a.Fragment()
			box, err = a.Box()
			break
		}
	}
	if err != nil || !box.Valid() {
		t.Fatal(box, err)
	}
	fragment, err := BoxFragment(box)
	if err != nil || fragment == nil {
		t.Fatal(fragment, err)
	}
	check := func(b Box) {
		t.Helper()
		if !b.Valid() || b.node() != nil || b.owner == root.owner || b.owner.retained == nil {
			t.Fatal("source tree retained", b)
		}
		s := b.owner
		if len(s.sources)+len(s.texts)+len(s.paint)+len(s.channels)+len(s.branches)+len(s.events) != 0 {
			t.Fatal("source document retained")
		}
		for _, tree := range s.trees {
			if tree.root != nil || tree.nodes != nil || tree.contexts != nil || tree.groups != nil || tree.provenance != nil || tree.markers != nil {
				t.Fatal("tree retained")
			}
		}
		original := Box{root.owner, b.tree, b.id}
		a, _ := original.Info()
		c, _ := b.Info()
		if !reflect.DeepEqual(a, c) || original.SourceIdentity() != b.SourceIdentity() {
			t.Fatal("source facts changed", a, c)
		}
		if prepared.Covers(b) {
			t.Fatal("inspection handle can resume")
		}
	}
	check(fragment.Root())
	for b := range fragment.Geometry() {
		check(b)
	}
	for _, p := range fragment.Paragraphs() {
		check(p.Group)
		check(p.Owner)
	}
	var visit func(SelectedBox)
	visit = func(b SelectedBox) {
		check(b.Box())
		for _, child := range b.Children() {
			visit(child)
		}
	}
	visit(fragment.SelectedRoot())
	sentinel := errors.New("detach failed")
	output := native.paragraphs[0].Output
	for _, faulty := range []retainerFailure{{cause: sentinel}, {}} {
		native.paragraphs[0].Output = faulty
		bad, err := (FitAlternative{progress: true, fragment: native}).Box()
		want := sentinel
		if faulty.cause == nil {
			want = ErrPreparationProtocol
		}
		if bad.Valid() || !errors.Is(err, want) {
			t.Fatal("failed retainer published output", bad, err)
		}
	}
	native.paragraphs[0].Output = output
	// Adapter snapshots are independent of even native producer-side storage.
	for _, p := range native.paragraphs {
		p.Output.(*neutralFitPayload).text[0] = '!'
	}
	clear(native.geometry)
	fragment.root = Box{}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	again, _ := BoxFragment(box)
	if !again.Root().Valid() || len(again.Geometry()) == 0 || string(again.Paragraphs()[0].Output.(*neutralFitPayload).text) != "AB" {
		t.Fatal("mutable native output escaped")
	}
	if err := ValidateBox(box); err != nil {
		t.Fatal(err)
	}
}

type badImageClone struct{}

func (*badImageClone) Clone() layout.FitPayload { return nil }

type retainerFailure struct{ cause error }

func (p retainerFailure) Clone() layout.FitPayload { return p }
func (p retainerFailure) RetainBoxOutput(func(Box) Box) (layout.FitPayload, error) {
	return &badImageClone{}, p.cause
}

func TestImageBoxOwnershipAndLogicalCoverage(t *testing.T) {
	payload := &neutralFitPayload{text: []byte("pixels")}
	box, err := NewImageBox(ImageSpec{Name: "stamp", Width: 0, Height: 0, Output: payload})
	if err != nil {
		t.Fatal(err)
	}
	payload.text[0] = '!'
	info, ok, err := BoxImage(box)
	if err != nil || !ok || !info.Source.Valid() || string(info.Output.(*neutralFitPayload).text) != "pixels" {
		t.Fatal(info, ok, err)
	}
	info.Output.(*neutralFitPayload).text[0] = '?'
	copy, _, _ := BoxImage(box)
	if string(copy.Output.(*neutralFitPayload).text) != "pixels" {
		t.Fatal("mutable inspection")
	}
	assembly, _ := layout.HBox(box, box)
	err = ValidateBox(assembly)
	var coverage *CoverageError
	if !errors.Is(err, ErrOverlappingContent) || !errors.As(err, &coverage) || coverage.Source != info.Source || !reflect.DeepEqual(coverage.Path, []int{1}) {
		t.Fatal("zero-size duplicate", err)
	}
	other, _ := NewImageBox(ImageSpec{Name: "stamp", Output: payload})
	assembly, _ = layout.HBox(box, other)
	if err := ValidateBox(assembly); err != nil {
		t.Fatal("independent generated identities", err)
	}
	for _, spec := range []ImageSpec{{Name: "x"}, {Output: payload}, {Name: "x", Width: -1, Output: payload}, {Name: "x", Height: float32(math.Inf(1)), Output: payload}, {Name: "x", Output: (*neutralFitPayload)(nil)}, {Name: "x", Output: &badImageClone{}}} {
		if b, e := NewImageBox(spec); e == nil || b.Valid() {
			t.Fatal("invalid image admitted", spec)
		}
	}
	unknown, _ := layout.NewRetainedBox(layout.CompositionSpec{}, layout.BoxAttachment{Payload: payload})
	if !errors.Is(ValidateBox(unknown), ErrUnsupportedBox) {
		t.Fatal("unknown attachment admitted")
	}
}

func TestFinishedBoxOwnsNativeGeometry(t *testing.T) {
	input, session := generatedFixture(t)
	box, _ := trialParagraph(t, input, session, 100, 20)
	info, ok := box.Info()
	if !ok {
		t.Fatal("missing paragraph box")
	}
	a, err := box.Attachment()
	if err != nil || len(a.Paragraphs) != 1 {
		t.Fatal(a, err)
	}
	spec := layout.CompositionSpec{Width: info.Width, Height: info.Height}
	// Even an exact copy of the inspection data cannot transfer ownership.
	// The second case changes just the owner's text overflow policy.
	for _, changePolicy := range []bool{false, true} {
		a.Paragraphs[0].AllowTextOverflow = changePolicy
		copy, err := layout.NewRetainedBox(spec, a)
		if err != nil {
			t.Fatal(err)
		}
		parent, err := layout.VBox(copy)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateBox(parent); !errors.Is(err, ErrUnsupportedBox) {
			t.Fatal("accepted copied payload", changePolicy, err)
		}
		if f, err := BoxFragment(copy); f != nil || !errors.Is(err, ErrUnsupportedBox) {
			t.Fatal("exposed mismatched paint data", f, err)
		}
	}
	// A genuine placement may overflow its parent. Finite fit is separate.
	parent, err := layout.Compose(layout.CompositionSpec{Width: 100, Height: 1, Children: []layout.Placement{{Box: box}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBox(parent); err != nil {
		t.Fatal(err)
	}
	if fits, err := layout.BoxFits(parent, 100, 1); err != nil || fits {
		t.Fatal("lost descendant bounds", fits, err)
	}
}

func TestFinishedBoxCoversEmptyAtomicInteriorContainers(t *testing.T) {
	doc := loaded(t, `<body><span style="display:inline-block;width:10px"><p></p></span></body>`, LoadOptions{})
	p, s := prepared(t, doc, &mockPreparer{})
	root := doc.Residual().Root
	var inner Box
	for id, node := range root.owner.trees[root.tree].nodes {
		if node.NodeID != 0 && root.owner.sources[node.NodeID].Name == "p" {
			inner = Box{root.owner, root.tree, id}
			break
		}
	}
	if !inner.Valid() {
		t.Fatal("missing empty interior fixture")
	}
	complete := func(source Box) layout.Box {
		t.Helper()
		f, err := NewFitter(p, s, source)
		if err != nil {
			t.Fatal(err)
		}
		choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Complete: true}, selectedAtomicFitter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range choices {
			if a.Complete() {
				b, err := a.Box()
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
		}
		t.Fatal("no complete result")
		return layout.Box{}
	}
	outer, empty := complete(root), complete(inner)
	fragment, _ := BoxFragment(outer)
	for _, c := range fragment.Containers() {
		if c.Box.SourceIdentity() == inner.SourceIdentity() {
			t.Fatal("fixture must cover a container outside the crossing list")
		}
	}
	composite, err := layout.HBox(outer, empty)
	if err != nil {
		t.Fatal(err)
	}
	err = ValidateBox(composite)
	var coverage *CoverageError
	if !errors.Is(err, ErrOverlappingContent) || !errors.As(err, &coverage) || coverage.Source != inner.SourceIdentity() {
		t.Fatal("duplicate empty interior must identify its container", err)
	}
}
