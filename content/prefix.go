package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// ParagraphPrefix declares a generated paragraph for one authored block.
// Document qualifies Host, the original source of a direct residual-root
// child containing one or more authored paragraph blocks. Supply resolved
// normal-whitespace text with a named origin and some surviving content.
// An omitted Origin.Template defaults to the host's source identity.
// See [PrepareWithPrefixes] for preparation order and ownership.
type ParagraphPrefix struct {
	Document SourceID
	Host     SourceRef
	Text     TextRequest
}

// Prefix returns the whole generated paragraph owner prepared for host.
// Only the exact document host matches. The owner has its own source scope
// and is absent from [PreparedSnapshot.Children] with a zero continuation.
// Pass it first to [BindSequenceWithKeeps] when binding this host.
// Inspection requires no live session.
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

// Resolve declarations by source identity, then collect them in normalized
// order. A split element cannot choose one of several boxes by accident.
func resolvePrefixes(d *Document, declarations []ParagraphPrefix) ([]resolvedPrefix, error) {
	requests := make(map[layout.NodeID]int, len(declarations))
	for i, q := range declarations {
		id := q.Host.NodeID
		if q.Document != d.SourceID() || id == 0 || uint64(id) >= uint64(len(d.material.sources)) ||
			d.material.sources[id].Source != q.Host {
			return nil, q.failure(Box{}, invalidGroup("expected a prefix host from this document"))
		}
		if _, exists := requests[id]; exists {
			return nil, q.failure(Box{}, invalidGroup("duplicate paragraph prefix"))
		}
		requests[id] = i
	}
	main := d.Residual().Root
	if !main.Valid() {
		return nil, declarations[0].failure(Box{}, fmt.Errorf("%w: prefix requires a residual root", layout.ErrUnsupportedCapability))
	}
	seen := make([]bool, len(declarations))
	ordered := make([]resolvedPrefix, 0, len(declarations))
	for _, n := range main.node().Children {
		i, ok := requests[n.NodeID]
		if !ok {
			continue
		}
		host := Box{main.owner, main.tree, n.BoxID}
		q := declarations[i]
		if seen[i] {
			return nil, q.failure(host, invalidGroup("ambiguous prefix host"))
		}
		if !authoredBlockUnder(host, main) || len(n.Children) == 0 {
			return nil, q.failure(host, fmt.Errorf("%w: prefix requires a direct authored host with paragraphs", layout.ErrUnsupportedCapability))
		}
		for j, child := range n.Children {
			if !authoredParagraphUnder(Box{main.owner, main.tree, child.BoxID}, host) {
				return nil, q.failure(host, fmt.Errorf("%w: expected authored paragraph at child %d", layout.ErrUnsupportedCapability, j))
			}
		}
		seen[i] = true
		ordered = append(ordered, resolvedPrefix{q, host})
	}
	for i, found := range seen {
		if !found {
			return nil, declarations[i].failure(Box{}, fmt.Errorf("%w: prefix host is outside the residual root's children", layout.ErrUnsupportedCapability))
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
