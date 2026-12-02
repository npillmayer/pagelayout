package extension

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/npillmayer/pagelayout/content"
)

// LayoutService lays out and fills Content using explicit preparation and fitting
// services. Copies share a lifecycle and fitter cache. All use, including Close,
// must be serialized with other uses of the borrowed session and backend.
type LayoutService struct{ state *layoutServiceState }

type serviceIdentity struct{ marker byte }

type layoutServiceState struct {
	id       *serviceIdentity
	prepared content.PreparedSnapshot
	session  content.PreparationSession
	backend  content.GroupFitter
	fitters  map[fitterKey]*content.Fitter
	busy     bool
	closed   bool
}

type fitterKey struct {
	root  content.Box
	scope *contentScope
}

// NewLayoutService checks and borrows an open, matching preparation/session pair
// and a nonnil backend. It executes no backend work. The host supplies a backend
// compatible with its preparation handles and keeps borrowed resources valid.
// Close drops this service's cache and references without closing the session or
// backend. Public preparation/session wrapper values are copied at construction.
func NewLayoutService(prepared *content.PreparedSnapshot, session *content.PreparationSession, backend content.GroupFitter) (*LayoutService, error) {
	if err := session.Check(prepared); err != nil {
		return nil, failure("new layout service", content.Box{}, err)
	}
	if nilBackend(backend) {
		return nil, failure("new layout service", content.Box{}, fmt.Errorf("%w: fitting backend required", content.ErrInvalidPreparation))
	}
	return &LayoutService{&layoutServiceState{
		id: &serviceIdentity{}, prepared: *prepared, session: *session,
		backend: backend, fitters: make(map[fitterKey]*content.Fitter),
	}}, nil
}

