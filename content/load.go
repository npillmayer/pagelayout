package content

import (
	"io"

	"github.com/npillmayer/css-box-layout/layout"
)

// Stylesheet supplies additional author CSS as text. SourceName labels its
// diagnostics; it is not a path or URL to load. An empty name gets a generated
// label. No resource I/O is implied by any of these values.
type Stylesheet struct {
	SourceName string
	CSS        string
}

// LoadOptions supplies source context for content loading. The zero value is valid.
type LoadOptions struct {
	SourceName string
	// Stylesheets follow embedded head sheets in supplied order. Normal author
	// specificity, inline precedence and importance still apply.
	Stylesheets []Stylesheet

	// ResolveBox optionally supplies a fixed interior for an empty static
	// block. Load calls it synchronously in source order for each element
	// in the main tree (including body) after routing and before normalization.
	// The argument is an independent copy. A nil callback or false result
	// lets ResolveContainer consider the element. Any error aborts loading.
	//
	// Return a valid, indivisible box and true to keep the element's CSS
	// wrapper and source identity around that interior. The host must have
	// no source children, even suppressed ones. Native source claims must
	// be disjoint across all interiors. Keep borrowed resources available
	// for as long as the resulting content uses them.
	ResolveBox func(SourceInfo) (layout.Box, bool, error)

	// ResolveContainer optionally declares a responsive interior for the
	// same eligible hosts as ResolveBox. It receives a fresh copy of the
	// source facts when ResolveBox is absent or declines. Return a result
	// from NewContainerDeclaration and true to bind it. Each host needs its
	// own capability. False lets ResolveStructure consider the element.
	// Any error aborts loading. Load neither invokes nor retains a formatter.
	ResolveContainer func(SourceInfo) (ContainerDeclaration, bool, error)

	// ResolveStructure supplies paragraphs for an empty static main-flow
	// block. It receives fresh source facts if ResolveBox and
	// ResolveContainer are absent or decline. Return a [NewStructure]
	// result and true to keep the host's CSS box and lay out the paragraphs
	// as ordinary children. Each match gets fresh text and box identities.
	// Paragraphs wrap and may split across frames subject to their keeps.
	// False preserves ordinary processing. Any error aborts loading.
	ResolveStructure func(SourceInfo) (Structure, bool, error)
}

// Load parses, styles, routes and normalizes a complete content document. It
// publishes no partial Document on failure. The caller owns r and supplies any
// additional CSS as text; loading neither fetches resources nor opens fonts.
func Load(r io.Reader, opts LoadOptions) (*Document, error) {
	p, err := loadPartition(r, opts)
	if err != nil {
		return nil, err
	}
	return normalizePartition(p, opts)
}

// loadSource parses and styles the original document. Its result is source, not a
// Document or validated layout material. Every invocation owns fresh DOM/CSSOM
// state. A failure returns no partial source. The caller retains reader ownership.
func loadSource(r io.Reader, opts LoadOptions) (*styledSource, error) {
	source, err := parseSource(r, opts.SourceName)
	if err != nil {
		return nil, err
	}
	return styleSource(source, opts.Stylesheets)
}
