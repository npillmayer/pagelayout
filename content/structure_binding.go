package content

import (
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"golang.org/x/net/html"
)

// Keep the declaration and its exact text reference independent of the
// builder input until normalization has accounted for every occurrence.
type boundParagraph struct {
	paragraph StructuredParagraph
	ref       boxtext.TextRef
}

// bindStructure runs on the private residual projection. It adds no HTML
// children or source nodes. All original IDs, even excluded ones, stay reserved.
func (p *partitionProjection) bindStructure(host *layout.RenderNode, declaration Structure) error {
	if !declaration.Valid() {
		return invalidGroup("valid structure required")
	}
	id := sourceID(host.ID)
	owner, ok := p.owners[id]
	if !ok || owner != 0 || p.sources[id].nodeType != html.ElementNode || len(p.sources[id].children) != 0 ||
		host.Generated != nil || p.structures[host.ID] != nil {
		return fmt.Errorf("%w: expected an empty residual host", layout.ErrInvalidGeneratedContent)
	}
	data := declaration.data
	first := uint64(len(p.sources)) + p.generatedCount
	if first+uint64(len(data.paragraphs)) > uint64(math.MaxUint32)+1 {
		return invalidGroup("generated text source IDs exhausted")
	}
	input := &layout.GeneratedContent{
		Paragraphs: make([]layout.GeneratedParagraph, len(data.paragraphs)),
		Keeps:      slices.Clone(data.keeps),
	}
	bound := make([]boundParagraph, len(data.paragraphs))
	for i, paragraph := range data.paragraphs {
		ref := boxtext.TextRef{Source: boxtext.TextSourceID(first + uint64(i)),
			Range: boxtext.TextRange{End: uint64(len(paragraph.Text.Text))}}
		bound[i] = boundParagraph{paragraph, ref}
		style := paragraph.Text.Style
		input.Paragraphs[i] = layout.GeneratedParagraph{
			Text: ref, FontSizePx: float32(style.FontSize.CSSPixels()), SpaceBefore: paragraph.SpaceBefore,
			WhiteSpace: projectedWhitespace(style.WhiteSpace), AllowTextOverflow: style.WhiteSpace == "pre",
		}
	}
	if p.structures == nil {
		p.structures = make(map[layout.NodeID][]boundParagraph)
	}
	p.structures[host.ID] = bound
	p.generatedCount += uint64(len(bound))
	host.Generated = input
	return nil
}

// indexStructure consumes one host's provenance in tree order. Check actual
// parent/child edges as well as IDs. An equal paragraph in another position
// cannot supply any of these boxes or its decoded text.
func (t *materialTree) indexStructure(host *layout.LayoutNode, bound []boundParagraph, records []layout.GeneratedParagraphBoxes) error {
	if host.Box != layout.BoxBlock || len(host.Children) != len(bound) || len(records) < len(bound) {
		return fmt.Errorf("generated paragraph count or host mismatch at box %d", host.BoxID)
	}
	if t.generated == nil {
		t.generated = make(map[layout.BoxID]*generatedSource)
	}
	for i, b := range bound {
		r := records[i]
		if r.Host != host.NodeID || r.HostBox != host.BoxID || r.Ordinal != i {
			return fmt.Errorf("invalid provenance for host %d paragraph %d", host.NodeID, i)
		}
		owner := host.Children[i]
		if !generatedBox(owner, r.Owner, layout.BoxAnonymousBlock, 1) {
			return fmt.Errorf("invalid generated owner %d", r.Owner)
		}
		group := owner.Children[0]
		if !generatedBox(group, r.Group, layout.BoxAnonymousInline, 1) {
			return fmt.Errorf("invalid generated group %d", r.Group)
		}
		leaf := group.Children[0]
		if !generatedBox(leaf, r.Leaf, layout.BoxText, 0) || leaf.Text != b.ref {
			return fmt.Errorf("invalid generated text leaf %d", r.Leaf)
		}
		request := b.paragraph.Text
		style := layout.DefaultComputedStyle()
		style.FontSizePx = float32(request.Style.FontSize.CSSPixels())
		style.WhiteSpace = projectedWhitespace(request.Style.WhiteSpace)
		block := style
		block.Margin.Top = layout.Length{Kind: layout.LenPx, Value: b.paragraph.SpaceBefore}
		if *owner.Style != block || *group.Style != style || *leaf.Style != style ||
			owner.AllowTextOverflow != (request.Style.WhiteSpace == "pre") || group.AllowTextOverflow || leaf.AllowTextOverflow {
			return fmt.Errorf("style mismatch for generated paragraph %d", r.Group)
		}
		source := &generatedSource{TextRequest: request}
		t.generated[r.Owner], t.generated[r.Group], t.generated[r.Leaf] = source, source, source
	}
	return nil
}

func generatedBox(n *layout.LayoutNode, id layout.BoxID, kind layout.BoxKind, children int) bool {
	return n != nil && n.BoxID == id && n.NodeID == 0 && n.Box == kind && n.Style != nil && len(n.Children) == children
}
