package content

import (
	"context"
	"errors"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// IntrinsicRequest supplies a definite containing width and an exact scope cursor.
// Zero Continuation starts the fitter's whole scope. Width is in CSS pixels and
// does not impose a paragraph line measure. No material is consumed.
type IntrinsicRequest struct {
	// Containers supplies measurement only and is borrowed for this call.
	Containers   layout.ContainerExecutor
	Width        float32
	Continuation FitContinuation
}

// MeasureIntrinsic measures the exact whole or continued fitter scope. Blocks
// return source-resolved border-box contributions excluding root margins;
// detached paragraphs return natural inline widths without their owner box.
// Calls borrow serialized preparation; failure publishes zero widths and keeps
// all input, prior output and continuations reusable.
func (f *Fitter) MeasureIntrinsic(ctx context.Context, p *PreparedSnapshot, s *PreparationSession, req IntrinsicRequest, backend GroupMeasurer) (layout.IntrinsicWidths, error) {
	var out layout.IntrinsicWidths
	err := s.withAccess(p, func(st *preparationState) error {
		if f == nil || f.id == nil || f.id.preparation != p.ID() || !p.Covers(f.Root()) || nilInterface(backend) || ctx == nil || req.Continuation.id != nil && req.Continuation.id != f.id {
			return &PreparationError{Stage: StageAccess, Err: ErrInvalidPreparation}
		}
		f.relay.containers = req.Containers
		defer func() { f.relay.containers = nil }()
		m := scopeMeasurer{ctx: ctx, fitter: f, state: st, backend: backend}
		var err error
		out, err = f.core.MeasureIntrinsic(ctx, layout.IntrinsicRequest{Width: req.Width, Continuation: req.Continuation.core}, m)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			var detail *PreparationError
			if errors.As(err, &detail) {
				return err
			}
			info, _ := f.Root().Info()
			return &PreparationError{Stage: StageMeasurement, Owner: f.Root(), Source: info.Context, Err: err}
		}
		return nil
	})
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return out, nil
}

type scopeMeasurer struct {
	ctx     context.Context
	fitter  *Fitter
	state   *preparationState
	backend GroupMeasurer
}

func (m scopeMeasurer) MeasureInline(r layout.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if err := m.ctx.Err(); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	if r.Group == nil {
		return layout.IntrinsicWidths{}, ErrPreparationProtocol
	}
	g, owner := m.fitter.boxes[r.Group.BoxID], m.fitter.boxes[r.OwnerID]
	info, ok := m.fitter.groups[g]
	if !ok || info.Owner != owner {
		return layout.IntrinsicWidths{}, ErrPreparationProtocol
	}
	var out layout.IntrinsicWidths
	err := m.state.useGroup(g, owner, func(h GroupHandle) error {
		var err error
		out, err = m.backend.MeasureGroup(m.ctx, h, InlineMeasureRequest{Markers: slices.Clone(r.Markers), ConsumedMarkers: slices.Clone(r.ConsumedMarkers), Group: g, Owner: owner, Edges: r.Edges, Atomics: r.Atomics, From: r.From, Checkpoint: r.Checkpoint, ConsumedAtomics: r.ConsumedAtomics})
		if err != nil {
			return preparationFailure(StageMeasurement, info, err)
		}
		return m.ctx.Err()
	})
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return out, nil
}
