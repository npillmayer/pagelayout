package content

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Each ASCII character occupies a 10 px square. Reuse the ordinary test
// backend's exact byte checkpoints, allowing cuts only at full lines.
type sequenceLines struct{ neutralFitter }

func (b sequenceLines) FitGroup(ctx context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	perLine := max(1, int(r.Width/10))
	return b.neutralFitter.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		n := int(a.End.Offset - r.From.Offset)
		if !a.Complete && n%perLine != 0 {
			return true
		}
		a.Extent = layout.InlineExtent{W: r.Width, H: float32((n+perLine-1)/perLine) * 10}
		return yield(a)
	})
}

type sequenceTrial struct {
	p                 *PreparedSnapshot
	s                 *PreparationSession
	panel, raw, bound PreparedInput
	order             []GroupInfo
}

// The panel has 8 px edges. Only the section's 3 px edges belong in a
// standalone fit. The split in P2 falls between regular and bold text.
func newSequenceTrial(t *testing.T, heading bool) sequenceTrial {
	t.Helper()
	d := loaded(t, `<style>body,p{margin:0;hyphens:none}</style><body>
		<article id="panel" style="padding:7px;border:1px solid red">
			<section id="warning" style="padding:2px;border:1px solid black">
				<p>1</p><p>23<strong>45</strong></p><p>6</p>
			</section><div><p>R</p></div>
		</article></body>`, LoadOptions{})
	var prefixes []ParagraphPrefix
	if heading {
		prefixes = append(prefixes, childPrefixFor(t, d, "panel", "warning", "H"))
	}
	p, s := preparePrefixes(t, d, &mockPreparer{}, prefixes...)
	panel, raw, _ := sequencePanelInputs(t, p)
	body := interiorChildren(t, p, raw.Root())
	groups := p.Groups()
	order := groups[:3:3]
	if heading {
		h, ok := p.Prefix(raw.Root())
		if !ok || h.Root() != groups[4].Owner {
			t.Fatal("expected H after P1, P2, P3 and R")
		}
		body = slices.Insert(body, 0, h)
		order = slices.Insert(order, 0, groups[4])
	}
	bound, err := BindSequenceChild(panel, raw, []layout.ParagraphKeep{{Start: 0, End: 2}}, body...)
	if err != nil {
		t.Fatal(err)
	}
	return sequenceTrial{p, s, panel, raw, bound, order}
}

func (x sequenceTrial) open(t *testing.T, input PreparedInput) *Fitter {
	t.Helper()
	f, err := NewFitterForInput(input, x.s)
	if err != nil || f.Root() != input.Root() || f.Contains(x.panel.Root()) {
		t.Fatalf("expected a fitter for the child alone: %v", err)
	}
	return f
}

func (x sequenceTrial) checkPart(t *testing.T, a FitAlternative, width, height float32, first, last bool, groups []GroupInfo, text string) {
	t.Helper()
	fragment := a.Fragment()
	root := fragment.SelectedRoot()
	host, ok := root.Container()
	if !ok || root.Box() != x.raw.Root() || host.First != first || host.Last != last || a.Complete() != last ||
		!a.Progress() || fragment.Extent() != (layout.InlineExtent{W: width, H: height}) {
		t.Fatalf("%q: wrong section, edges or extent: first=%t last=%t extent=%+v", text, host.First, host.Last, fragment.Extent())
	}
	border := layout.Edges{Left: 1, Right: 1}
	padding := layout.Edges{Left: 2, Right: 2}
	if first {
		border.Top, padding.Top = 1, 2
	}
	if last {
		border.Bottom, padding.Bottom = 1, 2
	}
	if host.Edges.Border != border || host.Edges.Padding != padding || host.Geometry.RelativeTo != 0 ||
		host.Geometry.Content.X != 3 || host.Geometry.Content.W != width-6 {
		t.Fatalf("%q: wrong section edges or origin: %+v %+v", text, host.Edges, host.Geometry)
	}
	owners, paragraphs := root.Children(), fragment.Paragraphs()
	if len(owners) != len(groups) || len(paragraphs) != len(groups) {
		t.Fatalf("%q: got %d owners and %d paragraphs", text, len(owners), len(paragraphs))
	}
	var got strings.Builder
	for i, g := range groups {
		part := paragraphs[i]
		if owners[i].Box() != g.Owner || part.Group != g.Group || part.Owner != g.Owner || part.X != 3 || part.Extent.W != width-6 {
			t.Fatalf("%q: wrong group, owner or measure at %d", text, i)
		}
		got.Write(part.Output.(*neutralFitPayload).text)
	}
	if got.String() != text {
		t.Fatalf("got %q, want %q", got.String(), text)
	}
}

