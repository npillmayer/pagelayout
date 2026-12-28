package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ParagraphPrefix declares a generated paragraph for one authored block.
// Document qualifies both source references. Host must contain one or
// more authored paragraph blocks. Ordinary static block ancestors in the
// residual main flow are allowed. Each edge must be direct in both the
// repaired HTML and the normalized tree.
//
// Leave Parent zero for a standalone section, even inside an article.
// For a section in a panel, set Parent to the panel's source. Every
// prefix under a declared panel must name it and occupy a direct slot.
// The residual root cannot be a host or panel.
//
// Supply resolved normal-whitespace text with a named origin and some
// surviving content. An omitted Origin.Template defaults to the host's
// source identity.
// See [PrepareWithPrefixes] for preparation order and ownership.
type ParagraphPrefix struct {
	Document SourceID
	Host     SourceRef
	Parent   SourceRef
	Text     TextRequest
}

// Prefix returns the whole generated paragraph owner prepared for host.
// Only the exact document host matches. The owner has its own source scope
// and is absent from [PreparedSnapshot.Children] with a zero continuation.
// Inspection requires no live session. Preparing a prefix does not grant
// permission to bind its host. For eligible hosts pass the prefix first
// to [BindSequenceWithKeeps] or, with a declared panel, [BindSequenceChild].
func (p *PreparedSnapshot) Prefix(host Box) (PreparedInput, bool) {
	if p == nil || p.data == nil {
		return PreparedInput{}, false
	}
	prefix, ok := p.data.prefixes.byHost[host]
	if !ok {
		return PreparedInput{}, false
	}
	return PreparedInput{prepared: *p, root: prefix.owner}, true
}

type preparedPrefixes struct {
	byHost map[Box]preparedPrefix
	boxes  map[layout.BoxID]Box // IDs disjoint from the residual tree
}

type preparedPrefix struct {
	owner Box // generated paragraph
	panel Box // exact arrangement parent, zero for a standalone host
}

// A single-style prefix has one owner, one group and one text leaf.
const prefixBoxCount = 3

type resolvedPrefix struct {
	ParagraphPrefix
	box, panel Box
}

func (q ParagraphPrefix) failure(host Box, err error) error {
	// A path failure at the host already locates the offending slot.
	// Keep a distinct ancestor failure as the cause of the request error.
	if detail, ok := err.(*PreparationError); ok && detail.Source == q.Host {
		host, err = detail.Owner, detail.Err
	}
	return &PreparationError{Stage: StagePreflight, Owner: host, Source: q.Host, Generated: q.Text.Origin, Err: err}
}

func (q ParagraphPrefix) checkSources(d *Document) error {
	matches := func(ref SourceRef) bool {
		id := ref.NodeID
		return id != 0 && uint64(id) < uint64(len(d.material.sources)) && d.material.sources[id].Source == ref
	}
	if q.Document != d.SourceID() || !matches(q.Host) {
		return q.failure(Box{}, invalidGroup("expected a prefix host from this document"))
	}
	if q.Parent != (SourceRef{}) && (!matches(q.Parent) || d.material.sources[q.Host.NodeID].Parent != q.Parent.NodeID) {
		return q.failure(Box{}, invalidGroup("expected the original parent of the prefix host"))
	}
	return nil
}

// checkSources verified the immediate source parent. The checked path
// establishes the same relationship in the normalized tree.
func (q ParagraphPrefix) panelFor(path *hostPath, panels map[layout.NodeID]bool) (Box, error) {
	var panel Box
	ancestor := path.parent
	if q.Parent != (SourceRef{}) {
		if ancestor.parent == nil {
			return Box{}, q.failure(path.box, fmt.Errorf("%w: residual root cannot be a prefix parent", layout.ErrUnsupportedCapability))
		}
		panel = ancestor.box
		ancestor = ancestor.parent
	}
	// Neither ordinary wrappers nor a second panel may hide a declared panel.
	for a := ancestor; a.parent != nil; a = a.parent {
		if panels[a.box.node().NodeID] {
			return Box{}, q.failure(path.box, fmt.Errorf("%w: prefix must name its enclosing panel and occupy a direct slot", layout.ErrUnsupportedCapability))
		}
	}
	return panel, nil
}

func (q ParagraphPrefix) checkParagraphs(host Box) error {
	n := host.node()
	if len(n.Children) == 0 {
		return q.failure(host, fmt.Errorf("%w: prefix requires a static authored host with paragraphs", layout.ErrUnsupportedCapability))
	}
	for i, child := range n.Children {
		block := Box{host.owner, host.tree, child.BoxID}
		if !authoredParagraphUnder(block, host) || !staticFlowBlock(child) {
			return q.failure(host, fmt.Errorf("%w: expected authored paragraph at child %d", layout.ErrUnsupportedCapability, i))
		}
	}
	return nil
}

