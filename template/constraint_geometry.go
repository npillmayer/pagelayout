package template

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

type rect64 struct{ x, y, w, h float64 }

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
			ds = append(ds, geometryDiagnostic(f.source, codeGeometrySizeBounds,
				fmt.Sprintf("content %s %g is below minimum %g", axis.name, axis.size, axis.min.value), nil))
		}
		if axis.max.present && axis.size > float64(axis.max.value) {
			ds = append(ds, geometryDiagnostic(f.source, codeGeometrySizeBounds,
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
// authored equations only. All geometry is extracted and validated before any
// result is returned; failures expose no partially resolved arrangement.
func resolveDefaultGeometry(preferred templateGeometry, base *constraintBase) ([]frameGeometry, []diagnostic) {
	viewport := Rect{W: preferred.page.width, H: preferred.page.height}
	widths, ds := fixedReceivingWidths(base, preferred.frames)
	if len(ds) != 0 {
		return nil, ds
	}
	trial, err := base.clone()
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
	raw := make([]arrangedFrame, len(preferred.frames))
	corners := make([]boxeq.SolvedBox, len(preferred.frames))
	for i, f := range preferred.frames {
		g, err := trial.Boxes[FrameID(f.id)].Geometry()
		if err != nil {
			d := constraintQueryFailure(f.source, "cannot extract default geometry", err)
			if errors.Is(err, boxeq.ErrIncompleteBox) {
				d.code = codeConstraintsIncomplete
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
			ds = append(ds, constraintDiagnostic(f.source, codeConstraintsNumeric, "nonfinite default rectangle arithmetic", nil))
		} else if target := targets[f.id]; target > 0 && content.h <= 0 {
			ds = append(ds, constraintDiagnostic(f.source, codeConstraintsNumeric, "solver rounding lost a positive default requirement", nil))
		}
	}
	if len(ds) != 0 {
		return nil, ds
	}
	if failures := validateArrangement64(viewport, raw); len(failures) != 0 {
		return nil, constrainedArrangementFailures(failures, codeConstraintsDefault)
	}
	resolved := slices.Clone(preferred.frames)
	for i, f := range raw {
		resolved[i].borderBox, resolved[i].contentBox = f.borderBox.published(), f.contentBox.published()
		published := resolved[i]
		var message string
		switch {
		case !positiveRect(published.borderBox) || !positiveRect(published.contentBox):
			message = "publication loses finite positive receiving geometry"
		case published.contentBox.W != widths[i]:
			message = "publication changes the fixed receiving width"
		case targets[f.id] > 0 && float64(published.contentBox.H) < targets[f.id]:
			message = "published receiving height is below its default requirement"
		case !certifyCorners(published.borderBox, corners[i], geometryTolerance(viewport)):
			message = "published border corners exceed the conversion tolerance"
		}
		if message != "" {
			ds = append(ds, constraintDiagnostic(f.source, codeConstraintsNumeric, message, nil))
		}
	}
	if len(ds) != 0 {
		return nil, ds
	}
	// Raw geometry already passed; a failure after narrowing is numerical.
	if failures := validateArrangement(viewport, resolved); len(failures) != 0 {
		return nil, constrainedArrangementFailures(failures, codeConstraintsNumeric)
	}
	return resolved, nil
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

func constrainedArrangementFailures(failures []diagnostic, code diagnosticCode) []diagnostic {
	ds := make([]diagnostic, len(failures))
	for i, d := range failures {
		ds[i] = constraintDiagnostic(d.source, code, "invalid constrained default: "+d.message, d)
	}
	return ds
}