func TestSequenceChildWhole(t *testing.T) {
	x := newSequenceTrial(t, true)
	f := x.open(t, x.bound)
	if !f.Contains(x.order[0].Owner) || f.Contains(x.p.Groups()[3].Owner) {
		t.Fatal("missing H or admitted the neighboring column")
	}
	for _, tc := range []struct{ width, height float32 }{{26, 56}, {16, 76}} {
		all := selectedFit(t, x.p, x.s, f, FitRequest{Width: tc.width, Complete: true}, sequenceLines{})
		if len(all) != 1 {
			t.Fatalf("expected one complete layout, got %d", len(all))
		}
		x.checkPart(t, all[0], tc.width, tc.height, true, true, x.order, "H123456")
	}
	// Reopening the original input from the same preparation omits H.
	ordinary := x.open(t, x.raw)
	all := selectedFit(t, x.p, x.s, ordinary, FitRequest{Width: 26, Complete: true}, sequenceLines{})
	x.checkPart(t, all[0], 26, 46, true, true, x.order[1:], "123456")
	if ordinary.Contains(x.order[0].Owner) {
		t.Fatal("the ordinary program acquired the prepared heading")
	}
}

func TestSequenceChildOpening(t *testing.T) {
	x := newSequenceTrial(t, true)
	f := x.open(t, x.bound)
	if _, err := f.Boundary(x.order[1].Owner, layout.BoundaryBefore); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatal("accepted a cut inside the opening keep", err)
	}
	// The top edge costs 3 px. H alone would fit, but the pair needs 23 px.
	req := FitRequest{Width: 26, Height: 22}
	if got, err := Fit(t.Context(), x.p, x.s, f, req, sequenceLines{}); err != nil || len(got) != 0 {
		t.Fatal("undersized receiver consumed part of the opening", err)
	}
	req.IncludeEmpty = true
	empty := selectedFit(t, x.p, x.s, f, req, sequenceLines{})
	if len(empty) != 1 || empty[0].Progress() || empty[0].Fragment().SelectedRoot().Valid() {
		t.Fatal("expected one deferral without visible edges")
	}
	from := empty[0].Continuation()
	children, err := x.p.Children(x.raw.Root(), from)
	if err != nil || len(children) != len(x.order) {
		t.Fatal("lost the pending opening", err)
	}
	for i, g := range x.order {
		if children[i] != (ChildInfo{Box: g.Owner, Ordinal: i}) {
			t.Fatalf("wrong pending owner at %d", i)
		}
	}
	rebound, err := NewFitterFrom(x.p, x.s, from)
	if err != nil || !rebound.Owns(from) {
		t.Fatal("lost the initial program", err)
	}
	exact := selectedFit(t, x.p, x.s, rebound, FitRequest{Width: 26, Height: 23, Continuation: from}, sequenceLines{})
	if len(exact) != 1 {
		t.Fatal("only H and P1 together should fit")
	}
	x.checkPart(t, exact[0], 26, 23, true, false, x.order[:2], "H1")
}

func (x sequenceTrial) split(t *testing.T, f *Fitter) FitAlternative {
	t.Helper()
	cuts := selectedFit(t, x.p, x.s, f, FitRequest{Width: 26, Height: 33}, sequenceLines{})
	if len(cuts) != 2 {
		t.Fatalf("got %d choices, want the opening and one line of P2", len(cuts))
	}
	x.checkPart(t, cuts[0], 26, 33, true, false, x.order[:3], "H123")
	x.checkPart(t, cuts[1], 26, 23, true, false, x.order[:2], "H1")
	pos := cuts[0].End().Logical()
	if !pos.IsText() || pos.Info().Group != x.order[2].Group || pos.Info().Offset != 2 {
		t.Fatalf("wrong P2 checkpoint: %+v", pos.Info())
	}
	return cuts[0]
}

