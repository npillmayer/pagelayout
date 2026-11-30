package template

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"weak"
)

func fc09Watch[T any](checks map[string]func() bool, name string, p *T) {
	w := weak.Make(p)
	checks[name] = func() bool { return w.Value() == nil }
}

// Retain the same detached values a selected page consumes, including a rejected
// competitor. Keep private ownership checks here rather than adding public hooks.
func fc09DetachedGeometry(t *testing.T) ([]GeometryResult, map[string]func() bool) {
	t.Helper()
	checks := map[string]func() bool{}
	inner := fc03Loader(t, 0, nil, nil)
	loader := &fc02Loader{begin: func(in ConstraintInput) (ConstraintSession, error) {
		fc09Watch(checks, "source", in.data.source)
		fc09Watch(checks, "document", in.data.source.document)
		fc09Watch(checks, "view", in.data)
		session, err := inner.BeginTemplate(in)
		if err != nil {
			return nil, err
		}
		s := session.(*fc02Session)
		fc09Watch(checks, "session", s)
		return &fc02Session{frame: s.LoadFrame, finish: func() (*ConstraintSystem, error) {
			system, err := s.Finish()
			if err != nil {
				return nil, err
			}
			fc09Watch(checks, "construction", system)
			fc09Watch(checks, "construction solver", system.Solver)
			for id, box := range system.Boxes {
				fc09Watch(checks, fmt.Sprint("construction box ", id), box)
			}
			return system, nil
		}}, nil
	}}
	fc09Watch(checks, "loader", loader)
	fc09Watch(checks, "inner loader", inner)
	catalog, err := Load(strings.NewReader(fc02Source(t, "stacked.html")), LoadOptions{Constraints: loader})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := catalog.Lookup("stacked")
	fc09Watch(checks, "catalog", catalog)
	fc09Watch(checks, "compiled template", page.data)
	fc09Watch(checks, "private base", page.data.base)
	fc09Watch(checks, "base solver", page.data.base.solver)
	for id, box := range page.data.base.boxes {
		fc09Watch(checks, fmt.Sprint("base box ", id), box)
	}
	var results []GeometryResult
	for _, h := range []float32{40, 55, 100, 60} {
		r, err := page.ResolveHeights(t.Context(), []HeightRequirement{{Frame: 2, Occupied: h}})
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, r)
	}
	return results, checks
}

func TestFC09GeometryReleasesCatalogAndSource(t *testing.T) {
	results, checks := fc09DetachedGeometry(t)
	for range 5 {
		runtime.GC()
	}
	for name, check := range checks {
		if !check() {
			t.Errorf("detached results retain %s", name)
		}
	}
	for i, h := range []float32{60, 45, 0, 40} {
		if h == 0 {
			if results[i].Outcome() != GeometryRejected || results[i].Rejection() == nil {
				t.Fatal("rejected competitor lost diagnostic")
			}
		} else if results[i].Outcome() != GeometryResolved || results[i].Frames()[0].ContentBox.H != h {
			t.Fatal("detached selected geometry changed")
		}
	}
	runtime.KeepAlive(results)
}
