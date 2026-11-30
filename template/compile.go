package template

import (
	"errors"
	"fmt"
	"math"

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

type frameGeometry struct {
	id                      frameID
	source                  sourceRef
	flow                    string
	borderBox, contentBox   Rect
	margin, padding, border Edges
	paint                   boxPaint
	sizing                  frameSizing
}

// compileTemplates accepts only validated, detached geometry inputs. The fixed
// path uses CSS preferences directly as the arrangement. Resolve and validate all
// definitions before building a catalog, retaining no intermediate input storage.
func compileTemplates(input *validatedCollection) (*Catalog, error) {
	var geometries []templateGeometry
	var ds []diagnostic
	for _, definition := range input.templates {
		page := definition.page
		viewport := Rect{W: page.width, H: page.height}
		if !positiveRect(viewport) {
			ds = append(ds, geometryDiagnostic(page.source, codeGeometryInvalid, "page dimensions must be finite and positive", nil))
			continue
		}
		frames, failures := resolvePreferredFrames(definition.frames, viewport)
		ds = append(ds, failures...)
		ds = append(ds, validateArrangement(viewport, frames)...)
		geometries = append(geometries, templateGeometry{id: definition.id, page: page, frames: frames})
	}
	if len(ds) > 0 {
		return nil, orderedStyleError(ds)
	}
	return buildCatalog(geometries), nil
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
	tolerance := geometryTolerance(viewport)
	var ds []diagnostic
	receiving := make([]int, 0, len(frames))
	for i, frame := range frames {
		if !positiveRect(frame.borderBox) || !positiveRect(frame.contentBox) {
			ds = append(ds, geometryDiagnostic(frame.source, codeGeometryReceiving, "frame border and receiving content rectangles must be finite and positive", nil))
			continue
		}
		if !containsRect(viewport, frame.borderBox, tolerance) {
			ds = append(ds, geometryDiagnostic(frame.source, codeGeometryBounds, "frame border box extends outside the page", nil))
		}
		for _, j := range receiving {
			earlier := frames[j]
			if overlaps(earlier.borderBox, frame.borderBox, tolerance) {
				ds = append(ds, geometryDiagnostic(frame.source, codeGeometryOverlap,
					fmt.Sprintf("frame %d overlaps frame %d at %s", frame.id, earlier.id, earlier.source.path), nil))
			}
		}
		// Out-of-page frames still participate in later overlap checks; frames
		// without a positive receiver cannot supply a meaningful comparison.
		receiving = append(receiving, i)
	}
	return ds
}

// buildCatalog copies fully validated arrangements into independent catalog
// storage. Callers must establish whole-collection success before calling it.
func buildCatalog(geometries []templateGeometry) *Catalog {
	out := &Catalog{byID: make(map[string]*compiledTemplate)}
	for _, geometry := range geometries {
		t := &compiledTemplate{id: geometry.id,
			page:  geometry.page.info(),
			flows: make(map[string][]int)}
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
	return max(1/float64(dimen.PX), 8*spacing)
}

func axisTolerance(tolerance float64, a, b float32) float64 {
	return min(tolerance, float64(min(a, b))/2)
}

func containsRect(outer, inner Rect, tolerance float64) bool {
	x, y := axisTolerance(tolerance, outer.W, inner.W), axisTolerance(tolerance, outer.H, inner.H)
	return float64(inner.X) >= float64(outer.X)-x && float64(inner.Y) >= float64(outer.Y)-y &&
		float64(inner.X)+float64(inner.W) <= float64(outer.X)+float64(outer.W)+x &&
		float64(inner.Y)+float64(inner.H) <= float64(outer.Y)+float64(outer.H)+y
}

func overlaps(a, b Rect, tolerance float64) bool {
	w := min(float64(a.X)+float64(a.W), float64(b.X)+float64(b.W)) - max(float64(a.X), float64(b.X))
	h := min(float64(a.Y)+float64(a.H), float64(b.Y)+float64(b.H)) - max(float64(a.Y), float64(b.Y))
	return w > axisTolerance(tolerance, a.W, b.W) && h > axisTolerance(tolerance, a.H, b.H)
}
