package pagelayout

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

func fc08Cuts(t *testing.T, s fc08Scenario, r *Pagination, c *Candidate) []int {
	t.Helper()
	cuts := make([]int, len(s.Widths)+len(s.Branches))
	if c == nil {
		return cuts
	}
	roots := map[content.Box]int{}
	for i, b := range s.Branches {
		roots[branchNamed(t, r.context.plan, b.ID).Material.Root] = i
	}
	mi := 0
	for _, f := range c.Page().Frames() {
		for _, part := range f.Fragments() {
			count := 0
			for _, g := range part.Paragraphs() {
				count += len(g.Output.(pagePayload).text)
			}
			if f.Frame.Flow == "main" {
				cuts[mi] += count
			} else {
				bi, ok := roots[part.SelectedRoot().Box()]
				if !ok {
					t.Fatal("unknown branch")
				}
				cuts[len(s.Widths)+bi] += count
			}
		}
		if f.Frame.Flow == "main" {
			mi++
		}
	}
	return cuts
}
func fc08Compare(t *testing.T, s fc08Scenario, start fc08Start, r *Pagination, report fc05Report) {
	t.Helper()
	expected := fc08Reference(s, start)
	if !report.Complete || len(report.Choices) != len(expected) {
		t.Fatalf("%s: got %d choices, expected %d; complete %v", s.ID, len(report.Choices), len(expected), report.Complete)
	}
	if start.consumed == nil {
		start.consumed = make([]int, len(s.Branches))
	}
	seen := map[string]bool{}
	for _, c := range report.Choices {
		cuts := fc08Cuts(t, s, r, c)
		key := fc08Key(cuts)
		e, ok := expected[key]
		if !ok || seen[key] {
			t.Fatal(s.ID, "unexpected/duplicate", key)
		}
		seen[key] = true
		score := c.Score()
		if score.Total.Info().Units != e.total || score.Page.Info().Units != 1 || score.Underfill.Info().Units != e.underfill || score.Split.Info().Units != e.split || score.Carry.Info().Units != e.carry || score.MissingMain.Info().Units != 0 {
			t.Fatal(s.ID, key, "loss", score, e)
		}
		mi, offset, x := 0, start.main, float32(0)
		for _, f := range c.Page().Frames() {
			index := mi
			want := template.Rect{}
			if f.Frame.Flow == "main" {
				want = template.Rect{X: x, W: s.Widths[mi], H: e.heights[mi]}
				x += s.Widths[mi] + 10
				text := ""
				for _, part := range f.Fragments() {
					for _, g := range part.Paragraphs() {
						if g.From.Offset != uint64(offset) || g.To.Offset != uint64(offset+cuts[mi]) {
							t.Fatal("main positions", g)
						}
						text += g.Output.(pagePayload).text
					}
				}
				if text != s.Main[offset:offset+cuts[mi]] {
					t.Fatal("main conservation", text)
				}
				offset += cuts[mi]
				mi++
			} else {
				ri := 0
				for s.Receivers[ri].Channel != f.Frame.Flow {
					ri++
				}
				index = len(s.Widths) + ri
				y := s.Height
				for j := ri; j < len(s.Receivers); j++ {
					y -= e.heights[len(s.Widths)+j] + s.Receivers[j].Edges
				}
				want = template.Rect{Y: y, W: s.Receivers[ri].Width, H: e.heights[index]}
				parts, pi := f.Fragments(), 0
				for bi, b := range s.Branches {
					if b.Channel != f.Frame.Flow || cuts[len(s.Widths)+bi] == 0 {
						continue
					}
					if pi >= len(parts) {
						t.Fatal("missing FIFO fragment")
					}
					part := parts[pi]
					pi++
					root := branchNamed(t, r.context.plan, b.ID).Material.Root
					from, count := start.consumed[bi], cuts[len(s.Widths)+bi]
					gs := part.Paragraphs()
					if part.SelectedRoot().Box() != root || len(gs) != 1 || gs[0].From.Offset != uint64(from) || gs[0].To.Offset != uint64(from+count) || gs[0].Output.(pagePayload).text != b.Text[from:from+count] {
						t.Fatal(s.ID, key, "secondary conservation", b.ID)
					}
					for _, box := range part.Containers() {
						if box.Box == root && (box.First != (from == 0) || box.Last != (from+count == len(b.Text))) {
							t.Fatal("secondary split edges", b.ID)
						}
					}
				}
				if pi != len(parts) {
					t.Fatal("extra secondary fragment")
				}
			}
			border := want
			if f.Frame.Flow != "main" {
				border.H += s.Receivers[index-len(s.Widths)].Edges
			}
			if f.Frame.ContentBox != want || f.Frame.BorderBox != border || f.Extent().H != e.occupied[index] {
				t.Fatal(s.ID, key, "geometry", f.Frame, want, f.Extent(), e.occupied)
			}
		}
		info := c.Successor().Info()
		for bi, b := range s.Branches {
			id := branchNamed(t, r.context.plan, b.ID).ID
			if slices.Contains(info.Activated, id) != e.active[bi] || slices.Contains(info.Pending, id) != e.pending[bi] {
				t.Fatal(s.ID, key, "activation", b.ID, info, e)
			}
		}
		for _, receiver := range s.Receivers {
			var expectedHead content.Box
			for bi, b := range s.Branches {
				if b.Channel == receiver.Channel && start.consumed[bi]+cuts[len(s.Widths)+bi] < len(b.Text) {
					expectedHead = branchNamed(t, r.context.plan, b.ID).Material.Root
					break
				}
			}
			head, _ := c.Successor().Bank().First(registers.RegisterID(receiver.Channel))
			if head != expectedHead {
				t.Fatal(s.ID, key, "wrong FIFO remainder", receiver.Channel)
			}
		}
	}
	got := ""
	if report.Best != nil {
		got = fc08Key(fc08Cuts(t, s, r, report.Best))
	}
	if want := fc08Best(s, expected); got != want {
		t.Fatal(s.ID, "winner", got, want)
	}
}
func TestFC08ExhaustiveFixtures(t *testing.T) {
	for _, s := range fc08Scenarios(t) {
		t.Run(s.ID, func(t *testing.T) {
			r, p, _ := fc08Run(t, s)
			input := r.InitialState()
			before, defaults := input.Info(), p.Frames()
			all, err := fc05Explore(t.Context(), r, input, p, 100000)
			if err != nil {
				t.Fatal(err)
			}
			fc08Compare(t, s, fc08Start{}, r, all)
			out, err := r.PageAttempt(t.Context(), input, p.ID())
			if err != nil {
				t.Fatal(err)
			}
			if all.Best == nil {
				if out.Outcome() != NoFit || out.Candidate() != nil {
					t.Fatal(out)
				}
			} else if out.Outcome() != Constructed || !reflect.DeepEqual(out.Candidate().Score(), all.Best.Score()) || !slices.Equal(fc08Cuts(t, s, r, out.Candidate()), fc08Cuts(t, s, r, all.Best)) || !reflect.DeepEqual(out.Candidate().Successor().Info(), all.Best.Successor().Info()) {
				t.Fatal("public attempt differs")
			}
			if !reflect.DeepEqual(before, input.Info()) || !reflect.DeepEqual(defaults, p.Frames()) {
				t.Fatal("mutated inputs")
			}
			best := ""
			if all.Best != nil {
				best = fc08Key(fc08Cuts(t, s, r, all.Best))
			}
			t.Logf("best=%s choices=%d work=%+v total=%d", best, len(all.Choices), all.Work, all.Work.total())
			if s.Best != best || s.Choices != len(all.Choices) || s.Work != all.Work {
				t.Fatal("reviewed expectation changed")
			}
		})
	}
}
func TestFC08ExhaustiveGrid(t *testing.T) {
	cases, choices := 0, 0
	for _, height := range []float32{30, 40, 60} {
		for _, widths := range [][]float32{{50}, {100}, {50, 100}, {100, 50}} {
			for _, transitive := range []bool{false, true} {
				for _, reverse := range []bool{false, true} {
					for _, mixed := range []bool{false, true} {
						s := fc08Scenario{ID: fmt.Sprint(height, widths, transitive, reverse, mixed), Main: "ABCD", Height: height, Widths: widths, Receivers: []fc08Receiver{{Channel: "notes", Width: 50, Preferred: 10, Minimum: 10}, {Channel: "figures", Width: 100, Preferred: 10, Minimum: 10, Unmarked: mixed}}, Branches: []fc08Branch{{ID: "a", Channel: "notes", Owner: "main", fc05Note: fc05Note{Text: "ab", Anchor: 2}}, {ID: "b", Channel: "figures", Owner: "main", fc05Note: fc05Note{Text: "cde", Anchor: 4}}}, Carry: 10, Split: 3, ReverseReceivers: reverse, SecondaryFirst: reverse}
						if transitive {
							s.Branches[1].Owner = "a"
							s.Branches[1].Anchor = 2
						}
						if reverse {
							slices.Reverse(s.Branches)
						}
						r, p, _ := fc08Run(t, s)
						all, err := fc05Explore(t.Context(), r, r.InitialState(), p, 100000)
						if err != nil {
							t.Fatal(s.ID, err)
						}
						fc08Compare(t, s, fc08Start{}, r, all)
						cases++
						choices += len(all.Choices)
					}
				}
			}
		}
	}
	t.Logf("%d cases, %d accepted arrangements", cases, choices)
	if cases != 96 || choices != 1196 {
		t.Fatal("grid coverage changed", cases, choices)
	}
}
