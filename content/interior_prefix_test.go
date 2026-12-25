package content

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

type prefixTrial struct {
	interiorTrial
	root          Box
	h, p1, p2, p3 GroupInfo
	in            PreparedInterior
	f             *Fitter
}

// P1's break propagates to the section. P2 retains its own boundary.
func newPrefixTrial(t *testing.T) prefixTrial {
	t.Helper()
	source := strings.Replace(interiorFitSource("456"), "<section ", `<section id="warning" `, 1)
	source = strings.Replace(source, "<p>1</p><p>2", `<p style="break-before:page">1</p><p style="break-before:page">2`, 1)
	d := loaded(t, source, LoadOptions{})
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	root := d.Residual().Root
	host := interiorChildren(t, p, root)[1]
	in := bindTestPrefix(t, p, host, layout.ParagraphKeep{Start: 0, End: 2})
	f, err := NewFitterWithInteriors(p, s, root, in)
	if err != nil {
		t.Fatal(err)
	}
	g := p.Groups()
	return prefixTrial{interiorTrial{p, s, host.Root()}, root, g[5], g[1], g[2], g[3], in, f}
}

func (x prefixTrial) fit(t *testing.T, f *Fitter, from FitContinuation, height float32, want ...string) []FitAlternative {
	t.Helper()
	return x.fitWithResume(t, f, from, x.p2, height, want...)
}

func (x prefixTrial) rebound(t *testing.T, c FitContinuation) *Fitter {
	t.Helper()
	f, err := NewFitterFrom(x.p, x.s, c)
	if err != nil || !f.Owns(c) {
		t.Fatal("lost exact program", err)
	}
	return f
}

func TestInteriorPrefixRebind(t *testing.T) {
	x := newPrefixTrial(t)
	p2, ok := x.p.Input(x.p2.Group)
	if !ok || p2.Text != "23" || len(p2.Styles) != 2 || p2.Styles[0].End != 1 ||
		p2.Styles[0].Style.Weight != 400 || p2.Styles[1].Style.Weight != 700 {
		t.Fatal("expected the checkpoint between regular and bold text in P2")
	}
	ordinary, err := NewFitter(x.p, x.s, x.root)
	if err != nil {
		t.Fatal(err)
	}
	control := x.fit(t, ordinary, FitContinuation{}, 33, "A12", "A1", "A")
	before := x.fit(t, x.f, FitContinuation{}, 32, "A")[0]
	from := before.Continuation()
	f := x.rebound(t, from)
	x.fit(t, f, from, 22)
	empty := selectedFit(t, x.p, x.s, f, FitRequest{Width: 100, Height: 22, Continuation: from, IncludeEmpty: true}, neutralFitter{})
	if len(empty) != 1 || empty[0].Progress() || empty[0].Fragment().SelectedRoot().Valid() ||
		empty[0].End().Logical() != before.End().Logical() || !reflect.DeepEqual(empty[0].Continuation().core.Info(), from.core.Info()) {
		t.Fatal("deferral changed the opening")
	}
	x.fit(t, f, empty[0].Continuation(), 23, "H1")
	opening := x.fit(t, f, from, 33, "H12", "H1")
	x.fit(t, f, from, 43, "H123", "H12", "H1")
	inside := opening[0].Continuation()
	if i := opening[0].End().Info(); i.Next != x.p2.Group || i.Paragraph != (layout.ParagraphPosition{Offset: 1}) {
		t.Fatal("wrong P2 checkpoint", i)
	}
	resumed := x.rebound(t, inside)
	rest := x.fit(t, resumed, inside, 53, "3456B", "3456", "345", "34", "3")
	checkInteriorChoices(t, rest, x.fit(t, x.f, inside, 53, "3456B", "3456", "345", "34", "3"))
	// Starting the same program afresh must still have the heading.
	x.fit(t, resumed, FitContinuation{}, 33, "AH1", "A")

	checkInteriorChoices(t, control, x.fit(t, ordinary, FitContinuation{}, 33, "A12", "A1", "A"))
	for i, a := range []FitAlternative{opening[0], opening[1], before} {
		if got, want := a.End().Logical(), control[i].End().Logical(); !got.Valid() || got != want {
			t.Fatalf("source position %d changed: %+v, want %+v", i, got.Info(), want.Info())
		}
	}
	_, end := x.p.Document().TreeBounds(x.root.tree)
	if rest[0].End().Logical() != end || rest[0].End().Info().Next.Valid() {
		t.Fatal("lost document end")
	}
}

