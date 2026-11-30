package template

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/arithm/polyn"
)

// HeightRequirement supplies the occupied receiving-content height in CSS pixels
// for one declared content-height frame. Occupied must be finite and nonnegative.
// Zero uses a positive minimum, or the CSS preferred height if none is present;
// it makes no statement about whether the caller has placed material.
type HeightRequirement struct {
	Frame    FrameID
	Occupied float32
}

// GeometryOutcome distinguishes successful resolution from a rejected height
// choice. The zero value is neither outcome; execution errors return a zero result.
type GeometryOutcome uint8

const (
	GeometryResolved GeometryOutcome = iota + 1
	GeometryRejected
)

// GeometryDiagnostic describes a rejection or execution/input failure. Code is
// machine-readable; Message is explanatory. Frames and Sources are parallel,
// copied slices identifying affected frames in diagnostic order. An overlap
// identifies the later frame followed by the earlier one. Frame zero denotes
// template-wide context; unknown frame IDs have no fabricated HTML identity.
// Unwrap preserves an original cause when available.
type GeometryDiagnostic struct {
	Code, Message string
	Frames        []FrameID
	Sources       []SourceRef
	cause         error
}

// Error describes the geometry failure, its context and original cause.
func (d *GeometryDiagnostic) Error() string {
	if d == nil {
		return ""
	}
	message := fmt.Sprintf("[%s] %s", d.Code, d.Message)
	if len(d.Sources) != 0 && d.Sources[0].Name != "" {
		message = d.Sources[0].Name + ": " + message
	}
	if len(d.Frames) != 0 {
		message += fmt.Sprintf(" (frames %v)", d.Frames)
	}
	if d.cause != nil {
		message += ": " + d.cause.Error()
	}
	return message
}

// Unwrap returns the original solver or context error, if any.
func (d *GeometryDiagnostic) Unwrap() error {
	if d == nil {
		return nil
	}
	return d.cause
}

func (d *GeometryDiagnostic) clone() *GeometryDiagnostic {
	if d == nil {
		return nil
	}
	copy := *d
	copy.Frames, copy.Sources = slices.Clone(d.Frames), slices.Clone(d.Sources)
	return &copy
}

// GeometryResult owns detached numeric geometry or one rejection. It retains no
// template, solver, input requirement slice or source view. Copies share immutable
// storage; accessor values may be changed independently.
type GeometryResult struct {
	outcome   GeometryOutcome
	frames    []FrameInfo
	rejection *GeometryDiagnostic
}

// Outcome returns the resolution outcome, or zero for an empty result.
func (r GeometryResult) Outcome() GeometryOutcome { return r.outcome }

// Frames returns copied source-ordered geometry only for GeometryResolved.
func (r GeometryResult) Frames() []FrameInfo { return slices.Clone(r.frames) }

// Rejection returns an independent diagnostic only for GeometryRejected.
// It can be inspected with errors.Is/As without retaining the trial solver.
func (r GeometryResult) Rejection() *GeometryDiagnostic { return r.rejection.clone() }

