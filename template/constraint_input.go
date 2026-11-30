package template

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// constraintInput is a borrowed read-only loading view. Its geometry is copied;
// source handles refer to the original repaired collection, not a styling clone.
// Loaders must not retain this input or source handles after loading returns.
type constraintInput struct{ data *constraintInputData }

type constraintInputData struct {
	source     *templateCollection
	definition *templateSource
	geometry   templateGeometry
}

// Inputs must describe the same successfully adapted template. Preferred frame
// resolution must have succeeded, but the preferred arrangement may overlap.
func newConstraintInput(source *templateCollection, definition *templateSource, geometry templateGeometry) constraintInput {
	geometry.frames = slices.Clone(geometry.frames)
	return constraintInput{data: &constraintInputData{source: source, definition: definition, geometry: geometry}}
}

func (in constraintInput) TemplateID() string {
	if in.data == nil {
		return ""
	}
	return in.data.geometry.id
}

func (in constraintInput) Page() PageInfo {
	if in.data == nil {
		return PageInfo{}
	}
	return in.data.geometry.page.info()
}

func (in constraintInput) Frames() []FrameInfo {
	if in.data == nil {
		return nil
	}
	var frames []FrameInfo
	for _, f := range in.data.geometry.frames {
		frames = append(frames, f.info())
	}
	return frames
}

func (in constraintInput) Frame(id FrameID) (FrameInfo, bool) {
	if in.data != nil {
		for _, f := range in.data.geometry.frames {
			if FrameID(f.id) == id {
				return f.info(), true
			}
		}
	}
	return FrameInfo{}, false
}

func (in constraintInput) FrameByHTMLID(id string) (FrameID, bool) {
	if in.data != nil && id != "" {
		for _, f := range in.data.definition.frames {
			if value, present := attribute(f.element, "id"); present && value == id {
				return FrameID(f.id), true
			}
		}
	}
	return 0, false
}

func (in constraintInput) Document() sourceNode {
	if in.data == nil {
		return sourceNode{}
	}
	return sourceNode{node: in.data.source.document, sources: in.data.source.sources}
}

func (in constraintInput) TemplateElement() sourceNode {
	if in.data == nil {
		return sourceNode{}
	}
	return sourceNode{node: in.data.definition.element, sources: in.data.source.sources}
}

func (in constraintInput) FrameElement(id FrameID) (sourceNode, bool) {
	if in.data != nil {
		for _, f := range in.data.definition.frames {
			if FrameID(f.id) == id {
				return sourceNode{node: f.element, sources: in.data.source.sources}, true
			}
		}
	}
	return sourceNode{}, false
}

// sourceNode exposes values and borrowed child handles, never a mutable DOM
// pointer or attribute slice. Zero handles have empty values and no children.
type sourceNode struct {
	node    *html.Node
	sources map[*html.Node]sourceRef
}

func (n sourceNode) Name() string {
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

func (n sourceNode) Attr(key string) (string, bool) {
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

func (n sourceNode) Text() string {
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

func (n sourceNode) Children() []sourceNode {
	if n.node == nil {
		return nil
	}
	var children []sourceNode
	for child := n.node.FirstChild; child != nil; child = child.NextSibling {
		children = append(children, sourceNode{node: child, sources: n.sources})
	}
	return children
}

func (n sourceNode) Source() SourceRef {
	return publicSource(n.sources[n.node])
}
