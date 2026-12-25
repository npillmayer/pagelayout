package content

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func rejectPrefixes(t *testing.T, d *Document, cause error, qs ...ParagraphPrefix) {
	t.Helper()
	m := &mockPreparer{}
	p, s, err := PrepareWithPrefixes(d, m, qs...)
	var detail *PreparationError
	last := qs[len(qs)-1]
	if p != nil || s != nil || !errors.Is(err, cause) || !errors.As(err, &detail) ||
		detail.Stage != StagePreflight || detail.Source != last.Host || detail.Generated.Name != last.Text.Origin.Name ||
		m.preflights != 0 || len(m.calls) != 0 {
		t.Fatalf("expected a located %v before preflight, got %v", cause, err)
	}
}

func TestPreparedPrefixInvalidDeclaration(t *testing.T) {
	const markup = `<body><section id="a"><p>A</p></section><section id="b"><p>B</p></section></body>`
	d := loaded(t, markup, LoadOptions{})
	a, b := prefixFor(t, d, "a", "Title"), prefixFor(t, d, "b", "Title")
	rejectPrefixes(t, d, ErrInvalidPreparation, a, a)
	rejectPrefixes(t, d, ErrInvalidPreparation, ParagraphPrefix{})
	foreign := loaded(t, markup, LoadOptions{})
	rejectPrefixes(t, d, ErrInvalidPreparation, prefixFor(t, foreign, "a", "Title"))
	for _, tc := range []struct {
		name   string
		change func(*ParagraphPrefix)
	}{
		{"wrong path", func(q *ParagraphPrefix) { q.Host.Path += "/p" }},
		{"blank", func(q *ParagraphPrefix) { q.Text.Text = " \t\n " }},
		{"empty", func(q *ParagraphPrefix) { q.Text.Text = "" }},
		{"invalid UTF-8", func(q *ParagraphPrefix) { q.Text.Text = "\xff" }},
		{"font size", func(q *ParagraphPrefix) { q.Text.Style.FontSize = 0 }},
		{"pre", func(q *ParagraphPrefix) { q.Text.Style.WhiteSpace = "pre" }},
		{"unnamed", func(q *ParagraphPrefix) { q.Text.Origin.Name = " " }},
		{"wrong template", func(q *ParagraphPrefix) { q.Text.Origin.Template = d.Residual().Root.SourceIdentity() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := b
			tc.change(&bad)
			rejectPrefixes(t, d, ErrInvalidPreparation, a, bad)
		})
	}
}

func TestPreparedPrefixUnsupportedHost(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"empty", `<section id="w"></section>`},
		{"routed", `<section id="w" style="flow-into:notes"><p>A</p></section>`},
		{"suppressed", `<section id="w" style="display:none"><p>A</p></section>`},
		{"nested", `<main><section id="w"><p>A</p></section></main>`},
		{"mixed", `<section id="w">Text<p>A</p></section>`},
		{"wrapped paragraph", `<section id="w"><div><p>A</p></div></section>`},
		{"wrong source parent", `<section id="w"><span><p>A</p></span></section>`},
		{"visible marker", `<section id="w"><div style="display:list-item;list-style:disc">A</div></section>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, "<body>"+tc.body+"</body>", LoadOptions{})
			rejectPrefixes(t, d, layout.ErrUnsupportedCapability, prefixFor(t, d, "w", "H"))
		})
	}
	d := structuredDocument(t, `<body><section id="w"></section></body>`, structuredWarning(t))
	rejectPrefixes(t, d, layout.ErrUnsupportedCapability, prefixFor(t, d, "w", "H"))
}

func TestPreparedPrefixAmbiguousHost(t *testing.T) {
	// Model two normalized slots with the same source in this private fixture.
	d := loaded(t, prefixWarning, LoadOptions{})
	root := d.Residual().Root.node()
	root.Children = append(root.Children, root.Children[1])
	rejectPrefixes(t, d, ErrInvalidPreparation, prefixFor(t, d, "warning", "H"))
}

func TestPreparedPrefixFailureAndCleanup(t *testing.T) {
	d := loaded(t, prefixWarning, LoadOptions{})
	q := prefixFor(t, d, "warning", "H")
	failure := errors.New("heading failed")
	cleanup := errors.New("body cleanup failed")
	m := &mockPreparer{preflight: func(inputs []GroupInput) error {
		h := inputs[len(inputs)-1]
		return &PreparationError{Group: h.Group, Owner: h.Owner, Generated: h.Generated, Err: failure}
	}}
	p, s, err := PrepareWithPrefixes(d, m, q)
	var detail *PreparationError
	if p != nil || s != nil || !errors.Is(err, failure) || !errors.As(err, &detail) ||
		detail.Stage != StagePreflight || detail.Source != q.Host || detail.Generated.Name != q.Text.Origin.Name ||
		m.preflights != 1 || len(m.inputs) != 6 || len(m.calls) != 0 {
		t.Fatal("prefix preflight failure", err)
	}

	body := d.Groups(d.Residual().Tree)
	m = &mockPreparer{releaseErrors: map[Box]error{body[2].Group: cleanup}}
	m.prepare = func(g GroupInput, call int) (GroupPreparation, error) {
		if call == 6 {
			return GroupPreparation{}, failure
		}
		return m.result(g), nil
	}
	p, s, err = PrepareWithPrefixes(d, m, q)
	if len(m.calls) != 6 {
		t.Fatalf("expected failure on the sixth acquisition, got %d attempts", len(m.calls))
	}
	want := slices.Clone(m.calls[:5])
	slices.Reverse(want)
	if p != nil || s != nil || !errors.Is(err, failure) || !errors.Is(err, cleanup) ||
		!errors.As(err, &detail) || detail.Stage != StagePreparation || detail.Source != q.Host ||
		detail.Group != m.calls[5] || !slices.Equal(m.released, want) {
		t.Fatal("prefix failure did not roll back all earlier handles", err)
	}

	// Retry from the same document. A release failure on the prefix
	// must still allow all five document handles to be released.
	m = &mockPreparer{releaseErrors: make(map[Box]error)}
	p, s = preparePrefixes(t, d, m, q)
	h := p.Groups()[5]
	if err := s.WithGroup(p, h.Group, h.Owner, func(handle GroupHandle) error {
		if handle != m.handles[5] || !errors.Is(s.Close(), ErrSessionBusy) ||
			!errors.Is(s.WithGroup(p, body[0].Group, body[0].Owner, func(GroupHandle) error { return nil }), ErrSessionBusy) {
			t.Fatal("heading and document did not share one reservation")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.releaseErrors[h.Group] = cleanup
	want = slices.Clone(m.calls)
	slices.Reverse(want)
	for range 2 {
		err := s.Close()
		if !errors.Is(err, cleanup) || !errors.As(err, &detail) || detail.Stage != StageRelease ||
			detail.Group != h.Group || !slices.Equal(m.released, want) || m.borrowedCloses != 0 {
			t.Fatal("unexpected cleanup", err)
		}
	}
	if !errors.Is(s.Check(p), ErrClosedSession) {
		t.Fatal("failed release left the session open")
	}
	if text, ok := p.GeneratedText(h.Owner); !ok || text != "H" {
		t.Fatal("failed release invalidated the immutable heading")
	}
}
