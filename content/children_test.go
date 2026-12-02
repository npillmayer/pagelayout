package content

import (
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestChildrenAtExactStructuralStops(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><p>A</p><section><p>BC</p><p>D</p></section><p>E</p></body>`, LoadOptions{})
	p, session := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	f, err := NewFitter(p, session, root)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := p.Children(root, FitContinuation{})
	if err != nil || len(whole) != 3 {
		t.Fatal(whole, err)
	}
	groups := p.Groups()
	for _, tc := range []struct {
		name      string
		box       Box
		edge      layout.BoundaryEdge
		first     int
		continued bool
	}{
		{"before root", root, layout.BoundaryBefore, 0, false},
		{"opened but untouched first child", groups[0].Group, layout.BoundaryBefore, 0, false},
		{"between siblings", whole[0].Box, layout.BoundaryAfter, 1, false},
		{"opened but untouched nested child", groups[1].Group, layout.BoundaryBefore, 1, false},
		{"inside nested child between groups", groups[2].Group, layout.BoundaryBefore, 1, true},
		{"after nested child's final descendant", groups[2].Group, layout.BoundaryAfter, 2, false},
		{"complete", root, layout.BoundaryAfter, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stop, err := f.Boundary(tc.box, tc.edge)
			if err != nil {
				t.Fatal(err)
			}
			choices, err := Fit(t.Context(), p, session, f, FitRequest{Width: 100, Height: 100, Stop: stop}, neutralFitter{})
			if err != nil || len(choices) == 0 || !choices[0].StopReached() {
				t.Fatal("stop", choices, err)
			}
			got, err := p.Children(root, choices[0].Continuation())
			if err != nil || len(got) != 3-tc.first {
				t.Fatal("remaining children", got, err)
			}
			for i, child := range got {
				want := whole[tc.first+i]
				want.Continued = i == 0 && tc.continued
				if child != want {
					t.Fatal("remaining child", child, want)
				}
			}
		})
	}
}

func TestChildrenQualificationCopiesAndClosedSession(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><p>AB</p><p>C</p></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	other, otherSession := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 10, Height: 10}, neutralFitter{})
	if err != nil || len(choices) == 0 {
		t.Fatal(choices, err)
	}
	from := choices[0].Continuation()
	owner := p.Groups()[0].Owner
	childFitter, err := NewFitter(p, s, owner)
	if err != nil {
		t.Fatal(err)
	}
	childChoices, err := Fit(t.Context(), p, s, childFitter, FitRequest{Width: 10, Height: 10}, neutralFitter{})
	if err != nil || len(childChoices) == 0 {
		t.Fatal(childChoices, err)
	}
	for _, tc := range []struct {
		p    *PreparedSnapshot
		root Box
		from FitContinuation
	}{
		{nil, root, FitContinuation{}},
		{&PreparedSnapshot{}, root, FitContinuation{}},
		{p, Box{}, FitContinuation{}},
		{other, root, from},
		{p, owner, from},
		{p, root, childChoices[0].Continuation()},
	} {
		got, err := tc.p.Children(tc.root, tc.from)
		var detail *PreparationError
		if got != nil || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &detail) || detail.Stage != StageAccess {
			t.Fatal("invalid association accepted", got, err)
		}
	}
	got, err := p.Children(root, from)
	if err != nil || len(got) != 2 || !got[0].Continued || got[1].Continued {
		t.Fatal(got, err)
	}
	before := append([]ChildInfo(nil), got...)
	got[0] = ChildInfo{}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := otherSession.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := p.Children(root, from)
	if err != nil || !reflect.DeepEqual(again, before) {
		t.Fatal("copy/lifetime", again, err)
	}
	// Paragraph groups are leaves even when text remains. This is native source
	// inspection; extension child extraction is deliberately not introduced.
	if leaf, err := p.Children(p.Groups()[0].Group, FitContinuation{}); err != nil || len(leaf) != 0 {
		t.Fatal("paragraph leaf", leaf, err)
	}
}
