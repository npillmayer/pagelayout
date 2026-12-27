package pagelayout

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

// Page is frozen rendering data, independent of execution and continuation
// lifetimes. Frame rectangles contain the selected arrangement's used geometry;
// paint is copied from the compiled catalog.
// Fragment coordinates are relative to the frame's ContentBox origin.
type Page struct {
	number   uint64
	template string
	info     template.PageInfo
	frames   []PageFrame
}

// PageFrame contains the selected receiver geometry and ordered branch fragments.
// An unused receiver has no fragments and a zero occupied extent.
type PageFrame struct {
	Frame     template.FrameInfo
	fragments []*content.FitFragment
	extent    layout.InlineExtent
}

// Extent is the furthest allocated frame extent after composing all fragments.
func (f PageFrame) Extent() layout.InlineExtent { return f.extent }

// Number returns the one-based physical page number, or zero for a nil page.
func (p *Page) Number() uint64 {
	if p == nil {
		return 0
	}
	return p.number
}

// Template returns the catalog ID used for this page, or empty for a nil page.
func (p *Page) Template() string {
	if p == nil {
		return ""
	}
	return p.template
}

// Info returns compiled page dimensions in CSS pixels, plus page paint and source.
func (p *Page) Info() template.PageInfo {
	if p == nil {
		return template.PageInfo{}
	}
	return p.info
}

// Fragments returns independent handles in register order. Geometry and paragraph
// origins are relative to this frame's ContentBox, including sibling placement.
func (f PageFrame) Fragments() []*content.FitFragment {
	out := make([]*content.FitFragment, len(f.fragments))
	for i, p := range f.fragments {
		copy := *p
		out[i] = &copy
	}
	return out
}

// Frames returns copied receivers in catalog order, including unused frames.
// Each receiver exposes independent handles to its frozen branch fragments.
// For content-height templates these are the selected resolved rectangles;
// rendering must not substitute the catalog's default geometry.
func (p *Page) Frames() []PageFrame {
	if p == nil {
		return nil
	}
	frames := slices.Clone(p.frames)
	for i := range frames {
		frames[i].fragments = frames[i].Fragments()
	}
	return frames
}

// PageAttempt enumerates complete arrangements across ordered flow chains,
// validates placement-dependent activation, and selects one by current-page
// loss, logical progress and stable enumeration order. Failures publish nothing.
// Content-height fitting supports one or two unmarked main receivers and one
// receiver per secondary channel, for up to two secondary channels. At least one
// secondary receiver must opt in to content-height sizing. Ownership may be
// transitive. Receivers keep fixed widths and main follows source order.
// Secondary branches are nonempty flat ASCII paragraphs; main may also be a
// sequence of direct ASCII P paragraphs with forced span breaks. Content blocks are
// static and auto-width with zero horizontal edges; main has zero vertical edges,
// while secondary roots admit nonnegative absolute vertical edges. Other dynamic
// families return Unsupported before fitting. Selected pages retain resolved
// geometry, never the catalog's inspection defaults.
func (r *Pagination) PageAttempt(ctx context.Context, input State, templateID string) (PageAttemptResult, error) {
	where := DiagnosticLocation{Template: templateID}
	fail := func(kind ErrorKind, cause error) (PageAttemptResult, error) {
		return PageAttemptResult{}, paginationError(kind, where, cause)
	}
	if ctx == nil {
		return fail(InvalidRequest, fmt.Errorf("context required"))
	}
	if err := r.Validate(input); err != nil {
		return PageAttemptResult{}, err
	}
	if r.busy {
		return fail(InvalidRequest, content.ErrSessionBusy)
	}
	r.busy = true
	defer func() { r.busy = false }()
	return r.pageAttempt(ctx, input, templateID)
}

// pageAttempt runs under the public operation's execution guard, including when
// called from a search. Eligibility filters cannot reenter either public API.
func (r *Pagination) pageAttempt(ctx context.Context, input State, templateID string) (PageAttemptResult, error) {
	where := DiagnosticLocation{Template: templateID}
	fail := func(kind ErrorKind, cause error) (PageAttemptResult, error) {
		return PageAttemptResult{}, paginationError(kind, where, cause)
	}
	if err := r.Validate(input); err != nil {
		return PageAttemptResult{}, err
	}
	t, ok := r.catalog.Lookup(templateID)
	if !ok {
		return fail(InvalidRequest, fmt.Errorf("unknown template %q", templateID))
	}
	if err := ctx.Err(); err != nil {
		return fail(Cancelled, err)
	}
	var constrained *constrainedEnumeration
	for _, sizing := range t.Sizing() {
		if sizing.ContentHeight {
			where.Frame = sizing.ID
			var err error
			constrained, err = newConstrainedEnumeration(ctx, r, input, t)
			if err != nil {
				return PageAttemptResult{}, pageExecutionError(where, err)
			}
			break
		}
	}
	if input.SpanComplete() {
		return finishAttempt(input, true, nil, nil)
	}
	if nilFittingBackend(r.backend) {
		return fail(InvalidRequest, fmt.Errorf("fitting backend required"))
	}
	for channel, cursor := range input.data.cursors {
		if !r.fitters[cursor.head].Owns(input.data.fits[channel].continuation) {
			return fail(InvalidRequest, fmt.Errorf("logical position without fitting checkpoint"))
		}
	}
	if constrained != nil {
		if err := constrained.enumerate(); err != nil {
			return PageAttemptResult{}, pageExecutionError(where, err)
		}
		result, err := finishAttempt(input, true, constrained.best, nil)
		if err == nil && result.Outcome() == NoFit {
			result.obstructions = newPageEnumeration(ctx, r, input, t).obstructions()
		}
		return result, err
	}
	run := newPageEnumeration(ctx, r, input, t)
	err := run.channels(0)
	if err == nil {
		err = run.budget.after(ctx)
	}
	if err != nil {
		return PageAttemptResult{}, pageExecutionError(where, err)
	}
	result, err := finishAttempt(input, true, run.best, nil)
	if err == nil && result.Outcome() == NoFit {
		result.obstructions = run.obstructions()
	}
	return result, err
}

