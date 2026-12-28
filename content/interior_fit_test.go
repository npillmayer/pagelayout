package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Each byte takes ten pixels of height with neutralFitter. The opening and
// closing edges of the section each add three pixels.
func interiorFitSource(p3 string) string {
	return `<body style="margin:0;hyphens:none"><p>A</p>
	<section style="padding:2px;border:1px solid #bc812c;background-color:#fff1cf">
		<p>1</p><p>2<strong>3</strong></p><p>` + p3 + `</p>
	</section><p>B</p></body>`
}

func bindTestInterior(t *testing.T, p *PreparedSnapshot, host PreparedInput) PreparedInterior {
	t.Helper()
	in, err := BindSequence(host, interiorChildren(t, p, host.Root())...)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestInteriorFitterPrivateTree(t *testing.T) {
	d := loaded(t, `<body><p>A</p><section><p>1</p></section><p>M</p><section><p>2</p></section><p>B</p></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	original := root.node()
	before := cloneTrialTree(original)
	children := interiorChildren(t, p, root)
	first := bindTestInterior(t, p, children[1])
	second := bindTestInterior(t, p, children[3])
	bindings := []PreparedInterior{second, first}
	bound, err := p.interiorRoot(root, bindings)
	if err != nil {
		t.Fatal(err)
	}
	tree := bound.root
	if tree == original || &tree.Children[0] == &original.Children[0] ||
		tree.Style != original.Style || !reflect.DeepEqual(tree, before) {
		t.Fatal("expected a private main root with the original structure and style")
	}
	for _, i := range []int{0, 2, 4} {
		if tree.Children[i] != original.Children[i] {
			t.Fatalf("unbound sibling %d was replaced", i)
		}
	}
	for _, in := range bindings {
		i := slices.Index(original.Children, in.host.node())
		if i < 0 {
			t.Fatal("original section is missing from the source tree")
		}
		host, source := tree.Children[i], original.Children[i]
		if host == source || host.Style != source.Style || &host.Children[0] == &source.Children[0] ||
			&host.Children[0] == &in.children[0] || !slices.Equal(host.Children, in.children) {
			t.Fatalf("host %d lost its private child list or shared paragraph roots", i)
		}
	}
	f, err := NewFitterWithInteriors(p, s, root, bindings...)
	if err != nil {
		t.Fatal(err)
	}
	clear(bindings)
	all := selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})
	groups := d.Groups(d.Residual().Tree)
	parts := all[0].Fragment().Paragraphs()
	if !all[0].Complete() || len(parts) != len(groups) {
		t.Fatal("incomplete main flow")
	}
	for i, g := range groups {
		if parts[i].Group != g.Group || parts[i].Owner != g.Owner {
			t.Fatalf("paragraph %d changed identity or order", i)
		}
	}
	if !reflect.DeepEqual(original, before) || original.Children[1] != first.host.node() || original.Children[3] != second.host.node() {
		t.Fatal("constructing or using the fitter changed the published tree")
	}
}

func TestInteriorFitterUsesAcceptedChildren(t *testing.T) {
	d := loaded(t, interiorFitSource("4"), LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	in := bindTestInterior(t, p, interiorChildren(t, p, root)[1])

	// A valid binding and ordinary HTML must look identical. Break only the
	// private copy of P2 so a CSS snapshot of the original tree would pass.
	probe := in
	probe.children = slices.Clone(in.children)
	p2 := *in.children[1]
	probe.children[1] = &p2
	p2.Children = nil
	f, err := NewFitterWithInteriors(p, s, root, probe)
	var fitErr *layout.FitError
	if f != nil || !errors.Is(err, layout.ErrInvalidFit) || !errors.As(err, &fitErr) || fitErr.Box != p2.BoxID {
		t.Fatalf("CSS fitter did not reject the empty owner at P2: %v", err)
	}

	// With keeps, the checked CSS host copy must already see the damaged
	// list. A copy made from the source children would miss this failure.
	kept := probe
	kept.keeps = []layout.ParagraphKeep{{Start: 0, End: 2}}
	f, err = NewFitterWithInteriors(p, s, root, kept)
	var detail *PreparationError
	if f != nil || !errors.Is(err, layout.ErrInvalidFit) || !errors.As(err, &fitErr) || fitErr.Box != in.host.id ||
		!errors.As(err, &detail) || detail.Stage != StageFitting || detail.Owner != in.host {
		t.Fatalf("expected the damaged sequence at the keep host: %v", err)
	}

	// A real group under the wrong owner must fail the preparation check
	// before CSS sees a duplicate group.
	p2.Children = in.children[0].Children
	if f, err := NewFitterWithInteriors(p, s, root, probe); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatalf("accepted P1's group under P2: %v", err)
	}
	bound, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, fitter := range []*Fitter{bound, ordinary} {
		all := selectedFit(t, p, s, fitter, FitRequest{Width: 100, Complete: true}, neutralFitter{})
		if !all[0].Complete() || len(all[0].Fragment().Paragraphs()) != 5 {
			t.Fatal("failed construction damaged the original paragraphs")
		}
	}
}

func TestInteriorFitterQualification(t *testing.T) {
	d := loaded(t, `<body><section><p>AB</p></section><aside style="flow-into:notes">Note</aside></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	other, otherSession := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	in := bindTestInterior(t, p, interiorChildren(t, p, root)[0])
	group := p.Groups()[0]
	// Changing just the host leaves the original child list under the wrong owner.
	unreachable := in
	unreachable.host = group.Owner
	reject := func(p *PreparedSnapshot, s *PreparationSession, root Box, want error, bindings ...PreparedInterior) {
		t.Helper()
		f, err := NewFitterWithInteriors(p, s, root, bindings...)
		var detail *PreparationError
		if f != nil || !errors.Is(err, want) || !errors.As(err, &detail) {
			t.Fatalf("expected no fitter and %v, got %v, %v", want, f, err)
		}
	}
	reject(p, s, root, ErrInvalidPreparation)
	reject(p, s, root, ErrInvalidPreparation, PreparedInterior{})
	reject(p, s, root, ErrInvalidPreparation, in, in)
	reject(p, s, root, ErrInvalidPreparation, in, unreachable)
	reject(p, s, in.host, ErrInvalidPreparation, in)
	reject(p, s, d.Branches("notes")[0].Root, ErrInvalidPreparation, in)
	reject(other, otherSession, root, ErrInvalidPreparation, in)
	reject(p, otherSession, root, ErrInvalidPreparation, in)
	if err := s.WithGroup(p, group.Group, group.Owner, func(GroupHandle) error {
		reject(p, s, root, ErrSessionBusy, in)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reject(p, s, root, ErrClosedSession, in)
}

func TestInteriorFitterContinuation(t *testing.T) {
	d := loaded(t, interiorFitSource("4"), LoadOptions{})
	backend := &mockPreparer{}
	p, s := prepared(t, d, backend)
	root := d.Residual().Root
	groups := d.Groups(d.Residual().Tree)
	in := bindTestInterior(t, p, interiorChildren(t, p, root)[1])
	ordinary, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil || bound.Root() != root || backend.preflights != 1 || len(backend.calls) != len(groups) {
		t.Fatalf("expected one preparation of the original main flow: %v", err)
	}

	// With the opening edge, the frame holds A, P1 and the first byte of P2.
	req := FitRequest{Width: 100, Height: 33}
	fit := func(f *Fitter, req FitRequest) []FitAlternative {
		t.Helper()
		return selectedFit(t, p, s, f, req, neutralFitter{})
	}
	control := fit(ordinary, req)
	trial := fit(bound, req)
	if len(trial) < 2 {
		t.Fatal("expected alternative breaks before and inside P2")
	}
	first := trial[0]
	inside := first.End().Logical()
	if first.Complete() || !inside.IsText() || inside.Info().Group != groups[2].Group || inside.Info().Offset != 1 {
		t.Fatalf("expected a break inside P2, got %+v", inside.Info())
	}
	if _, err := bound.BoundaryAt(inside); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatalf("a processed byte offset became a structural stop: %v", err)
	}
	from := first.Continuation()
	if !bound.Owns(from) || ordinary.Owns(from) || bound.Owns(control[0].Continuation()) {
		t.Fatal("ordinary and bound programs shared continuation authority")
	}
	resume := FitRequest{Width: 100, Height: 33, Continuation: from}
	if got, err := Fit(t.Context(), p, s, ordinary, resume, neutralFitter{}); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatalf("ordinary fitter accepted the bound continuation: %v", err)
	}
	rebound, err := NewFitterFrom(p, s, from)
	if err != nil || !rebound.Owns(from) {
		t.Fatalf("lost the original program on rebinding: %v", err)
	}
	rest := fit(rebound, resume)
	checkInteriorChoices(t, rest, fit(bound, resume))
	last := rest[0]
	if !last.Complete() {
		t.Fatal("P2 suffix, P3 and B should complete the document")
	}
	checkInteriorSplit(t, in.host, groups, first.Fragment(), last.Fragment())

	// A structural position from the ordinary program still identifies the
	// same source cut. Ask the bound program for its own stop at that cut.
	before, err := ordinary.Boundary(groups[2].Owner, layout.BoundaryBefore)
	if err != nil {
		t.Fatal(err)
	}
	stopReq := FitRequest{Width: 100, Height: 100, Stop: before}
	edge := fit(ordinary, stopReq)[0].End().Logical()
	stopReq.Stop, err = bound.BoundaryAt(edge)
	if err != nil {
		t.Fatal(err)
	}
	stopped := fit(bound, stopReq)[0]
	if !stopped.StopReached() || len(stopped.Fragment().Paragraphs()) != 2 || stopped.End().Logical() != edge {
		t.Fatal("source stop before P2 moved")
	}
	checkInteriorChoices(t, control, trial)
	checkInteriorChoices(t, trial, fit(bound, req))
}

func checkInteriorSplit(t *testing.T, host Box, groups []GroupInfo, first, last *FitFragment) {
	t.Helper()
	for _, part := range []struct {
		fragment    *FitFragment
		groups      []GroupInfo
		text        []string
		first, last bool
	}{
		{first, groups[:3], []string{"A", "1", "2"}, true, false},
		{last, groups[2:], []string{"3", "4", "B"}, false, true},
	} {
		var hosts int
		for _, box := range part.fragment.Containers() {
			if box.Box == host {
				hosts++
				if box.First != part.first || box.Last != part.last {
					t.Fatal("repeated or missing section edge")
				}
			}
		}
		paragraphs := part.fragment.Paragraphs()
		if hosts != 1 || len(paragraphs) != len(part.groups) || len(paragraphs) != len(part.text) {
			t.Fatalf("expected one section and %d paragraphs, got %d and %d", len(part.groups), hosts, len(paragraphs))
		}
		for i, para := range paragraphs {
			want := part.groups[i]
			if para.Group != want.Group || para.Owner != want.Owner || string(para.Output.(*neutralFitPayload).text) != part.text[i] {
				t.Fatalf("wrong paragraph at %d in %q", i, part.text)
			}
		}
	}
	prefix, suffix := first.Paragraphs()[2], last.Paragraphs()[0]
	if prefix.Complete || !suffix.Complete || prefix.To != suffix.From || suffix.From.Offset != 1 || suffix.To.Offset != 2 {
		t.Fatal("lost the exact P2 continuation")
	}
}

// Each trial issues fresh occurrence IDs. Compare the ordered break choices
// and section geometry, leaving continuation ownership to the fitter.
func checkInteriorChoices(t *testing.T, want, got []FitAlternative) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d alternatives, want %d", len(got), len(want))
	}
	for i, a := range got {
		b := want[i]
		if a.End().Logical() != b.End().Logical() || a.Progress() != b.Progress() || a.Complete() != b.Complete() ||
			!reflect.DeepEqual(a.Fragment().Containers(), b.Fragment().Containers()) {
			t.Fatalf("alternative %d changed at %+v", i, b.End().Info())
		}
	}
}
