package pagelayout

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

type fc09QualityCase struct {
	name       string
	widths     []int
	heights    []int
	transitive bool
}

func fc09QualityRun(t *testing.T, c fc09QualityCase) *Pagination {
	t.Helper()
	return fc09QualityAuthoringRun(t, c, false)
}

func fc09QualityAuthoringRun(t *testing.T, c fc09QualityCase, declarative bool) *Pagination {
	t.Helper()
	source := `<body style="hyphens:none"><a href="#n" data-flow-anchor>A</a>BCDEFG<aside id="n" style="flow-into:notes">a</aside></body>`
	receivers := []fc08Receiver{{Channel: "notes"}}
	if c.transitive {
		source = `<body style="hyphens:none"><a href="#n" data-flow-anchor>A</a>BCDEFGHIJKLM<aside id="f" style="flow-into:figures">cd</aside><aside id="n" style="flow-into:notes"><a href="#f" data-flow-anchor>a</a>b</aside></body>`
		receivers = append(receivers, fc08Receiver{Channel: "figures"})
	}
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	b := &pageBackend{widthDependent: true}
	p, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	var collection strings.Builder
	if declarative {
		var ids []string
		for i := range c.heights {
			ids = append(ids, fmt.Sprintf("t%d", i))
		}
		collection.WriteString(ca06ChannelBlocks(ids, len(c.widths), receivers))
	}
	collection.WriteString(`<body>`)
	for i, h := range c.heights {
		pageWidth := -10
		for _, w := range c.widths {
			pageWidth += w + 10
		}
		fmt.Fprintf(&collection, `<template id="t%d" data-type="page"><div style="width:%dpx;height:%dpx">`, i, pageWidth, h)
		x := 0
		for j, w := range c.widths {
			fmt.Fprintf(&collection, `<div id="main%d" style="position:fixed;left:%dpx;top:0;width:%dpx;height:10px;flow-from:main"></div>`, j+1, x, w)
			x += w + 10
		}
		// Target receiver precedes its owner in source; the loader retains the
		// intended visual stack. This must not change factual activation.
		for _, r := range slices.Backward(receivers) {
			fmt.Fprintf(&collection, `<div id="%s" data-frame-sizing="content-height" style="position:fixed;left:0;top:0;width:50px;height:10px;min-height:10px;flow-from:%s"></div>`, r.Channel, r.Channel)
		}
		collection.WriteString(`</div></template>`)
	}
	collection.WriteString(`</body>`)
	opts := template.LoadOptions{}
	if !declarative {
		opts.Constraints = fc08Loader{receivers}
	}
	catalog, err := template.Load(strings.NewReader(collection.String()), opts)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewPagination(PaginationConfig{Plan: plan, Catalog: catalog, Prepared: p, Session: session, Fitter: b, Policy: &LossPolicy{Page: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if r.context.beam != 32 {
		t.Fatal("default beam width changed", r.context.beam)
	}
	return r
}

type fc09QualityObservation struct {
	qualityObservation
	Work constrainedWork
}

// Use the production local winner, whose completeness is checked against scalar
// references separately. The global reference visits every template sequence
// without the production beam scheduler, pruning, merging or endpoint shortcuts.
func fc09QualityAttempt(r *Pagination, count *uint64, work *constrainedWork) func(context.Context, State, string) (beamStep[State], error) {
	return func(ctx context.Context, s State, id string) (beamStep[State], error) {
		tpl, _ := r.catalog.Lookup(id)
		m, err := newConstrainedEnumeration(ctx, r, s, tpl)
		if err != nil {
			return beamStep[State]{}, err
		}
		err = m.enumerate()
		*count += m.ordinal
		work.Explore += m.work.Explore
		work.Fit += m.work.Fit
		work.Measure += m.work.Measure
		work.Paragraph += m.work.Paragraph
		work.Alternatives += m.work.Alternatives
		work.Compose += m.work.Compose
		work.Geometry += m.work.Geometry
		if err != nil || m.best == nil {
			return beamStep[State]{}, err
		}
		return beamStep[State]{state: m.best.successor, page: m.best, loss: m.best.score.Total, fit: true}, nil
	}
}

func fc09PositionVector(s State) string {
	var key strings.Builder
	fmt.Fprintf(&key, "%d", s.Info().Span)
	for _, h := range s.Info().Heads {
		p := h.Position.Info()
		fmt.Fprintf(&key, "/%s:%d:%d:%d:%d", h.Channel, h.Branch, p.Order, p.Offset, p.Step)
	}
	return key.String()
}

func TestFC09ConstrainedSearchQuality(t *testing.T) {
	var observations []fc09QualityObservation
	for _, c := range []fc09QualityCase{
		{"repeated-main-notes", []int{50}, []int{40, 40, 40, 40, 40, 40}, false},
		{"transitive-main-chain", []int{50, 100}, []int{40, 40, 40, 40}, true},
		{"strict-bound", []int{50}, []int{30, 60, 60}, false},
		{"exhausted-nonfit", []int{50}, []int{15, 15}, false},
	} {
		r := fc09QualityRun(t, c)
		var count uint64
		var work constrainedWork
		ref := referenceQuality(t, c.name, r.InitialState(), r.catalog.IDs(), State.SpanComplete, fc09QualityAttempt(r, &count, &work), &count)
		refWork := work
		for _, width := range []int{8, 32, 128} {
			r := fc09QualityRun(t, c)
			count, work = 0, constrainedWork{}
			b := &beamSearch[State]{templates: r.catalog.IDs(), width: width, limits: DefaultWorkLimits(), minimum: FiniteLoss(1), complete: State.SpanComplete, attempt: fc09QualityAttempt(r, &count, &work)}
			b.start(r.InitialState())
			o := measureQuality(t, c.name, b, fc09PositionVector, &count)
			if o.Complete != ref.Complete || o.Loss != ref.Loss || !slices.Equal(o.Sequence, ref.Sequence) {
				t.Fatal("constrained search/reference disagreement", o, ref)
			}
			r.context.beam = width
			public, err := r.PaginationSearch(t.Context(), r.InitialState())
			if err != nil || public.Stats() != b.stats || !slices.Equal(sequenceNames(public.Selected()), o.Sequence) || public.HeuristicTruncated() != (o.WidthCuts > 0) {
				t.Fatal("public search differs", public, err)
			}
			if !ref.Complete && public.Outcome() != SearchInfeasible {
				t.Fatal("exhaustive non-fit misclassified", public.Outcome())
			}
			if c.name == "repeated-main-notes" && (o.RepeatedVectors == 0 || width < 128 && o.WidthCuts == 0) {
				t.Fatal("missing repeated-vector or beam-cut evidence", o)
			}
			if c.name == "strict-bound" && o.SafeCuts == 0 {
				t.Fatal("missing safe-cut evidence", o)
			}
			observations = append(observations, fc09QualityObservation{o, work})
		}
		observations = append(observations, fc09QualityObservation{ref, refWork})
	}
	data, err := json.MarshalIndent(observations, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	want, err := os.ReadFile("testdata/frame-constraints/search-quality.json")
	if err != nil || string(want) != string(data) {
		t.Fatalf("constrained work/quality expectations differ (%v):\n%s", err, data)
	}
}
