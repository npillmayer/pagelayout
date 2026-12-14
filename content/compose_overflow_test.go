package content

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Every paragraph is one complete 10px line. Only "target" gets the tested
// width report; outer groups keep their allocation and place their atomics.
type compositionFitter struct {
	neutralFitter
	textBounds *layout.Rect
	allocation float32
	calls      int
}

func (b *compositionFitter) FitGroup(_ context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.calls++
	g := h.(*mockGroupHandle).input
	a := layout.ParagraphAlternative{
		End:      layout.ParagraphPosition{Offset: uint64(len(g.Text))},
		Complete: true,
		Extent:   layout.InlineExtent{W: r.Width, H: 10},
		Output:   &neutralFitPayload{end: uint64(len(g.Text)), text: []byte(g.Text)},
	}
	if g.Text == "target" {
		a.TextBounds = b.textBounds
		if b.allocation != 0 {
			a.Extent.W = b.allocation
		}
	}
	for _, atom := range r.Atomics {
		a.Atomics = append(a.Atomics, layout.AtomicPlacement{BoxID: atom.BoxID})
	}
	if !yield(a) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

func TestComposeFragmentsCustomParagraphBounds(t *testing.T) {
	for _, tc := range []struct {
		mode string
		fits bool
	}{{"normal", false}, {"pre", true}} {
		t.Run(tc.mode, func(t *testing.T) {
			// A finished paragraph can contain text wider than its 40px owner.
			// Only the inner paragraph's white-space policy permits overflow.
			d := loaded(t, `<body style="white-space:`+tc.mode+`">target</body>`, LoadOptions{})
			p, s := prepared(t, d, &mockPreparer{})
			f, err := NewFitter(p, s, d.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			backend := &compositionFitter{textBounds: &layout.Rect{W: 102, H: 10}}
			inner, err := selectedFit(t, p, s, f, FitRequest{Width: 40, Complete: true}, backend)[0].Box()
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			host := loaded(t, `<div style="padding-left:4px"></div>`, LoadOptions{ResolveBox: func(src SourceInfo) (layout.Box, bool, error) {
				return inner, src.Name == "div", nil
			}})
			p, s = prepared(t, host, &mockPreparer{})
			f, err = NewFitter(p, s, host.Residual().Root)
			if err != nil {
				t.Fatal(err)
			}
			whole := selectedFit(t, p, s, f, FitRequest{Width: 100, Complete: true}, neutralFitter{})[0]
			frame, err := ComposeFragments(100, 10, []*FitFragment{whole.Fragment()})
			if err != nil || frame.Fits != tc.fits || frame.AllocationBounds.W != 100 || frame.ContentBounds.W != 106 {
				t.Fatal("custom paragraph lost its text bounds or overflow policy", frame, err)
			}
			box, err := whole.Box()
			if err != nil {
				t.Fatal(err)
			}
			info, _ := box.Info()
			if fits, err := layout.BoxFits(box, 100, 10); err != nil || fits != tc.fits || info.ContentBounds != frame.ContentBounds {
				t.Fatal("detached paragraph bounds differ from frame", info, fits, err)
			}
		})
	}
}

func TestPRE4CompositionChecksExactOwnerAfterCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		bounds     *layout.Rect
		allocation float32
		fits       bool
	}{
		{"normal-exact", `<aside style="flow-into:notes;width:10px">target</aside>`, &layout.Rect{W: 10, H: 10}, 0, true},
		{"normal-allocation", `<aside style="flow-into:notes;width:10px">target</aside>`, nil, 100, false},
		{"normal-text", `<aside style="flow-into:notes;width:10px">target</aside>`, &layout.Rect{W: 100, H: 10}, 0, false},
		{"normal-sub-DU-right", `<aside style="flow-into:notes;width:10px">target</aside>`, &layout.Rect{W: math.Nextafter32(10, float32(math.Inf(1))), H: 10}, 0, false},
		// Padding keeps the negative local edge inside the receiving frame.
		{"normal-sub-DU-left", `<aside style="flow-into:notes;width:10px;padding-left:5px">target</aside>`, &layout.Rect{X: -1.0 / 65536, W: 10, H: 10}, 0, false},
		{"pre-text", `<aside data-pre style="flow-into:notes;width:10px">target</aside>`, &layout.Rect{X: -2, W: 102, H: 10}, 0, true},
		{"pre-allocation", `<aside data-pre style="flow-into:notes;width:10px">target</aside>`, nil, 100, false},
		{"normal-block-in-pre", `<aside data-pre style="flow-into:notes;width:120px"><div data-normal style="width:10px">target</div></aside>`, &layout.Rect{W: 100, H: 10}, 0, false},
		{"normal-atomic-in-pre", `<aside data-pre style="flow-into:notes;width:120px"><span data-normal style="display:inline-block;width:10px">target</span></aside>`, &layout.Rect{W: 100, H: 10}, 0, false},
		{"pre-atomic", `<aside data-pre style="flow-into:notes;width:120px"><span style="display:inline-block;width:10px">target</span></aside>`, &layout.Rect{W: 100, H: 10}, 0, true},
		{"pre-atomic-allocation", `<aside data-pre style="flow-into:notes;width:120px"><span style="display:inline-block;width:10px">target</span></aside>`, nil, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := pre4Document(t, `<body style="hyphens:none">`+tc.body+`</body>`)
			p, s := prepared(t, d, &mockPreparer{})
			t.Cleanup(func() { _ = s.Close() })
			f, err := NewFitter(p, s, d.Branches("notes")[0].Root)
			if err != nil {
				t.Fatal(err)
			}
			backend := &compositionFitter{textBounds: tc.bounds, allocation: tc.allocation}
			finite, err := Fit(t.Context(), p, s, f, FitRequest{Width: 300, Height: 100}, backend)
			if err != nil || (len(finite) == 1) != tc.fits || len(finite) > 1 {
				t.Fatalf("finite fit: %d choices, %v; want fit=%v", len(finite), err, tc.fits)
			}
			complete, err := Fit(t.Context(), p, s, f, FitRequest{Width: 300, Complete: true}, backend)
			if err != nil || len(complete) != 1 || !complete[0].Complete() {
				t.Fatalf("completion: %d choices, %v", len(complete), err)
			}
			part := complete[0].Fragment()
			beforeGeometry, beforeParagraphs := part.Geometry(), part.Paragraphs()
			beforeAllocation, beforeContent := part.AllocationBounds(), part.ContentBounds()
			calls := backend.calls
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			composed, err := ComposeFragments(300, 100, []*FitFragment{part})
			if err != nil || composed.Fits != tc.fits {
				t.Fatalf("composition: Fits=%v, %v; want %v", composed.Fits, err, tc.fits)
			}
			if backend.calls != calls || !reflect.DeepEqual(beforeGeometry, part.Geometry()) || !reflect.DeepEqual(beforeParagraphs, part.Paragraphs()) || beforeAllocation != part.AllocationBounds() || beforeContent != part.ContentBounds() {
				t.Fatal("composition changed its input or called preparation services")
			}
			if tc.fits {
				short, err := ComposeFragments(300, 9, []*FitFragment{part})
				if err != nil || short.Fits {
					t.Fatal("horizontal permission waived vertical bounds", err)
				}
			}
			// A missing owner width is a protocol failure, never an implicit zero.
			broken := *part
			broken.used = part.UsedValues()
			delete(broken.used, beforeParagraphs[0].Owner)
			if out, err := ComposeFragments(300, 100, []*FitFragment{&broken}); !errors.Is(err, ErrPreparationProtocol) || len(out.Fragments) != 0 {
				t.Fatal("missing owner values published output", err)
			}
		})
	}
}

