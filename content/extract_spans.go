package content

import (
	"fmt"
	"sort"

	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func (p extractionPiece) sourceRange(from, to uint64) boxtext.TextRange {
	return boxtext.TextRange{Start: p.nodeStart + (from - p.start), End: p.nodeStart + (to - p.start)}
}

// project intersects whitespace transforms with the original runs. Both lists
// are in source order. One space can span many runs, and one run can contribute
// to several transforms, so advance past a piece only when it is exhausted.
func (x *groupExtraction) project(g *GroupInput, transforms []boxtext.Span) error {
	pieces := x.pieces
	for _, tr := range transforms {
		for len(pieces) > 0 && pieces[0].end <= tr.SourceStart {
			pieces = pieces[1:]
		}
		for _, p := range pieces {
			if p.start >= tr.SourceEnd {
				break
			}
			if err := x.projectPiece(g, p, tr); err != nil {
				return err
			}
		}
	}
	if len(g.Occurrences) != len(g.Atomics) {
		return x.failure(g.Source, nil, fmt.Errorf("missing indexed atomic occurrence"))
	}
	for _, scope := range x.isolates {
		start, end, found := projectExtractionScope(transforms, scope.start, scope.end)
		if found {
			g.Isolates = append(g.Isolates, IsolateSpan{start, end, scope.direction, scope.source})
		}
	}
	return nil
}

func (x *groupExtraction) projectPiece(g *GroupInput, p extractionPiece, tr boxtext.Span) error {
	from, to := max(tr.SourceStart, p.start), min(tr.SourceEnd, p.end)
	start, end := tr.Start, tr.End
	if tr.Kind == "" {
		start = tr.Start + (from - tr.SourceStart)
		end = start + (to - from)
	}
	if p.atomic {
		if tr.Kind != "" || end-start != 3 || g.Text[start:end] != "\uFFFC" {
			return x.failure(p.source, nil, fmt.Errorf("transformed atomic marker"))
		}
		i := len(g.Occurrences)
		if i >= len(g.Atomics) || p.box != g.Atomics[i] {
			return x.failure(p.source, nil, fmt.Errorf("atomic occurrence differs from group index"))
		}
		g.Occurrences = append(g.Occurrences, AtomicOccurrence{uint64(i + 1), start, end, p.box, p.source})
		g.appendStyle(start, end, p.style)
		return nil
	}
	ref := p.sourceRange(from, to)
	g.appendTextSource(TextSourceSpan{start, end, p.box, p.source, ref, tr.Kind, p.style})
	// Keep every contributor above. Only the first supplies a collapsed space's
	// style, paint and hyphenation policy. Omitted bytes have no output spans.
	if start == end || tr.Kind != "" && from != tr.SourceStart {
		return nil
	}
	g.appendStyle(start, end, p.style)
	g.Hyphens = append(g.Hyphens, HyphenationSpan{start, end, p.style.Hyphens, p.box, p.source, ref})
	return nil
}

func (g *GroupInput) appendStyle(start, end uint64, style textstyle.Style) {
	if n := len(g.Styles); n > 0 && g.Styles[n-1].End == start && g.Styles[n-1].Style == style {
		g.Styles[n-1].End = end
	} else {
		g.Styles = append(g.Styles, TextStyleSpan{start, end, style})
	}
	if n := len(g.Paint); n > 0 && g.Paint[n-1].End == start && g.Paint[n-1].Color == style.Foreground {
		g.Paint[n-1].End = end
	} else {
		g.Paint = append(g.Paint, TextPaintSpan{start, end, style.Foreground})
	}
}

func (g *GroupInput) appendTextSource(span TextSourceSpan) {
	if n := len(g.TextSources); n > 0 {
		last := &g.TextSources[n-1]
		if last.Box == span.Box && last.Source == span.Source && last.Style == span.Style && last.Range.End == span.Range.Start && last.Kind == span.Kind &&
			(span.Kind == "" && last.End == span.Start || span.Kind != "" && last.Start == span.Start && last.End == span.End) {
			last.End, last.Range.End = span.End, span.Range.End
			return
		}
	}
	g.TextSources = append(g.TextSources, span)
}

// Project structural scopes, including split inline fragments, onto the same
// transformed bytes as text/atomics. Collapsed bytes belong only to scopes
// containing the first raw contributing byte. Empty scopes introduce no markup.
func projectExtractionScope(transforms []boxtext.Span, from, to uint64) (start, end uint64, found bool) {
	i := sort.Search(len(transforms), func(i int) bool { return transforms[i].SourceEnd > from })
	for _, tr := range transforms[i:] {
		if tr.SourceStart >= to {
			break
		}
		if tr.Kind == "omitted" {
			continue
		}
		a, b := tr.Start, tr.End
		if tr.Kind == "" {
			a = tr.Start + max(from, tr.SourceStart) - tr.SourceStart
			b = tr.Start + min(to, tr.SourceEnd) - tr.SourceStart
		} else if tr.SourceStart < from {
			continue
		}
		if a < b {
			if !found {
				start, found = a, true
			}
			end = b
		}
	}
	return
}
