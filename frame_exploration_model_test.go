package pagelayout

import (
	"context"

	"github.com/npillmayer/pagelayout/template"
)

type fc05Report struct {
	Complete bool
	Choices  []*Candidate
	Best     *Candidate
	Work     constrainedWork
}

// Observe the production enumerator without retaining a parallel implementation.
// Like PageAttempt, report no provisional result when enumeration is interrupted.
func fc05Explore(ctx context.Context, r *Pagination, input State, t *template.Template, limit uint64) (fc05Report, error) {
	m, err := newConstrainedEnumeration(ctx, r, input, t)
	if err != nil {
		return fc05Report{}, err
	}
	m.budget.limit = limit
	var report fc05Report
	m.visit = func(c *Candidate) { report.Choices = append(report.Choices, c) }
	if err := m.enumerate(); err != nil {
		return fc05Report{Work: m.work}, err
	}
	report.Complete, report.Best, report.Work = true, m.best, m.work
	return report, nil
}
