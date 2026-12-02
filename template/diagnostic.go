package template

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Internal diagnostics retain private stage/code types. Public diagnostics are
// detached snapshots; codes and paths do not depend on human-readable messages.
type loadStage string

const (
	stageIO          loadStage = "io"
	stageParse       loadStage = "parse"
	stageDiscovery   loadStage = "discovery"
	stageStructure   loadStage = "structure"
	stageCSS         loadStage = "css"
	stageStyling     loadStage = "styling"
	stageProfile     loadStage = "profile"
	stageGeometry    loadStage = "geometry"
	stageConstraints loadStage = "constraints"
)

type diagnosticCode string

const (
	codeInputPath               diagnosticCode = "input.path"
	codeInputOpen               diagnosticCode = "input.open"
	codeInputClose              diagnosticCode = "input.close"
	codeNilInput                diagnosticCode = "input.nil"
	codeParseFailure            diagnosticCode = "input.parse"
	codeDocumentStructure       diagnosticCode = "collection.document-structure"
	codeEmptyCollection         diagnosticCode = "collection.empty"
	codeHeadContent             diagnosticCode = "collection.head-content"
	codeBodyContent             diagnosticCode = "collection.body-content"
	codeTemplateLocation        diagnosticCode = "template.location"
	codeMissingTemplateID       diagnosticCode = "template.id-missing"
	codeInvalidTemplateID       diagnosticCode = "template.id-invalid"
	codeDuplicateTemplateID     diagnosticCode = "template.id-duplicate"
	codeTemplateContent         diagnosticCode = "template.content"
	codeMissingPage             diagnosticCode = "template.page-missing"
	codeMultiplePages           diagnosticCode = "template.page-multiple"
	codePageElement             diagnosticCode = "template.page-element"
	codePageContent             diagnosticCode = "page.content"
	codeFrameElement            diagnosticCode = "frame.element"
	codeFrameContent            diagnosticCode = "frame.content"
	codeInvalidElementID        diagnosticCode = "element.id-invalid"
	codeDuplicateElementID      diagnosticCode = "element.id-duplicate"
	codeStyleAttribute          diagnosticCode = "css.style-attribute"
	codeStyleRegistration       diagnosticCode = "css.registration"
	codeStyleFailure            diagnosticCode = "css.styling"
	codeProfileProperty         diagnosticCode = "profile.property"
	codeProfileValue            diagnosticCode = "profile.value"
	codeProfileBox              diagnosticCode = "profile.box"
	codeProfileSizing           diagnosticCode = "profile.sizing"
	codeProfileFlow             diagnosticCode = "profile.flow"
	codeProfileFrameSizing      diagnosticCode = "profile.frame-sizing"
	codeProfileSizeBounds       diagnosticCode = "profile.size-bounds"
	codeConstraintsLoader       diagnosticCode = "constraints.loader"
	codeConstraintsSystem       diagnosticCode = "constraints.system"
	codeConstraintsMissing      diagnosticCode = "constraints.missing"
	codeConstraintsHorizontal   diagnosticCode = "constraints.horizontal"
	codeConstraintsIncomplete   diagnosticCode = "constraints.incomplete"
	codeConstraintsDefault      diagnosticCode = "constraints.default"
	codeConstraintsNumeric      diagnosticCode = "constraints.numeric"
	codeConstraintsDSLSyntax    diagnosticCode = "constraints.dsl.syntax"
	codeConstraintsDSLReference diagnosticCode = "constraints.dsl.reference"
	codeConstraintsDSLDimension diagnosticCode = "constraints.dsl.dimension"
	codeConstraintsDSLLimit     diagnosticCode = "constraints.dsl.limit"
	codeGeometryRequest         diagnosticCode = "geometry.request"
	codeGeometrySystem          diagnosticCode = "geometry.system"
	codeGeometryIncomplete      diagnosticCode = "geometry.incomplete"
	codeGeometryNumeric         diagnosticCode = "geometry.numeric"
	codeGeometryCancelled       diagnosticCode = "geometry.cancelled"
	codeGeometryConstraints     diagnosticCode = "geometry.constraints"
	codeGeometryInvalid         diagnosticCode = "geometry.invalid"
	codeGeometryResolve         diagnosticCode = "geometry.resolve"
	codeGeometryContent         diagnosticCode = "geometry.content-dependent"
	codeGeometryPosition        diagnosticCode = "geometry.position"
	codeGeometryReceiving       diagnosticCode = "geometry.receiving-size"
	codeGeometryBounds          diagnosticCode = "geometry.bounds"
	codeGeometryOverlap         diagnosticCode = "geometry.overlap"
	codeGeometrySizeBounds      diagnosticCode = "geometry.size-bounds"
)

