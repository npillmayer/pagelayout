package content

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestAdmitGroupMixedParagraph(t *testing.T) {
	d := loaded(t, "<body style='hyphens:none'><p id='label'> é  <b> B</b><span style='color:red'>C</span><bdi dir='rtl'>אב</bdi><span style='white-space:pre'>\tZ</span> </p><p>other</p>", LoadOptions{})
	backend := &mockPreparer{}
	p, s := prepared(t, d, backend)
	g := p.Groups()[0]
	input, _ := p.Input(g.Group)
	if input.Text != "é BCאב    Z" || len(input.Styles) < 3 || len(input.Paint) < 2 ||
		len(input.Isolates) != 1 || len(input.Whitespace.Boundaries) == 0 {
		t.Fatal("expected mixed text, paint, isolate and wrap boundaries", input)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	admitted, err := AdmitGroup(input)
	if err != nil || !admitted.Valid() {
		t.Fatal(err)
	}
	// Both the caller's input and independently returned views are writable.
	view := admitted.Input()
	for _, v := range []*GroupInput{&input, &view} {
		v.Styles[0].Style.Weight++
		v.Paint[0].Color.R++
		v.Hyphens[0].End++
		v.Isolates[0].Start++
		v.TextSources[0].Range.End++
		v.Whitespace.Scopes[0].Parent++
		v.Whitespace.Runs[0].InputRun++
		v.Whitespace.Boundaries[0].Offset++
	}
	want, _ := p.Input(g.Group)
	got := admitted.Input()
	if got.Owner != g.Owner || got.Group != g.Group || !reflect.DeepEqual(got, want) {
		t.Fatal("lost original paragraph facts or shared input storage")
	}
	if backend.preflights != 1 || len(backend.calls) != 2 || len(backend.released) != 2 {
		t.Fatal("admission ran preparation")
	}
}

func TestAdmitGroupGeneratedOriginAndWhitespace(t *testing.T) {
	for _, tc := range []struct{ raw, mode, text string }{
		{"", "normal", ""},
		{" \t ", "normal", ""},
		{" A   B\ufffc ", "normal", "A B\ufffc"},
		{"\tA\n", "pre", "    A\n"},
	} {
		req := textRequest(tc.raw, tc.mode)
		req.Origin.Template = loaded(t, "<p>template</p>", LoadOptions{}).Residual().Root.SourceIdentity()
		p, s, err := PrepareText(req, &mockPreparer{})
		if err != nil {
			t.Fatal(err)
		}
		input, _ := p.Input(p.Groups()[0].Group)
		admitted, err := AdmitGroup(input)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		got := admitted.Input()
		if got.Generated != req.Origin || got.Source != (SourceRef{}) || got.Text != tc.text ||
			got.AllowTextOverflow != (tc.mode == "pre") || !reflect.DeepEqual(got, input) {
			t.Fatal("generated input changed", got)
		}
		input.Generated.Name = "changed"
		detail := rejectGroup(t, input)
		if detail.Generated != req.Origin {
			t.Fatal("diagnostic trusted the caller's origin", detail)
		}
	}
}

func rejectGroup(t *testing.T, input GroupInput) *PreparationError {
	t.Helper()
	got, err := AdmitGroup(input)
	var detail *PreparationError
	if got.Valid() || !reflect.DeepEqual(got.Input(), GroupInput{}) || !errors.Is(err, ErrInvalidPreparation) ||
		!errors.As(err, &detail) || detail.Stage != StagePreflight {
		t.Fatalf("expected a preflight failure without output, got %v, %v", got, err)
	}
	return detail
}

func TestAdmitGroupChecksOriginalAssociations(t *testing.T) {
	const source = "<body><p> é  <span style='color:red'> B</span><bdi dir='rtl'>אב</bdi> </p><p>é</p>"
	d := loaded(t, source, LoadOptions{})
	groups := extractAllGroups(t, d)
	original, sibling := groups[0], groups[1]
	foreign := extractAllGroups(t, loaded(t, source, LoadOptions{}))[0]
	second := slices.IndexFunc(original.TextSources, func(s TextSourceSpan) bool {
		return s.Kind == "collapsed" && s.Range.Start == 0
	})
	if second < 0 {
		t.Fatal("missing collapsed contributor")
	}
	if _, err := AdmitGroup(*original); err != nil {
		t.Fatal(err)
	}
	rejectGroup(t, GroupInput{})
	rejectGroup(t, GroupInput{Group: original.Owner})
	detacher := sourceDetacher{owners: map[*snapshot]*snapshot{}}
	detached := cloneGroupInput(*original)
	detached.Group, detached.Owner = detacher.retain(original.Group), detacher.retain(original.Owner)
	rejectGroup(t, detached)

	for name, edit := range map[string]func(*GroupInput){
		"foreign owner":    func(g *GroupInput) { g.Owner = foreign.Owner },
		"sibling owner":    func(g *GroupInput) { g.Owner = sibling.Owner },
		"foreign text box": func(g *GroupInput) { g.TextSources[0].Box = foreign.TextSources[0].Box },
		"source":           func(g *GroupInput) { g.Source = sibling.Source },
		"owner defaults":   func(g *GroupInput) { g.TextStyle.Weight++ },
		"alignment":        func(g *GroupInput) { g.CellAlignment = "right" },
		"invalid UTF-8":    func(g *GroupInput) { g.Text = "\xff" + g.Text[1:] },
		"split rune":       func(g *GroupInput) { g.Styles[0].End = 1 },
		"style":            func(g *GroupInput) { g.Styles[0].Style.Weight++ },
		"paint gap":        func(g *GroupInput) { g.Paint = g.Paint[1:] },
		"paint":            func(g *GroupInput) { g.Paint[0].Color.B++ },
		"missing policy":   func(g *GroupInput) { g.Hyphens = nil },
		"removed isolate":  func(g *GroupInput) { g.Isolates = nil },
		"owner overflow":   func(g *GroupInput) { g.AllowTextOverflow = true },
		"whitespace scope": func(g *GroupInput) { g.Whitespace.Scopes[0].Parent = 0 },
		"whitespace join":  func(g *GroupInput) { g.Whitespace.Boundaries = nil },
		"omitted source":   func(g *GroupInput) { g.TextSources = g.TextSources[1:] },
		"second collapsed contributor": func(g *GroupInput) {
			g.TextSources = slices.Delete(g.TextSources, second, second+1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := cloneGroupInput(*original)
			edit(&g)
			detail := rejectGroup(t, g)
			if detail.Group != original.Group || detail.Owner != original.Owner || detail.Source != original.Source {
				t.Fatal("diagnostic lost original group context", detail)
			}
		})
	}
	if _, err := AdmitGroup(*original); err != nil {
		t.Fatal("failed admission changed original input", err)
	}
}

func TestAdmitGroupRejectsUnsupportedSourceMaterial(t *testing.T) {
	for _, source := range []string{
		`<p>before<span style="display:inline-block">inside</span>after</p>`,
		`<ul style="list-style:disc inside"><li>item</li></ul>`,
		`<ul style="list-style:disc outside"><li>item</li></ul>`,
	} {
		d := loaded(t, source, LoadOptions{})
		groups := extractAllGroups(t, d)
		if len(groups) == 0 {
			t.Fatal("missing fixture group")
		}
		for _, g := range groups {
			rejectGroup(t, *g)
			g.ParentAtomic, g.Atomics, g.Occurrences, g.Markers = Box{}, nil, nil, nil
			rejectGroup(t, *g)
		}
	}
}

func TestAdmitGroupDetectsStrippedOwnership(t *testing.T) {
	for _, paragraph := range []string{
		`<a data-flow-anchor href="#note">visible</a>`,
		`<a data-flow-anchor href="#note"></a>following`,
		`preceding<a data-flow-anchor href="#note"></a>`,
		`<a data-flow-anchor href="#note"></a>`,
	} {
		d := loaded(t, `<p>`+paragraph+`</p><p id="note">independent</p>`, LoadOptions{})
		p, _ := prepared(t, d, &mockPreparer{})
		groups := p.Groups()
		g, _ := p.Input(groups[0].Group)
		if len(g.Events) == 0 {
			t.Fatal("missing owning event", paragraph)
		}
		rejectGroup(t, g)
		g.Events = nil
		rejectGroup(t, g)
		other, _ := p.Input(groups[1].Group)
		if _, err := AdmitGroup(other); err != nil {
			t.Fatal("event on sibling excluded this group", err)
		}
	}
}

func TestAdmitGroupPreservesTreeLocalEventCoverage(t *testing.T) {
	// Each independent tree has local group IDs. The first notes paragraph
	// owns the empty anchor, while the other two paragraphs can stand alone.
	d := loaded(t, `<p>main</p><aside style="flow-into:notes"><p><a data-flow-anchor href="#x"></a>owned</p><p>free</p></aside>`, LoadOptions{})
	p, _ := prepared(t, d, &mockPreparer{})
	for _, info := range p.Groups() {
		g, _ := p.Input(info.Group)
		g.Events = nil
		if g.Text == "owned" {
			rejectGroup(t, g)
			continue
		}
		a, err := AdmitGroup(g)
		if err != nil || a.Input().Group != info.Group {
			t.Fatal("event from a different group or tree", g.Text, err)
		}
	}
}