func nilFittingBackend(b any) bool {
	if b == nil {
		return true
	}
	v := reflect.ValueOf(b)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}

func pageExecutionError(where DiagnosticLocation, err error) error {
	kind := ExecutionFailure
	var detail *PaginationError
	if errors.As(err, &detail) {
		kind = detail.Kind
		if detail.Location.Template != "" {
			return err
		}
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		kind = Cancelled
	case errors.Is(err, layout.ErrFitLimit), errors.Is(err, layout.ErrWorkLimit), errors.Is(err, ErrLimit):
		kind = LimitReached
	case errors.Is(err, layout.ErrUnsupportedFit), errors.Is(err, ErrUnsupported):
		kind = Unsupported
	}
	return paginationError(kind, where, err)
}

// Count orchestration work and synchronous backend units across the entire
// attempt. Each core call additionally caps its internal structural traversal.
type pageFitter struct {
	backend content.GroupFitter
	budget  *workBudget
	ctx     context.Context
	work    *constrainedWork // optional operation counts for bounded enumeration
}

func (b *pageFitter) MeasureGroup(ctx context.Context, h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if err := b.budget.before(b.ctx); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	if b.work != nil {
		b.work.Measure++
	}
	w, err := b.backend.MeasureGroup(ctx, h, r)
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return w, b.budget.after(b.ctx)
}
func (b *pageFitter) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if err := b.budget.before(ctx); err != nil {
		return layout.FitFailed, err
	}
	if b.work != nil {
		b.work.Paragraph++
	}
	var stopped error
	status, err := b.backend.FitGroup(ctx, h, r, func(a layout.ParagraphAlternative) bool {
		if stopped != nil {
			return false
		}
		stopped = b.budget.before(ctx)
		if stopped != nil {
			return false
		}
		if b.work != nil {
			b.work.Alternatives++
		}
		return yield(a)
	})
	if stopped != nil {
		return layout.FitFailed, stopped
	}
	if err != nil {
		return layout.FitFailed, err
	}
	if err := b.budget.after(ctx); err != nil {
		return layout.FitFailed, err
	}
	return status, nil
}

// pageContainers shares the attempt budget with paragraph fitting. Forward the
// caller's context unchanged so execution can enforce its own nested limits.
type pageContainers struct {
	executor layout.ContainerExecutor
	budget   *workBudget
}

var _ content.ArrangementExecutor = pageContainers{}

func (b pageContainers) MeasureContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	if err := b.budget.before(ctx); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	w, err := b.executor.MeasureContainer(ctx, key, q)
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return w, b.budget.after(ctx)
}

func (b pageContainers) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.Box, error) {
	if err := b.budget.before(ctx); err != nil {
		return layout.Box{}, err
	}
	box, err := b.executor.ComposeContainer(ctx, key, q)
	if err != nil {
		return layout.Box{}, err
	}
	return box, b.budget.after(ctx)
}

func (b pageContainers) arrangement(ctx context.Context, key layout.Capability, op string) (content.ArrangementExecutor, error) {
	if err := b.budget.before(ctx); err != nil {
		return nil, err
	}
	exec, ok := b.executor.(content.ArrangementExecutor)
	if !ok || nilFittingBackend(exec) {
		return nil, &layout.ExtensionError{Capability: key, Op: op, Err: layout.ErrUnsupportedCapability}
	}
	return exec, nil
}

func (b pageContainers) MeasureArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	exec, err := b.arrangement(ctx, key, "measure")
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	widths, err := exec.MeasureArrangement(ctx, key, q, children)
	if err = errors.Join(err, b.budget.after(ctx)); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return widths, nil
}

func (b pageContainers) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildLayouts) (layout.Box, error) {
	exec, err := b.arrangement(ctx, key, "compose")
	if err != nil {
		return layout.Box{}, err
	}
	view := &pageChildLayouts{ChildLayouts: children, budget: b.budget}
	defer func() { view.budget = nil }()
	box, err := exec.ComposeArrangement(ctx, key, q, view)
	if view.err != nil && !errors.Is(err, view.err) {
		err = errors.Join(err, view.err)
	}
	if err = errors.Join(err, b.budget.after(ctx)); err != nil {
		return layout.Box{}, err
	}
	return box, nil
}

// Child measurements, fits and yields already pass through pageFitter.
// Refresh the structural cap on each layout, including speculative trials.
type pageChildLayouts struct {
	content.ChildLayouts
	budget *workBudget
	err    error // exhaustion before dispatch must survive an ignored error
}

func (v *pageChildLayouts) Layout(ctx context.Context, ordinal int, width float32, maxSteps uint64) (layout.Box, error) {
	if v.budget == nil {
		return layout.Box{}, content.ErrExpiredChildAccess
	}
	steps, err := v.budget.fitSteps(maxSteps)
	if err != nil {
		v.err = err
		return layout.Box{}, err
	}
	return v.ChildLayouts.Layout(ctx, ordinal, width, steps)
}
