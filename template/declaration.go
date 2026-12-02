package template

import (
	"strings"

	"github.com/npillmayer/pagelayout/template/dsl"
	"golang.org/x/net/html"
)

const constraintMediaType = "application/x-pagelayout-constraints"

// constraintDeclaration retains the HTML parser's raw text, not original file
// bytes. Its explicit association is copied into source.templateID; the DOM's
// ancestry index stays unchanged. Declarations never enter active styling.
type constraintDeclaration struct {
	source sourceRef
	text   string
}

type parsedDeclaration struct {
	source   sourceRef
	document *dsl.Document
}

func isConstraintDataBlock(n *html.Node) bool {
	if n == nil || n.Type != html.ElementNode || n.Data != "script" {
		return false
	}
	kind, _ := attribute(n, "type")
	kind = strings.Trim(kind, htmlWhitespace)
	// Media type case is ASCII-insensitive; parameters are outside the profile.
	return len(kind) == len(constraintMediaType) && strings.EqualFold(kind, constraintMediaType)
}

func (v *sourceValidator) collectDeclaration(n *html.Node) {
	if _, exists := attribute(n, "src"); exists {
		v.report(stageStructure, codeHeadContent, n, "constraint data blocks must be inline and cannot have src")
		return
	}
	id, exists := attribute(n, "data-template")
	if !exists || id == "" {
		v.report(stageStructure, codeHeadContent, n, "constraint data block requires a nonempty data-template association")
		return
	}
	var text strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		// Script raw-text parsing yields text, including HTML-looking strings.
		// Never unescape character references or discover frames in that text.
		text.WriteString(child.Data)
	}
	ref := v.collection.sources[n]
	ref.templateID = id
	v.collection.declarations = append(v.collection.declarations, constraintDeclaration{source: ref, text: text.String()})
}

func (v *sourceValidator) associateDeclarations() {
	seen := make(map[string]sourceRef)
	for _, d := range v.collection.declarations {
		if v.templateIDs[d.source.templateID] == nil {
			v.diagnostics = append(v.diagnostics, withAuthoringContext(diagnostic{stage: stageConstraints, code: codeConstraintsDSLReference,
				source: d.source, message: "data-template does not identify a valid page template"}, authoringContext{}))
		} else if first, exists := seen[d.source.templateID]; exists {
			v.diagnostics = append(v.diagnostics, withAuthoringContext(diagnostic{stage: stageStructure, code: codeHeadContent,
				source: d.source, message: "duplicate constraint data block; first block is at " + first.path}, authoringContext{}))
		} else {
			seen[d.source.templateID] = d.source
		}
	}
}

// parseDeclarations owns every result or returns none. It interprets only DSL
// syntax; property/unit binding and system construction belong to the compiler.
// Keeping this separate from source discovery also permits caller-selected limits.
func parseDeclarations(c *templateCollection, options dsl.Options) ([]parsedDeclaration, error) {
	var parsed []parsedDeclaration
	var ds []diagnostic
	for _, declaration := range c.declarations {
		document, err := dsl.Parse(declaration.text, options)
		if err != nil {
			// Parse guarantees *dsl.Error, with detached diagnostic children.
			for _, cause := range err.(*dsl.Error).Diagnostics() {
				code := codeConstraintsDSLSyntax
				if cause.Kind == dsl.LimitDiagnostic || cause.Kind == dsl.OptionsDiagnostic {
					code = codeConstraintsDSLLimit
				}
				ds = append(ds, withAuthoringContext(diagnostic{stage: stageConstraints, code: code, source: declaration.source,
					dsl:     DSLLocation{Start: cause.Span.Start, End: cause.Span.End, Line: cause.Span.Line, Column: cause.Span.Column},
					message: "constraint declaration parsing failed", cause: cause}, authoringContext{text: declaration.text}))
			}
			continue
		}
		parsed = append(parsed, parsedDeclaration{source: declaration.source, document: document})
	}
	if len(ds) != 0 {
		return nil, orderedSourceError(ds)
	}
	return parsed, nil
}
