package content

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestSequenceChildAuthored(t *testing.T) {
	x := newSequenceTrial(t, false)
	plain, err := BindSequenceChild(x.panel, x.raw, nil, interiorChildren(t, x.p, x.raw.Root())...)
	if err != nil {
		t.Fatal(err)
	}
	flat, kept := x.open(t, plain), x.open(t, x.bound)
	ordinary, err := NewFitter(x.p, x.s, x.raw.Root())
	if err != nil {
		t.Fatal(err)
	}
	cuts := func(f *Fitter, req FitRequest) []FitAlternative {
		t.Helper()
		return selectedFit(t, x.p, x.s, f, req, sequenceLines{})
	}
	req := FitRequest{Width: 26, Height: 33}
	all := cuts(flat, req)
	checkInteriorChoices(t, cuts(ordinary, req), all)
	if len(all) != 3 {
		t.Fatal("expected a cut after P1 and each of P2's two lines")
	}
	x.checkPart(t, all[2], 26, 13, true, false, x.order[:1], "1")

	// Without a heading the keep covers P1 and all of P2. The check
	// must survive a resume even though the child list is unchanged.
	before := cuts(kept, FitRequest{Width: 26, Height: 32, IncludeEmpty: true})
	if len(before) != 1 || before[0].Progress() {
		t.Fatal("partial P2 escaped the keep")
	}
	from := before[0].Continuation()
	req.Continuation = from
	resumed := x.open(t, interiorInput(t, x.p, x.raw.Root(), from))
	exact := cuts(resumed, req)
	if len(exact) != 1 || flat.Owns(from) || ordinary.Owns(from) {
		t.Fatal("kept and ordinary programs were confused")
	}
	x.checkPart(t, exact[0], 26, 33, true, false, x.order[:2], "12345")
}

