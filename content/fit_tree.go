package content

import (
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// fitTree is the native view of the tree submitted to the CSS fitter.
// Only programs with a change in membership retain it. A changed host
// either gains a paragraph prefix or becomes a formatted leaf. The latter's
// original child scopes belong to the declaration, outside the CSS program.
// All progress and keep constraints remain in the CSS checkpoint.
type fitTree struct {
	root         *layout.LayoutNode
	hosts        map[Box]*layout.LayoutNode
	extra        map[layout.BoxID]prefixBox
	arrangements map[layout.Capability]PreparedInterior
}

func (t *fitTree) addArrangement(in PreparedInterior, node *layout.LayoutNode) {
	if t.hosts == nil {
		t.hosts = make(map[Box]*layout.LayoutNode)
	}
	if t.arrangements == nil {
		t.arrangements = make(map[layout.Capability]PreparedInterior)
	}
	t.hosts[in.host] = node
	t.arrangements[node.Custom.Capability()] = in
}

func (t *fitTree) arrangement(key layout.Capability) (PreparedInterior, bool) {
	if t == nil {
		return PreparedInterior{}, false
	}
	in, ok := t.arrangements[key]
	return in, ok
}

// The source box of an authored arrangement remains an ordinary block.
// Only the active program knows which interior a selection must match.
func (t *fitTree) custom(box Box) layout.CustomBlock {
	if t != nil && t.hosts[box] != nil {
		return t.hosts[box].Custom
	}
	return box.node().Custom
}

// A generated box has its own source scope. Its opening in the document
// has the host's source position.
type prefixBox struct {
	box, host Box
}

// installSequence builds a private host from the accepted paragraph owners.
// The same host can be a child of the main tree or the root of its own
// program. Only a prefix changes membership and needs extra source records.
func (t *fitTree) installSequence(p *PreparedSnapshot, in PreparedInterior) (*layout.LayoutNode, error) {
	host := *in.host.node()
	host.Children = in.children
	if in.prefix != (Box{}) {
		return t.addPrefix(p, in, &host)
	}
	if len(in.keeps) == 0 {
		host.Children = slices.Clone(in.children)
		return &host, nil
	}
	// WithParagraphKeeps checks and copies the submitted list.
	kept, err := layout.WithParagraphKeeps(&host, in.keeps)
	if err != nil {
		return nil, fitFailure(in.host, err)
	}
	return kept, nil
}

// A numeric ID alone cannot establish source. Check the prepared occurrence
// before CSS validates the combined order, then check every supplemental
// box against the whole main tree, including other hosts.
func (t *fitTree) addPrefix(p *PreparedSnapshot, in PreparedInterior, host *layout.LayoutNode) (*layout.LayoutNode, error) {
	prefix := p.data.prefixes.byHost[in.host].owner
	fail := func(err error) (*layout.LayoutNode, error) {
		info, _ := in.host.Info()
		h, _ := prefix.Info()
		return nil, &PreparationError{Stage: StageFitting, Owner: in.host, Source: info.Source, Generated: h.Generated, Err: err}
	}
	if prefix != in.prefix || !p.Covers(prefix) {
		return fail(fmt.Errorf("%w: foreign paragraph prefix", ErrInvalidPreparation))
	}
	node, err := layout.WithParagraphPrefix(host, prefix.node(), in.keeps)
	if err != nil {
		return fail(err)
	}
	if t.hosts == nil {
		t.hosts = make(map[Box]*layout.LayoutNode)
	}
	if t.extra == nil {
		t.extra = make(map[layout.BoxID]prefixBox)
	}
	source := in.host.owner.trees[in.host.tree].nodes
	for _, n := range prefixNodes(node) {
		box := Box{prefix.owner, prefix.tree, n.BoxID}
		_, used := t.extra[n.BoxID]
		if used || source[n.BoxID] != nil || box.node() != n || !p.Covers(box) {
			return fail(fmt.Errorf("%w: missing or conflicting prefix box %d", ErrInvalidPreparation, n.BoxID))
		}
		t.extra[n.BoxID] = prefixBox{box, in.host}
	}
	t.hosts[in.host] = node
	return node, nil
}

// WithParagraphPrefix guarantees exactly one owner, group and text leaf.
func prefixNodes(host *layout.LayoutNode) [prefixBoxCount]*layout.LayoutNode {
	owner := host.Children[0]
	group := owner.Children[0]
	return [prefixBoxCount]*layout.LayoutNode{owner, group, group.Children[0]}
}

// project uses the slot in the fitted order, including any prefix. The
// checkpoint owns progress. The program must still describe the entire
// child subtree so that a zero continuation can start it afresh.
func (t *fitTree) project(child ChildInfo) *fitTree {
	if t == nil {
		return nil
	}
	root := t.root.Children[child.Ordinal]
	if root == child.Box.node() {
		return nil
	}
	sub := &fitTree{root: root, hosts: make(map[Box]*layout.LayoutNode)}
	// Follow only private copies. A shared source node cannot contain
	// a binding, and a changed host owns the rest of its subtree.
	var collect func(*layout.LayoutNode)
	collect = func(node *layout.LayoutNode) {
		box := Box{child.Box.owner, child.Box.tree, node.BoxID}
		if node == box.node() {
			return
		}
		if t.hosts[box] == nil {
			for _, n := range node.Children {
				collect(n)
			}
			return
		}
		if node.Custom.Valid() {
			sub.addArrangement(t.arrangements[node.Custom.Capability()], node)
			return
		}
		sub.hosts[box] = node
		if sub.extra == nil {
			sub.extra = make(map[layout.BoxID]prefixBox)
		}
		for _, n := range prefixNodes(node) {
			sub.extra[n.BoxID] = t.extra[n.BoxID]
		}
	}
	collect(root)
	if len(sub.hosts) == 0 {
		return nil // keeps alone live in the CSS checkpoint
	}
	return sub
}

func (id *fitIdentity) box(n layout.BoxID) Box {
	if id.bound != nil {
		if ref, ok := id.bound.extra[n]; ok {
			return ref.box
		}
	}
	return Box{id.root.owner, id.root.tree, n}
}

// Index the actual structural order, independently of preparation order.
// A detached group is indexed through its original single-group owner.
func (f *Fitter) indexTree(root *layout.LayoutNode, st *preparationState) error {
	f.boxes = make(map[layout.BoxID]Box)
	var walk func(*layout.LayoutNode) error
	walk = func(n *layout.LayoutNode) error {
		if n == nil {
			return fitFailure(f.Root(), ErrInvalidPreparation)
		}
		box := f.id.box(n.BoxID)
		if _, exists := f.boxes[n.BoxID]; exists || !box.Valid() {
			return fitFailure(f.Root(), fmt.Errorf("%w: missing or duplicate box %d", ErrInvalidPreparation, n.BoxID))
		}
		f.boxes[n.BoxID] = box
		for _, child := range n.Children {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return err
	}
	f.groups = make(map[Box]GroupInfo)
	for g := range layout.InlineGroups(root) {
		group, owner := f.boxes[g.Group.BoxID], f.boxes[g.Owner.BoxID]
		index, ok := st.index[group]
		if !ok || index < 0 || index >= len(st.owned) {
			return fitFailure(f.Root(), ErrInvalidPreparation)
		}
		record := &st.owned[index]
		if record.info.Group != group || record.info.Owner != owner || nilInterface(record.handle) {
			return fitFailure(f.Root(), ErrInvalidPreparation)
		}
		f.groups[group] = record.info
		f.order = append(f.order, group)
	}
	return nil
}
