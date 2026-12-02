package content

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestParagraphChildQualificationBindingAndStops(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><p>AB</p><p>C</p></body>`, LoadOptions{})
	p, session := prepared(t, d, &mockPreparer{})
	other, os := prepared(t, d, &mockPreparer{})
	owner, group := p.Groups()[0].Owner, p.Groups()[0].Group
	f, err := NewFitter(p, session, owner)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := Fit(t.Context(), p, session, f, FitRequest{Width: 10, Height: 10}, neutralFitter{})
	if err != nil || len(choices) == 0 || choices[0].Complete() {
		t.Fatal("continued fixture", err)
	}
	from := choices[0].Continuation()
	for _, tc := range []struct {
		p             *PreparedSnapshot
		parent, child Box
		from          FitContinuation
	}{
		{nil, owner, group, FitContinuation{}},
		{other, owner, group, from},
		{p, d.Residual().Root, group, from},
		{p, owner, p.Groups()[1].Group, from},
		{p, owner, Box{}, from},
	} {
		if got, err := tc.p.ParagraphChild(tc.parent, tc.from, tc.child); got.Valid() || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("invalid paragraph association", got, err)
		}
	}
	if got, err := p.ParagraphChild(d.Residual().Root, FitContinuation{}, owner); got.Valid() || !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("block accepted as paragraph", got, err)
	}
	continued, err := p.ParagraphChild(owner, from, group)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := NewFitterFrom(other, os, continued); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign preparation accepted", err)
	}
	cf, err := NewFitterFrom(p, session, continued)
	if err != nil || !cf.Owns(continued) || f.Owns(continued) {
		t.Fatal("program qualification", err)
	}
	selected, err := Fit(t.Context(), p, session, cf, FitRequest{Width: 10, Height: 100, Continuation: continued}, neutralFitter{})
	if err != nil || len(selected) == 0 || !selected[0].Complete() || selected[0].Fragment().Root() != group {
		t.Fatal("paragraph fit", err)
	}
	end := selected[0].End().Logical()
	want := d.material.logical(group.tree, cf.after[group], SourceRef{})
	if end != want {
		t.Fatal("paragraph completion belongs to owner instead of group", end, want)
	}
	if leaves, err := p.Children(group, continued); err != nil || len(leaves) != 0 {
		t.Fatal("continued paragraph not leaf", err)
	}
	whole, err := p.ParagraphChild(owner, FitContinuation{}, group)
	if err != nil || !whole.Valid() {
		t.Fatal("whole paragraph scope", err)
	}
	wf, err := NewFitterFrom(p, session, whole)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := wf.Boundary(group, layout.BoundaryBefore)
	stopped, err := Fit(t.Context(), p, session, wf, FitRequest{Width: 10, Height: 0, Stop: before}, neutralFitter{})
	if err != nil || len(stopped) != 1 || stopped[0].Progress() || !stopped[0].StopReached() || stopped[0].End().Info().Next != group {
		t.Fatal("paragraph beginning stop", err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if late, err := p.ParagraphChild(owner, from, group); err != nil || !late.Valid() {
		t.Fatal("closed extraction", err)
	}
	if got, err := NewFitterFrom(p, session, continued); got != nil || !errors.Is(err, ErrClosedSession) {
		t.Fatal("closed binding", err)
	}
}
