package pagelayout

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/template"
)

func fc07Cuts(c *Candidate) [3]int {
	var cuts [3]int
	if c == nil {
		return cuts
	}
	i := 0
	for _, f := range c.Page().Frames() {
		count := 0
		for _, p := range f.Fragments() {
			for _, g := range p.Paragraphs() {
				count += len(g.Output.(pagePayload).text)
			}
		}
		if f.Frame.Flow == "main" {
			cuts[i] = count
			i++
		} else {
			cuts[2] = count
		}
	}
	return cuts
}
func fc07Compare(t *testing.T, s fc07Scenario, start fc05Start, r *Pagination, report fc05Report) {
	t.Helper()
	expected := fc07Reference(s, start)
	if !report.Complete || len(report.Choices) != len(expected) {
		t.Fatalf("%s: choices %d; expected %d; complete %v", s.ID, len(report.Choices), len(expected), report.Complete)
	}
	seen := map[string]bool{}
	for _, c := range report.Choices {
		key := fc07Key(fc07Cuts(c))
		e, ok := expected[key]
		if !ok || seen[key] {
			t.Fatal(s.ID, "unexpected/duplicate distribution", key)
		}
		seen[key] = true
		score := c.Score()
		if score.Total.Info().Units != e.total || score.Page.Info().Units != 1 || score.Underfill.Info().Units != e.underfill || score.Split.Info().Units != e.split || score.Carry.Info().Units != e.carry || score.MissingMain.Info().Units != 0 {
			t.Fatal(s.ID, key, "loss", score, e)
		}
		ci := 0
		offset := start.main
		for _, f := range c.Page().Frames() {
			if f.Frame.Flow == "main" {
				wantX := float32(0)
				if ci == 1 {
					wantX = s.Widths[0] + 10
				}
				if s.Reverse {
					wantX = 0
					if ci == 0 {
						wantX = s.Widths[1] + 10
					}
				}
				wantBorder := template.Rect{X: wantX, W: s.Widths[ci], H: e.mainHeight[ci] + s.MainEdges[ci]}
				wantContent := template.Rect{X: wantX, Y: s.MainEdges[ci], W: s.Widths[ci], H: e.mainHeight[ci]}
				if f.Frame.BorderBox != wantBorder || f.Frame.ContentBox != wantContent || f.Extent().H != e.occupied[ci] {
					t.Fatal(s.ID, key, "main geometry", f, e)
				}
				text := ""
				for _, p := range f.Fragments() {
					for _, box := range p.Containers() {
						if box.Box == p.SelectedRoot().Box() && (box.First != (offset == 0) || box.Last != (offset+e.cuts[ci] == len(s.Main))) {
							t.Fatal(s.ID, key, "main split edges", box)
						}
					}
					for _, g := range p.Paragraphs() {
						if g.From.Offset != uint64(offset) || g.To.Offset != uint64(offset+e.cuts[ci]) {
							t.Fatal(s.ID, key, "source positions", g)
						}
						text += g.Output.(pagePayload).text
					}
				}
				if text != s.Main[offset:offset+e.cuts[ci]] {
					t.Fatal(s.ID, key, "source conservation", text)
				}
				offset += e.cuts[ci]
				ci++
			} else {
				wantBorder := template.Rect{Y: s.Height - e.notesHeight - s.NotesEdges, W: 50, H: e.notesHeight + s.NotesEdges}
				wantContent := wantBorder
				wantContent.H = e.notesHeight
				if f.Frame.BorderBox != wantBorder || f.Frame.ContentBox != wantContent || f.Extent().H != e.notesOccupied {
					t.Fatal(s.ID, key, "notes geometry", f, e)
				}
				parts := f.Fragments()
				remaining, partIndex := e.cuts[2], 0
				branches := r.context.plan.document.Branches("notes")
				for ni, note := range s.Notes {
					from := 0
					if start.notes != nil {
						from = start.notes[ni]
					}
					count := min(remaining, len(note.Text)-from)
					remaining -= count
					if count == 0 {
						continue
					}
					if partIndex >= len(parts) || parts[partIndex].SelectedRoot().Box() != branches[ni].Root {
						t.Fatal(s.ID, key, "note source order")
					}
					part := parts[partIndex]
					partIndex++
					paragraphs := part.Paragraphs()
					if len(paragraphs) != 1 || paragraphs[0].From.Offset != uint64(from) || paragraphs[0].To.Offset != uint64(from+count) || paragraphs[0].Output.(pagePayload).text != note.Text[from:from+count] {
						t.Fatal(s.ID, key, "notes source conservation")
					}
					for _, box := range part.Containers() {
						if box.Box == part.SelectedRoot().Box() && (box.First != (from == 0) || box.Last != (from+count == len(note.Text))) {
							t.Fatal(s.ID, key, "notes split edges", box)
						}
					}
				}
				if remaining != 0 || partIndex != len(parts) {
					t.Fatal(s.ID, key, "notes fragment coverage")
				}
			}
		}
		var pending []int
		for _, id := range c.Successor().Info().Pending {
			for i, b := range r.context.plan.document.Branches("notes") {
				if r.context.branches[b.Root].ID == id {
					pending = append(pending, i)
				}
			}
		}
		if !slices.Equal(pending, e.pending) {
			t.Fatal(s.ID, key, "activation", pending, e.pending)
		}
	}
	want := fc07Best(expected)
	got := ""
	if report.Best != nil {
		got = fc07Key(fc07Cuts(report.Best))
	}
	if got != want {
		t.Fatal(s.ID, "winner", got, want)
	}
}
func fc07CheckPublic(t *testing.T, r *Pagination, p *template.Template, input State, best *Candidate) {
	t.Helper()
	out, err := r.PageAttempt(t.Context(), input, p.ID())
	if err != nil {
		t.Fatal(err)
	}
	if best == nil {
		if out.Outcome() != NoFit || out.Candidate() != nil {
			t.Fatal(out)
		}
		return
	}
	c := out.Candidate()
	if out.Outcome() != Constructed || fc07Cuts(c) != fc07Cuts(best) || !reflect.DeepEqual(c.Score(), best.Score()) || !reflect.DeepEqual(c.Successor().Info(), best.Successor().Info()) {
		t.Fatal("public attempt differs", out, best)
	}
}
func TestFC07ExhaustiveFixtures(t *testing.T) {
	for _, s := range fc07Scenarios(t) {
		t.Run(s.ID, func(t *testing.T) {
			r, p, _ := fc07Run(t, s)
			input := r.InitialState()
			before, defaults := input.Info(), p.Frames()
			report, err := fc05Explore(t.Context(), r, input, p, 100000)
			if err != nil {
				t.Fatal(err)
			}
			fc07Compare(t, s, fc05Start{}, r, report)
			fc07CheckPublic(t, r, p, input, report.Best)
			if !reflect.DeepEqual(before, input.Info()) || !reflect.DeepEqual(defaults, p.Frames()) {
				t.Fatal("mutated input/defaults")
			}
			if s.Work != report.Work || s.Choices != len(report.Choices) {
				t.Fatal("work changed", report.Work, len(report.Choices))
			}
			t.Logf("choices=%d work=%+v total=%d", len(report.Choices), report.Work, report.Work.total())
		})
	}
}
func TestFC07ExhaustiveGrid(t *testing.T) {
	cases, choices := 0, 0
	for _, height := range []float32{30, 40, 60} {
		for _, widths := range [][2]float32{{50, 50}, {50, 100}, {100, 50}, {100, 150}} {
			for _, length := range []int{3, 6, 9} {
				for _, n := range []int{1, 2} {
					for _, reverse := range []bool{false, true} {
						a, b := 1, length
						if reverse {
							a, b = b, a
						}
						s := fc07Scenario{ID: fmt.Sprint(height, widths, length, n, reverse), Height: height, Preferred: 10, Minimum: 10, Widths: widths, Main: strings.Repeat("M", length), Notes: []fc05Note{{Text: strings.Repeat("a", n), Anchor: a, MarginBottom: 2}, {Text: strings.Repeat("b", n), Anchor: b, MarginTop: 3}}, Carry: 10, Split: 3, Reverse: reverse, NotesFirst: reverse}
						r, p, _ := fc07Run(t, s)
						out, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
						if err != nil {
							t.Fatal(s.ID, err)
						}
						fc07Compare(t, s, fc05Start{}, r, out)
						cases++
						choices += len(out.Choices)
					}
				}
			}
		}
	}
	t.Logf("%d cases, %d accepted distributions", cases, choices)
	if cases != 144 || choices != 2772 {
		t.Fatal("grid coverage changed", cases, choices)
	}
}
