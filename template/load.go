package template

import (
	"io"

	"github.com/npillmayer/pagelayout/template/dsl"
)

// Stylesheet is an additional author stylesheet. CSS is its text; SourceName
// labels diagnostics (for example, a local filename), not a URL to fetch.
// An empty SourceName receives a generated label. No external resources load.
type Stylesheet struct {
	SourceName string
	CSS        string
}

// LoadOptions supplies collection loading context. The zero value is valid.
type LoadOptions struct {
	// SourceName labels diagnostics and source references. It does not enable
	// external resource loading or define a stylesheet base URL.
	SourceName string
	// Stylesheets are applied in order after the collection's head stylesheets.
	// Normal author cascade rules, including specificity, inline styles and
	// !important, apply. Every declaration is checked against the CSS profile,
	// including nonmatching/losing declarations. Geometry is compiled afterward.
	Stylesheets []Stylesheet
	// Constraints optionally supplies a per-template Go equation system. Nil
	// sessions/results abstain. A nonnil system conflicts with an HTML declaration
	// for that template. With neither, fixed CSS geometry applies; content-height
	// directives require a system. All declarations are preflighted before callbacks.
	Constraints ConstraintLoader
	// ConstraintLimits bounds each HTML declaration independently. Zero fields
	// select dsl.DefaultLimits; negative fields fail before parsing or callbacks,
	// even without a declaration. These limits do not constrain Go equation systems.
	// The equation budget counts adjacent authored equalities, excluding generated
	// CSS anchors and internal box alignment. Exhaustion returns a LoadError;
	// it is not evidence that the template geometry is infeasible.
	ConstraintLimits dsl.Limits
}

// Load reads an HTML page-template collection, styles each definition in
// isolation, validates the supported CSS profile and compiles all geometry.
// It returns a complete immutable catalog, or nil with a *LoadError. A failure
// never publishes a partial catalog or changes previously returned catalogs.
// The reader remains owned by the caller and is not closed.
//
// Embedded constraint data blocks are compiled automatically, with no supplied
// ConstraintLoader required. Every declaration is checked before Go callbacks;
// a declaration and a nonnil Go system for the same template are a conflict.
// Additional stylesheets affect CSS anchors and preferred sizes through the
// normal cascade, but do not override explicit equations.
//
// Frames need positive receiving areas, must fit within the page, and must not
// overlap in their border boxes. Touching edges are allowed within the documented
// numerical tolerance. Parsing follows HTML recovery; this is not an HTML
// conformance checker. No scripts, external resources or content layout run.
func Load(r io.Reader, opts LoadOptions) (*Catalog, error) {
	limits, err := opts.ConstraintLimits.Normalize()
	if err != nil {
		d := constraintDiagnostic(sourceRef{name: opts.SourceName}, codeConstraintsDSLLimit, "invalid constraint limits", err)
		return nil, newLoadError([]diagnostic{withAuthoringContext(d, authoringContext{})})
	}
	source, err := parseTemplateCollection(r, opts.SourceName)
	if err != nil {
		return nil, err
	}
	styled, err := styleTemplateCollection(source, opts.Stylesheets...)
	if err != nil {
		return nil, err
	}
	validated, err := validateTemplateCollection(styled)
	if err != nil {
		return nil, err
	}
	declarations, err := parseDeclarations(source, dsl.Options{Limits: limits})
	if err != nil {
		return nil, err
	}
	return compileTemplates(validated, source, opts.Constraints, declarations)
}
