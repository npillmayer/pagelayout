// Package typography connects frozen typography paragraphs to pagelayout's
// neutral box paint traversal. It submits positioned glyph ranges and enters
// atomic interiors at the existing FragmentResult anchors, without extracting
// outlines or choosing a drawing backend.
//
// # Delivering selected pages
//
// Call [WalkPage] from a pagelayout.Sequence.Shipout consumer for pages
// produced with preparation/typography. For a finished assembly use [WalkBox].
// Both take an explicit render.GlyphOrderer, paint.Decorations and a glyph
// callback. Supply Box for both walks, Page and Frame for pages, and Marker
// and Image whenever the corresponding material occurs. Keep borrowed fonts
// usable during the walk and while the consumer retains results.
//
// Each glyph callback receives a nonempty half-open range in one immutable
// render.FragmentResult. Consume only that range. The bridge enters atomic
// interiors between ranges and resumes the same parent result; drawing the full
// result on every call would duplicate glyphs. It preserves khipu/typography's
// existing style-span, cluster, glyph-order and foreground decisions.
//
// # Units and ownership
//
// Glyph X/Y and the supplied translation are big points, top-left, Y down. Add
// the translation to each glyph origin once. Decoration callbacks still receive
// CSS pixels. Baselines, frame attachment and atomic placement are already
// accounted for; do not apply another conversion or anchor translation.
//
// Callbacks and ordering run serially. A glyph callback may retain its immutable
// result while keeping borrowed fonts valid; source text and preparation state
// are not retained in that result. The caller owns drawing resources and document
// finalization. Errors preserve their causes in paint.Error and stop traversal
// without rolling back earlier output.
//
// For direct PDF output, pair Decorations from
// github.com/npillmayer/docrender/adapter/pagelayoutpdf with the same PDF
// page's PaintFragmentGlyphs method. For capture, bind the adapters in
// github.com/npillmayer/docrender/adapter/pagelayout and
// github.com/npillmayer/docrender/adapter/typography to the same target.
// The caller chooses and imports these adapters. Semantic text and
// display-list representation remain outside the bridge's scope.
package typography

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/render"
	"golang.org/x/text/unicode/bidi"
)

// WalkPage connects paint.WalkPage to typed frozen paragraph output. It builds
// one FragmentResult per selected paragraph, using existing resolved foreground
// paint and the explicit orderer. No shaping, line breaking, outline extraction
// or new paragraph ordering policy occurs.
//
// ctx must be nonnil and page must be a valid frozen page with typography
// preparation payloads. Missing inputs or services return paint.ErrInvalidRequest
// wrapped in paint.Error before output. Incompatible payloads or occurrence
// associations can fail later, after decoration callbacks have run.
//
// glyphs receives nonempty half-open ranges in a result's existing glyph order,
// interleaved with atomic interiors at their existing anchors. Equal-boundary
// and line-end anchors keep their order, including in glyph-free paragraphs.
// xBP/yBP translate local glyph origins to page-local big points, Y down. They
// convert the neutral paragraph origin from CSS pixels exactly once; consumers
// must not add baseline, ancestor or atomic-anchor offsets again. Decoration
// callbacks retain the neutral API's CSS-pixel coordinates.
//
// Supply the orderer, glyph callback and the decoration callbacks required
// by [paint.WalkPage]. The glyph callback may retain its immutable result
// while keeping borrowed font resources valid. Each call gets an independent
// result wrapper. Replacing it cannot affect later calls. Failures stop
// playback and preserve their causes in [paint.Error]. The caller owns page
// finalization and any recovery from partial output.
func WalkPage(ctx context.Context, page *pagelayout.Page, orderer render.GlyphOrderer,
	decorations paint.Decorations,
	glyphs func(result *render.FragmentResult, span render.IndexRange, xBP, yBP float64) error,
) error {
	if nilOrderer(orderer) || glyphs == nil {
		return &paint.Error{Page: page.Number(), Operation: "input",
			Err: fmt.Errorf("%w: glyph orderer and glyph callback required", paint.ErrInvalidRequest)}
	}
	return paint.WalkPage(ctx, page, decorations, func(p paint.Paragraph, enterAtomic func(content.Box) error) error {
		return paintParagraph(ctx, p, contextOrderer{ctx, orderer}, glyphs, enterAtomic)
	})
}

// paintParagraph joins by selected occurrence ID, not group identity alone: a
// continued group can appear on several pages. Atomic anchors schedule entry;
// each interior uses its own published paragraph origin, not the parent's anchor
// as an additional translation.
func paintParagraph(ctx context.Context, p paint.Paragraph, orderer render.GlyphOrderer,
	glyphs func(*render.FragmentResult, render.IndexRange, float64, float64) error,
	enterAtomic func(content.Box) error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bundle, err := prep.InspectFragment(p.Fragment)
	if err != nil {
		return err
	}
	g, ok := bundle.Group(p.Info.ID)
	if !ok || g.Input.Group != p.Info.Group || g.Input.Owner != p.Info.Owner ||
		g.Input.ParentAtomic != p.Info.ParentAtomic || g.X != p.Info.X || g.Y != p.Info.Y {
		return fmt.Errorf("%w: selected paragraph association", content.ErrPreparationProtocol)
	}
	textPaint := render.TextPaint{Default: g.Input.TextStyle.Foreground,
		Spans: make([]render.SolidPaintSpan, len(g.Input.Paint))}
	for i, span := range g.Input.Paint {
		textPaint.Spans[i] = render.SolidPaintSpan{Start: span.Start, End: span.End, Color: span.Color}
	}
	result, err := render.BuildFragmentResult(g.Paragraph, textPaint, orderer)
	if err != nil {
		return err
	}
	x, y := .75*float64(p.PageX), .75*float64(p.PageY)
	submit := func(start, end int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if start == end {
			return nil
		}
		copy := *result // Share frozen backing, not the callback's writable wrapper.
		return errors.Join(glyphs(&copy, render.IndexRange{Start: start, End: end}, x, y), ctx.Err())
	}
	start := 0
	for i := 0; i < result.AtomicCount(); i++ {
		anchor, _ := result.Atomic(i)
		// IDs address the full paragraph's occurrence table, also for a suffix.
		// They are neither BoxIDs nor indexes into this result's selected anchors.
		id := uint64(anchor.ID)
		if id == 0 || id > uint64(len(g.Input.Occurrences)) || g.Input.Occurrences[id-1].ID != id {
			return fmt.Errorf("%w: atomic occurrence %d", content.ErrPreparationProtocol, id)
		}
		if err := submit(start, anchor.BeforeGlyph); err != nil {
			return err
		}
		if err := enterAtomic(g.Input.Occurrences[id-1].Box); err != nil {
			return err
		}
		start = anchor.BeforeGlyph
	}
	return submit(start, result.GlyphCount())
}

// contextOrderer checks cancellation around a synchronous borrowed service call.
// It preserves the service's permutation and cannot interrupt an in-flight call.
type contextOrderer struct {
	ctx     context.Context
	orderer render.GlyphOrderer
}

func (o contextOrderer) VisualPermutation(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
	if err := o.ctx.Err(); err != nil {
		return nil, err
	}
	order, err := o.orderer.VisualPermutation(g, d)
	return order, errors.Join(err, o.ctx.Err())
}

func nilOrderer(orderer render.GlyphOrderer) bool {
	if orderer == nil {
		return true
	}
	v := reflect.ValueOf(orderer)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan, reflect.Interface:
		return v.IsNil()
	}
	return false
}