func nilBackend(backend content.GroupFitter) bool {
	if backend == nil {
		return true
	}
	v := reflect.ValueOf(backend)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// FillPolicy selects one alternative after complete enumeration.
type FillPolicy uint8

const (
	// MostProgress selects the furthest logical endpoint. Equal endpoints keep
	// stable enumeration order without merging their exact checkpoints.
	MostProgress FillPolicy = iota + 1
)

// FillRequest supplies finite, nonnegative receiving dimensions in CSS pixels
// and an explicit policy. MaxSteps limits structural fitting work per call;
// zero imposes no core work cap. Backends must cooperate with context/yield.
// Width is the containing width: source widths and margins remain authoritative.
type FillRequest struct {
	Width, Height float32
	Policy        FillPolicy
	MaxSteps      uint64
}

// Fill selects a fitting prefix and its exact remainder without changing input.
// Whole content requires the same preparation; service-produced remainders,
// including exhausted values, require their originating service. Width may change
// between calls. No fit returns a valid nonprogressing selection with unchanged
// rest. Exhausted input does likewise after all request/lifecycle checks.
//
// Complete enumeration is required: errors, interruption, cancellation and work
// limits return an invalid selection, never a provisional best. Inputs and earlier
// selections remain reusable. This operation does not choose or publish a page.
func (s *LayoutService) Fill(ctx context.Context, input Content, request FillRequest) (Selection, error) {
	return s.execute(ctx, input, request, false)
}

// LayoutRequest supplies a finite nonnegative containing width in CSS pixels.
// Source CSS determines used block widths and margins; for detached paragraphs
// Width is the line measure. MaxSteps zero imposes no structural work cap.
type LayoutRequest struct {
	Width    float32
	MaxSteps uint64
}

// Layout completes exactly the material available in input, including a continued
// block or paragraph. It returns frozen output and an exhausted remainder without
// changing input or its parent. There is no height cut. Source widths and margins
// are honored, and finite overflow is retained in the output geometry; completion
// does not certify physical fit. Empty input returns an unchanged, nonprogressing
// selection after all checks. Lifecycle, qualification and transactional failure
// rules are the same as Fill: errors never publish partial output.
func (s *LayoutService) Layout(ctx context.Context, input Content, request LayoutRequest) (Selection, error) {
	return s.execute(ctx, input, FillRequest{Width: request.Width, Policy: MostProgress, MaxSteps: request.MaxSteps}, true)
}

func (s *LayoutService) execute(ctx context.Context, input Content, request FillRequest, complete bool) (Selection, error) {
	op := "fill"
	if complete {
		op = "layout"
	}
	info, _ := input.Info()
	fail := func(err error) (Selection, error) { return Selection{}, failure(op, info.Root, err) }
	if s == nil || s.state == nil || s.state.closed {
		return fail(ErrClosedService)
	}
	st := s.state
	if st.busy {
		return fail(ErrServiceBusy)
	}
	st.busy = true
	defer func() { st.busy = false }()
	if !input.Valid() || info.Preparation != st.prepared.ID() || input.data.service != nil && input.data.service != st.id {
		return fail(ErrInvalidContent)
	}
	if ctx == nil || request.Policy != MostProgress || !finiteNonnegative(request.Width) || !finiteNonnegative(request.Height) {
		return fail(ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := st.session.Check(&st.prepared); err != nil {
		return fail(err)
	}
	unchanged := Selection{&selectionData{input: input, rest: input}}
	if input.Empty() {
		return unchanged, nil
	}
	key := fitterKey{info.Root, input.data.scope}
	fitter := st.fitters[key]
	if fitter == nil {
		var err error
		if input.data.continuation.Valid() {
			fitter, err = content.NewFitterFrom(&st.prepared, &st.session, input.data.continuation)
		} else {
			fitter, err = content.NewFitter(&st.prepared, &st.session, info.Root)
		}
		if err != nil {
			return fail(err)
		}
		st.fitters[key] = fitter
	}
	if input.data.service != nil && !fitter.Owns(input.data.continuation) {
		return fail(ErrInvalidContent)
	}
	choices, err := content.Fit(ctx, &st.prepared, &st.session, fitter, content.FitRequest{
		Width: request.Width, Height: request.Height, Complete: complete,
		Continuation: input.data.continuation, MaxSteps: request.MaxSteps,
	}, st.backend)
	if err != nil {
		return fail(err)
	}
	best := -1
	for i, choice := range choices {
		if !choice.Progress() {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		order, ok := choice.End().Compare(choices[best].End())
		if !ok {
			return fail(content.ErrPreparationProtocol)
		}
		if order > 0 {
			best = i
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if complete && (best < 0 || !choices[best].Complete()) {
		return fail(content.ErrPreparationProtocol)
	}
	if best < 0 {
		return unchanged, nil
	}
	choice := choices[best]
	if choice.Fragment() == nil || !choice.Complete() && !fitter.Owns(choice.Continuation()) {
		return fail(content.ErrPreparationProtocol)
	}
	rest := *input.data
	rest.service, rest.empty, rest.continuation = st.id, choice.Complete(), content.FitContinuation{}
	if !rest.empty {
		rest.continuation = choice.Continuation()
	}
	fragment := *choice.Fragment()
	return Selection{&selectionData{input: input, rest: Content{&rest}, fragment: &fragment, progress: true}}, nil
}

func finiteNonnegative(v float32) bool {
	return v >= 0 && !math.IsInf(float64(v), 0) && !math.IsNaN(float64(v))
}

// Close releases the fitter cache and borrowed references without closing the
// preparation session or backend. It is idempotent, including on nil/zero values.
// Copies share closure. A reentrant close returns ErrServiceBusy without closing.
// Content metadata, selections and frozen fragments remain valid; remainders
// cannot resume after closure. The host closes its preparation session separately.
func (s *LayoutService) Close() error {
	if s == nil || s.state == nil || s.state.closed {
		return nil
	}
	st := s.state
	if st.busy {
		return failure("close", content.Box{}, ErrServiceBusy)
	}
	st.closed = true
	st.fitters, st.backend = nil, nil
	st.prepared, st.session = content.PreparedSnapshot{}, content.PreparationSession{}
	return nil
}