func TestInteriorPrefixStops(t *testing.T) {
	x := newPrefixTrial(t)
	events, err := x.p.Document().EventPositions()
	if err != nil || len(events) != 2 || events[0].Position.Info().Box != x.host || events[1].Position.Info().Box != x.p2.Owner {
		t.Fatal("expected breaks before the section and P2", err)
	}
	stopAt := func(b FitBoundary, want LogicalPosition, next Box, count int) FitAlternative {
		t.Helper()
		a := selectedFit(t, x.p, x.s, x.f, FitRequest{Width: 100, Height: 100, Stop: b}, neutralFitter{})[0]
		order, ok := a.End().Logical().Compare(want)
		if !a.StopReached() || !ok || order != 0 || a.End().Info().Next != next || len(a.Fragment().Paragraphs()) != count {
			t.Fatalf("wrong stop at %+v: %+v", next, a.End().Info())
		}
		return a
	}
	for i, event := range events {
		stop, err := x.f.BoundaryAt(event.Position)
		if err != nil {
			t.Fatal(err)
		}
		stopAt(stop, event.Position, event.Position.Info().Box, 1+2*i)
	}
	for _, box := range []Box{x.h.Owner, x.h.Group} {
		stop, err := x.f.Boundary(box, layout.BoundaryBefore)
		if err != nil {
			t.Fatal(err)
		}
		a := stopAt(stop, events[0].Position, box, 1)
		if a.End().Logical().IsText() || a.End().Logical().Info().Box != x.host {
			t.Fatal("pending heading gained an authored offset")
		}
		x.fit(t, x.rebound(t, a.Continuation()), a.Continuation(), 23, "H1")
	}
	if _, err := x.f.Boundary(x.p1.Owner, layout.BoundaryBefore); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("allowed a stop between H and P1", err)
	}
}

func TestInteriorPrefixProjection(t *testing.T) {
	x := newPrefixTrial(t)
	choices := x.fit(t, x.f, FitContinuation{}, 43, "AH12", "AH1", "A")
	project := func(c FitContinuation) FitContinuation {
		t.Helper()
		from, err := x.p.BlockChild(x.root, c, x.host)
		if err != nil || !from.Valid() {
			t.Fatal("cannot project section", err)
		}
		return from
	}
	start, inside := project(choices[2].Continuation()), project(choices[0].Continuation())
	check := func(from FitContinuation, want ...ChildInfo) {
		t.Helper()
		children, err := x.p.Children(x.host, from)
		if err != nil || !slices.Equal(children, want) {
			t.Fatalf("children %+v, want %+v: %v", children, want, err)
		}
		clear(children)
	}
	check(FitContinuation{}, ChildInfo{x.p1.Owner, 0, false}, ChildInfo{x.p2.Owner, 1, false}, ChildInfo{x.p3.Owner, 2, false})
	check(start, ChildInfo{x.h.Owner, 0, false}, ChildInfo{x.p1.Owner, 1, false}, ChildInfo{x.p2.Owner, 2, false}, ChildInfo{x.p3.Owner, 3, false})
	check(inside, ChildInfo{x.p2.Owner, 2, true}, ChildInfo{x.p3.Owner, 3, false})
	f := x.rebound(t, start)
	x.fit(t, f, start, 22)
	x.fit(t, f, start, 23, "H1")
	x.fit(t, x.rebound(t, inside), inside, 10, "3")
	if _, err := x.p.BlockChild(x.host, FitContinuation{}, x.h.Owner); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("source section exposed generated heading", err)
	}
	for _, consumed := range []Box{x.h.Owner, x.p1.Owner} {
		if _, err := x.p.BlockChild(x.host, inside, consumed); !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("projected consumed child", err)
		}
	}
	for _, trial := range []struct {
		from  FitContinuation
		group GroupInfo
		want  string
	}{{start, x.h, "H"}, {inside, x.p2, "3"}} {
		owner, err := x.p.BlockChild(x.host, trial.from, trial.group.Owner)
		if err != nil {
			t.Fatal(err)
		}
		paragraph, err := x.p.ParagraphChild(trial.group.Owner, owner, trial.group.Group)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []FitContinuation{owner, paragraph} {
			scope := x.rebound(t, c)
			a := selectedFit(t, x.p, x.s, scope, FitRequest{Width: 80, Height: 10, Continuation: c}, neutralFitter{})[0]
			ps := a.Fragment().Paragraphs()
			if !a.Complete() || len(ps) != 1 || ps[0].Group != trial.group.Group || ps[0].Owner != trial.group.Owner ||
				string(ps[0].Output.(*neutralFitPayload).text) != trial.want || !a.End().Logical().Valid() ||
				a.End().Logical().Info().Box != scope.Root() {
				t.Fatal("projected scope lost its source or checkpoint")
			}
		}
	}
	if err := x.s.Close(); err != nil {
		t.Fatal(err)
	}
	check(inside, ChildInfo{x.p2.Owner, 2, true}, ChildInfo{x.p3.Owner, 3, false})
}

