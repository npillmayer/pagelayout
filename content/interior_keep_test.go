package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestInteriorFitterFlatAndKeptPrefixes(t *testing.T) {
	d := loaded(t, interiorFitSource("456"), LoadOptions{})
	backend := &mockPreparer{}
	p, s := prepared(t, d, backend)
	root := d.Residual().Root
	before := cloneTrialTree(root.node())
	host := interiorChildren(t, p, root)[1]
	trial := interiorTrial{p, s, host.Root()}
	ordinary, err := NewFitter(p, s, root)
	if err != nil {
		t.Fatal(err)
	}
	flat, err := NewFitterWithInteriors(p, s, root, bindTestInterior(t, p, host))
	if err != nil {
		t.Fatal(err)
	}
	keeps := []layout.ParagraphKeep{{Start: 0, End: 2}}
	in, err := BindSequenceWithKeeps(host, keeps, interiorChildren(t, p, host.Root())...)
	if err != nil {
		t.Fatal(err)
	}
	keeps[0] = layout.ParagraphKeep{Start: 1, End: 3}
	kept, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil {
		t.Fatal(err)
	}

	// Each trial follows its own checkpoints. Compare the source positions
	// and geometry of the alternatives that survive the keep.
	control := func(f *Fitter) []FitAlternative {
		t.Helper()
		a := trial.fit(t, f, FitContinuation{}, 33, "A12", "A1", "A")[2]
		afterA := a.Continuation()
		trial.fit(t, f, afterA, 32, "12", "1")
		exact := trial.fit(t, f, afterA, 33, "123", "12", "1")
		longer := trial.fit(t, f, afterA, 43, "1234", "123", "12", "1")
		rest := trial.fit(t, f, longer[0].Continuation(), 33, "56B", "56", "5")
		return append([]FitAlternative{a, exact[0], longer[0], longer[1]}, rest...)
	}
	want := control(ordinary)
	checkInteriorChoices(t, want, control(flat))

	start := trial.fit(t, kept, FitContinuation{}, 33, "A")
	afterA := start[0].Continuation()
	if ordinary.Owns(afterA) || flat.Owns(afterA) || kept.Owns(want[0].Continuation()) {
		t.Fatal("ordinary and bound programs shared continuation authority")
	}
	trial.fit(t, kept, afterA, 32)
	empty := selectedFit(t, p, s, kept, FitRequest{Width: 100, Height: 32, Continuation: afterA, IncludeEmpty: true}, neutralFitter{})
	if len(empty) != 1 || empty[0].Progress() || empty[0].Fragment().Extent().H != 0 ||
		len(empty[0].Fragment().Containers()) != 0 || !reflect.DeepEqual(empty[0].Continuation().core.Info(), afterA.core.Info()) {
		t.Fatal("undersized receiver consumed the opening or its edges")
	}
	exact := trial.fit(t, kept, empty[0].Continuation(), 33, "123")
	longer := trial.fit(t, kept, afterA, 43, "1234", "123")
	checkInteriorChoices(t, exact, trial.fit(t, kept, afterA, 33, "123"))
	checkInteriorChoices(t, longer, trial.fit(t, kept, afterA, 43, "1234", "123"))

	inside := longer[0].Continuation()
	end := longer[0].End().Logical()
	p3 := p.Groups()[3]
	if !end.IsText() || end.Info().Group != p3.Group || end.Info().Offset != 1 {
		t.Fatalf("expected the first byte of P3, got %+v", end.Info())
	}
	pending := layout.OpenContainer{Box: host.Root().id, NextChild: 2, ClosingPending: true}
	if !slices.Contains(inside.core.Info().Open, pending) {
		t.Fatal("the P3 checkpoint must leave the section open with only its closing edge pending")
	}
	rebound, err := NewFitterFrom(p, s, inside)
	if err != nil || !rebound.Owns(inside) {
		t.Fatalf("lost P3 checkpoint: %v", err)
	}
	rest := trial.fit(t, rebound, inside, 33, "56B", "56", "5")
	checkInteriorChoices(t, rest, trial.fit(t, kept, inside, 33, "56B", "56", "5"))
	checkInteriorChoices(t, want, slices.Concat(start, exact, longer, rest))

	trial.checkProjection(t, root, afterA)
	if !reflect.DeepEqual(root.node(), before) || backend.preflights != 1 || len(backend.calls) != 5 {
		t.Fatal("binding or retry modified the source or repeated preparation")
	}
}