// ResolveHeights resolves exactly one requirement for every content-height frame.
// Requirements may arrive in any order; equations are submitted in frame source
// order. Every requirement is checked before creating mutable solver scratch.
// Positive occupied heights are raised to their content minimum. Zero uses a
// positive minimum, otherwise the CSS preference. Maxima never clip requirements.
// All translated border heights are enforced, including already-implied heights.
//
// GeometryRejected with nil error means this choice conflicts with equations or
// violates receiving sizes, bounds, containment or nonoverlap. Frames is empty on
// rejection. Malformed inputs, cancellation, incomplete systems and numeric
// failures return a zero result and *GeometryDiagnostic; use errors.As and Code.
// Cancellation preserves ctx.Err(). Work checks cancellation between solver
// primitives, without promising interruption inside a primitive.
//
// Templates without content-height receivers accept only an empty list and
// return copied compiled geometry without solver work.
// Successful constrained results keep loading-time receiving widths and effective
// edges/paint. Defaults, base equations and previous results remain unchanged.
// Independent calls may run concurrently. No fonts, content or session is needed.
func (t *Template) ResolveHeights(ctx context.Context, requirements []HeightRequirement) (GeometryResult, error) {
	fail := func(code diagnosticCode, frame FrameID, message string, cause error) (GeometryResult, error) {
		return GeometryResult{}, t.geometryDiagnostic(code, []FrameID{frame}, message, cause)
	}
	if ctx == nil || t == nil || t.data == nil {
		return fail(codeGeometryRequest, 0, "context and compiled template required", nil)
	}
	if err := ctx.Err(); err != nil {
		return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", err)
	}
	frames := t.data.preferred
	byID := make(map[FrameID]frameGeometry, len(frames))
	for _, f := range frames {
		byID[FrameID(f.id)] = f
	}
	occupied := make(map[FrameID]float32, len(requirements))
	for _, r := range requirements {
		f, exists := byID[r.Frame]
		if !exists || !f.sizing.contentHeight {
			return fail(codeGeometryRequest, r.Frame, "requirement must identify a declared content-height frame", nil)
		}
		if _, duplicate := occupied[r.Frame]; duplicate {
			return fail(codeGeometryRequest, r.Frame, "duplicate height requirement", nil)
		}
		if !finite64(float64(r.Occupied)) || r.Occupied < 0 {
			return fail(codeGeometryRequest, r.Frame, "occupied height must be finite and nonnegative", nil)
		}
		occupied[r.Frame] = r.Occupied
	}
	targets := make(map[frameID]float64, len(occupied))
	for _, f := range frames {
		if !f.sizing.contentHeight {
			continue
		}
		h, exists := occupied[FrameID(f.id)]
		if !exists {
			return fail(codeGeometryRequest, FrameID(f.id), "missing height requirement", nil)
		}
		minimum := float32(0)
		if f.sizing.minHeight.present {
			minimum = f.sizing.minHeight.value
		}
		target := max(h, minimum)
		if h == 0 && minimum <= 0 {
			target = f.contentBox.H
		}
		targets[f.id] = float64(target)
	}
	if err := ctx.Err(); err != nil {
		return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", err)
	}
	if len(targets) == 0 {
		result := GeometryResult{outcome: GeometryResolved, frames: t.Frames()}
		if err := ctx.Err(); err != nil {
			return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", err)
		}
		return result, nil
	}
	trial, err := t.data.base.clone(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", ctx.Err())
		}
		return fail(codeGeometrySystem, 0, "cannot clone geometry system", err)
	}
	for _, f := range frames {
		target, required := targets[f.id]
		if !required {
			continue
		}
		if err := ctx.Err(); err != nil {
			return fail(codeGeometryCancelled, FrameID(f.id), "geometry resolution cancelled", err)
		}
		top, bottom := verticalEdges(f)
		borderHeight := target + top + bottom
		if !finite64(borderHeight) {
			return fail(codeGeometryNumeric, FrameID(f.id), "nonfinite border height requirement", nil)
		}
		err := trial.Boxes[FrameID(f.id)].Constrain().Height(borderHeight).Err()
		if cancelled := ctx.Err(); cancelled != nil {
			return fail(codeGeometryCancelled, FrameID(f.id), "geometry resolution cancelled", cancelled)
		}
		if errors.Is(err, polyn.ErrInconsistentEquation) {
			return GeometryResult{outcome: GeometryRejected, rejection: t.geometryDiagnostic(codeGeometryConstraints,
				[]FrameID{FrameID(f.id)}, "height requirement conflicts with frame equations", err)}, nil
		}
		if err != nil {
			code := codeGeometrySystem
			if errors.Is(err, polyn.ErrNonFinite) {
				code = codeGeometryNumeric
			}
			return fail(code, FrameID(f.id), "cannot submit height requirement", err)
		}
	}
	widths := make([]float32, len(t.data.frames))
	for i, f := range t.data.frames {
		widths[i] = f.ContentBox.W
	}
	resolved, ds, err := checkSolvedGeometry(ctx, Rect{W: t.data.page.Width, H: t.data.page.Height}, frames, trial, widths, targets)
	if err != nil {
		return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", err)
	}
	if len(ds) != 0 {
		d := ds[0] // Deterministic first source-ordered failure; no partial geometry.
		ids := make([]FrameID, len(d.frames))
		for i, id := range d.frames {
			ids[i] = FrameID(id)
		}
		failure := t.geometryDiagnostic(d.code, ids, d.message, d.cause)
		switch d.code {
		case codeGeometrySystem, codeGeometryIncomplete, codeGeometryNumeric:
			return GeometryResult{}, failure
		default:
			return GeometryResult{outcome: GeometryRejected, rejection: failure}, nil
		}
	}
	result := GeometryResult{outcome: GeometryResolved, frames: make([]FrameInfo, len(resolved))}
	for i, f := range resolved {
		result.frames[i] = f.info()
	}
	if err := ctx.Err(); err != nil {
		return fail(codeGeometryCancelled, 0, "geometry resolution cancelled", err)
	}
	return result, nil
}

func (t *Template) geometryDiagnostic(code diagnosticCode, ids []FrameID, message string, cause error) *GeometryDiagnostic {
	d := &GeometryDiagnostic{Code: string(code), Message: message, Frames: slices.Clone(ids), Sources: make([]SourceRef, len(ids)), cause: cause}
	if t == nil || t.data == nil {
		return d
	}
	for i, id := range ids {
		if id == 0 {
			d.Sources[i] = t.data.page.Source
			continue
		}
		d.Sources[i] = SourceRef{Name: t.data.page.Source.Name, TemplateID: t.ID()}
		for _, f := range t.data.frames {
			if f.ID == id {
				d.Sources[i] = f.Source
				break
			}
		}
	}
	return d
}