func TestSequenceChildResume(t *testing.T) {
	x := newSequenceTrial(t, true)
	f := x.open(t, x.bound)
	from := x.split(t, f).Continuation()
	root := x.raw.Root()
	p2, p3 := x.order[2], x.order[3]
	for _, g := range x.order[:2] {
		if _, err := x.p.BlockChild(root, from, g.Owner); !errors.Is(err, ErrInvalidPreparation) {
			t.Fatal("consumed owner is still available", err)
		}
	}
	for _, tc := range []struct{ width, p2Height, height float32 }{{26, 10, 23}, {16, 20, 33}} {
		children, err := x.p.Children(root, from)
		if err != nil || !slices.Equal(children, []ChildInfo{{p2.Owner, 2, true}, {p3.Owner, 3, false}}) {
			t.Fatal("expected the suffix of P2 and untouched P3", err)
		}
		// Projecting a child must leave the parent checkpoint reusable.
		cp, err := x.p.BlockChild(root, from, p2.Owner)
		if err != nil {
			t.Fatal(err)
		}
		paragraph := x.open(t, interiorInput(t, x.p, p2.Owner, cp))
		req := FitRequest{Width: tc.width - 6, Complete: true, Continuation: cp}
		piece := selectedFit(t, x.p, x.s, paragraph, req, sequenceLines{})[0]
		parts := piece.Fragment().Paragraphs()
		if !piece.Complete() || len(parts) != 1 || parts[0].Group != p2.Group || parts[0].From.Offset != 2 ||
			string(parts[0].Output.(*neutralFitPayload).text) != "45" || piece.Fragment().Extent().H != tc.p2Height {
			t.Fatal("projection lost P2's exact remainder")
		}
		rebound, err := NewFitterFrom(x.p, x.s, from)
		if err != nil || !rebound.Owns(from) {
			t.Fatal("cannot reopen the section's program", err)
		}
		scope := x.open(t, interiorInput(t, x.p, root, from))
		for _, branch := range []*Fitter{f, rebound, scope} {
			if !branch.Owns(from) {
				t.Fatal("resume substituted a fresh program")
			}
			req := FitRequest{Width: tc.width, Height: tc.height, Continuation: from}
			end := selectedFit(t, x.p, x.s, branch, req, sequenceLines{})[0]
			x.checkPart(t, end, tc.width, tc.height, false, true, x.order[2:], "456")
			suffix := end.Fragment().Paragraphs()[0]
			if suffix.From.Offset != 2 || suffix.To.Offset != 4 || !suffix.Complete || end.End().Logical().Info().Box != root {
				t.Fatal("suffix lost its P2 range or section endpoint")
			}
			if rest, err := x.p.Children(root, end.Continuation()); err != nil || len(rest) != 0 {
				t.Fatal("exhausted section still has children", err)
			}
		}
	}
	// A zero request checkpoint restarts the same program, including H.
	x.split(t, x.open(t, interiorInput(t, x.p, root, from)))
}

func TestSequenceChildMeasurement(t *testing.T) {
	x := newSequenceTrial(t, true)
	f := x.open(t, x.bound)
	inside := x.split(t, f).Continuation()
	for _, tc := range []struct {
		from   FitContinuation
		groups []GroupInfo
		want   float32
	}{
		{FitContinuation{}, x.order, 56},
		{inside, x.order[2:], 26},
	} {
		var calls []Box
		// Give H the largest intrinsic width so dropping it changes both bounds.
		measure := groupMeasureFunc(func(h GroupHandle, r InlineMeasureRequest) (layout.IntrinsicWidths, error) {
			g := h.(*mockGroupHandle).input
			if g.Group != r.Group || g.Owner != r.Owner {
				t.Fatal("measurement borrowed the wrong handle")
			}
			calls = append(calls, r.Group)
			if tc.from.Valid() && r.Group == x.order[2].Group {
				cp, ok := r.Checkpoint.(*neutralFitPayload)
				if !ok || cp.end != 2 || r.From.Offset != 2 {
					t.Fatal("P2 measurement lost its checkpoint")
				}
			}
			width := float32(20)
			if r.Group == x.order[0].Group {
				width = 50
			}
			return layout.IntrinsicWidths{MinContent: width, MaxContent: width}, nil
		})
		w, err := f.MeasureIntrinsic(t.Context(), x.p, x.s, IntrinsicRequest{Width: 100, Continuation: tc.from}, measure)
		if err != nil || w.MinContent != tc.want || w.MaxContent != tc.want || len(calls) != len(tc.groups) {
			t.Fatalf("got widths %+v and %d groups: %v", w, len(calls), err)
		}
		for i, g := range tc.groups {
			if calls[i] != g.Group {
				t.Fatalf("wrong group measured at %d", i)
			}
		}
	}
}