func TestInteriorPrefixMeasurement(t *testing.T) {
	x := newPrefixTrial(t)
	g := x.p.Groups()
	order := []Box{g[0].Group, x.h.Group, x.p1.Group, x.p2.Group, x.p3.Group, g[4].Group}
	if !slices.Equal(x.f.order, order) {
		t.Fatal("groups must follow the fitted tree, independently of preparation order")
	}
	choices := x.fit(t, x.f, FitContinuation{}, 43, "AH12", "AH1", "A")
	for _, tc := range []struct {
		from  FitContinuation
		want  []Box
		width float32
	}{
		{choices[2].Continuation(), order[1:], 46},
		{choices[0].Continuation(), order[3:], 26},
	} {
		f := x.rebound(t, tc.from)
		var calls []Box
		measure := groupMeasureFunc(func(h GroupHandle, r InlineMeasureRequest) (layout.IntrinsicWidths, error) {
			in := h.(*mockGroupHandle).input
			if in.Group != r.Group || in.Owner != r.Owner {
				t.Fatal("measurement borrowed a foreign handle")
			}
			if tc.want[0] == x.p2.Group && r.Group == x.p2.Group {
				cp, ok := r.Checkpoint.(*neutralFitPayload)
				if !ok || cp.end != 1 || r.From.Offset != 1 {
					t.Fatal("missing P2 measurement checkpoint")
				}
				cp.end = 999
			}
			calls = append(calls, r.Group)
			width := float32(20)
			if r.Group == x.h.Group {
				width = 40
			}
			return layout.IntrinsicWidths{MinContent: width, MaxContent: width}, nil
		})
		w, err := f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 100, Continuation: tc.from}, measure)
		if err != nil || w.MinContent != tc.width || w.MaxContent != tc.width || !slices.Equal(calls, tc.want) {
			t.Fatalf("measurement %v, groups %v: %v", w, calls, err)
		}
	}
	x.fit(t, x.f, choices[2].Continuation(), 23, "H1")
	x.fit(t, x.f, choices[0].Continuation(), 10, "3")
}

