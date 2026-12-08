package template

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/w3c-dom/dimen"
)

// templateGeometry owns numeric frame values in source order. It contains no
// styles or solver state; preferred geometry still needs arrangement validation.
type templateGeometry struct {
	id     string
	page   pageInput
	frames []frameGeometry
}

type catalogInput struct {
	geometry  templateGeometry
	preferred []frameGeometry
	base      *constraintBase
}

type frameGeometry struct {
	id                      frameID
	source                  sourceRef
	flow                    string
	borderBox, contentBox   Rect
	margin, padding, border Edges
	paint                   boxPaint
	sizing                  frameSizing
}

// compileTemplates prepares every CSS preference and declaration before invoking
// any Go callback. Each selected contribution is then snapshotted and completed
// independently. Publication is whole-collection and retains no loading objects.
// Source is required when declarations or a Go loader are supplied.
func compileTemplates(input *validatedCollection, source *templateCollection, loader ConstraintLoader, declarations []parsedDeclaration) (*Catalog, error) {
	declared := make(map[string]parsedDeclaration, len(declarations))
	for _, d := range declarations {
		declared[d.source.templateID] = d
	}
	var geometries []templateGeometry
	byID := make(map[string]templateGeometry)
	var ds []diagnostic
	for _, definition := range input.templates {
		_, hasDeclaration := declared[definition.id]
		page := definition.page
		viewport := Rect{W: page.width, H: page.height}
		if !positiveRect(viewport) {
			ds = append(ds, geometryDiagnostic(page.source, codeGeometryInvalid, "page dimensions must be finite and positive", nil))
			continue
		}
		frames, failures := resolvePreferredFrames(definition.frames, viewport)
		ds = append(ds, failures...)
		if loader == nil && !hasDeclaration {
			// These frames can only use fixed geometry. Retain independent
			// arrangement diagnostics even when another frame cannot resolve.
			if len(failures) == 0 {
				if err := missingConstraintSystem(frames); err != nil {
					ds = append(ds, err.(*LoadError).diagnostics()...)
				} else {
					ds = append(ds, validateArrangement(viewport, frames)...)
				}
			} else {
				ds = append(ds, validateArrangement(viewport, frames)...)
			}
		}
		if len(failures) != 0 {
			continue
		}
		geometry := templateGeometry{id: definition.id, page: page, frames: frames}
		geometries = append(geometries, geometry)
		byID[definition.id] = geometry
	}
	contributions := make(map[string]*compiledDeclaration, len(declarations))
	for _, d := range declarations { // Block source order, not template order.
		geometry, available := byID[d.source.templateID]
		if !available {
			continue // Preferred geometry already supplied the diagnostic.
		}
		system, err := compileDeclaration(d, source.byID[geometry.id], geometry)
		if err != nil {
			for _, failure := range err.(*LoadError).diagnostics() {
				ds = append(ds, withAuthoringContext(failure, declarationContext(source, d, geometry)))
			}
			continue
		}
		contributions[geometry.id] = &compiledDeclaration{system: system, source: d.source}
	}
	if len(ds) != 0 {
		return nil, orderedSourceError(ds)
	}

	var compiled []catalogInput
	for _, geometry := range geometries {
		declaration, hasDeclaration := declared[geometry.id]
		frames := geometry.frames
		var base *constraintBase
		if loader != nil || contributions[geometry.id] != nil {
			in := newConstraintInput(source, source.byID[geometry.id], geometry)
			var err error
			base, err = loadConstraints(loader, in, contributions[geometry.id])
			if err != nil {
				// A loader error stops callbacks, including later definitions.
				for _, failure := range err.(*LoadError).diagnostics() {
					// Callback execution errors keep their own context even when a
					// declaration exists. They are not mistakes in the DSL.
					if hasDeclaration && failure.code != codeConstraintsLoader {
						failure = withAuthoringContext(failure, declarationContext(source, declaration, geometry))
					}
					ds = append(ds, failure)
				}
				return nil, orderedSourceError(ds)
			}
		}
		if base == nil {
			if loader != nil { // An abstaining Go loader selects fixed geometry.
				ds = append(ds, validateArrangement(Rect{W: geometry.page.width, H: geometry.page.height}, frames)...)
			}
		} else {
			var failures []diagnostic
			preferred := geometry
			geometry.frames, failures = resolveDefaultGeometry(geometry, base)
			if hasDeclaration {
				for i, failure := range failures {
					failures[i] = withAuthoringContext(failure, declarationContext(source, declaration, preferred))
				}
			}
			ds = append(ds, failures...)
		}
		compiled = append(compiled, catalogInput{geometry: geometry, preferred: frames, base: base})
	}
	if len(ds) > 0 {
		return nil, orderedSourceError(ds)
	}
	return buildCatalog(compiled), nil
}

