package content

import (
	"context"
	"errors"

	"github.com/npillmayer/css-box-layout/layout"
)

// ErrExpiredChildAccess reports use of a child view outside its request.
var ErrExpiredChildAccess = errors.New("arrangement child access has expired")

// ChildMeasurements borrows the parent's preparation for one synchronous
// arrangement request. Check verifies the capability and ordered whole
// inputs against [BindArrangement], including each checked sequence.
// Copies match. Rebinding the same sequence produces a distinct input.
// Measure uses the zero-based source ordinal and a containing width in
// CSS pixels. Pass the request context or a derived context so cancellation
// and enclosing work limits apply.
//
// Use the view serially. A failed operation fails the request even if
// ignored. All copies expire when the request returns. A measurement
// request never provides a [ChildLayouts] implementation.
type ChildMeasurements interface {
	Check(key layout.Capability, inputs ...PreparedInput) error
	Measure(ctx context.Context, ordinal int, width float32) (layout.IntrinsicWidths, error)
}

// ChildLayouts additionally lays out one whole child. Layout returns a
// frozen box, retaining any overflow. The caller cannot select a prefix or
// obtain a continuation. A zero maxSteps imposes no extra structural cap.
type ChildLayouts interface {
	ChildMeasurements
	Layout(ctx context.Context, ordinal int, width float32, maxSteps uint64) (layout.Box, error)
}

// Only the invoking operation creates these views. Even a backend that
// implements both interfaces supplies no layout authority during measurement.
type childMeasurements struct{ request *childRequest }
type childLayouts struct{ childMeasurements }

type childRequest struct {
	ctx      context.Context
	state    *preparationState
	binding  PreparedInterior
	measurer GroupMeasurer
	backend  GroupFitter // composition only
	fitters  []*Fitter   // lazy, reused only during this callback
	issued   [][]layout.Box
	busy     bool
	err      error
}

