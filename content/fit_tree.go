package content

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// fitTree is the native view of the tree submitted to the CSS fitter.
// Only programs with a change in membership retain it. The root and
// affected hosts own private child slices and borrow the original nodes.
// All progress and keep constraints remain in the CSS checkpoint.
type fitTree struct {
	root  *layout.LayoutNode
	hosts map[Box]*layout.LayoutNode
	extra map[layout.BoxID]prefixBox
}

// A generated box has its own source scope. Its opening in the document
// has the host's source position.
type prefixBox struct {
	box, host Box
}

// A numeric ID alone cannot establish source. Check the prepared occurrence
// before CSS validates the combined order, then check every supplemental
// box against the whole main tree, including other hosts.
func (t *fitTree) addPrefix(p *PreparedSnapshot, in PreparedInterior, host *layout.LayoutNode) (*layout.LayoutNode, error) {
	prefix := p.data.prefixes.owners[in.host]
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

// Hosts are direct children of the main root. Below a host, even a
// projected heading is an ordinary single-source subtree again.
func (t *fitTree) project(child Box) *fitTree {
	if t == nil || t.hosts[child] == nil {
		return nil
	}
	node := t.hosts[child]
	sub := &fitTree{
		root:  node,
		hosts: map[Box]*layout.LayoutNode{child: node},
		extra: make(map[layout.BoxID]prefixBox),
	}
	for _, n := range prefixNodes(node) {
		sub.extra[n.BoxID] = t.extra[n.BoxID]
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