func TestInteriorPrefixQualification(t *testing.T) {
	x := newPrefixTrial(t)
	from := x.fit(t, x.f, FitContinuation{}, 32, "A")[0].Continuation()
	other, err := NewFitterWithInteriors(x.p, x.s, x.root, x.in)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Fit(t.Context(), x.p, x.s, other, FitRequest{Width: 100, Height: 23, Continuation: from}, neutralFitter{}); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("sibling program accepted a checkpoint", err)
	}
	d := x.p.Document()
	foreign, session := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", "H"))
	foreignH, _ := foreign.Prefix(x.host)
	if f, err := NewFitterFrom(foreign, session, from); f != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign preparation rebound a checkpoint", err)
	}
	if got, err := foreign.Children(x.root, from); got != nil || !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("foreign preparation inspected a checkpoint", err)
	}
	if _, err := x.f.Boundary(foreignH.Root(), layout.BoundaryBefore); !errors.Is(err, ErrInvalidPreparation) {
		t.Fatal("accepted a foreign heading with the same numeric ID", err)
	}
	reject := func(in PreparedInterior) {
		t.Helper()
		if f, err := NewFitterWithInteriors(x.p, x.s, x.root, in); f != nil || !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("published a program with invalid coverage", err)
		}
	}
	bad := x.in
	bad.keeps = []layout.ParagraphKeep{{Start: 0, End: 1}}
	invalid, err := NewFitterWithInteriors(x.p, x.s, x.root, bad)
	var detail *PreparationError
	if invalid != nil || !errors.Is(err, layout.ErrInvalidFit) || !errors.As(err, &detail) ||
		detail.Stage != StageFitting || detail.Owner != x.host || detail.Source != x.h.Source || detail.Generated != x.h.Generated {
		t.Fatal("invalid opening lost its host, origin or CSS cause", err)
	}
	bad = x.in
	bad.prefix = foreignH.Root()
	reject(bad)
	// A repeated box outside the section cannot be detected by checking
	// the section alone. Exercise the program-wide identity check.
	bad = x.in
	bad.children = slices.Clone(bad.children)
	bad.children[2] = x.root.node().Children[0]
	reject(bad)
	input, _ := x.p.Input(x.h.Group)
	leaf := input.TextSources[0].Box
	delete(x.p.data.prefixes.boxes, leaf.id)
	reject(x.in)
	x.p.data.prefixes.boxes[leaf.id] = leaf
	x.fit(t, x.f, from, 23, "H1")
}

func TestInteriorPrefixOpening(t *testing.T) {
	for _, tc := range []struct {
		name, title, first string
	}{
		{"empty first paragraph", "H", ""},
		{"multiline heading and body", "HH", "11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := loaded(t, `<body style="margin:0;hyphens:none"><section id="warning"><p>`+tc.first+`</p><p>xy</p></section></body>`, LoadOptions{})
			p, s := preparePrefixes(t, d, &mockPreparer{}, prefixFor(t, d, "warning", tc.title))
			root := d.Residual().Root
			host := interiorChildren(t, p, root)[0]
			in := bindTestPrefix(t, p, host, layout.ParagraphKeep{Start: 0, End: 2})
			f, err := NewFitterWithInteriors(p, s, root, in)
			if err != nil {
				t.Fatal(err)
			}
			// Each byte occupies a line of 10 px. Even the empty P1 must
			// complete with H before the first legal boundary.
			req := FitRequest{Width: 100, Height: 10*float32(len(tc.title)+len(tc.first)) - 1}
			if got, err := Fit(t.Context(), p, s, f, req, neutralFitter{}); err != nil || len(got) != 0 {
				t.Fatal("premature cut in the opening", err)
			}
			req.Height++
			all := selectedFit(t, p, s, f, req, neutralFitter{})
			g := p.Groups()
			parts := all[0].Fragment().Paragraphs()
			if len(all) != 1 || len(parts) != 2 || parts[0].Group != g[2].Group || !parts[0].Complete ||
				parts[1].Group != g[0].Group || !parts[1].Complete || parts[1].To.Offset != uint64(len(tc.first)) ||
				parts[1].Extent.H != 10*float32(len(tc.first)) || all[0].End().Info().Next != g[1].Owner {
				t.Fatal("expected exactly H and all of P1", parts)
			}
			from := all[0].Continuation()
			section, err := p.BlockChild(root, from, host.Root())
			if err != nil {
				t.Fatal(err)
			}
			children, err := p.Children(host.Root(), section)
			if err != nil || !slices.Equal(children, []ChildInfo{{Box: g[1].Owner, Ordinal: 2}}) {
				t.Fatal("expected only the untouched second paragraph", children, err)
			}
			next, err := NewFitterFrom(p, s, from)
			if err != nil {
				t.Fatal(err)
			}
			last := selectedFit(t, p, s, next, FitRequest{Width: 80, Height: 20, Continuation: from}, neutralFitter{})[0]
			rest := last.Fragment().Paragraphs()
			if !last.Complete() || len(rest) != 1 || rest[0].Group != g[1].Group || string(rest[0].Output.(*neutralFitPayload).text) != "xy" {
				t.Fatal("wrong suffix after P1", rest)
			}
		})
	}
}