// resolvePreferredFrames resolves each frame independently against a positive
// page viewport. Conflicting positions and nonpositive receiving sizes remain
// available for arrangement validation. Unresolvable frames are omitted without
// renumbering the others; callers must retain the diagnostics and not publish a
// partial result. Returned values share no mutable storage with the inputs.
func resolvePreferredFrames(input []frameInput, viewport Rect) ([]frameGeometry, []diagnostic) {
	var frames []frameGeometry
	var ds []diagnostic
	for _, frame := range input {
		g, err := layout.ResolveFixedGeometry(frame.constraints, viewport, layout.FixedLayoutOptions{})
		if err != nil {
			code := codeGeometryResolve
			if errors.Is(err, layout.ErrFixedContentDependency) {
				code = codeGeometryContent
			}
			if errors.Is(err, layout.ErrUnsupportedPosition) {
				code = codeGeometryPosition
			}
			ds = append(ds, geometryDiagnostic(frame.source, code, "cannot resolve fixed frame", err))
			continue
		}
		frames = append(frames, frameGeometry{
			id: frame.id, source: frame.source, flow: frame.flow,
			borderBox: g.Frame, contentBox: g.Content,
			margin: absoluteEdges(frame.constraints.Margin), padding: absoluteEdges(frame.constraints.Padding), border: absoluteEdges(frame.constraints.Border),
			paint: frame.paint, sizing: frame.sizing})
	}
	return frames, ds
}

// validateArrangement checks numeric geometry against a positive page viewport,
// without consulting CSS inputs or modifying the rectangles. Frames arrive in
// source order, with content rectangles derived from their effective edges.
func validateArrangement(viewport Rect, frames []frameGeometry) []diagnostic {
	values := make([]arrangedFrame, len(frames))
	for i, f := range frames {
		values[i] = arrangedFrame{id: f.id, source: f.source, sizing: f.sizing,
			borderBox: rectangle64(f.borderBox), contentBox: rectangle64(f.contentBox)}
	}
	return validateArrangement64(viewport, values)
}

// arrangedFrame holds either solver precision or published rectangle values.
// Both use the same arrangement checks and page-scale tolerance.
type arrangedFrame struct {
	id                    frameID
	source                sourceRef
	sizing                frameSizing
	borderBox, contentBox rect64
}

func validateArrangement64(viewport Rect, frames []arrangedFrame) []diagnostic {
	tolerance := geometryTolerance(viewport)
	var ds []diagnostic
	receiving := make([]int, 0, len(frames))
	for i, frame := range frames {
		if !frame.borderBox.positive() || !frame.contentBox.positive() {
			ds = append(ds, frameGeometryDiagnostic(frame, codeGeometryReceiving, "frame border and receiving content rectangles must be finite and positive", nil))
			continue
		}
		ds = append(ds, validateSizeBounds(frame)...)
		if !containsRect(rectangle64(viewport), frame.borderBox, tolerance) {
			ds = append(ds, frameGeometryDiagnostic(frame, codeGeometryBounds, "frame border box extends outside the page", nil))
		}
		for _, j := range receiving {
			earlier := frames[j]
			if overlaps(earlier.borderBox, frame.borderBox, tolerance) {
				d := frameGeometryDiagnostic(frame, codeGeometryOverlap,
					fmt.Sprintf("frame %d overlaps frame %d at %s", frame.id, earlier.id, earlier.source.path), nil)
				d.frames = append(d.frames, earlier.id)
				ds = append(ds, d)
			}
		}
		// Out-of-page frames still participate in later overlap checks; frames
		// without a positive receiver cannot supply a meaningful comparison.
		receiving = append(receiving, i)
	}
	return ds
}

