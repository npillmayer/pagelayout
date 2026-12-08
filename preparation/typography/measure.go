package typography

import (
	"context"
	"fmt"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/typography/glyphing/paragraph"
)

// MeasureIntrinsic returns a covered block container's border-box bounds in CSS
// pixels, excluding its own margins. It borrows the exact preparation/session
// pair created with this bridge. ctx supplies a definite root percentage basis
// and fallback font size; it does not constrain paragraph line widths.
// Atomic border bounds round outward to DU and returned paragraph bounds round
// outward to CSS float32. Signed physical margins use nearest conversion and are
// added once. These conservative bounds are not exact frozen sizes or a substitute
// for Fit's physical enclosure and height checks.
//
// CSS core aggregates nested bounds; only retained paragraphs are measured.
// Calls are serialized with session/shared-service use. No request, geometry or
// width-dependent answer is retained. Base shaping is reused; manual alternatives
// may be discovered lazily. Failure returns zero widths without poisoning the
// session or prior outputs. Missing/mismatched handles never trigger preparation.
func MeasureIntrinsic(p *content.PreparedSnapshot, s *content.PreparationSession, root content.Box, ctx layout.ResolveContext) (layout.IntrinsicWidths, error) {
	return content.MeasureIntrinsic(p, s, root, ctx, groupMeasurer{})
}

type groupMeasurer struct{}

func (groupMeasurer) MeasureGroup(ctx context.Context, handle content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if ctx == nil {
		return layout.IntrinsicWidths{}, content.ErrInvalidPreparation
	}
	if err := ctx.Err(); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	h, ok := handle.(*preparedGroup)
	if !ok || h == nil || h.paragraph == nil || h.input.Group != r.Group || h.input.Owner != r.Owner {
		return layout.IntrinsicWidths{}, content.ErrInvalidPreparation
	}
	fail := func(err error) (layout.IntrinsicWidths, error) {
		return layout.IntrinsicWidths{}, groupError(h.input, content.StageMeasurement, err)
	}
	if nilService(r.Edges) || nilService(r.Atomics) {
		return fail(invalidMeasurement("missing measurement views"))
	}
	atoms, err := atomicIntrinsics(h.input, r)
	if err != nil {
		return fail(err)
	}
	var checkpoint *paragraph.TrialCheckpoint
	var consumed []layout.BoxID
	if r.Checkpoint != nil {
		cp, ok := r.Checkpoint.(*fitCheckpoint)
		if !ok || cp == nil || cp.group != r.Group || cp.position != r.From || cp.checkpoint == nil {
			return fail(content.ErrPreparationProtocol)
		}
		checkpoint = cp.checkpoint
		consumed = cp.markers
	} else if r.From != (layout.ParagraphPosition{}) || len(r.ConsumedAtomics) != 0 {
		return fail(content.ErrPreparationProtocol)
	}
	if err := validateMarkers(h.input, r.Markers, r.ConsumedMarkers, consumed); err != nil {
		return fail(err)
	}
	w, err := h.paragraph.MeasureIntrinsic(paragraph.MeasureRequest{Atomics: atoms, Prefix: checkpoint})
	if err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// Khipu already includes each leading advance. The public CSS bounds must
	// also contain its retained metric box plus gap, which may exceed the sum
	// of the separately rounded DU primitives. Cover that inequality in DU
	// before publication so a containing auto-width atomic cannot round it away.
	for _, m := range r.Markers {
		advance, err := cssMinimumToDU(m.Metrics.Width + m.Metrics.Gap)
		if err != nil {
			return fail(err)
		}
		w.MinContent = max(w.MinContent, advance)
		w.MaxContent = max(w.MaxContent, advance)
	}
	result, err := intrinsicSummary(w)
	if err != nil {
		return fail(err)
	}
	return result, nil
}

