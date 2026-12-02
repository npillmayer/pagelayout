package template

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/arithm/polyn"
	"github.com/npillmayer/pagelayout/template/dsl"
)

// ConstraintExcerpt is a copied portion of one parsed constraint-block line.
// Location describes Text's exact byte range, not a whole-file HTML location.
// Omitted flags indicate clipping before or after the excerpt on that line.
// Text is at most 240 bytes; formatting quotes control characters safely.
type ConstraintExcerpt struct {
	Location                     DSLLocation
	Text                         string
	PrefixOmitted, SuffixOmitted bool
}

// ConstraintAuthoringError adds author-facing context to a loading diagnostic.
// Use errors.As on a LoadError or one of its Diagnostics to inspect it. The
// surrounding diagnostic retains its code and original source/DSL location.
// Unwrap preserves the parser, binding or solver cause, if any. This context
// does not imply a mathematical contradiction: work limits, configuration and
// numeric/execution failures keep their distinct codes and causes.
//
// Excerpts and advice are detached values, never a DOM, parsed document or solver.
// Suggestions are possible author actions, not automatic changes or guarantees
// of valid geometry. Related lines do not identify a minimal contradiction set.
type ConstraintAuthoringError struct {
	diagnostic  diagnostic
	excerpts    []ConstraintExcerpt
	explanation string
	suggestion  string
}

// Error formats the authoring context, original diagnostic, excerpts and advice.
func (e *ConstraintAuthoringError) Error() string { return e.format(e.diagnostic) }

// Unwrap returns the original cause, which may be nil for a binding failure.
func (e *ConstraintAuthoringError) Unwrap() error { return e.diagnostic.cause }

// Excerpts returns independent copies in block source order, with at most four
// entries. Combined-geometry diagnostics keep their DSL location unset; these
// related excerpts provide context without assigning blame to one equation.
func (e *ConstraintAuthoringError) Excerpts() []ConstraintExcerpt { return slices.Clone(e.excerpts) }

// Explanation describes the failure and relevant CSS-anchor consequences.
func (e *ConstraintAuthoringError) Explanation() string { return e.explanation }

// Suggestion describes an explicit next step for the author or caller.
func (e *ConstraintAuthoringError) Suggestion() string { return e.suggestion }

func (e *ConstraintAuthoringError) format(d diagnostic) string {
	d.cause = e.diagnostic.cause
	var out strings.Builder
	out.WriteString("Constraint authoring failed")
	if d.source.templateID != "" {
		fmt.Fprintf(&out, " for template %q", d.source.templateID)
	}
	if d.source.name != "" {
		fmt.Fprintf(&out, " in %q", d.source.name)
	}
	out.WriteString(".\n")
	out.WriteString(d.Error())
	if len(e.excerpts) != 0 {
		out.WriteString("\nConstraint block excerpts (related context):")
		for _, excerpt := range e.excerpts {
			prefix, suffix := "", ""
			if excerpt.PrefixOmitted {
				prefix = "…"
			}
			if excerpt.SuffixOmitted {
				suffix = "…"
			}
			fmt.Fprintf(&out, "\n  %d:%d | %s%s%s", excerpt.Location.Line, excerpt.Location.Column,
				prefix, strconv.Quote(excerpt.Text), suffix)
		}
	}
	if e.explanation != "" {
		out.WriteString("\n" + e.explanation)
	}
	if e.suggestion != "" {
		out.WriteString("\nSuggestion: " + e.suggestion)
	}
	return out.String()
}

// authoringContext borrows loading inputs only while constructing a failure.
// None of these handles is stored in ConstraintAuthoringError.
type authoringContext struct {
	text       string
	document   *dsl.Document
	definition *templateSource
	geometry   templateGeometry
}

func declarationContext(source *templateCollection, declaration parsedDeclaration, geometry templateGeometry) authoringContext {
	ctx := authoringContext{document: declaration.document, definition: source.byID[declaration.source.templateID], geometry: geometry}
	for _, block := range source.declarations {
		if block.source.nodeID == declaration.source.nodeID {
			ctx.text = block.text
			break
		}
	}
	return ctx
}