func TestPRE4CompositionRebuildsFractionalBounds(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		bounds     *layout.Rect
	}{
		{"direct", `<aside style="flow-into:notes;padding-top:0.3px">target</aside>`, nil},
		{"nested", `<aside style="flow-into:notes;padding-top:0.3px"><div style="padding-top:0.2px">target</div></aside>`, nil},
		{"signed-text", `<aside data-pre style="flow-into:notes;padding-top:0.3px">target</aside>`, &layout.Rect{X: -2.3, W: 305.6, H: 10}},
		{"negative-margin", `<aside data-pre style="flow-into:notes;padding-top:0.3px;margin-top:-0.2px">target</aside>`, &layout.Rect{X: -2.3, W: 305.6, H: 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := pre4Document(t, `<body style="hyphens:none"><aside style="flow-into:notes;margin-bottom:90px">A</aside>`+tc.body+`</body>`)
			p, s := prepared(t, d, &mockPreparer{})
			t.Cleanup(func() { _ = s.Close() })
			backend := &compositionFitter{textBounds: tc.bounds}
			var parts []*FitFragment
			for _, branch := range d.Branches("notes") {
				f, err := NewFitter(p, s, branch.Root)
				if err != nil {
					t.Fatal(err)
				}
				choices, err := Fit(t.Context(), p, s, f, FitRequest{Width: 300, Height: 200, DeferVerticalBounds: true}, backend)
				if err != nil || len(choices) != 1 {
					t.Fatalf("fit: %d choices, %v", len(choices), err)
				}
				parts = append(parts, choices[0].Fragment())
			}
			beforeGeometry, beforeParagraphs := parts[1].Geometry(), parts[1].Paragraphs()
			beforeAllocation, beforeContent := parts[1].AllocationBounds(), parts[1].ContentBounds()
			calls := backend.calls
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			composed, err := ComposeFragments(300, 200, parts)
			if err != nil || !composed.Fits {
				t.Fatal("composition", err)
			}
			for _, part := range composed.Fragments {
				assertCompositionBounds(t, part.AllocationBounds(), part.ContentBounds(), part)
				assertCompositionBounds(t, composed.AllocationBounds, composed.ContentBounds, part)
			}
			if tc.bounds != nil && (composed.ContentBounds.X >= 0 || composed.ContentBounds.W <= composed.AllocationBounds.W) {
				t.Fatal("permitted text overflow was lost", composed.ContentBounds)
			}
			if backend.calls != calls || !reflect.DeepEqual(beforeGeometry, parts[1].Geometry()) || !reflect.DeepEqual(beforeParagraphs, parts[1].Paragraphs()) || beforeAllocation != parts[1].AllocationBounds() || beforeContent != parts[1].ContentBounds() {
				t.Fatal("composition changed its input or called preparation services")
			}
			// Recomposition must not grow rounded bounds or lose retained identities.
			again, err := ComposeFragments(300, 200, composed.Fragments)
			if err != nil || !again.Fits || again.AllocationBounds != composed.AllocationBounds || again.ContentBounds != composed.ContentBounds {
				t.Fatal("recomposition changed aggregate bounds", err)
			}
			for i, part := range again.Fragments {
				old := composed.Fragments[i]
				if part.AllocationBounds() != old.AllocationBounds() || part.ContentBounds() != old.ContentBounds() || !reflect.DeepEqual(part.Paragraphs(), old.Paragraphs()) || !reflect.DeepEqual(part.Geometry(), old.Geometry()) {
					t.Fatal("recomposition changed a retained fragment")
				}
			}
		})
	}
}