func atomicIntrinsics(g content.GroupInput, r content.InlineMeasureRequest) ([]khipu.AtomicIntrinsic, error) {
	atoms := make([]khipu.AtomicIntrinsic, 0, len(g.Occurrences))
	if len(r.ConsumedAtomics) > len(g.Occurrences) {
		return nil, invalidMeasurement("too many consumed atomics")
	}
	for index, occurrence := range g.Occurrences {
		info, _ := occurrence.Box.Info()
		if index < len(r.ConsumedAtomics) {
			if r.ConsumedAtomics[index] != info.ID {
				return nil, invalidMeasurement("consumed atomic prefix identity")
			}
			if _, present := r.Atomics.Lookup(info.ID); present {
				return nil, invalidMeasurement("consumed atomic was remeasured")
			}
			continue
		}
		atom, ok := r.Atomics.Lookup(info.ID)
		if !ok || atom.BoxID != info.ID {
			return nil, invalidMeasurement("missing or mismatched atomic bounds")
		}
		edges, ok := r.Edges.Lookup(info.ID)
		if !ok {
			return nil, invalidMeasurement("missing atomic margins")
		}
		// Check ordering before quantization: reversed endpoints can round equal.
		if atom.BorderWidths.MinContent > atom.BorderWidths.MaxContent {
			return nil, invalidMeasurement("reversed atomic border bounds")
		}
		var values [4]dimen.DU
		for i, px := range []float32{atom.BorderWidths.MinContent, atom.BorderWidths.MaxContent, edges.Margin.Left, edges.Margin.Right} {
			var v dimen.DU
			var err error
			if i < 2 {
				v, err = cssMinimumToDU(px)
			} else {
				v, err = cssToDU(px, true)
			}
			if err != nil {
				return nil, fmt.Errorf("atomic box %d: %w", info.ID, err)
			}
			values[i] = v
		}
		// Border widths are conservative intrinsic bounds, not physical sizes:
		// round them outward before the enclosing paragraph measures its advance.
		// Signed margins retain nearest primitive conversion. Add in int64 and
		// check the complete advances; a wide prefix may be canceled by a margin.
		lo := int64(values[0]) + int64(values[2]) + int64(values[3])
		hi := int64(values[1]) + int64(values[2]) + int64(values[3])
		if lo <= -int64(dimen.Fil) || hi >= int64(dimen.Fil) || lo > hi {
			return nil, invalidMeasurement("atomic advance outside finite DU domain")
		}
		// Border widths already include padding/borders. Owner edges, vertical
		// margins and final heights are not part of the paragraph contribution.
		atoms = append(atoms, khipu.AtomicIntrinsic{ID: contracts.AtomicID(occurrence.ID), MinAdvance: dimen.DU(lo), MaxAdvance: dimen.DU(hi)})
	}
	return atoms, nil
}

const duPerCSSPixel = float64(dimen.BP) * 3 / 4 // 96 CSS px = 72 big points.

func invalidMeasurement(message string) error {
	return fmt.Errorf("%w: %s", contracts.ErrIllegalArguments, message)
}

// cssToDU converts physical primitives to nearest DU, with checked signedness
// and finite range. Intrinsic bounds and receiver limits need directed rounding.
func cssToDU(px float32, signed bool) (dimen.DU, error) {
	v := float64(px)
	if math.IsNaN(v) || math.IsInf(v, 0) || !signed && v < 0 {
		return 0, invalidMeasurement("non-finite or negative CSS dimension")
	}
	v = math.Round(v * duPerCSSPixel)
	if math.Abs(v) >= float64(dimen.Fil) {
		return 0, invalidMeasurement("CSS dimension outside finite DU domain")
	}
	return dimen.DU(v), nil
}

// cssMinimumToDU converts a nonnegative CSS lower bound, rather than a physical
// primitive. Round outward; nearest conversion is retained for material itself.
func cssMinimumToDU(px float32) (dimen.DU, error) {
	if _, err := cssToDU(px, false); err != nil {
		return 0, err
	}
	v := math.Ceil(float64(px) * duPerCSSPixel)
	if v >= float64(dimen.Fil) {
		return 0, invalidMeasurement("CSS minimum outside finite DU domain")
	}
	return dimen.DU(v), nil
}

func intrinsicSummary(w khipu.IntrinsicWidths) (layout.IntrinsicWidths, error) {
	if w.MinContent < 0 || w.MaxContent < w.MinContent || w.MaxContent >= dimen.Fil {
		return layout.IntrinsicWidths{}, invalidMeasurement("invalid paragraph intrinsic bounds")
	}
	lo, err := widthToCSS(w.MinContent.Points())
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	hi, err := widthToCSS(w.MaxContent.Points())
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return layout.IntrinsicWidths{MinContent: lo, MaxContent: hi}, nil
}