func withAuthoringContext(d diagnostic, ctx authoringContext) diagnostic {
	if _, wrapped := d.cause.(*ConstraintAuthoringError); wrapped {
		return d
	}
	e := &ConstraintAuthoringError{diagnostic: d}
	if d.dsl.Line > 0 {
		e.excerpts = append(e.excerpts, authoringExcerpt(ctx.text, d.dsl))
	}
	switch {
	case errors.Is(d.cause, dsl.ErrOptions):
		e.explanation = "Constraint parsing could not start because the caller's work-limit configuration is invalid. No conclusion about the equations or geometry was reached."
		e.suggestion = "Use zero for a default limit or a positive per-block limit in LoadOptions.ConstraintLimits; negative limits are invalid."
	case errors.Is(d.cause, dsl.ErrLimit):
		e.explanation = "Constraint parsing stopped at a work limit. This does not establish that the equations are inconsistent or the geometry is impossible."
		e.suggestion = "Review the reported limit and input; if the work is intended, explicitly raise that field in LoadOptions.ConstraintLimits."
	case d.code == codeConstraintsDSLSyntax:
		e.explanation = "Each noncomment line must contain one complete equality or equality chain. Only flat sums, absolute lengths and one numeric coefficient per quantity are supported."
		e.suggestion = "Check the indicated token. Remove parentheses, division, unary signs and semicolons; use binary subtraction (0px - value) for a negative first term."
	case d.code == codeConstraintsDSLReference:
		e.explanation = "Frame references use exact, case-sensitive HTML IDs, not flow-channel names or CSS selectors. Frame properties are top, bottom and height; @page also permits left, right and width."
		if ctx.definition != nil {
			var names []string
			for _, f := range ctx.definition.frames {
				if name, present := attribute(f.element, "id"); present {
					names = append(names, strconv.Quote(name))
				}
				if len(names) == 8 {
					break
				}
			}
			if len(names) != 0 {
				e.explanation += " Frame IDs in this template (up to eight): " + strings.Join(names, ", ") + "."
			}
		}
		e.suggestion = "Check the template association, frame ID and lowercase property. Set horizontal frame geometry in CSS."
	case d.code == codeConstraintsDSLDimension:
		e.explanation = "Lengths must use a supported absolute unit (px, pt, pc, in, cm, mm or q) and fit the checked numeric range. Font-relative lengths and percentages are unsupported."
		e.suggestion = "Use a representable absolute length with its unit immediately after the number, or scale an @page quantity by a finite unitless coefficient."
	case errors.Is(d.cause, polyn.ErrInconsistentEquation):
		e.explanation = "The retained CSS anchors and authored relationships cannot all hold simultaneously."
		if d.dsl.Line > 0 {
			e.explanation += " The indicated equation is where the contradiction was detected; it need not be its sole cause."
		} else {
			e.explanation += " The contradiction arose during default completion or validation; no single authored equation is identified."
		}
		e.suggestion = "Review the related equations together with the retained CSS edges and marked-frame height requirements. Equations do not override one another in source order."
		e.addRelated(ctx, nil, d.dsl.Line)
	case d.code == codeConstraintsIncomplete:
		e.explainIncomplete(ctx)
	case d.code == codeConstraintsDefault:
		e.explanation = "The combined default arrangement violates the geometry requirements. Check positive receiving sizes, CSS content bounds, page containment and nonoverlapping border boxes. Touching edges are allowed."
		e.suggestion = "Review the equations and CSS preferences of the affected frames, including padding and borders. A bottom reference is a page coordinate, not a CSS bottom inset."
		e.addAffected(ctx)
	case d.code == codeConstraintsNumeric:
		e.explanation = "A numeric conversion, calculation or publication check failed. This is distinct from a contradictory equation system."
		e.suggestion = "Check the reported cause and numeric magnitudes; use finite, representable coefficients and lengths. If ordinary values still fail, report the collection and cause."
	case d.code == codeConstraintsSystem || d.code == codeConstraintsHorizontal:
		e.explanation = "The constraint system could not be constructed or inspected. The original cause is preserved; this diagnostic alone does not establish geometric infeasibility."
		e.suggestion = "Check the cause and ensure only one equation source contributes to the template. Report unexpected solver failures with the collection."
	default:
		e.explanation = "Constraint declarations require one nonempty inline data block per template, directly inside head, with an exact data-template association."
		e.suggestion = "Check the block's placement and association; do not use src or combine multiple blocks for the same template."
	}
	// Parsing an oversized block may stop before a real source location exists.
	// Never fabricate an excerpt when no text was supplied.
	if ctx.text == "" {
		e.excerpts = nil
	}
	d.cause = e
	return d
}

func (e *ConstraintAuthoringError) addAffected(ctx authoringContext) {
	var failure diagnostic
	if !errors.As(e.diagnostic.cause, &failure) {
		return
	}
	var names []string
	for _, id := range failure.frames {
		if name := ctx.frameName(id); name != "" {
			names = append(names, name)
		}
	}
	if len(names) != 0 {
		e.explanation += " Affected frames: " + strings.Join(names, ", ") + "."
		e.addRelated(ctx, names, 0)
	}
}

func (ctx authoringContext) frameName(id frameID) string {
	if ctx.definition != nil {
		for _, f := range ctx.definition.frames {
			if f.id == id {
				name, _ := attribute(f.element, "id")
				return name
			}
		}
	}
	return ""
}

