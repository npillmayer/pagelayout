package pagelayout

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc00PageFixtures struct {
	Units    string
	Baseline struct {
		Template, Content string
		TemplateID        string `json:"template_id"`
		Policy            LossPolicy
		Frames            [][4]float32
		Pages             []struct {
			Text                           string
			From, To                       uint64
			PageLoss                       uint64 `json:"page_loss"`
			Underfill, Split, Carry, Total uint64
			MissingMain                    uint64 `json:"missing_main"`
			SpanComplete                   bool   `json:"span_complete"`
		}
	}
	Sources []struct {
		File     string
		Channels []string
		Owners   map[string]string
		Queues   map[string][]string
	}
	Arrangements []struct {
		ID, Outcome             string
		Allocation, Notes, Main float64
		Anchor                  float64
		Selected                bool `json:"selected_target"`
	}
	Selection struct {
		Status, Selected  string
		Width             float64
		MainHeight        float64  `json:"main_height"`
		NotesHeight       float64  `json:"notes_height"`
		HighCarryPolicy   uint64   `json:"high_carry_policy"`
		HighCarryTotals   []uint64 `json:"high_carry_totals"`
		HighCarrySelected string   `json:"high_carry_selected"`
		Alternatives      []struct {
			ID                      string
			MainOccupied            float64 `json:"main_occupied"`
			NotesOccupied           float64 `json:"notes_occupied"`
			Pending                 []string
			Underfill, Carry, Total uint64
		}
	}
	FutureProtocols []struct{ ID, Gate, Expect string } `json:"future_protocols"`
}