func frameGeometryDiagnostic(f arrangedFrame, code diagnosticCode, message string, cause error) diagnostic {
	d := geometryDiagnostic(f.source, code, message, cause)
	d.frames = []frameID{f.id}
	return d
}

// buildCatalog copies fully validated arrangements into independent catalog
// storage. Callers must establish whole-collection success before calling it.
func buildCatalog(inputs []catalogInput) *Catalog {
	out := &Catalog{byID: make(map[string]*compiledTemplate)}
	for _, input := range inputs {
		geometry := input.geometry
		t := &compiledTemplate{id: geometry.id,
			page:  geometry.page.info(),
			flows: make(map[string][]int), preferred: slices.Clone(input.preferred), base: input.base}
		for _, frame := range geometry.frames {
			position := len(t.frames)
			t.frames = append(t.frames, frame.info())
			t.flows[frame.flow] = append(t.flows[frame.flow], position)
		}
		out.ids = append(out.ids, t.id)
		out.byID[t.id] = t
	}
	return out
}

func (p pageInput) info() PageInfo {
	return PageInfo{Width: p.width, Height: p.height, Paint: publicPaint(p.paint), Source: publicSource(p.source)}
}

func (f frameGeometry) info() FrameInfo {
	return FrameInfo{ID: FrameID(f.id), Flow: f.flow, BorderBox: f.borderBox, ContentBox: f.contentBox,
		Margin: f.margin, Padding: f.padding, Border: f.border,
		Paint: publicPaint(f.paint), Source: publicSource(f.source)}
}

func geometryDiagnostic(source sourceRef, code diagnosticCode, message string, cause error) diagnostic {
	return diagnostic{stage: stageGeometry, code: code, source: source, message: message, cause: cause}
}

// The template profile restricts effective edges to absolute CSS pixels and zero margins.
func absoluteEdges(e layout.EdgeLengths) Edges {
	return Edges{Top: e.Top.Value, Right: e.Right.Value, Bottom: e.Bottom.Value, Left: e.Left.Value}
}

func positiveRect(r Rect) bool {
	for _, v := range []float32{r.X, r.Y, r.W, r.H} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return r.W > 0 && r.H > 0
}

// Comparisons allow one source DU or eight float32 spacings below the larger
// page dimension, whichever is greater. Sum endpoints in float64 to avoid adding
// another rounding step. Tolerance never changes published geometry or relaxes
// strictly positive sizes. Cap it at half the smaller span for each axis so an
// entire tiny receiver cannot be treated as a rounding-sized overlap/overflow.
func geometryTolerance(page Rect) float64 {
	scale := max(page.W, page.H)
	spacing := float64(scale) - float64(math.Nextafter32(scale, 0))
	return max(dimen.DU(1).CSSPixels(), 8*spacing)
}

func axisTolerance(tolerance, a, b float64) float64 {
	return min(tolerance, min(a, b)/2)
}

func containsRect(outer, inner rect64, tolerance float64) bool {
	x, y := axisTolerance(tolerance, outer.w, inner.w), axisTolerance(tolerance, outer.h, inner.h)
	return inner.x >= outer.x-x && inner.y >= outer.y-y &&
		inner.x+inner.w <= outer.x+outer.w+x && inner.y+inner.h <= outer.y+outer.h+y
}

func overlaps(a, b rect64, tolerance float64) bool {
	w := min(a.x+a.w, b.x+b.w) - max(a.x, b.x)
	h := min(a.y+a.h, b.y+b.h) - max(a.y, b.y)
	return w > axisTolerance(tolerance, a.w, b.w) && h > axisTolerance(tolerance, a.h, b.h)
}
