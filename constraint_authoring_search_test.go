package pagelayout

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/template"
)

// Authored stack relationships, independent of both the DSL compiler and the
// scalar enumeration oracle. Horizontal edges and main tops stay at CSS values.
func ca06ChannelBlocks(ids []string, mains int, receivers []fc08Receiver) string {
	var out strings.Builder
	out.WriteString("<head>")
	for _, id := range ids {
		fmt.Fprintf(&out, `<script type="application/x-pagelayout-constraints" data-template="%s">`+"\n", id)
		for i := 1; i <= mains; i++ {
			fmt.Fprintf(&out, "main%d.bottom = %s.top\n", i, receivers[0].Channel)
		}
		marked := ""
		for _, r := range receivers {
			if !r.Unmarked {
				marked = r.Channel
				break
			}
		}
		for i, r := range receivers {
			if i+1 == len(receivers) {
				fmt.Fprintf(&out, "%s.bottom = @page.bottom\n", r.Channel)
			} else {
				fmt.Fprintf(&out, "%s.bottom = %s.top\n", r.Channel, receivers[i+1].Channel)
			}
			if r.Unmarked {
				fmt.Fprintf(&out, "%s.height = %s.height\n", r.Channel, marked)
			}
		}
		out.WriteString("</script>")
	}
	out.WriteString("</head>")
	return out.String()
}

func ca06ChannelRun(t *testing.T, s fc08Scenario, reference *Pagination) (*Pagination, *template.Template) {
	t.Helper()
	source := ca06ChannelBlocks([]string{"cross"}, len(s.Widths), s.Receivers) + fc08Collection(s)
	catalog, err := template.Load(strings.NewReader(source), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	policy := LossPolicy{Page: 1, Underfill: 100, Carry: s.Carry, OneLineSplit: s.Split}
	r, err := NewPagination(PaginationConfig{Plan: reference.context.plan, Catalog: catalog, Prepared: reference.prepared, Session: reference.session, Fitter: reference.backend, Policy: &policy})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := catalog.Lookup("cross")
	return r, p
}

func TestCA06DeclarativeEnumeration(t *testing.T) {
	for _, s := range fc08Scenarios(t) {
		t.Run(s.ID, func(t *testing.T) {
			goRun, goPage, _ := fc08Run(t, s)
			r, tpl := ca06ChannelRun(t, s, goRun)
			before := r.InitialState().Info()
			all, err := fc05Explore(t.Context(), r, r.InitialState(), tpl, 100000)
			if err != nil {
				t.Fatal(err)
			}
			// Checks every candidate against the independent scalar reference:
			// source order, geometry, edges, FIFO suffixes, factual activation,
			// deferral and all score components, including the final winner.
			fc08Compare(t, s, fc08Start{}, r, all)
			reference, err := fc05Explore(t.Context(), goRun, goRun.InitialState(), goPage, 100000)
			if err != nil || len(all.Choices) != len(reference.Choices) || all.Work != reference.Work || all.Work != s.Work {
				t.Fatal("authoring changed enumeration/work", err, all.Work, reference.Work)
			}
			got, err := r.PageAttempt(t.Context(), r.InitialState(), "cross")
			if err != nil {
				t.Fatal(err)
			}
			if all.Best == nil {
				if got.Outcome() != NoFit || got.Candidate() != nil {
					t.Fatal("infeasible enumeration published a page")
				}
			} else if got.Outcome() != Constructed || !reflect.DeepEqual(got.Candidate().Score(), reference.Best.Score()) || !slices.Equal(fc08Cuts(t, s, r, got.Candidate()), fc08Cuts(t, s, goRun, reference.Best)) {
				t.Fatal("authoring changed local winner")
			}
			if !reflect.DeepEqual(before, r.InitialState().Info()) {
				t.Fatal("enumeration changed input state")
			}
		})
	}
}

func TestCA06DeclarativeSearchReference(t *testing.T) {
	for _, c := range []fc09QualityCase{
		{"transitive-main-chain", []int{50, 100}, []int{40, 40, 40, 40}, true},
		{"strict-bound", []int{50}, []int{30, 60, 60}, false},
		{"exhausted-nonfit", []int{50}, []int{15, 15}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			goRun := fc09QualityRun(t, c)
			var count uint64
			var work constrainedWork
			ref := referenceQuality(t, c.name, goRun.InitialState(), goRun.catalog.IDs(), State.SpanComplete, fc09QualityAttempt(goRun, &count, &work), &count)
			for _, width := range []int{8, 32, 128} {
				r := fc09QualityAuthoringRun(t, c, true)
				r.context.beam, goRun.context.beam = width, width
				got, err := r.PaginationSearch(t.Context(), r.InitialState())
				if err != nil {
					t.Fatal(err)
				}
				want, err := goRun.PaginationSearch(t.Context(), goRun.InitialState())
				if err != nil || got.Outcome() != want.Outcome() || got.Stats() != want.Stats() || got.HeuristicTruncated() != want.HeuristicTruncated() || !slices.Equal(sequenceNames(got.Selected()), ref.Sequence) {
					t.Fatal("declarative/Go/exhaustive search differs", got, want, ref, err)
				}
				if ref.Complete {
					if got.Selected() == nil || got.Selected().Loss().Info().Units != ref.Loss {
						t.Fatal("selected loss differs from exhaustive reference")
					}
				} else if got.Outcome() != SearchInfeasible || got.Selected() != nil {
					t.Fatal("exhausted search misclassified")
				}
			}
		})
	}
}

func TestCA06DeclarativeProfileGuard(t *testing.T) {
	s := fc08Fixture(t, "target-before-owner")
	s.Branches[0].Text = "ä"
	goRun, _, backend := fc08Run(t, s)
	r, _ := ca06ChannelRun(t, s, goRun)
	for _, run := range []*Pagination{goRun, r} {
		before := run.InitialState().Info()
		result, err := run.PageAttempt(t.Context(), run.InitialState(), "cross")
		if !errors.Is(err, ErrUnsupported) || result.Candidate() != nil || backend.calls != 0 || !reflect.DeepEqual(before, run.InitialState().Info()) {
			t.Fatal("authoring bypassed the dynamic content profile", result, err)
		}
	}
}
