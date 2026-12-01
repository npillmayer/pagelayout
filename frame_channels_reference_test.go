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

type fc08Branch struct {
	ID, Channel, Owner string
	fc05Note
}
type fc08Receiver struct {
	Channel                                   string
	Width, Preferred, Minimum, Maximum, Edges float32
	Unmarked                                  bool
}
type fc08Scenario struct {
	ID, Main                         string
	Height                           float32
	Widths                           []float32
	Receivers                        []fc08Receiver // visual stack order, independent of source order
	Branches                         []fc08Branch   // authored register order, never ownership sorted
	ReverseReceivers, SecondaryFirst bool
	Carry, Split                     uint64
	Best                             string
	Choices                          int
	Work                             constrainedWork
}

func fc08Scenarios(t *testing.T) []fc08Scenario {
	t.Helper()
	data, err := os.ReadFile("testdata/frame-constraints/channels.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Units string
		Cases []fc08Scenario
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err := d.Decode(&table); err != nil {
		t.Fatal(err)
	}
	if table.Units != "css-px" {
		t.Fatal("fixture units")
	}
	return table.Cases
}

func fc08Text(s fc08Scenario, owner, text string) string {
	var out strings.Builder
	for i, ch := range text {
		target := ""
		for _, b := range s.Branches {
			if b.Owner == owner && b.Anchor == i+1 {
				target = b.ID
				break
			}
		}
		if target == "" {
			out.WriteRune(ch)
		} else {
			fmt.Fprintf(&out, `<a data-flow-anchor href="#%s">%c</a>`, target, ch)
		}
	}
	return out.String()
}
func fc08HTML(s fc08Scenario) string {
	var out strings.Builder
	out.WriteString(`<body style="hyphens:none">`)
	out.WriteString(fc08Text(s, "main", s.Main))
	for _, b := range s.Branches {
		fmt.Fprintf(&out, `<aside id="%s" style="flow-into:%s;margin-top:%gpx;margin-bottom:%gpx;padding-top:%gpx;padding-bottom:%gpx;border-top:%gpx solid;border-bottom:%gpx solid">%s</aside>`, b.ID, b.Channel, b.MarginTop, b.MarginBottom, b.PaddingTop, b.PaddingBottom, b.BorderTop, b.BorderBottom, fc08Text(s, b.ID, b.Text))
	}
	out.WriteString(`</body>`)
	return out.String()
}

// All secondary border boxes stack below main. An unmarked receiver's authored
// equation gives it the same border height as the marked receiver; no selected
// material requirement may be supplied for it.
type fc08Loader struct{ receivers []fc08Receiver }

func (l fc08Loader) BeginTemplate(in template.ConstraintInput) (template.ConstraintSession, error) {
	system := &template.ConstraintSystem{Solver: polyn.NewLinEqSolver(), Boxes: map[template.FrameID]*boxeq.Box{}}
	byFlow := map[string]*boxeq.Box{}
	for _, f := range in.Frames() {
		b, err := boxeq.NewBox(system.Solver)
		if err != nil {
			return nil, err
		}
		system.Boxes[f.ID], byFlow[f.Flow] = b, b
	}
	var marked *boxeq.Box
	for _, r := range l.receivers {
		if !r.Unmarked {
			marked = byFlow[r.Channel]
			break
		}
	}
	for _, f := range in.Frames() {
		b := system.Boxes[f.ID]
		c := b.Constrain().Left(boxeq.Const(float64(f.BorderBox.X))).Width(float64(f.BorderBox.W))
		if f.Flow == "main" {
			c.Top(boxeq.Const(0)).Bottom(byFlow[l.receivers[0].Channel].Top())
		} else {
			for i, r := range l.receivers {
				if r.Channel != f.Flow {
					continue
				}
				if i+1 == len(l.receivers) {
					c.Bottom(boxeq.Const(float64(in.Page().Height)))
				} else {
					c.Bottom(byFlow[l.receivers[i+1].Channel].Top())
				}
				if r.Unmarked {
					c.Equal(b.Height(), marked.Height())
				}
			}
		}
		if err := c.Err(); err != nil {
			return nil, err
		}
	}
	return &fc05Session{system}, nil
}
func fc08Catalog(t *testing.T, s fc08Scenario) *template.Catalog {
	t.Helper()
	catalog, err := template.Load(strings.NewReader(fc08Collection(s)), template.LoadOptions{Constraints: fc08Loader{s.Receivers}})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func fc08Collection(s fc08Scenario) string {
	var main, secondary strings.Builder
	x := float32(0)
	for i, width := range s.Widths {
		fmt.Fprintf(&main, `<div id="main%d" style="position:fixed;left:%gpx;top:0;width:%gpx;height:10px;flow-from:main"></div>`, i+1, x, width)
		x += width + 10
	}
	rs := slices.Clone(s.Receivers)
	if s.ReverseReceivers {
		slices.Reverse(rs)
	}
	for _, r := range rs {
		attr, maxCSS := ` data-frame-sizing="content-height"`, ""
		if r.Unmarked {
			attr = ""
		}
		if r.Maximum > 0 {
			maxCSS = fmt.Sprintf("max-height:%gpx;", r.Maximum)
		}
		fmt.Fprintf(&secondary, `<div id="%s"%s style="position:fixed;left:0;top:0;width:%gpx;height:%gpx;min-height:%gpx;padding-bottom:%gpx;%sflow-from:%s"></div>`, r.Channel, attr, r.Width, r.Preferred, r.Minimum, r.Edges, maxCSS, r.Channel)
	}
	frames := main.String() + secondary.String()
	if s.SecondaryFirst {
		frames = secondary.String() + main.String()
	}
	pageWidth := x - 10
	for _, r := range s.Receivers {
		pageWidth = max(pageWidth, r.Width)
	}
	return fmt.Sprintf(`<body><template id="cross" data-type="page"><div style="width:%gpx;height:%gpx">%s</div></template>`, pageWidth, s.Height, frames)
}
func fc08RunSource(t *testing.T, s fc08Scenario, source string) (*Pagination, *template.Template, *pageBackend) {
	t.Helper()
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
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
	for _, branch := range s.Branches {
		if branch.Zero {
			zero[branchNamed(t, plan, branch.ID).Material.Tree] = true
		}
	}
	catalog := fc08Catalog(t, s)
	policy := LossPolicy{Page: 1, Underfill: 100, Carry: s.Carry, OneLineSplit: s.Split}
	r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: fc05TextBackend{b, zero}, Policy: &policy})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := catalog.Lookup("cross")
	return r, p, b
}
func fc08Run(t *testing.T, s fc08Scenario) (*Pagination, *template.Template, *pageBackend) {
	t.Helper()
	return fc08RunSource(t, s, fc08HTML(s))
}