// CSS locations refer to a stylesheet's text or style attribute value.
// HTML locations remain source paths; rule/declaration ordinals are one-based.
type cssLocation struct {
	rule, declaration, line, column int
	property                        string
	inline                          bool
}

type diagnostic struct {
	frames     []frameID           // Structured geometry context; never inferred from messages.
	unresolved *unresolvedGeometry // Detached facts queried only on incomplete geometry.
	stage      loadStage
	code       diagnosticCode
	source     sourceRef
	css        cssLocation
	dsl        DSLLocation
	message    string
	cause      error
}

func (d diagnostic) Error() string {
	if authoring, ok := d.cause.(*ConstraintAuthoringError); ok {
		return authoring.format(d)
	}
	name := d.source.name
	if name == "" {
		name = "<input>"
	}
	where := name
	if d.source.path != "" {
		where += ": " + d.source.path
	}
	if d.source.templateID != "" {
		where += fmt.Sprintf(" (template %q)", d.source.templateID)
	}
	if d.css.line != 0 {
		where += fmt.Sprintf(" (CSS %d:%d", d.css.line, d.css.column)
		if d.css.inline {
			where += ", inline style"
		}
		if d.css.rule != 0 {
			where += fmt.Sprintf(", rule %d", d.css.rule)
		}
		if d.css.declaration != 0 {
			where += fmt.Sprintf(", declaration %d", d.css.declaration)
		}
		where += ")"
	} else if d.css.property != "" {
		where += fmt.Sprintf(" (CSS property %q)", d.css.property)
	}
	if d.dsl.Line != 0 {
		where += fmt.Sprintf(" (DSL %d:%d)", d.dsl.Line, d.dsl.Column)
	}
	message := fmt.Sprintf("%s [%s/%s]: %s", where, d.stage, d.code, d.message)
	if d.cause != nil {
		message += ": " + d.cause.Error()
	}
	return message
}

func (d diagnostic) Unwrap() error { return d.cause }

// CSSLocation refers to stylesheet text (embedded or additional) or a style
// attribute. Rule and Declaration are one-based ordinals; zero means unavailable/not applicable.
// Line/Column are CSS locations, not enclosing HTML locations. Effective-style
// and geometry diagnostics identify a node/property without inventing positions.
type CSSLocation struct {
	Rule, Declaration, Line, Column int
	Property                        string
	Inline                          bool
}

// DSLLocation is a half-open byte range within a constraint data block's parsed
// text. Start and End are zero-based offsets; Line and Column use one-based line
// and UTF-8-byte coordinates. The HTML parser's raw-text processing precedes
// these locations; they are not whole-file offsets. CRLF counts as one newline.
// A zero value means unavailable; EOF locations have Start == End and positive
// Line/Column values. Carrier/association and combined-geometry failures can
// identify HTML sources without a DSL location.
type DSLLocation struct {
	Start, End   int
	Line, Column int
}