func fc00Pages(t *testing.T) fc00PageFixtures {
	t.Helper()
	b, err := os.ReadFile("testdata/frame-constraints/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures fc00PageFixtures
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(&fixtures); err != nil {
		t.Fatal(err)
	}
	if fixtures.Units != "css-px" {
		t.Fatal("fixture units")
	}
	return fixtures
}

func fc00Source(t *testing.T, name string) *content.Document {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata/frame-constraints", name))
	if err != nil {
		t.Fatal(err)
	}
	d, err := content.Load(strings.NewReader(string(b)), content.LoadOptions{SourceName: name})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFC00FixedPaginationBaseline(t *testing.T) {
	want := fc00Pages(t).Baseline
	d := fc00Source(t, want.Content)
	plan, err := Plan(d)
	if err != nil {
		t.Fatal(err)
	}
	b := &pageBackend{}
	prepared, session, err := content.Prepare(d, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	catalog, err := template.LoadFS(os.DirFS("."), filepath.ToSlash(filepath.Clean(filepath.Join("testdata/frame-constraints", want.Template))))
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: b, Policy: &want.Policy})
	if err != nil {
		t.Fatal(err)
	}
	initial := r.InitialState()
	before := initial.Info()
	state := initial
	var frozen []*Page
	for i, expected := range want.Pages {
		c := attempt(t, r, state, want.TemplateID)
		p := c.Page()
		if p.Number() != uint64(i+1) || p.Template() != want.TemplateID || pageText(p) != expected.Text {
			t.Fatal("fixed page sequence changed", i, pageText(p))
		}
		frames := p.Frames()
		if len(frames) != len(want.Frames) {
			t.Fatal("fixed frame count changed")
		}
		for j, frame := range frames {
			r := frame.Frame.ContentBox
			if [4]float32{r.X, r.Y, r.W, r.H} != want.Frames[j] || frame.Frame.BorderBox != r {
				t.Fatal("fixed geometry changed", frame.Frame)
			}
		}
		paragraphs := frames[0].Fragments()[0].Paragraphs()
		if len(paragraphs) != 1 || paragraphs[0].From.Offset != expected.From || paragraphs[0].To.Offset != expected.To {
			t.Fatal("fixed prefix/remainder changed", paragraphs)
		}
		score := c.Score()
		got := []uint64{score.Page.Info().Units, score.Underfill.Info().Units, score.Split.Info().Units, score.Carry.Info().Units, score.MissingMain.Info().Units, score.Total.Info().Units}
		costs := []uint64{expected.PageLoss, expected.Underfill, expected.Split, expected.Carry, expected.MissingMain, expected.Total}
		if !slices.Equal(got, costs) {
			t.Fatal("fixed score changed", got, costs)
		}
		state = c.Successor()
		if state.SpanComplete() != expected.SpanComplete {
			t.Fatal("fixed completion changed")
		}
		frozen = append(frozen, p)
	}
	if !reflect.DeepEqual(initial.Info(), before) || b.prepared != 1 || !state.SpanComplete() {
		t.Fatal("fixed input/preparation changed")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	for i, p := range frozen {
		if pageText(p) != want.Pages[i].Text {
			t.Fatal("frozen page invalidated")
		}
	}
}

func TestFC00SourceOwnershipFixtures(t *testing.T) {
	for _, tc := range fc00Pages(t).Sources {
		t.Run(tc.File, func(t *testing.T) {
			d := fc00Source(t, tc.File)
			p, err := Plan(d)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Channels(), tc.Channels) {
				t.Fatal("channels", d.Channels())
			}
			labels := map[BranchID]string{}
			queues := map[string][]string{}
			for _, branch := range p.Branches() {
				if branch.Channel == "main" {
					labels[branch.ID] = "main"
				} else {
					labels[branch.ID] = sourceLabel(d, branch.Material.Source)
					queues[branch.Channel] = append(queues[branch.Channel], labels[branch.ID])
				}
			}
			owners := map[string]string{}
			for _, anchor := range p.Anchors() {
				owners[labels[anchor.Target]] = labels[anchor.OwnerBranch]
			}
			if !reflect.DeepEqual(owners, tc.Owners) || !reflect.DeepEqual(queues, tc.Queues) {
				t.Fatal("source ownership/order changed", owners, queues)
			}
		})
	}
}

func TestFC00ArrangementAndScoringExpectations(t *testing.T) {
	table := fc00Pages(t)
	for _, tc := range table.Arrangements {
		if tc.Allocation-tc.Notes != tc.Main || tc.Main <= 0 || tc.Notes <= 0 {
			t.Fatal("invalid hand-authored allocation", tc.ID)
		}
		// This is a synthetic anchor coordinate, not a substitute for source
		// coverage or production activation validation in FC-06.
		if (tc.Selected && tc.Anchor > tc.Main) != (tc.Outcome == "invalid-activation") {
			t.Fatal("activation expectation", tc.ID)
		}
	}
	s := table.Selection
	for _, highCarry := range []bool{false, true} {
		policy := table.Baseline.Policy
		if highCarry {
			policy.Carry = s.HighCarryPolicy
		}
		var best Loss
		var selected string
		for i, alt := range s.Alternatives {
			facts := PageAssessment{MainRemaining: true, Frames: []FrameAssessment{
				{Channel: "main", Width: s.Width, Height: s.MainHeight, Occupied: alt.MainOccupied},
				{Channel: "notes", Width: s.Width, Height: s.NotesHeight, Occupied: alt.NotesOccupied},
			}}
			for j := range alt.Pending {
				facts.PendingAfter = append(facts.PendingAfter, PendingTarget{ID: BranchID(j + 1), Channel: "notes"})
			}
			score, err := AssessPage(policy, facts)
			if err != nil {
				t.Fatal(err)
			}
			want := alt.Total
			if highCarry {
				want = s.HighCarryTotals[i]
			}
			if score.Total.Info().Units != want || score.Underfill.Info().Units != alt.Underfill || !highCarry && score.Carry.Info().Units != alt.Carry {
				t.Fatal("scoring contract changed", alt.ID, score, want)
			}
			if i == 0 || score.Total.Compare(best) < 0 {
				best, selected = score.Total, alt.ID
			}
		}
		want := s.Selected
		if highCarry {
			want = s.HighCarrySelected
		}
		if selected != want {
			t.Fatal("shorter-prefix tradeoff", selected, want)
		}
	}
	for _, protocol := range table.FutureProtocols {
		if protocol.ID == "" || protocol.Gate == "" || protocol.Expect == "" {
			t.Fatal("incomplete future protocol")
		}
	}
}