// The parent holds withAccess throughout. Never reserve or release the
// session here, and never share a child's relay with the parent.
func (st *preparationState) childRequest(ctx context.Context, in PreparedInterior, key layout.Capability, m GroupMeasurer) (*childRequest, error) {
	if st == nil || !st.busy || st.closed || st.prepared == nil || ctx == nil || nilInterface(m) ||
		!in.Valid() || in.preparation != st.prepared.id || in.arrangement == nil {
		return nil, &PreparationError{Stage: StageAccess, Err: ErrInvalidPreparation}
	}
	if key != in.arrangement.block.Capability() {
		return nil, layout.ErrInvalidCapability
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &childRequest{
		ctx: ctx, state: st, binding: in, measurer: m,
		fitters: make([]*Fitter, len(in.arrangement.children)),
	}, nil
}

func (st *preparationState) withChildMeasurements(ctx context.Context, in PreparedInterior, key layout.Capability,
	m GroupMeasurer, use func(ChildMeasurements) error) error {
	r, err := st.childRequest(ctx, in, key, m)
	if err != nil {
		return err
	}
	defer r.expire()
	return r.finish(use(childMeasurements{r}))
}

// Only a successful invocation passes its receipts back to the parent
// for coverage validation. A retained view never keeps a receipt alive.
func (st *preparationState) withChildLayouts(ctx context.Context, in PreparedInterior, key layout.Capability,
	backend GroupFitter, use func(ChildLayouts) error) ([][]layout.Box, error) {
	r, err := st.childRequest(ctx, in, key, backend)
	if err != nil {
		return nil, err
	}
	defer r.expire()
	r.backend = backend
	r.issued = make([][]layout.Box, len(r.fitters))
	if err := r.finish(use(childLayouts{childMeasurements{r}})); err != nil {
		return nil, err
	}
	return r.issued, nil
}

func (r *childRequest) expire() { *r = childRequest{} }

// Keep a callback error alongside any ignored service failure or late
// cancellation. Avoid repeating a cause already returned by the callback.
func (r *childRequest) finish(err error) error {
	for _, cause := range []error{r.err, r.ctx.Err()} {
		if cause != nil && !errors.Is(err, cause) {
			err = errors.Join(err, cause)
		}
	}
	return err
}

// Return the first service failure, including one raised by a nested call
// whose error the backend discarded.
func (r *childRequest) latch(err error) error {
	if r.err == nil && err != nil {
		r.err = err
	}
	return r.err
}

func (r *childRequest) check() error {
	switch {
	case r == nil || r.state == nil:
		return ErrExpiredChildAccess
	case r.err != nil:
		return r.err
	case r.busy:
		return r.latch(ErrSessionBusy)
	default:
		return r.latch(r.ctx.Err())
	}
}

func (r *childRequest) invalidChild(i int) error {
	host := PreparedInput{prepared: PreparedSnapshot{r.state.prepared}, root: r.binding.host}
	return r.latch(host.interiorError(i, ErrInvalidPreparation, "expected the bound whole child"))
}

func (v childMeasurements) Check(key layout.Capability, inputs ...PreparedInput) error {
	r := v.request
	if err := r.check(); err != nil {
		return err
	}
	a := r.binding.arrangement
	if key != a.block.Capability() {
		return r.latch(layout.ErrInvalidCapability)
	}
	for i, child := range a.children {
		if i >= len(inputs) || inputs[i].prepared.data != r.state.prepared ||
			inputs[i].root != child.root || inputs[i].from.Valid() || inputs[i].sequence != child.sequence {
			return r.invalidChild(i)
		}
	}
	if len(inputs) > len(a.children) {
		return r.invalidChild(len(a.children))
	}
	return nil
}

// Guard the entire operation, including backend calls and output freezing.
// A nested call can fail the request while the outer backend returns success.
func (r *childRequest) withChild(ctx context.Context, ordinal int, use func(*Fitter) error) error {
	if err := r.check(); err != nil {
		return err
	}
	if ordinal < 0 || ordinal >= len(r.fitters) {
		return r.invalidChild(ordinal)
	}
	if ctx == nil {
		return r.latch(ErrInvalidPreparation)
	}
	if err := ctx.Err(); err != nil {
		return r.latch(err)
	}
	r.busy = true
	defer func() { r.busy = false }()
	if r.fitters[ordinal] == nil {
		child := r.binding.arrangement.children[ordinal]
		input := PreparedInput{prepared: PreparedSnapshot{r.state.prepared}, root: child.root, sequence: child.sequence}
		f, err := r.state.newFitter(input, nil)
		if err != nil {
			return r.latch(err)
		}
		r.fitters[ordinal] = f
	}
	if err := use(r.fitters[ordinal]); err != nil {
		return r.latch(err)
	}
	if err := ctx.Err(); err != nil {
		return r.latch(err)
	}
	return r.latch(r.ctx.Err())
}

func (v childMeasurements) Measure(ctx context.Context, ordinal int, width float32) (layout.IntrinsicWidths, error) {
	r := v.request
	var out layout.IntrinsicWidths
	err := r.withChild(ctx, ordinal, func(f *Fitter) error {
		var err error
		out, err = r.state.measureIntrinsic(ctx, f, IntrinsicRequest{Width: width}, r.measurer)
		return err
	})
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return out, nil
}

func (v childLayouts) Layout(ctx context.Context, ordinal int, width float32, maxSteps uint64) (layout.Box, error) {
	r := v.request
	var box layout.Box
	err := r.withChild(ctx, ordinal, func(f *Fitter) error {
		if r.backend == nil {
			return layout.ErrUnsupportedCapability
		}
		req := FitRequest{Width: width, Complete: true, MaxSteps: maxSteps}
		choices, err := r.state.fit(ctx, f, req, r.backend)
		if err != nil {
			return err
		}
		// Complete mode filters prefixes. As in public layout, the first
		// complete alternative wins ties in backend enumeration order.
		if len(choices) == 0 || !choices[0].Progress() || !choices[0].Complete() {
			return fitFailure(f.Root(), ErrPreparationProtocol)
		}
		box, err = choices[0].Box()
		return err
	})
	if err != nil {
		return layout.Box{}, err
	}
	r.issued[ordinal] = append(r.issued[ordinal], box)
	return box, nil
}