// Resolve the complete set of roles first. A panel named by a later
// declaration constrains earlier requests for its other slots too.
func resolvePrefixes(d *Document, declarations []ParagraphPrefix) ([]resolvedPrefix, error) {
	hosts := make(map[layout.NodeID]bool, len(declarations))
	panels := make(map[layout.NodeID]bool)
	for _, q := range declarations {
		if err := q.checkSources(d); err != nil {
			return nil, err
		}
		id, parent := q.Host.NodeID, q.Parent.NodeID
		if hosts[id] {
			return nil, q.failure(Box{}, invalidGroup("duplicate paragraph prefix"))
		}
		if hosts[parent] || panels[id] {
			return nil, q.failure(Box{}, invalidGroup("prefix host cannot also be a prefix parent"))
		}
		hosts[id] = true
		if parent != 0 {
			panels[parent] = true
		}
	}

	paths := d.newHostPaths(StagePreflight)
	byFirst := make(map[Box]*resolvedPrefix, len(declarations))
	for _, q := range declarations {
		path, err := paths.forSource(q.Document, q.Host)
		if err != nil {
			return nil, q.failure(Box{}, err)
		}
		panel, err := q.panelFor(path, panels)
		if err != nil {
			return nil, err
		}
		if err := q.checkParagraphs(path.box); err != nil {
			return nil, err
		}
		first := Box{path.box.owner, path.box.tree, path.box.node().Children[0].BoxID}
		if byFirst[first] != nil {
			return nil, q.failure(path.box, invalidGroup("ambiguous first paragraph of prefix host"))
		}
		byFirst[first] = &resolvedPrefix{ParagraphPrefix: q, box: path.box, panel: panel}
	}

	// Each host has a distinct first paragraph. The residual group index
	// already enumerates their owners in normalized preorder, even for
	// empty paragraphs. Numeric box IDs carry no ordering information.
	ordered := make([]resolvedPrefix, 0, len(declarations))
	groups := d.material.trees[paths.root.tree].groups
	for i := range groups {
		r := byFirst[groups[i].Owner]
		if r == nil {
			continue
		}
		ordered = append(ordered, *r)
		delete(byFirst, groups[i].Owner)
		if len(byFirst) == 0 {
			break
		}
	}
	if len(byFirst) != 0 {
		return nil, &PreparationError{Stage: StagePreflight, Owner: paths.root,
			Err: invalidGroup("missing prefix host paragraph in the residual group index")}
	}
	return ordered, nil
}

func (data *preparedData) addPrefixes(d *Document, declarations []ParagraphPrefix) error {
	ordered, err := resolvePrefixes(d, declarations)
	if err != nil {
		return err
	}
	data.prefixes.byHost = make(map[Box]preparedPrefix, len(ordered))
	data.prefixes.boxes = make(map[layout.BoxID]Box)
	nodes := data.source.trees[d.Residual().Tree].nodes
	var last layout.BoxID
	for _, q := range ordered {
		if ref := q.box.SourceIdentity(); q.Text.Origin.Template == (layout.BoxSourceRef{}) {
			q.Text.Origin.Template = ref
		} else if q.Text.Origin.Template != ref {
			return q.failure(q.box, invalidGroup("prefix origin refers to another host"))
		}
		if err := (StructuredParagraph{Text: q.Text}).validate(); err != nil {
			return q.failure(q.box, err)
		}
		if q.Text.Style.WhiteSpace != "normal" {
			return q.failure(q.box, invalidGroup("prefix requires normal whitespace"))
		}
		first, err := nextPrefixID(nodes, last)
		if err != nil {
			return q.failure(q.box, err)
		}
		g, err := generatedGroup(q.Text, nil, first, q.Host)
		if err != nil {
			return err
		}
		last = first + (prefixBoxCount - 1)
		data.inputs = append(data.inputs, g)
		data.prefixes.byHost[q.box] = preparedPrefix{owner: g.Owner, panel: q.panel}
		for id := range g.Owner.owner.trees[g.Owner.tree].nodes {
			data.prefixes.boxes[id] = Box{g.Owner.owner, g.Owner.tree, id}
		}
	}
	return nil
}

// A single-style prefix needs three consecutive IDs. Start just after the
// preceding allocation and skip every occupied ID, including descendants.
func nextPrefixID(nodes map[layout.BoxID]*layout.LayoutNode, last layout.BoxID) (layout.BoxID, error) {
	free := 0
	for id := last + 1; id != 0; id++ {
		if _, used := nodes[id]; used {
			free = 0
			continue
		}
		free++
		if free == prefixBoxCount {
			return id - (prefixBoxCount - 1), nil
		}
	}
	return 0, invalidGroup("prefix box IDs exhausted")
}