type interiorTrial struct {
	p    *PreparedSnapshot
	s    *PreparationSession
	host Box
}

// Project from the nonzero parent continuation. A new fit directly over
// the source host has no obligation to the parent's declaration.
func (trial interiorTrial) checkProjection(t *testing.T, root Box, afterA FitContinuation) {
	t.Helper()
	projected, err := trial.p.BlockChild(root, afterA, trial.host)
	if err != nil || !projected.Valid() {
		t.Fatalf("project pending section: %v", err)
	}
	child, err := NewFitterFrom(trial.p, trial.s, projected)
	if err != nil {
		t.Fatal(err)
	}
	trial.fit(t, child, projected, 32)
	trial.fit(t, child, projected, 33, "123")
	source, err := NewFitter(trial.p, trial.s, trial.host)
	if err != nil {
		t.Fatal(err)
	}
	trial.fit(t, source, FitContinuation{}, 32, "12", "1")
}

// Each character occurs once. Check every offer in decreasing source
// order, including the original owner and byte range behind each piece.
func (trial interiorTrial) fit(t *testing.T, f *Fitter, from FitContinuation, height float32, want ...string) []FitAlternative {
	t.Helper()
	// Authored-only trials resume P3 after "4".
	return trial.fitWithResume(t, f, from, trial.p.Groups()[3], height, want...)
}

func (trial interiorTrial) fitWithResume(t *testing.T, f *Fitter, from FitContinuation, resume GroupInfo, height float32, want ...string) []FitAlternative {
	t.Helper()
	req := FitRequest{Width: 100, Height: height, Continuation: from}
	// neutralFitter mutates the borrowed checkpoint after this check.
	backend := neutralFitter{before: func(r GroupFitRequest) error {
		if r.From != (layout.ParagraphPosition{}) {
			cp, ok := r.Checkpoint.(*neutralFitPayload)
			if r.Group != resume.Group || r.Owner != resume.Owner || r.From != (layout.ParagraphPosition{Offset: 1}) ||
				!ok || cp == nil || cp.end != 1 {
				t.Fatal("missing or misplaced paragraph checkpoint")
			}
		}
		return nil
	}}
	choices, err := Fit(t.Context(), trial.p, trial.s, f, req, backend)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, choice := range choices {
		if !choice.Progress() || !f.Owns(choice.Continuation()) {
			t.Fatal("empty prefix or foreign checkpoint")
		}
		var text strings.Builder
		for _, part := range choice.Fragment().Paragraphs() {
			input, ok := trial.p.Input(part.Group)
			start, end := part.From.Offset, part.To.Offset
			output := part.Output.(*neutralFitPayload)
			if !ok || input.Owner != part.Owner || start >= end || end > uint64(len(input.Text)) ||
				output.end != end || part.Complete != (end == uint64(len(input.Text))) || string(output.text) != input.Text[start:end] {
				t.Fatalf("wrong source or output for %q [%d,%d)", input.Text, start, end)
			}
			text.Write(output.text)
		}
		prefix := text.String()
		checkInteriorPrefix(t, choice, trial.host, prefix)
		got = append(got, prefix)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("height %g: got prefixes %q, want %q", height, got, want)
	}
	return choices
}

