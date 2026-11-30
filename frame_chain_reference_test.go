package pagelayout

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc07Scenario struct {
	ID                                                   string
	Height, Preferred, Minimum, Maximum, Gap, NotesEdges float32
	Widths, MainEdges, MainMinimum, MainMaximum          [2]float32
	Main                                                 string
	Notes                                                []fc05Note
	Reverse, NotesFirst                                  bool
	Carry, Split                                         uint64
	Best                                                 string
	Choices                                              int
	Work                                                 constrainedWork
}

func fc07Scenarios(t *testing.T) []fc07Scenario {
	t.Helper()
	f, err := os.Open("testdata/frame-constraints/chains.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var table struct {
		Units string
		Cases []fc07Scenario
	}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(&table); err != nil {
		t.Fatal(err)
	}
	if table.Units != "css-px" {
		t.Fatal("fixture units")
	}
	return table.Cases
}

// The loader supplies explicit column relationships, independent of exploration.
// Horizontal source preferences stay fixed; visual position never orders flow.
type fc07Loader struct{ gap float64 }

func (l fc07Loader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	s := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	var notes template.FrameID
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(s.Solver)
		if err != nil {
			return nil, err
		}
		s.Boxes[f.ID] = b
		if f.Flow == "notes" {
			notes = f.ID
		}
	}
	for _, f := range in.Frames() {
		c := s.Boxes[f.ID].Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
		if f.Flow == "main" {
			c.Top(boxeq.Const(0)).Bottom(s.Boxes[notes].Top().Minus(l.gap))
		} else {
			c.Bottom(boxeq.Const(float64(in.Page().Height)))
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &fc05Session{s}, nil
}
func fc07Catalog(t *testing.T, s fc07Scenario) *template.Catalog {
	t.Helper()
	x := [2]float32{0, s.Widths[0] + 10}
	if s.Reverse {
		x = [2]float32{s.Widths[1] + 10, 0}
	}
	maxCSS := func(v float32) string {
		if v > 0 {
			return fmt.Sprintf("max-height:%gpx;", v)
		}
		return ""
	}
	var main strings.Builder
	for i := range 2 {
		fmt.Fprintf(&main, `<div style="position:fixed;left:%gpx;top:0;width:%gpx;height:%gpx;padding-top:%gpx;min-height:%gpx;%sflow-from:main"></div>`, x[i], s.Widths[i], s.Height-s.Preferred-s.NotesEdges-s.Gap-s.MainEdges[i], s.MainEdges[i], s.MainMinimum[i], maxCSS(s.MainMaximum[i]))
	}
	notes := fmt.Sprintf(`<div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:50px;height:%gpx;padding-bottom:%gpx;min-height:%gpx;%sflow-from:notes"></div>`, s.Preferred, s.NotesEdges, s.Minimum, maxCSS(s.Maximum))
	frames := main.String() + notes
	if s.NotesFirst {
		frames = notes + main.String()
	}
	source := fmt.Sprintf(`<body><template id="chain" data-type="page"><div style="width:%gpx;height:%gpx">%s</div></template>`, s.Widths[0]+s.Widths[1]+10, s.Height, frames)
	c, err := template.Load(strings.NewReader(source), template.LoadOptions{Constraints: fc07Loader{float64(s.Gap)}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func fc07Run(t *testing.T, s fc07Scenario) (*Pagination, *template.Template, *pageBackend) {
	t.Helper()
	doc, err := content.Load(strings.NewReader(fc05HTML(fc05Scenario{Main: s.Main, Notes: s.Notes})), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	b := &pageBackend{widthDependent: true}
	prepared, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	zero := map[content.TreeID]bool{}
	for i, n := range doc.Branches("notes") {
		zero[n.Tree] = s.Notes[i].Zero
	}
	c := fc07Catalog(t, s)
	p, _ := c.Lookup("chain")
	policy := LossPolicy{Page: 1, Underfill: 100, Carry: s.Carry, OneLineSplit: s.Split}
	r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: c, Prepared: prepared, Session: session, Fitter: fc05TextBackend{b, zero}, Policy: &policy})
	if err != nil {
		t.Fatal(err)
	}
	return r, p, b
}

// This reference enumerates independent byte-cut triples, never production Fit,
// ComposeFragments, ResolveHeights, activation, assessment or comparison helpers.
// A line holds floor(width/50) bytes, minimum one; only the final line may be short.
type fc07Expected struct {
	cuts                           [3]int
	mainHeight, occupied           [2]float32
	notesHeight, notesOccupied     float32
	underfill, split, carry, total uint64
	pending                        []int
}

func fc07Key(cuts [3]int) string { return fmt.Sprintf("%d/%d/%d", cuts[0], cuts[1], cuts[2]) }
func fc07Legal(count, remaining, per int) bool {
	return count == 0 || count == remaining || count%per == 0
}
func fc07Reference(s fc07Scenario, start fc05Start) map[string]fc07Expected {
	if start.notes == nil {
		start.notes = make([]int, len(s.Notes))
	}
	leftMain := len(s.Main) - start.main
	leftNotes := 0
	for i, n := range s.Notes {
		leftNotes += len(n.Text) - start.notes[i]
	}
	results := map[string]fc07Expected{}
	for a := 0; a <= leftMain; a++ {
		per0 := max(1, int(s.Widths[0])/50)
		if !fc07Legal(a, leftMain, per0) {
			continue
		}
		for b := 0; b <= leftMain-a; b++ {
			per1 := max(1, int(s.Widths[1])/50)
			if !fc07Legal(b, leftMain-a, per1) {
				continue
			}
			for n := 0; n <= leftNotes; n++ {
				if a+b+n == 0 {
					continue
				}
				e := fc07Expected{cuts: [3]int{a, b, n}, occupied: [2]float32{float32((a+per0-1)/per0) * 10, float32((b+per1-1)/per1) * 10}}
				consumed := slices.Clone(start.notes)
				todo := n
				var previous float32
				valid := true
				entryNotes := false
				for i, note := range s.Notes {
					count := min(todo, len(note.Text)-start.notes[i])
					todo -= count
					consumed[i] += count
					if note.Anchor <= start.main && start.notes[i] < len(note.Text) {
						entryNotes = true
					}
					if note.Anchor <= start.main+a+b && consumed[i] < len(note.Text) {
						e.pending = append(e.pending, i)
					}
					if count == 0 {
						continue
					}
					if note.Anchor > start.main+a+b {
						valid = false
						break
					}
					var top, bottom, mt, mb float32
					if start.notes[i] == 0 {
						top = note.PaddingTop + note.BorderTop
						mt = note.MarginTop
					}
					if consumed[i] == len(note.Text) {
						bottom = note.PaddingBottom + note.BorderBottom
						mb = note.MarginBottom
					}
					height := float32(count) * 10
					if note.Zero {
						height = 0
					}
					e.notesOccupied += max(previous, mt) + top + height + bottom
					previous = mb
					if count == 1 && (start.notes[i] > 0 || consumed[i] < len(note.Text)) {
						e.split += s.Split
					}
				}
				if !valid {
					continue
				}
				e.notesOccupied += previous
				e.notesHeight = max(e.notesOccupied, s.Minimum)
				if e.notesOccupied == 0 && s.Minimum <= 0 {
					e.notesHeight = s.Preferred
				}
				if e.notesHeight <= 0 || s.Maximum > 0 && e.notesHeight > s.Maximum {
					continue
				}
				finish := -1
				if a+b == leftMain && leftMain > 0 {
					finish = 1
					if a == leftMain {
						finish = 0
					}
				}
				for i, count := range [2]int{a, b} {
					e.mainHeight[i] = s.Height - s.Gap - s.NotesEdges - e.notesHeight - s.MainEdges[i]
					if e.mainHeight[i] <= 0 || e.mainHeight[i] < s.MainMinimum[i] || s.MainMaximum[i] > 0 && e.mainHeight[i] > s.MainMaximum[i] || e.occupied[i] > e.mainHeight[i] {
						valid = false
						break
					}
					from := start.main
					if i == 1 {
						from += a
					}
					if count > 0 && e.occupied[i] == 10 && (from > 0 || from+count < len(s.Main)) {
						e.split += s.Split
					}
				}
				if !valid {
					continue
				}
				// Area-weighted squared underfill, calculated with exact rational numbers.
				sum, area := new(big.Rat), new(big.Rat)
				add := func(width, height, used float32, exempt bool) {
					w := new(big.Rat).SetFloat64(float64(width))
					h := new(big.Rat).SetFloat64(float64(height))
					area.Add(area, new(big.Rat).Mul(w, h))
					if exempt {
						return
					}
					d := new(big.Rat).SetFloat64(float64(height - used))
					term := new(big.Rat).Mul(d, d)
					term.Mul(term, w)
					term.Quo(term, h)
					sum.Add(sum, term)
				}
				if leftMain > 0 {
					for i := range 2 {
						add(s.Widths[i], e.mainHeight[i], e.occupied[i], finish >= 0 && i >= finish)
					}
				}
				if entryNotes {
					add(50, e.notesHeight, e.notesOccupied, false)
				}
				if area.Sign() > 0 {
					sum.Quo(sum, area)
					sum.Mul(sum, big.NewRat(100, 1))
					e.underfill = roundReferenceLoss(sum)
				}
				e.carry = s.Carry * uint64(len(e.pending))
				e.total = 1 + e.underfill + e.split + e.carry
				results[fc07Key(e.cuts)] = e
			}
		}
	}
	return results
}
func fc07Best(all map[string]fc07Expected) string {
	var best *fc07Expected
	key := ""
	for k, e := range all {
		// Synthetic provider order is descending cut length, with empty last.
		// For exact loss/progress ties this visits the larger first-frame cut first.
		if best == nil || e.total < best.total || e.total == best.total && (e.cuts[0]+e.cuts[1] > best.cuts[0]+best.cuts[1] || e.cuts[0]+e.cuts[1] == best.cuts[0]+best.cuts[1] && (e.cuts[2] > best.cuts[2] || e.cuts[2] == best.cuts[2] && e.cuts[0] > best.cuts[0])) {
			copy := e
			best = &copy
			key = k
		}
	}
	return key
}
func TestFC07ReferenceFixtures(t *testing.T) {
	for _, s := range fc07Scenarios(t) {
		all := fc07Reference(s, fc05Start{})
		best := fc07Best(all)
		if best != s.Best {
			t.Errorf("%s: best %s, expected %s (%d choices)", s.ID, best, s.Best, len(all))
		}
		t.Logf("%s: best %s; %d choices", s.ID, best, len(all))
	}
}
