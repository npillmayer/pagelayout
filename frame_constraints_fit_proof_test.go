package pagelayout_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	page "github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

func fc09FragmentSignature(t *testing.T, f *prep.Fragment) string {
	t.Helper()
	type group struct {
		Info   paragraph.PrefixInfo
		Proof  *render.ParagraphProof
		X, Y   float32
		Atomic bool
	}
	var groups []group
	renderer := renderot.New()
	for _, id := range f.Groups() {
		g, _ := f.Group(id)
		p, err := render.BuildFragmentProof(render.FragmentInput{Fragment: g.Paragraph, Text: g.Input.Text}, render.Services{Backend: renderer, Identity: renderer})
		if err != nil {
			t.Fatal(err)
		}
		groups = append(groups, group{g.Info, p, g.X, g.Y, g.Input.ParentAtomic.Valid()})
	}
	b, err := json.Marshal(groups)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func fc09Fit(t *testing.T, p *content.PreparedSnapshot, s *content.PreparationSession, f *content.Fitter, w, h float32, cp content.FitContinuation) []prep.FitAlternative {
	t.Helper()
	all, err := prep.Fit(t.Context(), p, s, f, prep.FitRequest{FitRequest: content.FitRequest{Width: w, Height: h, Continuation: cp}, Breaker: paragraph.FirstFit})
	if err != nil {
		t.Fatal(err)
	}
	return all
}
func TestFC09RealCeilingContinuationCoverage(t *testing.T) {
	recipe := &proofRecipe{}
	backend := pinnedProofBackend(t, recipe)
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none;font-size:20px">`+strings.Repeat("Office text flows across receivers. ", 3)+`</body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, s, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, err := content.NewFitter(p, s, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	shapes := recipe.shapes
	checked := 0
	for _, widths := range [][2]float32{{100, 160}, {160, 100}} {
		high := fc09Fit(t, p, s, f, widths[0], 320, content.FitContinuation{})
		for _, height := range []float32{32, 64, 96} {
			for _, low := range fc09Fit(t, p, s, f, widths[0], height, content.FitContinuation{}) {
				key := fc09FragmentSignature(t, low.Fragment())
				matched := false
				for _, ceiling := range high {
					if fc09FragmentSignature(t, ceiling.Fragment()) != key {
						continue
					}
					matched = true
					if !low.Complete() {
						suffixes := func(cp content.FitContinuation) []string {
							var keys []string
							for _, a := range fc09Fit(t, p, s, f, widths[1], 96, cp) {
								keys = append(keys, fc09FragmentSignature(t, a.Fragment()))
							}
							return keys
						}
						if !slices.Equal(suffixes(low.Continuation()), suffixes(ceiling.Continuation())) {
							t.Fatal("ceiling changed continuation behavior")
						}
					}
					break
				}
				if !matched {
					t.Fatal("ceiling lost real prefix", widths, height)
				}
				checked++
			}
		}
	}
	if checked != 12 || recipe.shapes != shapes {
		t.Fatal("missing coverage or repeated shaping")
	}
	t.Logf("checked %d low-height prefixes and their unequal-width continuations", checked)
}

func fc09HeightTemplate(t *testing.T, width float32) *template.Catalog {
	t.Helper()
	html := fmt.Sprintf(`<body><template id="resolved" data-type="page"><div style="width:%gpx;height:160px"><div style="position:fixed;left:0;top:0;width:%gpx;height:120px;flow-from:main"></div><div data-frame-sizing="content-height" style="position:fixed;left:0;bottom:0;width:%gpx;height:40px;min-height:1px;flow-from:notes"></div></div></template>`, width, width, width)
	catalog, err := template.Load(strings.NewReader(html), template.LoadOptions{Constraints: constraintExampleLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}
func fc09ResolvedFrame(t *testing.T, c *template.Catalog, mainHeight float32) template.FrameInfo {
	t.Helper()
	tpl, _ := c.Lookup("resolved")
	g, err := tpl.ResolveHeights(t.Context(), []template.HeightRequirement{{Frame: 2, Occupied: 160 - mainHeight}})
	if err != nil || g.Outcome() != template.GeometryResolved {
		t.Fatal(g, err)
	}
	return g.Frames()[0]
}

type fc09CountFitter struct {
	content.GroupFitter
	calls int
}

func (f *fc09CountFitter) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	f.calls++
	return f.GroupFitter.FitGroup(ctx, h, r, yield)
}

// Soft hyphens and atomics exercise the geometry/fitting boundary explicitly.
// This proof does not admit them to the constrained PageAttempt profile.
func fc09ResolvedFitProof(t *testing.T, manual bool) []string {
	t.Helper()
	recipe := &proofRecipe{}
	backend := pinnedProofBackend(t, recipe)
	source := `<body style="font-size:20px;hyphens:none"><span style="display:inline-block;width:50%;padding:1px">One</span> <span style="display:inline-block;width:50%;padding:1px">Two</span><aside id="n" style="flow-into:notes">Note.</aside></body>`
	firstWidth, lastWidth := float32(100), float32(160)
	// The atomic root needs an owner only for the public pagination rejection.
	source = strings.Replace(source, `>One<`, `><a href="#n" data-flow-anchor>One</a><`, 1)
	if manual {
		source = `<body style="font-size:20px;hyphens:manual"><a href="#n" data-flow-anchor>co&shy;operate</a><aside id="n" style="flow-into:notes">Note.</aside></body>`
		firstWidth, lastWidth = 30, 140
	}
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, s, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, err := content.NewFitter(p, s, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	narrow, wide := fc09HeightTemplate(t, firstWidth), fc09HeightTemplate(t, lastWidth)
	a, z := fc09ResolvedFrame(t, narrow, 40), fc09ResolvedFrame(t, wide, 100)
	first := fc09Fit(t, p, s, f, a.ContentBox.W, a.ContentBox.H, content.FitContinuation{})
	if len(first) == 0 || first[0].Complete() {
		t.Fatal("missing partial fit", manual)
	}
	prefix := first[0]
	before := fc09FragmentSignature(t, prefix.Fragment())
	geometry := prefix.Fragment().Geometry()
	shapes, discoveries := recipe.shapes, recipe.discoveries
	last := fc09Fit(t, p, s, f, z.ContentBox.W, z.ContentBox.H, prefix.Continuation())
	if len(last) == 0 || !last[0].Complete() {
		t.Fatal("unfitted suffix", manual)
	}
	suffix := last[0]
	if recipe.shapes != shapes || recipe.discoveries != discoveries || before != fc09FragmentSignature(t, prefix.Fragment()) || !reflect.DeepEqual(geometry, prefix.Fragment().Geometry()) {
		t.Fatal("resumption repeated shaping or changed prefix")
	}
	var outer []prep.FragmentGroup
	replacements := [2]int{}
	events := 0
	for i, alternative := range []prep.FitAlternative{prefix, suffix} {
		if alternative.Fragment().Extent().H > []float32{a.ContentBox.H, z.ContentBox.H}[i] || alternative.Fragment().Extent().W > []float32{a.ContentBox.W, z.ContentBox.W}[i] {
			t.Fatal("overflow")
		}
		for _, id := range alternative.Fragment().Groups() {
			g, _ := alternative.Fragment().Group(id)
			events += len(g.Events)
			if !g.Input.ParentAtomic.Valid() {
				outer = append(outer, g)
			}
			for _, c := range g.Coverage {
				if c.Coverage.Kind == paragraph.ReplacementCoverage {
					replacements[i]++
				}
			}
		}
	}
	if len(outer) != 2 || events != 1 {
		t.Fatal("source/event conservation", len(outer), events)
	}
	if cmp, ok := outer[0].Info.To.Compare(outer[1].Info.From); !ok || cmp != 0 {
		t.Fatal("lost exact carry")
	}
	if outer[1].Info.To.Offset != uint64(len(outer[0].Input.Text)) {
		t.Fatal("lost suffix")
	}
	if manual {
		if replacements[0] == 0 || replacements[1] == 0 || discoveries != 1 {
			t.Fatal("manual replacement carry missing", replacements, discoveries)
		}
	} else {
		atomics := outer[0].Input.Atomics
		if len(atomics) != 2 || geometry[atomics[0]].Content.W != 50 || suffix.Fragment().Geometry()[atomics[1]].Content.W != 80 {
			t.Fatal("atomic interiors not rebound")
		}
		if _, ok := suffix.Fragment().Geometry()[atomics[0]]; ok {
			t.Fatal("consumed interior replayed")
		}
	}
	plan, err := page.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	counter := &fc09CountFitter{GroupFitter: prep.FittingAdapter()}
	run, err := page.NewPagination(page.PaginationConfig{Plan: plan, Catalog: narrow, Prepared: p, Session: s, Fitter: counter})
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := run.PageAttempt(t.Context(), run.InitialState(), "resolved")
	if !errors.Is(err, page.ErrUnsupported) || rejected.Candidate() != nil || counter.calls != 0 {
		t.Fatal("broadened dynamic profile", err)
	}
	tpl, _ := narrow.Lookup("resolved")
	invalid, err := tpl.ResolveHeights(t.Context(), []template.HeightRequirement{{Frame: 2, Occupied: 160}})
	if err != nil || invalid.Outcome() != template.GeometryRejected {
		t.Fatal("physical rejection", invalid, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return []string{fc09FragmentSignature(t, prefix.Fragment()), fc09FragmentSignature(t, suffix.Fragment())}
}
func TestFC09ResolvedManualAndAtomicFit(t *testing.T) {
	for _, manual := range []bool{false, true} {
		name := "atomics"
		if manual {
			name = "manual"
		}
		t.Run(name, func(t *testing.T) {
			a := fc09ResolvedFitProof(t, manual)
			b := fc09ResolvedFitProof(t, manual)
			if !slices.Equal(a, b) {
				t.Fatal("fresh/reused prefix output differs")
			}
		})
	}
}