// Check the public rectangles against the retained placements independently,
// using exact float64 sums of their float32 components, without a tolerance.
func assertCompositionBounds(t *testing.T, allocation, content layout.Rect, part *FitFragment) {
	t.Helper()
	contains := func(bounds, r layout.Rect, x, y float64) {
		t.Helper()
		left, top := x+float64(r.X), y+float64(r.Y)
		if float64(bounds.X) > left || float64(bounds.Y) > top || float64(bounds.X)+float64(bounds.W) < left+float64(r.W) || float64(bounds.Y)+float64(bounds.H) < top+float64(r.H) {
			t.Fatalf("bounds %+v exclude rectangle %+v at (%g,%g)", bounds, r, x, y)
		}
	}
	geometry := part.Geometry()
	for _, g := range geometry {
		// Match the published parent-relative coordinate model, without using
		// the production bounds accumulator or its outward-rounding helpers.
		r := g.Frame
		for parent := g.RelativeTo; parent != 0; {
			pg := geometry[Box{part.root.owner, part.root.tree, parent}]
			r.X += pg.Content.X
			r.Y += pg.Content.Y
			parent = pg.RelativeTo
		}
		contains(allocation, r, 0, 0)
		contains(content, r, 0, 0)
	}
	for _, p := range part.Paragraphs() {
		r := layout.Rect{W: p.Extent.W, H: p.Extent.H}
		contains(allocation, r, float64(p.X), float64(p.Y))
		contains(content, r, float64(p.X), float64(p.Y))
		contains(content, p.TextBounds, float64(p.X), float64(p.Y))
	}
}
