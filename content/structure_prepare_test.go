package content

import (
	"errors"
	"image/color"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
)

func structuredDocument(t *testing.T, source string, declaration Structure) *Document {
	t.Helper()
	return loaded(t, source, LoadOptions{SourceName: "mixed.html", ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
		return declaration, src.Name == "section", nil
	}})
}

func structuredWarning(t *testing.T) Structure {
	t.Helper()
	h := textRequest("H", "normal")
	h.Origin = GeneratedOrigin{Name: "warning", Template: layout.NewBoxSourceScope().Ref(7)}
	h.Style.Weight = 700
	h.Style.Color, h.Style.Foreground = "red", color.NRGBA{R: 255, A: 255}
	d, err := NewStructure(
		ParagraphGroup{KeepTogether: true, Paragraphs: []StructuredParagraph{
			{Text: h}, {Text: textRequest("  P1 \t café  ", "normal"), SpaceBefore: 4},
		}},
		ParagraphGroup{Paragraphs: []StructuredParagraph{
			{Text: textRequest("P2\tβ", "pre")}, {Text: textRequest("P3", "normal")},
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const mixedSource = `<body style="hyphens:none"><p>A</p><section style="display:flow-root"></section><p>B</p>`

func TestPrepareStructuredDocument(t *testing.T) {
	warning := structuredWarning(t)
	d := structuredDocument(t, mixedSource, warning)
	m := &mockPreparer{}
	p, session := prepared(t, d, m)
	groups := d.Groups(1)
	want := []string{"A", "H", "P1 café", "P2    β", "P3", "B"}
	if len(groups) != len(want) || p.Document().SourceID() != d.SourceID() ||
		m.preflights != 1 || len(m.inputs) != len(want) || len(m.calls) != len(want) {
		t.Fatal("expected one complete mixed-document preparation", len(groups), m.preflights, len(m.calls))
	}
	host, ok := d.NodeSource(groups[1].Source.NodeID)
	if !ok || host.Name != "section" || len(host.Children) != 0 || !host.HasTextStyle {
		t.Fatal("original section changed", host)
	}
	seen := map[layout.BoxSourceRef]bool{}
	for i, g := range groups {
		ref := g.Group.SourceIdentity()
		if !ref.Valid() || seen[ref] || m.calls[i] != g.Group || m.inputs[i].Text != want[i] {
			t.Fatalf("group %d: unexpected occurrence or text %q", i, m.inputs[i].Text)
		}
		seen[ref] = true
		for range 2 {
			err := session.WithGroup(p, g.Group, g.Owner, func(h GroupHandle) error {
				if h != m.handles[i] {
					t.Fatal("wrong prepared handle", i)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		in, ok := p.Input(g.Group)
		if !ok || in.Text != want[i] {
			t.Fatal("missing prepared input", i)
		}
		if i == 0 || i == len(want)-1 {
			if g.Generated.Valid() || in.TextSources[0].Source.NodeID == 0 {
				t.Fatal("lost HTML provenance", i)
			}
			continue
		}
		paragraph := warning.data.paragraphs[i-1]
		req := paragraph.Text
		if g.Generated != req.Origin || g.Source != host.Source || g.TextStyle != req.Style ||
			in.AllowTextOverflow != (req.Style.WhiteSpace == "pre") {
			t.Fatal("wrong paragraph origin or defaults", i)
		}
		owner, _ := g.Owner.Info()
		if owner.Constraints.Margin.Top.Value != paragraph.SpaceBefore {
			t.Fatal("lost paragraph spacing", i)
		}
		leaf := in.TextSources[0].Box
		for _, b := range []Box{g.Owner, g.Group, leaf} {
			v, ok := b.Info()
			if !ok || v.Context != host.Source || v.Generated != req.Origin || v.Source != (SourceRef{}) || v.TextStyle != req.Style {
				t.Fatal("incorrect generated box provenance", i)
			}
		}
		v, _ := leaf.Info()
		raw, ok := d.TextSource(v.Text.Source)
		if !ok || raw.Source != (SourceRef{}) || raw.Text != req.Text {
			t.Fatal("wrong supplied string", i, raw)
		}
		// Compare every processed range, including omitted edges, collapsed
		// contributors and the expanded tab, with standalone extraction.
		standalone, err := NewGeneratedGroup(req, nil)
		if err != nil {
			t.Fatal(err)
		}
		for j := range standalone.TextSources {
			standalone.TextSources[j].Box = leaf
		}
		for j := range standalone.Hyphens {
			standalone.Hyphens[j].Box = leaf
		}
		if !slices.Equal(in.TextSources, standalone.TextSources) || !slices.Equal(in.Hyphens, standalone.Hyphens) ||
			!slices.Equal(in.Styles, standalone.Styles) || !slices.Equal(in.Paint, standalone.Paint) {
			t.Fatalf("different extraction of %q", req.Text)
		}
	}
	if err := session.Close(); err != nil || len(m.released) != len(groups) {
		t.Fatal("session cleanup", err)
	}
}

func TestStructuredOccurrenceAdmission(t *testing.T) {
	body := StructuredParagraph{Text: textRequest("same", "normal")}
	warning, err := NewStructure(ParagraphGroup{Paragraphs: []StructuredParagraph{body, body}})
	if err != nil {
		t.Fatal(err)
	}
	const source = `<section></section><section></section>`
	d := structuredDocument(t, source, warning)
	p, session := prepared(t, d, &mockPreparer{})
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	groups := p.Groups()
	if len(groups) != 4 || groups[0].Source == groups[2].Source {
		t.Fatal("expected two warnings")
	}
	again := structuredDocument(t, source, warning)
	seen := make(map[layout.BoxSourceRef]bool)
	for _, doc := range []*Document{d, again} {
		if len(doc.Groups(1)) != 4 {
			t.Fatal("reusing a declaration lost paragraphs")
		}
		for _, g := range doc.Groups(1) {
			id := g.Group.SourceIdentity()
			if !id.Valid() || seen[id] {
				t.Fatal("reused a paragraph identity across hosts or documents")
			}
			seen[id] = true
		}
	}
	first, _ := p.Input(groups[0].Group)
	for _, other := range groups[1:] {
		foreign, _ := p.Input(other.Group)
		for _, edit := range []func(*GroupInput){
			func(g *GroupInput) { g.TextSources[0].Box = foreign.TextSources[0].Box },
			func(g *GroupInput) { g.Hyphens[0].Box = foreign.Hyphens[0].Box },
			func(g *GroupInput) { g.Owner = other.Owner },
		} {
			forged := cloneGroupInput(first)
			edit(&forged)
			if err := validateGroupInput(forged); !errors.Is(err, ErrInvalidPreparation) {
				t.Fatal("accepted foreign occurrence", err)
			}
			if admitted, err := AdmitGroup(forged); admitted.Valid() || !errors.Is(err, ErrInvalidPreparation) {
				t.Fatal("admitted foreign occurrence", err)
			}
		}
	}
	independent, fresh, err := PrepareGroup(first, &mockPreparer{})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if independent.Document() != nil || independent.Groups()[0].Group.SourceIdentity() != first.Group.SourceIdentity() {
		t.Fatal("independent preparation changed coverage or identity")
	}
	key, err := layout.NewCapability("warning")
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []*PreparedSnapshot{p, independent} {
		start, err := scope.ParagraphChild(first.Owner, FitContinuation{}, first.Group)
		if err != nil {
			t.Fatal(err)
		}
		in, err := NewPreparedInput(scope, first.Group, start)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewContainerDeclaration(key, in); !errors.Is(err, layout.ErrUnsupportedCapability) {
			t.Fatal("embedded paragraph admitted as a standalone obligation", err)
		}
	}
}

func TestStructuredPreparationFailure(t *testing.T) {
	d := structuredDocument(t, mixedSource, structuredWarning(t))
	groups := d.Groups(1)
	cause := errors.New("backend failed")
	for _, fail := range []int{4, 5} { // Last generated paragraph and final HTML paragraph.
		m := &mockPreparer{}
		m.prepare = func(g GroupInput, call int) (GroupPreparation, error) {
			if call == fail+1 {
				return GroupPreparation{}, cause
			}
			return m.result(g), nil
		}
		p, s, err := Prepare(d, m)
		var e *PreparationError
		g := groups[fail]
		if p != nil || s != nil || !errors.Is(err, cause) || !errors.As(err, &e) ||
			e.Group != g.Group || e.Source != g.Source || e.Generated != g.Generated ||
			m.preflights != 1 || len(m.inputs) != len(groups) || len(m.released) != fail {
			t.Fatal("wrong failure or partial publication", err)
		}
		for i, b := range m.released {
			if b != groups[fail-1-i].Group {
				t.Fatal("wrong cleanup order", i)
			}
		}
	}
	// All body paragraphs share a name. Only P2 has β at bytes [3,5).
	for _, i := range []int{3, 4} {
		g := groups[i]
		detail := &PreparationError{Group: g.Group, Owner: g.Owner, Generated: g.Generated,
			Range: boxtext.TextRange{Start: 3, End: 5}, HasRange: true, Err: cause}
		e := preparationFailure(StagePreparation, g, detail)
		if e.HasRange != (i == 3) || e.Source != g.Source || e.Generated != g.Generated {
			t.Fatal("range checked against the wrong occurrence", i, e)
		}
	}
}

func TestStructuredValidationPrecedesBackend(t *testing.T) {
	for _, stage := range []PreparationStage{StageExtraction, StagePreflight} {
		t.Run(string(stage), func(t *testing.T) {
			d := structuredDocument(t, mixedSource, structuredWarning(t))
			last := d.Groups(1)[4]
			// Inject a late fault in a private fixture after indexing. Even
			// the preceding HTML must not have reached backend preflight.
			if stage == StageExtraction {
				delete(d.material.trees[1].nodes, last.Group.id)
			} else {
				last.Owner.node().AllowTextOverflow = true
			}
			m := &mockPreparer{}
			p, s, err := Prepare(d, m)
			var e *PreparationError
			if p != nil || s != nil || !errors.As(err, &e) || e.Stage != stage ||
				e.Group != last.Group || e.Source != last.Source || e.Generated != last.Generated ||
				m.preflights != 0 || len(m.calls) != 0 {
				t.Fatal("late input failure lost its location or reached backend", err)
			}
		})
	}
}
