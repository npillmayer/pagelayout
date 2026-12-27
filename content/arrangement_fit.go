package content

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ArrangementExecutor extends the operations of a [layout.ContainerExecutor]
// for authored hosts installed by [NewFitterWithInteriors]. Supply both
// interfaces on the same executor. Dispatch by capability and check the
// ordered inputs against the borrowed view before invoking a formatter.
//
// MeasureArrangement receives the containing width for intrinsic sizing.
// ComposeArrangement receives the resolved content width of the host and
// must return one indivisible box of that width. Place exactly one complete
// result from this call for each child, including empty children. Additional
// trials and source-free wrappers or spacers are allowed. The views are
// synchronous and expire as soon as the corresponding method returns.
type ArrangementExecutor interface {
	MeasureArrangement(context.Context, layout.Capability, layout.ContainerRequest, ChildMeasurements) (layout.IntrinsicWidths, error)
	ComposeArrangement(context.Context, layout.Capability, layout.ContainerRequest, ChildLayouts) (layout.Box, error)
}

// Locate the failing formatter at the authored host, retaining more
// specific child and backend errors in the cause chain.
func (in PreparedInterior) arrangementFailure(stage PreparationStage, op string, err error) error {
	info, _ := in.host.Info()
	return &PreparationError{Stage: stage, Owner: in.host, Source: info.Source,
		Err: containerFailure(in.arrangement.block.Capability(), op, err)}
}

func (r *fitRelay) measureArrangement(ctx context.Context, in PreparedInterior, key layout.Capability, req layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	exec, ok := r.containers.(ArrangementExecutor)
	if !ok || nilInterface(exec) {
		return layout.IntrinsicWidths{}, layout.ErrUnsupportedCapability
	}
	var widths layout.IntrinsicWidths
	err := r.state.withChildMeasurements(ctx, in, key, r.measurer, func(view ChildMeasurements) error {
		var err error
		widths, err = exec.MeasureArrangement(ctx, key, req, view)
		return err
	})
	return widths, err
}

func (r *fitRelay) composeArrangement(ctx context.Context, in PreparedInterior, key layout.Capability, req layout.ContainerRequest) (layout.Box, error) {
	exec, ok := r.containers.(ArrangementExecutor)
	if !ok || nilInterface(exec) {
		return layout.Box{}, layout.ErrUnsupportedCapability
	}
	var box layout.Box
	issued, err := r.state.withChildLayouts(ctx, in, key, r.backend, func(view ChildLayouts) error {
		var err error
		box, err = exec.ComposeArrangement(ctx, key, req, view)
		return err
	})
	if err != nil {
		return layout.Box{}, err
	}
	// Check the allocation here as well as in CSS so even a width
	// mismatch identifies the source host. Descendants may overflow.
	info, ok := box.Info()
	if !ok {
		return layout.Box{}, layout.ErrInvalidBox
	}
	if info.Width != req.Width {
		return layout.Box{}, fmt.Errorf("%w: arrangement width %g differs from host content width %g", layout.ErrInvalidBox, info.Width, req.Width)
	}
	if box.Fragmentation().Valid() {
		return layout.Box{}, fmt.Errorf("%w: arrangement must be indivisible", layout.ErrUnsupportedCapability)
	}
	if err := ValidateComposition(box, issued, nil); err != nil {
		return layout.Box{}, err
	}
	return box, nil
}