func TestInteriorPrefixSiblingSections(t *testing.T) {
	generated, err := NewStructure(ParagraphGroup{Paragraphs: []StructuredParagraph{{Text: textRequest("G", "normal")}}})
	if err != nil {
		t.Fatal(err)
	}
	d := loaded(t, `<body style="margin:0;hyphens:none">
		<section id="one"><p>A</p></section><section><p>M</p></section>
		<aside></aside><section id="two"><p>A</p></section></body>`,
		LoadOptions{ResolveStructure: func(src SourceInfo) (Structure, bool, error) {
			return generated, src.Name == "aside", nil
		}})
	backend := &mockPreparer{}
	p, s := preparePrefixes(t, d, backend, prefixFor(t, d, "two", "H"), prefixFor(t, d, "one", "H"))
	root := d.Residual().Root
	hosts := interiorChildren(t, p, root)
	pair := layout.ParagraphKeep{Start: 0, End: 2}
	first := bindTestPrefix(t, p, hosts[0], pair)
	plain := bindTestInterior(t, p, hosts[1])
	second := bindTestPrefix(t, p, hosts[3], pair)
	// Both headings have the same bytes and come from this preparation.
	// Neither can fill the other host's slot or extend the plain section.
	h, _ := p.Prefix(hosts[3].Root())
	for _, host := range hosts[:2] {
		list := append([]PreparedInput{h}, interiorChildren(t, p, host.Root())...)
		got, err := BindSequenceWithKeeps(host, []layout.ParagraphKeep{pair}, list...)
		checkInteriorError(t, host, got, err, 0, ErrInvalidPreparation)
	}
	for _, order := range [][]PreparedInterior{{first, second}, {second, first}} {
		f, err := NewFitterWithInteriors(p, s, root, order[0], order[1], order[1], order[0])
		var detail *PreparationError
		if f != nil || !errors.Is(err, ErrInvalidPreparation) || !errors.As(err, &detail) || detail.Owner != order[1].host {
			t.Fatal("expected the first duplicate in caller order", err)
		}
	}

	// Preparation appends the two H groups after A, M, G, A. Fit in
	// document order regardless of the declaration or binding order.
	g := p.Groups()
	want := []GroupInfo{g[4], g[0], g[1], g[2], g[5], g[3]}
	for _, bindings := range [][]PreparedInterior{{first, plain, second}, {second, plain, first}} {
		f, err := NewFitterWithInteriors(p, s, root, bindings...)
		if err != nil {
			t.Fatal(err)
		}
		clear(bindings)
		got := selectedFit(t, p, s, f, FitRequest{Width: 100, Height: 60}, neutralFitter{})
		if len(got) != 4 || !got[0].Complete() {
			t.Fatal("expected exactly HA, HAM, HAMG and HAMGHA")
		}
		for i, count := range []int{6, 4, 3, 2} {
			fragment := got[i].Fragment()
			checkPrefixSelection(t, fragment, fragment, want[:count])
		}
		from := got[1].Continuation()
		rebound, err := NewFitterFrom(p, s, from)
		if err != nil {
			t.Fatal(err)
		}
		last := selectedFit(t, p, s, rebound, FitRequest{Width: 100, Height: 20, Continuation: from}, neutralFitter{})[0]
		if !last.Complete() {
			t.Fatal("the second warning did not complete")
		}
		checkPrefixSelection(t, last.Fragment(), last.Fragment(), want[4:])
	}
	if backend.preflights != 1 || len(backend.calls) != 6 {
		t.Fatal("binding or retry repeated preparation")
	}
}
