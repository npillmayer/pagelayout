package template

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// ConstraintInput is a borrowed read-only loading view. Its geometry is copied;
// source handles refer to the original repaired collection, not a styling clone.
// Loaders must not retain this input or source handles after loading returns.
type ConstraintInput struct{ data *constraintInputData }

type constraintInputData struct {
	source     *templateCollection
	definition *templateSource
	geometry   templateGeometry
}

// Inputs must describe the same successfully adapted template. Preferred frame
// resolution must have succeeded, but the preferred arrangement may overlap.
func newConstraintInput(source *templateCollection, definition *templateSource, geometry templateGeometry) ConstraintInput {
	geometry.frames = slices.Clone(geometry.frames)
	return ConstraintInput{data: &constraintInputData{source: source, definition: definition, geometry: geometry}}
}

// TemplateID returns the collection-local template name, or empty for a zero view.
func (in ConstraintInput) TemplateID() string {
	if in.data == nil {
		return ""
	}
	return in.data.geometry.id
}

// Page returns a copy of the page description, or zero for a zero view.
func (in ConstraintInput) Page() PageInfo {
	if in.data == nil {
		return PageInfo{}
	}
	return in.data.geometry.page.info()
}

// Frames returns copied CSS preferred frames in source order, before equations.
// Their arrangement need not be valid. A zero view returns an empty slice.
func (in ConstraintInput) Frames() []FrameInfo {
	if in.data == nil {
		return nil
	}
	var frames []FrameInfo
	for _, f := range in.data.geometry.frames {
		frames = append(frames, f.info())
	}
	return frames
}

// Frame looks up a template-local ID and returns its copied CSS preferences.
func (in ConstraintInput) Frame(id FrameID) (FrameInfo, bool) {
	if in.data != nil {
		for _, f := range in.data.geometry.frames {
			if FrameID(f.id) == id {
				return f.info(), true
			}
		}
	}
	return FrameInfo{}, false
}

// FrameByHTMLID matches an exact HTML id among this template's frames only.
// Empty, unknown and differently cased IDs do not match.
func (in ConstraintInput) FrameByHTMLID(id string) (FrameID, bool) {
	if in.data != nil && id != "" {
		for _, f := range in.data.definition.frames {
			if value, present := attribute(f.element, "id"); present && value == id {
				return FrameID(f.id), true
			}
		}
	}
	return 0, false
}

// Document borrows the original parsed collection, including HTML repairs and
// inert content. It returns a zero handle for a zero input.
func (in ConstraintInput) Document() SourceNode {
	if in.data == nil {
		return SourceNode{}
	}
	return SourceNode{node: in.data.source.document, sources: in.data.source.sources}
}

// TemplateElement borrows the original storage template element, or zero.
func (in ConstraintInput) TemplateElement() SourceNode {
	if in.data == nil {
		return SourceNode{}
	}
	return SourceNode{node: in.data.definition.element, sources: in.data.source.sources}
}

// FrameElement borrows the original frame element for a template-local ID.
func (in ConstraintInput) FrameElement(id FrameID) (SourceNode, bool) {
	if in.data != nil {
		for _, f := range in.data.definition.frames {
			if FrameID(f.id) == id {
				return SourceNode{node: f.element, sources: in.data.source.sources}, true
			}
		}
	}
	return SourceNode{}, false
}

// SourceNode exposes values and borrowed child handles, never a mutable DOM
// pointer or attribute slice. Zero handles have empty values and no children.
type SourceNode struct {
	node    *html.Node
	sources map[*html.Node]sourceRef
}

// Name returns the normalized element name, #document, #text, #comment or
// #doctype. A zero or otherwise unsupported node has an empty name.
func (n SourceNode) Name() string {
	if n.node != nil {
		switch n.node.Type {
		case html.ElementNode:
			return n.node.Data
		case html.DocumentNode:
			return "#document"
		case html.TextNode:
			return "#text"
		case html.CommentNode:
			return "#comment"
		case html.DoctypeNode:
			return "#doctype"
		}
	}
	return ""
}

// Attr looks up an unnamespaced attribute using ASCII case-insensitive names.
// Its returned value has HTML character references decoded by parsing.
func (n SourceNode) Attr(key string) (string, bool) {
	if n.node != nil && n.node.Type == html.ElementNode {
		// Parsed HTML attribute names are ASCII-lowercased. Non-ASCII names
		// must not become equal through Unicode case folding.
		key = strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + ('a' - 'A')
			}
			return r
		}, key)
		return attribute(n.node, key)
	}
	return "", false
}

// Text returns a text/comment node's data, or concatenated descendant text for
// an element/document. Inert text is included; descendant comments are excluded.
// No CSS whitespace processing or script execution occurs. Other nodes return empty.
func (n SourceNode) Text() string {
	if n.node == nil {
		return ""
	}
	if n.node.Type == html.TextNode || n.node.Type == html.CommentNode {
		return n.node.Data
	}
	if n.node.Type != html.ElementNode && n.node.Type != html.DocumentNode {
		return ""
	}
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(n.node)
	return text.String()
}

// Children returns a new slice of borrowed children, including text/comments,
// in original source order. Zero handles have no children.
func (n SourceNode) Children() []SourceNode {
	if n.node == nil {
		return nil
	}
	var children []SourceNode
	for child := n.node.FirstChild; child != nil; child = child.NextSibling {
		children = append(children, SourceNode{node: child, sources: n.sources})
	}
	return children
}

// Source returns the original collection identity, or zero for a zero handle.
func (n SourceNode) Source() SourceRef {
	return publicSource(n.sources[n.node])
}
