package content

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestBlockChildQualificationAndBinding(t *testing.T) {
	d := loaded(t, `<body style="hyphens:none"><p>AB</p><p>C</p></body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	other, os := prepared(t, d, &mockPreparer{})
	root, child := d.Residual().Root, p.Groups()[0].Owner
	f, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	all, err := Fit(t.Context(), p, s, f, FitRequest{Width: 100, Height: 10}, neutralFitter{})
	if err != nil || len(all) == 0 {
		t.Fatal(all, err)
	}
	from := all[0].Continuation()
	for _, tc := range []struct {
		p             *PreparedSnapshot
		parent, child Box
		from          FitContinuation
	}{
		{nil, root, child, FitContinuation{}},
		{other, root, child, from},
		{p, child, p.Groups()[0].Group, from},
		{p, root, root, from},
		{p, root, Box{}, from},
	} {
		if got, err := tc.p.BlockChild(tc.parent, tc.from, tc.child); got.Valid() || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("foreign/nonchild projection", got, err)
		}
	}
	if got, err := p.BlockChild(child, FitContinuation{}, p.Groups()[0].Group); got.Valid() || !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("paragraph extraction", got, err)
	}
	if got, err := p.BlockChild(root, FitContinuation{}, child); err != nil || got.Valid() {
		t.Fatal("whole child should use ordinary beginning", got, err)
	}
	projected, err := p.BlockChild(root, from, child)
	if err != nil || !projected.Valid() {
		t.Fatal(projected, err)
	}
	for _, pair := range []struct {
		p *PreparedSnapshot
		s *PreparationSession
	}{{other, os}, {p, os}} {
		if got, err := NewFitterFrom(pair.p, pair.s, projected); got != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("foreign preparation binding", got, err)
		}
	}
	cf, err := NewFitterFrom(p, s, projected)
	if err != nil || !cf.Owns(projected) || f.Owns(projected) {
		t.Fatal("binding identity", err)
	}
	choices, err := Fit(t.Context(), p, s, cf, FitRequest{Width: 100, Height: 100, Continuation: projected}, neutralFitter{})
	if err != nil || !choices[0].Complete() || choices[0].Fragment().Root() != child || len(choices[0].Fragment().Paragraphs()) != 1 {
		t.Fatal("child output", choices, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.BlockChild(root, from, child); err != nil {
		t.Fatal("projection requires live session", err)
	}
	if got, err := NewFitterFrom(p, s, projected); got != nil || !errors.Is(err, ErrClosedSession) {
		t.Fatal("closed binding", got, err)
	}
	if got, err := NewFitterFrom(p, os, FitContinuation{}); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("zero binding", got, err)
	}
}
