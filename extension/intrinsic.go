package extension

import (
	"context"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// IntrinsicRequest supplies a definite containing width in CSS pixels for source
// dimension resolution. It must be finite and nonnegative; zero is definite.
// Width is neither an assigned content width nor a paragraph line measure.
type IntrinsicRequest struct{ Width float32 }

// Intrinsic measures the material available in whole or continued block and
// paragraph Content, without consuming it or binding independent input to this
// service. Blocks retain source widths and horizontal edges, excluding root
// margins. Paragraphs expose natural inline widths without their owner's box.
// Results are finite CSS pixels with 0 <= MinContent <= MaxContent, not physical
// fit guarantees. Unresolved percentage dependencies and unsupported policies
// return errors. Exhausted input returns zero widths after all checks.
//
// Lifecycle, qualification and serialization rules match Layout and Fill.
// Cancellation or failure returns zero widths and leaves all input reusable.
func (s *LayoutService) Intrinsic(ctx context.Context, input Content, request IntrinsicRequest) (layout.IntrinsicWidths, error) {
	return s.intrinsicBound(ctx, input, request, nil)
}

func (s *LayoutService) intrinsicBound(ctx context.Context, input Content, request IntrinsicRequest, permit *executionIdentity) (layout.IntrinsicWidths, error) {
	info, _ := input.Info()
	fail := func(err error) (layout.IntrinsicWidths, error) {
		return layout.IntrinsicWidths{}, failure("intrinsic", info.Root, err)
	}
	if s == nil || s.state == nil || s.state.closed {
		return fail(ErrClosedService)
	}
	st := s.state
	if st.busy || st.reserved != nil && st.reserved != permit {
		return fail(ErrServiceBusy)
	}
	st.busy = true
	defer func() { st.busy = false }()
	if input.Valid() && input.data.block.Valid() {
		if err := st.checkPreparations(); err != nil {
			return fail(err)
		}
		if ctx == nil || !finiteNonnegative(request.Width) {
			return fail(ErrInvalidRequest)
		}
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if input.Empty() {
			return layout.IntrinsicWidths{}, nil
		}
		return content.MeasureBlock(ctx, input.data.block, request.Width, nil)
	}
	prepared, session := st.preparation(input)
	if prepared == nil || input.data.service != nil && input.data.service != st.id {
		return fail(ErrInvalidContent)
	}
	if ctx == nil || !finiteNonnegative(request.Width) {
		return fail(ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := session.Check(prepared); err != nil {
		return fail(err)
	}
	if input.Empty() {
		return layout.IntrinsicWidths{}, nil
	}
	fitter, err := st.fitter(input)
	if err != nil {
		return fail(err)
	}
	out, err := fitter.MeasureIntrinsic(ctx, prepared, session, content.IntrinsicRequest{Width: request.Width, Continuation: input.data.continuation}, st.backend)
	if err != nil {
		return fail(err)
	}
	return out, nil
}

func (st *layoutServiceState) fitter(input Content) (*content.Fitter, error) {
	prepared, session := st.preparation(input)
	if prepared == nil {
		return nil, ErrInvalidContent
	}
	key := fitterKey{preparation: prepared.ID(), root: input.data.root, scope: input.data.scope}
	fitter := st.fitters[key]
	if fitter == nil {
		var err error
		if input.data.continuation.Valid() {
			fitter, err = content.NewFitterFrom(prepared, session, input.data.continuation)
		} else {
			fitter, err = content.NewFitter(prepared, session, input.data.root)
		}
		if err != nil {
			return nil, err
		}
		st.fitters[key] = fitter
	}
	if input.data.service != nil && !fitter.Owns(input.data.continuation) {
		return nil, ErrInvalidContent
	}
	return fitter, nil
}