func checkInteriorPrefix(t *testing.T, choice FitAlternative, host Box, text string) {
	t.Helper()
	// Only the fragment containing "1" opens the section. Only the
	// fragment containing "6" closes it.
	first, last := strings.Contains(text, "1"), strings.Contains(text, "6")
	height := float32(10 * len(text))
	if first {
		height += 3
	}
	if last {
		height += 3
	}
	var hosts int
	for _, c := range choice.Fragment().Containers() {
		if c.Box == host {
			hosts++
			border := layout.Edges{Left: 1, Right: 1}
			padding := layout.Edges{Left: 2, Right: 2}
			if first {
				border.Top, padding.Top = 1, 2
			}
			if last {
				border.Bottom, padding.Bottom = 1, 2
			}
			if c.First != first || c.Last != last || c.Edges.Border != border || c.Edges.Padding != padding {
				t.Fatalf("%q: wrong section edges %+v, first=%t last=%t", text, c.Edges, c.First, c.Last)
			}
		}
	}
	wantHosts := 0
	if strings.ContainsAny(text, "123456") {
		wantHosts = 1
	}
	if h := choice.Fragment().Extent().H; h != height || hosts != wantHosts || choice.Complete() != strings.HasSuffix(text, "B") {
		t.Fatalf("%q: height %g, sections %d, complete=%t, want height %g and %d sections", text, h, hosts, choice.Complete(), height, wantHosts)
	}
}

func TestInteriorFitterSiblingKeeps(t *testing.T) {
	const section = `<section><p></p><p>2<strong>3</strong></p><p>45</p></section>`
	d := loaded(t, `<body style="margin:0;hyphens:none">`+section+section+`</body>`, LoadOptions{})
	p, s := prepared(t, d, &mockPreparer{})
	root := d.Residual().Root
	hosts := interiorChildren(t, p, root)
	groups := p.Groups()
	bind := func(host PreparedInput, start int) PreparedInterior {
		t.Helper()
		children := interiorChildren(t, p, host.Root())
		keeps := []layout.ParagraphKeep{{Start: start, End: start + 2}}
		in, err := BindSequenceWithKeeps(host, keeps, children...)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	first, second := bind(hosts[0], 0), bind(hosts[1], 1)
	for _, index := range []int{1, 4} {
		g, ok := p.Input(groups[index].Group)
		if !ok || g.Text != "23" || len(g.Styles) != 2 || g.Styles[0].End != 1 ||
			g.Styles[0].Style.Weight != 400 || g.Styles[1].Style.Weight != 700 {
			t.Fatalf("expected regular and bold text in group %d: %+v", index, g.Styles)
		}
	}
	// Each first paragraph is empty. The first host holds it with "23".
	// The second permits the empty paragraph alone but holds "23" with "45".
	// Distinguish the equal text before and after the second empty owner.
	want := []struct {
		group int
		end   uint64
	}{{5, 2}, {3, 0}, {2, 2}, {2, 1}, {1, 2}}
	var forward []FitAlternative
	for _, order := range [][]PreparedInterior{{first, second}, {second, first}} {
		f, err := NewFitterWithInteriors(p, s, root, order...)
		if err != nil {
			t.Fatal(err)
		}
		choices := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 80}, neutralFitter{})
		if len(choices) != len(want) {
			t.Fatalf("got %d offers, want %d", len(choices), len(want))
		}
		for i, cut := range want {
			parts := choices[i].Fragment().Paragraphs()
			if len(parts) != cut.group+1 || parts[cut.group].To.Offset != cut.end || choices[i].Complete() != (i == 0) {
				t.Fatalf("choice %d: expected group %d byte %d, got %+v", i, cut.group, cut.end, choices[i].End().Info())
			}
			for j, part := range parts {
				if part.Group != groups[j].Group || part.Owner != groups[j].Owner {
					t.Fatalf("choice %d: source mismatch at paragraph %d", i, j)
				}
			}
		}
		for _, i := range []int{0, 1, 3, 4} {
			_, err := f.Boundary(groups[i].Owner, layout.BoundaryAfter)
			if i == 0 || i == 4 {
				if !errors.Is(err, layout.ErrUnsupportedFit) {
					t.Fatalf("expected prohibited cut after group %d: %v", i, err)
				}
			} else if err != nil {
				t.Fatalf("lost legal cut after group %d: %v", i, err)
			}
		}
		if forward == nil {
			forward = choices
		} else {
			checkInteriorChoices(t, forward, choices)
		}
	}
}