// Diagnostic is a value snapshot of one load failure. Stage and Code are stable
// machine-readable identifiers; Message is descriptive text. Unwrap preserves
// the original cause when available. Mutating a snapshot does not change its error.
type Diagnostic struct {
	Stage, Code string
	Source      SourceRef
	CSS         CSSLocation
	// DSL locates a parsing, binding or authored-equation failure in block text.
	// It is zero when no equation-text location applies.
	DSL     DSLLocation
	Message string
	cause   error
}

func (d diagnostic) public() Diagnostic {
	return Diagnostic{Stage: string(d.stage), Code: string(d.code), Source: publicSource(d.source),
		CSS: CSSLocation{Rule: d.css.rule, Declaration: d.css.declaration, Line: d.css.line, Column: d.css.column, Property: d.css.property, Inline: d.css.inline},
		DSL: d.dsl, Message: d.message, cause: d.cause}
}

// Error formats this diagnostic with source context and its original cause.
func (d Diagnostic) Error() string {
	return (diagnostic{stage: loadStage(d.Stage), code: diagnosticCode(d.Code),
		source: sourceRef{name: d.Source.Name, templateID: d.Source.TemplateID, path: d.Source.Path, nodeID: sourceNodeID(d.Source.NodeID)},
		css:    cssLocation{rule: d.CSS.Rule, declaration: d.CSS.Declaration, line: d.CSS.Line, column: d.CSS.Column, property: d.CSS.Property, inline: d.CSS.Inline}, dsl: d.DSL, message: d.Message, cause: d.cause}).Error()
}

// Unwrap returns the cause, if any. Declarative constraint failures expose a
// ConstraintAuthoringError, which in turn preserves the original parser or
// geometry cause. Other diagnostics expose their original cause directly.
func (d Diagnostic) Unwrap() error { return d.cause }

// LoadError owns an ordered diagnostic snapshot. Use errors.As to inspect it;
// errors.Is/As also reach original causes through its diagnostic children.
// Diagnostics and Unwrap return copies, and expose no DOM or mutable style state.
type LoadError struct {
	items []diagnostic
}

func newLoadError(items []diagnostic) *LoadError {
	return &LoadError{items: slices.Clone(items)}
}

// Keep HTML/CSS order stable, with supplied sheets following HTML sources.
// Only diagnostics with DSL locations use span order within their source node.
func orderedSourceError(ds []diagnostic) error {
	slices.SortStableFunc(ds, func(a, b diagnostic) int {
		if order := cmp.Compare(a.source.stylesheet, b.source.stylesheet); order != 0 {
			return order
		}
		if order := cmp.Compare(a.source.nodeID, b.source.nodeID); order != 0 {
			return order
		}
		if (a.dsl.Line != 0) != (b.dsl.Line != 0) {
			if a.dsl.Line != 0 {
				return 1
			}
			return -1
		}
		if a.dsl.Line != 0 {
			if order := cmp.Compare(a.dsl.Start, b.dsl.Start); order != 0 {
				return order
			}
			return cmp.Compare(a.dsl.End, b.dsl.End)
		}
		return 0
	})
	return newLoadError(ds)
}

// Error formats diagnostics in source order, or search order for file lookup.
func (e *LoadError) Error() string {
	messages := make([]string, len(e.items))
	for i, d := range e.items {
		messages[i] = d.Error()
	}
	return strings.Join(messages, "\n")
}

func (e *LoadError) diagnostics() []diagnostic { return slices.Clone(e.items) }

// Diagnostics returns independent value snapshots in deterministic source order,
// or search order for file lookup. A close failure follows any load diagnostics.
func (e *LoadError) Diagnostics() []Diagnostic {
	ds := make([]Diagnostic, len(e.items))
	for i, d := range e.items {
		ds[i] = d.public()
	}
	return ds
}

// Unwrap returns diagnostic children without exposing the error's backing slice.
func (e *LoadError) Unwrap() []error {
	causes := make([]error, len(e.items))
	for i, d := range e.items {
		causes[i] = d.public()
	}
	return causes
}
