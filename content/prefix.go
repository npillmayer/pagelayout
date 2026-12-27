package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ParagraphPrefix declares a generated paragraph for one authored block.
// Document qualifies both source references. With a zero Parent, Host must
// be a direct child of the residual root. Otherwise Parent must be such a
// child and Host its immediate child, both in the HTML and after normalization.
// Host must contain one or more authored paragraph blocks.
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
// Inspection requires no live session. Pass the prefix first to
// [BindSequenceWithKeeps] for a top-level host or [BindSequenceChild]
// for a host qualified by its parent.
func (p *PreparedSnapshot) Prefix(host Box) (PreparedInput, bool) {
	if p == nil || p.data == nil {
		return PreparedInput{}, false
	}
	owner, ok := p.data.prefixes.owners[host]
	if !ok {
		return PreparedInput{}, false
	}
	return PreparedInput{prepared: *p, root: owner}, true
}

type preparedPrefixes struct {
	owners map[Box]Box          // original host → generated owner
	boxes  map[layout.BoxID]Box // IDs disjoint from the residual tree
}

// A single-style prefix has one owner, one group and one text leaf.
const prefixBoxCount = 3

type resolvedPrefix struct {
	ParagraphPrefix
	box Box
}

func (q ParagraphPrefix) failure(host Box, err error) error {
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

func staticPrefixBlock(n *layout.LayoutNode) bool {
	return n.FC == layout.FCBlock && !n.Custom.Valid() &&
		(n.Style == nil || n.Style.Position == layout.PositionStatic && n.Style.Fixed == nil && n.Style.Table == nil)
}

func (q ParagraphPrefix) checkHost(host, parent Box) error {
	n := host.node()
	if !authoredBlockUnder(host, parent) || !staticPrefixBlock(n) || len(n.Children) == 0 {
		return q.failure(host, fmt.Errorf("%w: prefix requires a static authored host with paragraphs", layout.ErrUnsupportedCapability))
	}
	for i, child := range n.Children {
		block := Box{host.owner, host.tree, child.BoxID}
		if !authoredParagraphUnder(block, host) || !staticPrefixBlock(child) {
			return q.failure(host, fmt.Errorf("%w: expected authored paragraph at child %d", layout.ErrUnsupportedCapability, i))
		}
	}
	return nil
}

// Several prefixes can share one parent. Keep the first request for
// diagnostics and require exactly one normalized slot for the parent.
type prefixParent struct {
	first int
	seen  bool
}

// Index the declared sources, then visit the residual root and only those
// children explicitly named as parents. Traversal determines prefix order.
func resolvePrefixes(d *Document, declarations []ParagraphPrefix) ([]resolvedPrefix, error) {
	requests := make(map[layout.NodeID]int, len(declarations))
	parents := make(map[layout.NodeID]*prefixParent)
	for i, q := range declarations {
		if err := q.checkSources(d); err != nil {
			return nil, err
		}
		id, parent := q.Host.NodeID, q.Parent.NodeID
		if _, exists := requests[id]; exists {
			return nil, q.failure(Box{}, invalidGroup("duplicate paragraph prefix"))
		}
		if _, conflict := requests[parent]; conflict || parents[id] != nil {
			return nil, q.failure(Box{}, invalidGroup("prefix host cannot also be a prefix parent"))
		}
		if parent != 0 && parents[parent] == nil {
			parents[parent] = &prefixParent{first: i}
		}
		requests[id] = i
	}
	main := d.Residual().Root
	if !main.Valid() {
		return nil, declarations[0].failure(Box{}, fmt.Errorf("%w: prefix requires a residual root", layout.ErrUnsupportedCapability))
	}
	seen := make([]bool, len(declarations))
	ordered := make([]resolvedPrefix, 0, len(declarations))
	collect := func(n *layout.LayoutNode, parent Box) error {
		i, ok := requests[n.NodeID]
		if !ok {
			return nil
		}
		q := declarations[i]
		host := Box{main.owner, main.tree, n.BoxID}
		if seen[i] {
			return q.failure(host, invalidGroup("ambiguous prefix host"))
		}
		// A declaration for a sibling cannot qualify an unscoped request.
		var scope layout.NodeID
		if parent != main {
			scope = parent.node().NodeID
		}
		if q.Parent.NodeID != scope {
			return q.failure(host, fmt.Errorf("%w: prefix host is outside the declared scope", layout.ErrUnsupportedCapability))
		}
		if err := q.checkHost(host, parent); err != nil {
			return err
		}
		seen[i] = true
		ordered = append(ordered, resolvedPrefix{q, host})
		return nil
	}
	for _, n := range main.node().Children {
		target := parents[n.NodeID]
		if target == nil {
			if err := collect(n, main); err != nil {
				return nil, err
			}
			continue
		}
		q := declarations[target.first]
		if target.seen {
			return nil, q.failure(Box{}, invalidGroup("ambiguous prefix parent"))
		}
		target.seen = true
		parent := Box{main.owner, main.tree, n.BoxID}
		if !authoredBlockUnder(parent, main) || !staticPrefixBlock(n) {
			return nil, q.failure(Box{}, fmt.Errorf("%w: prefix parent must be a static authored block under the residual root", layout.ErrUnsupportedCapability))
		}
		for _, child := range n.Children {
			if err := collect(child, parent); err != nil {
				return nil, err
			}
		}
	}
	for i, found := range seen {
		if !found {
			return nil, declarations[i].failure(Box{}, fmt.Errorf("%w: prefix host is outside the declared scope", layout.ErrUnsupportedCapability))
		}
	}
	return ordered, nil
}

func (data *preparedData) addPrefixes(d *Document, declarations []ParagraphPrefix) error {
	ordered, err := resolvePrefixes(d, declarations)
	if err != nil {
		return err
	}
	data.prefixes.owners = make(map[Box]Box, len(ordered))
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
		data.prefixes.owners[q.box] = g.Owner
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
