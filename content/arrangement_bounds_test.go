package content

import (
	"context"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Model a word wider than the 64 px track at the B1.5 narrow offer.
// It can enlarge the paragraph allocation or just its text bounds.
type columnWord struct {
	neutralFitter
	allocate, leftOnly bool
}

func (b columnWord) FitGroup(ctx context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.neutralFitter.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		a.Extent.W = r.Width
		if !b.leftOnly || h.(*mockGroupHandle).input.Text == "L" {
			word := max(r.Width, float32(77.25))
			a.TextBounds = &layout.Rect{W: word, H: a.Extent.H}
			if b.allocate {
				a.Extent.W = word
			}
		}
		return yield(a)
	})
}

func TestArrangementFitBounds(t *testing.T) {
	// The right track starts at 76 px. A 77.25 px word ends at
	// 153.25 px. Even the left word alone can violate its owner's
	// width while staying inside the overall allocation.
	for _, tc := range []struct {
		name                string
		backend             columnWord
		pre                 bool
		allocation, content float32
		fits                bool
	}{
		{"allocation", columnWord{allocate: true}, false, 153.25, 153.25, false},
		{"text", columnWord{}, false, 140, 153.25, false},
		{"left owner", columnWord{leftOnly: true}, false, 140, 140, false},
		{"permitted text", columnWord{}, true, 140, 153.25, true},
		{"strict allocation", columnWord{allocate: true}, true, 153.25, 153.25, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			story := columnHost
			if tc.pre {
				story = `<article><p style="white-space:pre">L</p><p style="white-space:pre">RR</p></article>`
			}
			x := newColumnProgram(t, story+`<aside style="flow-into:notes">A</aside>`, 0)
			note, err := NewFitter(x.p, x.s, x.p.Document().Branches("notes")[0].Root)
			if err != nil {
				t.Fatal(err)
			}
			before := selectedFit(t, x.p, x.s, note, FitRequest{Width: 140, Complete: true}, neutralFitter{})[0].Fragment()
			complete := selectedFit(t, x.p, x.s, x.f, FitRequest{Width: 140, Complete: true, Containers: x.exec}, tc.backend)[0]
			f := complete.Fragment()
			host, _ := f.Selected(x.in.host)
			row, _ := host.Interior().Info()
			if row.Width != 140 || row.Height != 20 || row.AllocationBounds.W != tc.allocation || row.ContentBounds.W != tc.content ||
				f.AllocationBounds().W != tc.allocation || f.ContentBounds().W != tc.content {
				t.Fatalf("changed retained bounds: row %+v, parent %+v / %+v", row, f.AllocationBounds(), f.ContentBounds())
			}
			box, err := complete.Box()
			if err != nil {
				t.Fatal(err)
			}
			info, _ := box.Info()
			if info.AllocationBounds != f.AllocationBounds() || info.ContentBounds != f.ContentBounds() {
				t.Fatal("detached bounds differ", info)
			}
			for _, height := range []float32{20, math.Nextafter32(20, 0)} {
				want := tc.fits && height == 20
				choices, err := Fit(t.Context(), x.p, x.s, x.f, FitRequest{Width: 140, Height: height, Containers: x.exec}, tc.backend)
				if err != nil || (len(choices) != 0) != want {
					t.Fatalf("height %g: %d choices, want fit %v: %v", height, len(choices), want, err)
				}
				if fits, err := layout.BoxFits(box, 140, height); err != nil || fits != want {
					t.Fatal("detached fit", fits, err)
				}
			}
			if err := x.s.Close(); err != nil {
				t.Fatal(err)
			}
			// Shift the frozen result down by 10 px. The translated bounds
			// must include the same descendants at the new origin.
			for _, height := range []float32{30, math.Nextafter32(30, 0)} {
				frame, err := ComposeFragments(140, height, []*FitFragment{before, f})
				if err != nil || frame.Fits != (tc.fits && height == 30) || frame.AllocationBounds.W != tc.allocation || frame.ContentBounds.W != tc.content {
					t.Fatalf("height %g: replay %+v, %v", height, frame, err)
				}
				moved := frame.Fragments[1]
				selected, _ := moved.Selected(x.in.host)
				if selected.Interior() != host.Interior() || moved.ContentBounds().Y != 10 || moved.AllocationBounds().Y != 10 {
					t.Fatal("lost placement or selected interior on translation")
				}
			}
		})
	}
}

// Only the generated title overflows its track. An 8 px panel inset
// and the gap leave both extremes inside the parent's allocation.
type overflowingHeading struct {
	sequenceLines
	start float32 // left edge in W, relative to its border box
}

func (b overflowingHeading) FitGroup(ctx context.Context, h GroupHandle, r GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	return b.sequenceLines.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		if h.(*mockGroupHandle).input.Generated.Valid() {
			// W has a 3 px inset. The ink reaches 4.25 px into the gap.
			a.TextBounds = &layout.Rect{X: b.start - 3, W: 30.25 - b.start, H: a.Extent.H}
		}
		return yield(a)
	})
}

func TestArrangementSequenceBounds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start float32
	}{
		{"inside row", 0}, {"negative left edge", -1.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newSequenceTrial(t, true)
			cols := x.columns(t)
			b := overflowingHeading{start: tc.start}
			frag, row := cols.selectedRow(t, 80, b)
			left := arrangedPart(t, row, 0)
			info, _ := row.Info()
			if left.AllocationBounds() != (layout.Rect{W: 26, H: 56}) ||
				left.ContentBounds() != (layout.Rect{X: tc.start, W: 30.25 - tc.start, H: 56}) ||
				info.AllocationBounds != (layout.Rect{W: 64, H: 56}) ||
				info.ContentBounds != (layout.Rect{X: tc.start, W: 64 - tc.start, H: 56}) ||
				frag.ContentBounds() != (layout.Rect{W: 80, H: 72}) {
				t.Fatalf("wrong retained bounds: child %+v, row %+v, parent %+v", left.ContentBounds(), info, frag.ContentBounds())
			}
			// Complete mode retains the ink. A finite receiver must still reject
			// it at its owner, even though the entire panel fits geometrically.
			req := FitRequest{Width: 80, Height: 72, Containers: cols.exec}
			if all, err := Fit(t.Context(), x.p, x.s, cols.f, req, b); err != nil || len(all) != 0 {
				t.Fatalf("accepted overflowing heading: %d choices, %v", len(all), err)
			}
			if err := x.s.Close(); err != nil {
				t.Fatal(err)
			}
			if fits, err := layout.BoxFits(row, 64, 56); err != nil || fits {
				t.Fatal("frozen row lost the owner's fit check", err)
			}
			frame, err := ComposeFragments(80, 72, []*FitFragment{frag})
			if err != nil || frame.Fits || frame.ContentBounds != frag.ContentBounds() {
				t.Fatal("frozen composition lost the owner's fit check", err)
			}
		})
	}
}