func (e *ConstraintAuthoringError) explainIncomplete(ctx authoringContext) {
	e.explanation = "Some frame coordinates remain undetermined after default completion. Released CSS anchors are not restored automatically."
	e.suggestion = "Add independent relationships locating the unresolved edges. A height alone determines a distance, not a vertical position."
	var failure diagnostic
	if !errors.As(e.diagnostic.cause, &failure) || len(failure.frames) != 1 || failure.unresolved == nil {
		return
	}
	id := failure.frames[0]
	name := ctx.frameName(id)
	if name == "" {
		return
	}
	unknown := failure.unresolved
	var quantities []string
	if unknown.top {
		quantities = append(quantities, name+".top")
	}
	if unknown.bottom {
		quantities = append(quantities, name+".bottom")
	}
	if unknown.height {
		quantities = append(quantities, name+".height")
	}
	if len(quantities) != 0 {
		e.explanation += " Unresolved: " + strings.Join(quantities, ", ") + "."
	}
	if unknown.heightKnown {
		e.explanation += fmt.Sprintf(" The border height is already fixed at %gpx, but that does not locate the frame.", unknown.heightValue)
	}
	var top, bottom, height bool
	if ctx.document != nil {
		for _, statement := range ctx.document.Statements {
			for _, sum := range statement.Sums {
				for _, term := range sum.Terms {
					if term.Kind == dsl.QuantityTerm && term.Quantity.Name == name {
						switch term.Quantity.Property {
						case "top":
							top = true
						case "bottom":
							bottom = true
						case "height":
							height = true
						}
					}
				}
			}
		}
	}
	if height {
		e.explanation += " Referencing " + name + ".height releases both its CSS top and bottom anchors."
	} else {
		var released []string
		if top {
			released = append(released, "top")
		}
		if bottom {
			released = append(released, "bottom")
		}
		if len(released) != 0 {
			e.explanation += " References to " + name + " release its CSS " + strings.Join(released, " and ") + " anchors."
		}
	}
	e.explanation += " Mentions on either side count, including zero coefficients and cancelling terms. There is no separate fixed CSS-height anchor."
	for _, f := range ctx.geometry.frames {
		if f.id != id {
			continue
		}
		var retained []string
		if !top && !height {
			retained = append(retained, fmt.Sprintf("top=%gpx", f.borderBox.Y))
		}
		if !bottom && !height {
			retained = append(retained, fmt.Sprintf("bottom=%gpx", float64(f.borderBox.Y)+float64(f.borderBox.H)))
		}
		if len(retained) == 0 {
			e.explanation += " Neither CSS vertical anchor remains."
		} else {
			e.explanation += " Retained CSS vertical anchors: " + strings.Join(retained, ", ") + "."
		}
		if unknown.top && unknown.bottom && unknown.heightKnown {
			e.suggestion = fmt.Sprintf("Add a relationship locating %s.top or %s.bottom. If its preferred CSS top is intended, one possible equation is %s.top = %gpx. This fixes a coordinate explicitly; later CSS overrides cannot move that anchor.", name, name, name, f.borderBox.Y)
		} else if unknown.height && !f.sizing.contentHeight {
			e.suggestion = "Add an independent position or height relationship for " + name + "."
			if f.flow != "main" {
				e.suggestion += " If its height should instead follow selected content, explicitly mark that secondary frame data-frame-sizing=\"content-height\" and retain enough relationships to locate it."
			}
		}
		break
	}
	e.addRelated(ctx, []string{name}, 0)
}

func (e *ConstraintAuthoringError) addRelated(ctx authoringContext, names []string, throughLine int) {
	if ctx.document == nil || ctx.text == "" {
		return
	}
	var related []dsl.Span
	for _, statement := range ctx.document.Statements {
		if throughLine > 0 && statement.Span.Line > throughLine {
			break
		}
		matches := names == nil
		for _, sum := range statement.Sums {
			for _, term := range sum.Terms {
				matches = matches || term.Kind == dsl.QuantityTerm && slices.Contains(names, term.Quantity.Name)
			}
		}
		if matches {
			related = append(related, statement.Span)
		}
	}
	// For a construction failure show the most recent context including the
	// detected equation. For missing geometry show the earliest relevant lines.
	if throughLine > 0 && len(related) > 4 {
		related = related[len(related)-4:]
	}
	for _, span := range related {
		if len(e.excerpts) == 4 {
			break
		}
		if slices.ContainsFunc(e.excerpts, func(x ConstraintExcerpt) bool { return x.Location.Line == span.Line }) {
			continue
		}
		e.excerpts = append(e.excerpts, authoringExcerpt(ctx.text, DSLLocation{Start: span.Start, End: span.End, Line: span.Line, Column: span.Column}))
	}
	slices.SortFunc(e.excerpts, func(a, b ConstraintExcerpt) int { return a.Location.Start - b.Location.Start })
}

func authoringExcerpt(text string, location DSLLocation) ConstraintExcerpt {
	position := min(max(location.Start, 0), len(text))
	lineStart, lineEnd := position, position
	for lineStart > 0 && text[lineStart-1] != '\n' && text[lineStart-1] != '\r' {
		lineStart--
	}
	for lineEnd < len(text) && text[lineEnd] != '\n' && text[lineEnd] != '\r' {
		lineEnd++
	}
	start := max(lineStart, position-80)
	for start < position && !utf8.RuneStart(text[start]) {
		start++
	}
	end := min(lineEnd, start+240)
	for end < lineEnd && end > start && !utf8.RuneStart(text[end]) {
		end--
	}
	return ConstraintExcerpt{Location: DSLLocation{Start: start, End: end, Line: location.Line, Column: start - lineStart + 1},
		Text: strings.Clone(text[start:end]), PrefixOmitted: start > lineStart, SuffixOmitted: end < lineEnd}
}
