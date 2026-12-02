package template

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

type rect64 struct{ x, y, w, h float64 }

// unresolvedGeometry records checked facts from the failed completion clone.
// Error explanations never infer coordinates by parsing a solver's prose.
type unresolvedGeometry struct {
	top, bottom, height bool
	heightKnown         bool
	heightValue         float64
}

func unresolvedCoordinates(box *boxeq.Box) *unresolvedGeometry {
	u := &unresolvedGeometry{}
	for _, q := range []struct {
		expression polyn.Expr
		unknown    *bool
	}{{box.Top(), &u.top}, {box.Bottom(), &u.bottom}, {box.Height(), &u.height}} {
		value, known, err := q.expression.Evaluate()
		if err != nil {
			continue // Failure to query is not evidence that a value is unknown.
		}
		*q.unknown = !known
		if q.unknown == &u.height && known {
			u.heightValue, u.heightKnown = value, true
		}
	}
	return u
}

func rectangle64(r Rect) rect64 {
	return rect64{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
}

func finite64(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (r rect64) finite() bool {
	return finite64(r.x) && finite64(r.y) && finite64(r.w) && finite64(r.h) && finite64(r.x+r.w) && finite64(r.y+r.h)
}

func (r rect64) positive() bool { return r.finite() && r.w > 0 && r.h > 0 }

func (r rect64) published() Rect {
	return Rect{X: float32(r.x), Y: float32(r.y), W: float32(r.w), H: float32(r.h)}
}

func validateSizeBounds(f arrangedFrame) []diagnostic {
	var ds []diagnostic
	for _, axis := range []struct {
		name     string
		size     float64
		min, max optionalBound
	}{{"width", f.contentBox.w, f.sizing.minWidth, f.sizing.maxWidth},
		{"height", f.contentBox.h, f.sizing.minHeight, f.sizing.maxHeight}} {
		if axis.min.present && axis.size < float64(axis.min.value) {
			ds = append(ds, frameGeometryDiagnostic(f, codeGeometrySizeBounds,
				fmt.Sprintf("content %s %g is below minimum %g", axis.name, axis.size, axis.min.value), nil))
		}
		if axis.max.present && axis.size > float64(axis.max.value) {
			ds = append(ds, frameGeometryDiagnostic(f, codeGeometrySizeBounds,
				fmt.Sprintf("content %s %g exceeds maximum %g", axis.name, axis.size, axis.max.value), nil))
		}
	}
	return ds
}

func horizontalEdges(f frameGeometry) (left, right float64) {
	return float64(f.border.Left) + float64(f.padding.Left), float64(f.border.Right) + float64(f.padding.Right)
}

func verticalEdges(f frameGeometry) (top, bottom float64) {
	return float64(f.border.Top) + float64(f.padding.Top), float64(f.border.Bottom) + float64(f.padding.Bottom)
}

func constraintDiagnostic(source sourceRef, code diagnosticCode, message string, cause error) diagnostic {
	return diagnostic{stage: stageConstraints, code: code, source: source, message: message, cause: cause}
}

// Query errors are invalid programs or numeric failures, never unknown geometry.
func constraintQueryFailure(source sourceRef, message string, err error) diagnostic {
	code := codeConstraintsSystem
	if errors.Is(err, polyn.ErrNonFinite) {
		code = codeConstraintsNumeric
	}
	return constraintDiagnostic(source, code, message, err)
}

// resolveDefaultGeometry owns a temporary completion clone. The base retains
// the contributed system without preferred-height completion. All geometry is
// extracted and validated before any result is returned; failures expose no
// partially resolved arrangement.
func resolveDefaultGeometry(preferred templateGeometry, base *constraintBase) ([]frameGeometry, []diagnostic) {
	viewport := Rect{W: preferred.page.width, H: preferred.page.height}
	widths, ds := fixedReceivingWidths(base, preferred.frames)
	if len(ds) != 0 {
		return nil, ds
	}
	trial, err := base.clone(context.Background())
	if err != nil {
		return nil, []diagnostic{constraintQueryFailure(preferred.page.source, "cannot clone default constraints", err)}
	}
	// These are content heights, before solver/narrowing losses. A hard implied
	// height wins over its CSS preference but must survive final publication too.
	targets := make(map[frameID]float64)
	for _, f := range preferred.frames {
		if !f.sizing.contentHeight {
			continue
		}
		box := trial.Boxes[FrameID(f.id)]
		height, known, err := box.Height().Evaluate()
		if err != nil {
			return nil, []diagnostic{constraintQueryFailure(f.source, "cannot evaluate default height", err)}
		}
		top, bottom := verticalEdges(f)
		if known {
			targets[f.id] = height - top - bottom
			continue
		}
		targets[f.id] = float64(f.contentBox.H)
		if err := box.Constrain().Height(float64(f.contentBox.H) + top + bottom).Err(); err != nil {
			code := codeConstraintsDefault
			if errors.Is(err, polyn.ErrNonFinite) {
				code = codeConstraintsNumeric
			}
			return nil, []diagnostic{constraintDiagnostic(f.source, code, "cannot supply preferred height", err)}
		}
	}
	resolved, failures, err := checkSolvedGeometry(context.Background(), viewport, preferred.frames, trial, widths, targets)
	if err != nil {
		return nil, []diagnostic{constraintQueryFailure(preferred.page.source, "cannot validate default geometry", err)}
	}
	for _, d := range failures {
		code := codeConstraintsDefault
		switch d.code {
		case codeGeometryNumeric:
			code = codeConstraintsNumeric
		case codeGeometryIncomplete:
			code = codeConstraintsIncomplete
		case codeGeometrySystem:
			code = codeConstraintsSystem
		}
		ds = append(ds, constraintDiagnostic(d.source, code, "invalid constrained default: "+d.message, d))
	}
	return resolved, ds
}

// checkSolvedGeometry is shared by loading and explicit height resolution.
// Genuine arrangement violations retain their geometry codes. Extraction and
// publication failures have execution-error codes. Context cancellation publishes
// nothing, including when it occurs after the last solver operation.
func checkSolvedGeometry(ctx context.Context, viewport Rect, frames []frameGeometry, system *ConstraintSystem, widths []float32, targets map[frameID]float64) ([]frameGeometry, []diagnostic, error) {
	raw := make([]arrangedFrame, len(frames))
	corners := make([]boxeq.SolvedBox, len(frames))
	var ds []diagnostic
	for i, f := range frames {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		g, err := system.Boxes[FrameID(f.id)].Geometry()
		if cancelled := ctx.Err(); cancelled != nil {
			return nil, nil, cancelled
		}
		if err != nil {
			code := codeGeometrySystem
			if errors.Is(err, boxeq.ErrIncompleteBox) {
				code = codeGeometryIncomplete
			}
			if errors.Is(err, polyn.ErrNonFinite) {
				code = codeGeometryNumeric
			}
			d := geometryDiagnostic(f.source, code, "cannot extract solved geometry", err)
			d.frames = []frameID{f.id}
			if code == codeGeometryIncomplete {
				d.unresolved = unresolvedCoordinates(system.Boxes[FrameID(f.id)])
			}
			ds = append(ds, d)
			continue
		}
		corners[i] = g
		border := rect64{g.Corners[0].X(), g.Corners[0].Y(), g.Corners[1].X() - g.Corners[0].X(), g.Corners[2].Y() - g.Corners[0].Y()}
		left, right := horizontalEdges(f)
		top, bottom := verticalEdges(f)
		content := rect64{border.x + left, border.y + top, border.w - left - right, border.h - top - bottom}
		raw[i] = arrangedFrame{id: f.id, source: f.source, sizing: f.sizing, borderBox: border, contentBox: content}
		if !border.finite() || !content.finite() {
			ds = append(ds, frameGeometryDiagnostic(raw[i], codeGeometryNumeric, "nonfinite rectangle arithmetic", nil))
		} else if target := targets[f.id]; target > 0 && content.h <= 0 {
			ds = append(ds, frameGeometryDiagnostic(raw[i], codeGeometryNumeric, "solver rounding lost a positive height requirement", nil))
		}
	}
	if len(ds) != 0 {
		return nil, ds, nil
	}
	if failures := validateArrangement64(viewport, raw); len(failures) != 0 {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		return nil, failures, nil
	}
	resolved := slices.Clone(frames)
	for i, f := range raw {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		resolved[i].borderBox, resolved[i].contentBox = f.borderBox.published(), f.contentBox.published()
		published := resolved[i]
		var message string
		switch {
		case !positiveRect(published.borderBox) || !positiveRect(published.contentBox):
			message = "publication loses finite positive receiving geometry"
		case published.contentBox.W != widths[i]:
			message = "publication changes the fixed receiving width"
		case targets[f.id] > 0 && float64(published.contentBox.H) < targets[f.id]:
			message = "published receiving height is below its requirement"
		case !certifyCorners(published.borderBox, corners[i], geometryTolerance(viewport)):
			message = "published border corners exceed the conversion tolerance"
		}
		if message != "" {
			ds = append(ds, frameGeometryDiagnostic(f, codeGeometryNumeric, message, nil))
		}
	}
	if len(ds) != 0 {
		return nil, ds, nil
	}
	// Raw geometry passed; a failure after narrowing is numerical.
	for _, d := range validateArrangement(viewport, resolved) {
		failure := d
		failure.code, failure.cause = codeGeometryNumeric, d
		ds = append(ds, failure)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if len(ds) != 0 {
		return nil, ds, nil
	}
	return resolved, nil, nil
}

// All X coordinates must be known before any temporary height is introduced.
// Checking only a width would admit an unanchored horizontal position.
func fixedReceivingWidths(base *constraintBase, frames []frameGeometry) ([]float32, []diagnostic) {
	widths := make([]float32, len(frames))
	var ds []diagnostic
	for i, f := range frames {
		var x [4]float64
		valid := true
		for corner := range x {
			value, known, err := base.boxes[FrameID(f.id)].Point(corner).X.Evaluate()
			if err != nil {
				ds = append(ds, constraintQueryFailure(f.source, "cannot evaluate horizontal geometry", err))
				valid = false
				break
			}
			if !known {
				ds = append(ds, constraintDiagnostic(f.source, codeConstraintsHorizontal, "horizontal coordinates must be fixed before supplying heights", nil))
				valid = false
				break
			}
			x[corner] = value
		}
		if valid {
			left, right := horizontalEdges(f)
			width := x[1] - x[0] - left - right
			widths[i] = float32(width)
			if !finite64(width) || !finite64(float64(widths[i])) {
				ds = append(ds, constraintDiagnostic(f.source, codeConstraintsNumeric, "nonfinite fixed receiving width", nil))
			}
		}
	}
	return widths, ds
}

func certifyCorners(published Rect, solved boxeq.SolvedBox, tolerance float64) bool {
	r := rectangle64(published)
	x, y := [4]float64{r.x, r.x + r.w, r.x, r.x + r.w}, [4]float64{r.y, r.y, r.y + r.h, r.y + r.h}
	for i, corner := range solved.Corners {
		if math.Abs(x[i]-corner.X()) > tolerance || math.Abs(y[i]-corner.Y()) > tolerance {
			return false
		}
	}
	return true
}
