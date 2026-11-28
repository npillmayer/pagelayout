// Package typography connects frozen typography paragraphs to pagelayout's
// neutral box paint traversal. It submits positioned glyph ranges and enters
// atomic interiors at the existing FragmentResult anchors, without extracting
// outlines or choosing a drawing backend.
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
// glyphs receives nonempty half-open ranges in a result's existing glyph order,
// interleaved with atomic interiors at their existing anchors. Equal-boundary
// and line-end anchors keep their order, including in glyph-free paragraphs.
// xBP/yBP translate local glyph origins to page-local big points, Y down. They
// convert the neutral paragraph origin from CSS pixels exactly once; consumers
// must not add baseline, ancestor or atomic-anchor offsets again. Decoration
// callbacks retain the neutral API's CSS-pixel coordinates.
//
// All callbacks and orderer are required and borrowed synchronously. The glyph
// callback may retain its immutable result while keeping borrowed font resources
// valid. Each call gets an independent result wrapper; replacing it cannot
// retarget subsequent submissions. No preparation session is needed. Construction,
// association, cancellation and output failures retain their causes in paint.Error;
// previous output is not rolled back. Page lifecycle belongs to the caller.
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

// Cancellation guards the borrowed service without changing its permutation.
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