type fc08Start struct {
	main     int
	consumed []int
	active   []bool
}
type fc08Expected struct {
	cuts                           []int     // main receivers, then authored branches, counts placed on this page
	heights, occupied              []float32 // main receivers, then visual secondary stack
	active, pending                []bool
	underfill, split, carry, total uint64
}

func fc08Key(cuts []int) string {
	parts := make([]string, len(cuts))
	for i, c := range cuts {
		parts[i] = fmt.Sprint(c)
	}
	return strings.Join(parts, "/")
}

// Enumerate Cartesian byte cuts without fitting, solving, activation or scoring
// helpers from production. Width-dependent line cuts and FIFO feasibility are
// scalar arithmetic. The ownership closure uses authored IDs and placed ranges.
func fc08Reference(s fc08Scenario, start fc08Start) map[string]fc08Expected {
	if start.consumed == nil {
		start.consumed = make([]int, len(s.Branches))
	}
	if start.active == nil {
		start.active = make([]bool, len(s.Branches))
	}
	nmain := len(s.Widths)
	cuts := make([]int, nmain+len(s.Branches))
	results := map[string]fc08Expected{}
	var enumerate func(int)
	enumerate = func(index int) {
		if index < len(cuts) {
			limit := 0
			if index < nmain {
				limit = len(s.Main) - start.main
				for i := 0; i < index; i++ {
					limit -= cuts[i]
				}
			} else {
				bi := index - nmain
				limit = len(s.Branches[bi].Text) - start.consumed[bi]
			}
			for count := 0; count <= limit; count++ {
				cuts[index] = count
				enumerate(index + 1)
			}
			return
		}
		e := fc08Expected{cuts: slices.Clone(cuts), heights: make([]float32, nmain+len(s.Receivers)), occupied: make([]float32, nmain+len(s.Receivers)), active: slices.Clone(start.active), pending: make([]bool, len(s.Branches))}
		total, mainCount := 0, 0
		for _, c := range cuts {
			total += c
		}
		if total == 0 {
			return
		}
		remaining := len(s.Main) - start.main
		finish := -1
		for i, w := range s.Widths {
			c, per := cuts[i], max(1, int(w)/50)
			if !fc07Legal(c, remaining, per) {
				return
			}
			e.occupied[i] = float32((c+per-1)/per) * 10
			if c > 0 && e.occupied[i] == 10 && (start.main+mainCount > 0 || c < remaining) {
				e.split += s.Split
			}
			mainCount += c
			remaining -= c
			if remaining == 0 && c > 0 {
				finish = i
			}
		}
		receiver := map[string]int{}
		for i, r := range s.Receivers {
			receiver[r.Channel] = i
		}
		for i, r := range s.Receivers {
			previous := float32(0)
			stopped := false
			for bi, b := range s.Branches {
				if b.Channel != r.Channel {
					continue
				}
				from, count := start.consumed[bi], cuts[nmain+bi]
				left := len(b.Text) - from
				if left == 0 {
					continue
				}
				if stopped && count > 0 {
					return
				}
				if count < left {
					stopped = true
				}
				per := max(1, int(r.Width)/50)
				if !fc07Legal(count, left, per) {
					return
				}
				if count == 0 {
					continue
				}
				var top, bottom, mt, mb float32
				if from == 0 {
					top = b.PaddingTop + b.BorderTop
					mt = b.MarginTop
				}
				if count == left {
					bottom = b.PaddingBottom + b.BorderBottom
					mb = b.MarginBottom
				}
				lines := (count + per - 1) / per
				height := float32(lines) * 10
				if b.Zero {
					height = 0
				}
				e.occupied[nmain+i] += max(previous, mt) + top + height + bottom
				previous = mb
				if lines == 1 && (from > 0 || count < left) {
					e.split += s.Split
				}
			}
			e.occupied[nmain+i] += previous
			if !r.Unmarked {
				h := max(e.occupied[nmain+i], r.Minimum)
				if h == 0 {
					h = r.Preferred
				}
				e.heights[nmain+i] = h
			}
		}
		for i, r := range s.Receivers {
			if r.Unmarked {
				for j, m := range s.Receivers {
					if !m.Unmarked {
						e.heights[nmain+i] = e.heights[nmain+j] + m.Edges - r.Edges
						break
					}
				}
			}
		}
		mainHeight := s.Height
		for i, r := range s.Receivers {
			h := e.heights[nmain+i]
			if h <= 0 || h < r.Minimum || r.Maximum > 0 && h > r.Maximum || e.occupied[nmain+i] > h {
				return
			}
			mainHeight -= h + r.Edges
		}
		if mainHeight <= 0 {
			return
		}
		for i := range s.Widths {
			e.heights[i] = mainHeight
			if e.occupied[i] > mainHeight {
				return
			}
		}
		byID := map[string]int{}
		for i, b := range s.Branches {
			byID[b.ID] = i
		}
		for changed := true; changed; {
			changed = false
			for i, b := range s.Branches {
				if e.active[i] {
					continue
				}
				hit := false
				if b.Owner == "main" {
					hit = b.Anchor > start.main && b.Anchor <= start.main+mainCount
				} else {
					oi := byID[b.Owner]
					hit = e.active[oi] && b.Anchor > start.consumed[oi] && b.Anchor <= start.consumed[oi]+cuts[nmain+oi]
				}
				if hit {
					e.active[i] = true
					changed = true
				}
			}
		}
		pendingChannels := map[string]bool{}
		for i, b := range s.Branches {
			if cuts[nmain+i] > 0 && !e.active[i] {
				return
			}
			if start.active[i] && start.consumed[i] < len(b.Text) {
				pendingChannels[b.Channel] = true
			}
			if e.active[i] && start.consumed[i]+cuts[nmain+i] < len(b.Text) {
				e.pending[i] = true
				e.carry += s.Carry
			}
		}
		numerator, denominator := new(big.Rat), new(big.Rat)
		add := func(width, height, used float32, exempt bool) {
			w := new(big.Rat).SetFloat64(float64(width))
			h := new(big.Rat).SetFloat64(float64(height))
			denominator.Add(denominator, new(big.Rat).Mul(w, h))
			if exempt {
				return
			}
			d := new(big.Rat).SetFloat64(float64(height - used))
			term := new(big.Rat).Mul(d, d)
			term.Mul(term, w)
			term.Quo(term, h)
			numerator.Add(numerator, term)
		}
		if start.main < len(s.Main) {
			for i, w := range s.Widths {
				add(w, e.heights[i], e.occupied[i], finish >= 0 && i >= finish)
			}
		}
		for channel := range pendingChannels {
			i := receiver[channel]
			add(s.Receivers[i].Width, e.heights[nmain+i], e.occupied[nmain+i], false)
		}
		if denominator.Sign() > 0 {
			numerator.Quo(numerator, denominator)
			numerator.Mul(numerator, big.NewRat(100, 1))
			e.underfill = roundReferenceLoss(numerator)
		}
		e.total = 1 + e.underfill + e.split + e.carry
		results[fc08Key(cuts)] = e
	}
	enumerate(0)
	return results
}
func fc08Best(s fc08Scenario, all map[string]fc08Expected) string {
	key := ""
	var best *fc08Expected
	for k, e := range all {
		prefer := best == nil
		if !prefer {
			a, b := 0, 0
			for i := range s.Widths {
				a += e.cuts[i]
				b += best.cuts[i]
			}
			order := slices.Compare(e.cuts[len(s.Widths):], best.cuts[len(s.Widths):])
			prefer = e.total < best.total || e.total == best.total && (a > b || a == b && (order > 0 || order == 0 && e.cuts[0] > best.cuts[0]))
		}
		if prefer {
			copy := e
			best = &copy
			key = k
		}
	}
	return key
}