func TestSequenceChildEmptyRange(t *testing.T) {
	d := loaded(t, `<style>body,p{margin:0}</style><body><article id="panel">
		<section id="warning"><p></p><p></p></section><div></div></article></body>`, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, childPrefixFor(t, d, "panel", "warning", "H"))
	panel, raw, _ := sequencePanelInputs(t, p)
	root := raw.Root()
	h, _ := p.Prefix(root)
	body := interiorChildren(t, p, root)
	bound, err := BindSequenceChild(panel, raw, []layout.ParagraphKeep{{Start: 0, End: 2}}, h, body[0], body[1])
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFitterForInput(bound, s)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := NewFitterForInput(raw, s)
	if err != nil {
		t.Fatal(err)
	}
	start := root.owner.logical(root.tree, f.before[root], SourceRef{})
	middle := root.owner.logical(root.tree, f.before[body[1].Root()], SourceRef{})
	end := root.owner.logical(root.tree, f.after[root], SourceRef{})
	a := selectedFit(t, p, s, f, FitRequest{Width: 26, Complete: true}, sequenceLines{})[0]
	if !a.Complete() || a.Fragment().Extent().H != 10 || !a.Fragment().selects(h.Root()) {
		t.Fatal("expected H as the only visible text")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !plain.EmptyRange(p, start, end) || f.EmptyRange(p, start, end) ||
		f.EmptyRange(p, start, middle) || !f.EmptyRange(p, middle, end) {
		t.Fatal("only intervals containing the bound opening require the heading")
	}
}

func TestSequenceChildReservation(t *testing.T) {
	x := newSequenceTrial(t, true)
	other, session := prepared(t, x.p.Document(), &mockPreparer{})
	if f, err := NewFitterForInput(x.bound, session); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("another preparation of the same tree opened W", err)
	}
	if f, err := NewFitterForInput(PreparedInput{}, x.s); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("accepted a zero input", err)
	}
	f := x.open(t, x.bound)
	first := x.split(t, f)
	from := first.Continuation()
	if g, err := x.s.state.newFitter(x.bound, nil); g != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("internal constructor requires a reservation", err)
	}
	if f, err := NewFitterFrom(other, session, from); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("another preparation resumed W", err)
	}
	// The internal entry point uses the reservation already held by the caller.
	// An independent opening of the same input gets its own program and relay.
	err := x.s.withAccess(x.p, func(st *preparationState) error {
		if got, err := NewFitterForInput(x.bound, x.s); got != nil || !errors.Is(err, ErrSessionBusy) {
			t.Fatal("public constructor reentered the reservation", err)
		}
		if got, err := st.newFitter(interiorInput(t, other, x.raw.Root(), FitContinuation{}), nil); got != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("reserved construction accepted a foreign input", err)
		}
		g, err := st.newFitter(x.bound, nil)
		if err != nil || g.relay == f.relay || g.Owns(from) {
			t.Fatal("expected independent programs", err)
		}
		if a, err := st.fit(t.Context(), g, FitRequest{Width: 26, Complete: true, Continuation: from}, sequenceLines{}); a != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("accepted a foreign checkpoint", err)
		}
		all, err := st.fit(t.Context(), g, FitRequest{Width: 26, Complete: true}, sequenceLines{})
		if err != nil || len(all) != 1 {
			t.Fatal("failed to fit during the reservation", err)
		}
		x.checkPart(t, all[0], 26, 56, true, true, x.order, "H123456")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := x.s.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := NewFitterForInput(x.bound, x.s); got != nil || !errors.Is(err, ErrClosedSession) {
		t.Fatal("opened a closed preparation", err)
	}
	if a, err := Fit(t.Context(), x.p, x.s, f, FitRequest{Width: 26, Complete: true, Continuation: from}, sequenceLines{}); a != nil || !errors.Is(err, ErrClosedSession) {
		t.Fatal("fit after closure", err)
	}
	children, err := x.p.Children(x.raw.Root(), from)
	if err != nil || !slices.Equal(children, []ChildInfo{{x.order[2].Owner, 2, true}, {x.order[3].Owner, 3, false}}) {
		t.Fatal("closure invalidated the immutable child view", err)
	}
	x.checkPart(t, first, 26, 33, true, false, x.order[:3], "H123")
	box, err := first.Box()
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := BoxFragment(box)
	if err != nil || frozen == nil || frozen.Root().SourceIdentity() != x.raw.Root().SourceIdentity() ||
		len(frozen.Paragraphs()) != 3 || frozen.Paragraphs()[0].Owner.SourceIdentity() != x.order[0].Owner.SourceIdentity() {
		t.Fatal("detached selection lost the section or heading after closure", err)
	}
}

func TestSequenceChildProgramQualification(t *testing.T) {
	x := newSequenceTrial(t, true)
	// Damage only private copies. A malformed declaration must fail before
	// a program can be published, without changing the original input.
	for _, tc := range []struct {
		name   string
		change func(*childSequence)
		cause  error
	}{
		{"neighbor slot", func(seq *childSequence) { seq.ordinal++ }, ErrInvalidPreparation},
		{"missing H", func(seq *childSequence) { seq.interior.prefix = Box{} }, ErrInvalidPreparation},
		{"wrong owner", func(seq *childSequence) {
			seq.interior.children = slices.Clone(seq.interior.children)
			seq.interior.children[1] = seq.interior.children[0]
		}, ErrInvalidPreparation},
		{"unprotected H", func(seq *childSequence) {
			seq.interior.keeps = []layout.ParagraphKeep{{Start: 0, End: 1}}
		}, layout.ErrInvalidFit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := x.bound
			seq := *input.sequence
			tc.change(&seq)
			input.sequence = &seq
			f, err := NewFitterForInput(input, x.s)
			var detail *PreparationError
			if f != nil || !errors.Is(err, tc.cause) || !errors.As(err, &detail) ||
				detail.Stage != StageFitting || detail.Owner != x.raw.Root() {
				t.Fatal("expected a fitting failure at the warning", err)
			}
		})
	}
	x.split(t, x.open(t, x.bound))
}
