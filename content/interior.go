package content

import (
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// PreparedInterior binds a prepared host to a paragraph sequence or an
// indivisible arrangement of its original blocks. It retains immutable
// source material and preparation identity, without a session, backend
// or callback. The zero value is invalid.
type PreparedInterior struct {
	preparation PreparationID
	host        Box
	arrangement *preparedArrangement

	// A sequence bound to a panel slot cannot also be installed in the
	// document, even when it has no generated heading.
	panel    Box                    // zero for a document binding
	prefix   Box                    // optional generated owner, separate from the authored children
	children []*layout.LayoutNode   // original paragraph owners in source order
	keeps    []layout.ParagraphKeep // ordinals include the prefix when present
}

// Valid reports whether the interior has one checked declaration.
func (b PreparedInterior) Valid() bool {
	if !b.preparation.Valid() || !b.host.Valid() {
		return false
	}
	if a := b.arrangement; a != nil {
		return b.panel == (Box{}) && b.children == nil && b.prefix == (Box{}) && b.keeps == nil &&
			a.block.Capability().Valid() && len(a.children) != 0
	}
	return len(b.children) != 0
}

// InteriorChildError identifies the first offending position in a submitted
// interior. Ordinal counts from zero, including any prepared prefix. The
// enclosing [PreparationError] identifies the original host.
type InteriorChildError struct {
	Ordinal int
	Err     error
}

// Error reports the submitted position and the underlying cause.
func (e *InteriorChildError) Error() string {
	return fmt.Sprintf("child %d: %v", e.Ordinal, e.Err)
}

// Unwrap preserves the cause of the failed child check.
func (e *InteriorChildError) Unwrap() error { return e.Err }

func (host PreparedInput) interiorError(ordinal int, cause error, message string) error {
	info, _ := host.root.Info()
	source := info.Source
	if source.NodeID == 0 {
		source = info.Context
	}
	err := fmt.Errorf("%w: %s", cause, message)
	if ordinal >= 0 {
		err = &InteriorChildError{Ordinal: ordinal, Err: err}
	}
	detail := &PreparationError{Stage: StageAccess, Owner: host.root, Source: source, Err: err}
	if prefix, ok := host.prepared.Prefix(host.root); ok {
		heading, _ := prefix.root.Info()
		detail.Generated = heading.Generated
	}
	return detail
}

func (host PreparedInput) checkInteriorHost() error {
	doc := host.prepared.Document()
	if doc == nil || !host.prepared.Covers(host.root) || !host.unboundWhole() {
		return host.interiorError(-1, ErrInvalidPreparation, "expected a whole unbound host from a document preparation")
	}
	if _, err := doc.newHostPaths(StageAccess).forBox(host.root); err != nil {
		// Locate the request at the host. A failing ancestor retains its
		// own source and normalized slot as the underlying cause.
		if detail, ok := err.(*PreparationError); ok && detail.Source.NodeID == host.root.node().NodeID {
			err = detail.Err
		}
		return host.interiorError(-1, err, "invalid document host path")
	}
	return nil
}

// Derive obligations from the whole source. Check each position before
// reporting a length mismatch, even when two children have identical text.
// first is the submitted ordinal of the first authored block.
func (host PreparedInput) checkInteriorChildren(children []PreparedInput, first int, check func(int, PreparedInput) error) error {
	p := &host.prepared
	required, err := p.Children(host.root, FitContinuation{})
	if err != nil {
		return err
	}
	for ordinal, want := range required {
		i := first + ordinal
		if i >= len(children) {
			return host.interiorError(i, ErrInvalidPreparation, "missing required block")
		}
		got := children[i]
		if got.prepared.ID() != p.ID() || !p.Covers(got.root) {
			return host.interiorError(i, ErrInvalidPreparation, "expected a block from the host's preparation")
		}
		if !got.from.isZero() || got.root != want.Box || want.Ordinal != ordinal || want.Continued ||
			host.root.node().Children[ordinal] != got.root.node() {
			return host.interiorError(i, ErrInvalidPreparation, "expected the whole block at this position")
		}
		if err := check(i, got); err != nil {
			return err
		}
	}
	if count := first + len(required); len(children) > count {
		return host.interiorError(count, ErrInvalidPreparation, "unexpected extra block")
	}
	return nil
}

// BindSequence binds a nonempty sequence of whole authored paragraph blocks
// to a whole authored block below the document's residual main root.
// The host and its ancestors below that root must be static normal-flow
// blocks with matching source parents and unique normalized slots.
// Each child must occur exactly once in its original position, from the host's own
// document preparation. Each child owns a single inline group, which may have
// mixed text styles or be empty. Hosts and children with visible list markers
// are unsupported. Routed and suppressed elements have no position here.
// For a host with a prepared prefix, use [BindSequenceWithKeeps] instead.
//
// Binding performs no layout, consumes no input and needs no live session.
// Failure returns the zero value and a [PreparationError] identifying the host.
// Invalid inputs wrap [ErrInvalidPreparation]. Unsupported block shapes wrap
// [layout.ErrUnsupportedCapability]. Child ordinals are zero-based.
func BindSequence(host PreparedInput, children ...PreparedInput) (PreparedInterior, error) {
	return BindSequenceWithKeeps(host, nil, children...)
}

// BindSequenceWithKeeps checks the authored blocks as in [BindSequence] and
// copies the supplied [layout.ParagraphKeep] ranges. If [PreparedSnapshot.Prefix]
// returns a paragraph for this host, supply that whole owner first, followed
// by all authored blocks. The first keep must cover the prefix and at least
// the first authored block. Without a prefix, keeps are optional.
//
// Ranges and child diagnostics index the submitted list from zero, counting
// the prefix and empty paragraphs. Paragraphs wrap independently, but the
// fitter can only break outside each range. Adjacent ranges allow a break
// at their shared boundary. Invalid ranges return a zero binding and a
// [PreparationError] at the host wrapping [ErrInvalidPreparation] and any
// cause from [layout.ValidateParagraphKeeps].
func BindSequenceWithKeeps(host PreparedInput, keeps []layout.ParagraphKeep, children ...PreparedInput) (PreparedInterior, error) {
	if err := host.checkInteriorHost(); err != nil {
		return PreparedInterior{}, err
	}
	return host.bindSequence(Box{}, keeps, children)
}

// The caller checks where the host belongs. Both a document host and a
// child in its original slot must cover the same ordered paragraph list.
func (host PreparedInput) bindSequence(panel Box, keeps []layout.ParagraphKeep, children []PreparedInput) (PreparedInterior, error) {
	if len(children) == 0 {
		return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "empty sequence")
	}
	// Prefix membership comes from this preparation. The original source
	// list starts at zero regardless of the prefix's place in the result.
	p := &host.prepared
	prefix, prefixed := p.data.prefixes.byHost[host.root]
	firstAuthored := 0
	if prefixed {
		if prefix.panel != panel {
			return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "prefix declared for a different scope")
		}
		got := children[0]
		if got.prepared.ID() != p.ID() || got.root != prefix.owner || !p.Covers(got.root) || !got.unboundWhole() {
			return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "expected the whole prefix prepared for this host")
		}
		firstAuthored = 1
	}
	if err := host.checkInteriorChildren(children, firstAuthored, host.checkParagraph); err != nil {
		return PreparedInterior{}, err
	}
	if err := layout.ValidateParagraphKeeps(keeps, len(children)); err != nil {
		return PreparedInterior{}, host.interiorError(-1, fmt.Errorf("%w: %w", ErrInvalidPreparation, err), "invalid paragraph keeps")
	}
	if prefixed && (len(keeps) == 0 || keeps[0].Start != 0 || keeps[0].End < 2) {
		return PreparedInterior{}, host.interiorError(0, ErrInvalidPreparation, "keep the prefix with the first authored paragraph")
	}

	// Keep the generated source separate from the authored nodes. The
	// fitter installs it once, using the combined ordinals checked above.
	body := children[firstAuthored:]
	nodes := make([]*layout.LayoutNode, len(body))
	for i, child := range body {
		nodes[i] = child.root.node()
	}
	return PreparedInterior{preparation: p.ID(), host: host.root, panel: panel,
		prefix: prefix.owner, children: nodes, keeps: slices.Clone(keeps)}, nil
}

// Normalization can introduce anonymous boxes that share a source context
// with an element. Only the element's own node establishes source parentage.
func authoredBlockUnder(block, parent Box) bool {
	if block.owner != parent.owner || block.tree != parent.tree {
		return false
	}
	n := block.node()
	if n.Box != layout.BoxBlock || n.NodeID == 0 || n.Marker != nil || n.Replaced != nil {
		return false
	}
	src := &block.owner.sources[n.NodeID]
	return src.Classification == SourceResidual && src.Tree == block.tree && src.Parent == parent.node().NodeID
}

func authoredParagraphUnder(block, parent Box) bool {
	children := block.node().Children
	return authoredBlockUnder(block, parent) && len(children) == 1 && children[0].Box == layout.BoxAnonymousInline
}

func (host PreparedInput) checkParagraph(i int, child PreparedInput) error {
	if child.sequence != nil {
		return host.interiorError(i, ErrInvalidPreparation, "expected an unbound paragraph")
	}
	if host.prepared.authoredParagraph(child.root, host.root) == nil {
		return host.interiorError(i, layout.ErrUnsupportedCapability, "expected an authored paragraph")
	}
	return nil
}

func (p *PreparedSnapshot) authoredParagraph(block, parent Box) *GroupInput {
	if !authoredParagraphUnder(block, parent) {
		return nil
	}
	group := Box{block.owner, block.tree, block.node().Children[0].BoxID}
	index, ok := p.data.index[group]
	if !ok {
		return nil
	}
	input := &p.data.inputs[index]
	if input.Owner != block || input.Generated.Valid() {
		return nil
	}
	return input
}

// The checked path is scratch for installation. A fitter retains only
// the resulting tree and the records needed to interpret it.
type interiorBinding struct {
	PreparedInterior
	path *hostPath
}

// Each verified path node records the first host whose claim reached it.
// The paths share pointers within one batch. At the first intersection,
// either one host contains the other or both share an ordinary ancestor.
// In the latter case the rest of the path has already been checked.
type interiorClaims map[*hostPath]*hostPath

func (claims interiorClaims) add(path *hostPath) error {
	for a := path; a != nil; a = a.parent {
		earlier := claims[a]
		if earlier == nil {
			claims[a] = path
			continue
		}
		if earlier == path {
			return fitFailure(path.box, fmt.Errorf("%w: duplicate interior for host", ErrInvalidPreparation))
		}
		if a == path || a == earlier {
			info, _ := earlier.box.Info()
			return fitFailure(path.box, fmt.Errorf("%w: interior overlaps earlier binding at %s", ErrInvalidPreparation, info.Source.Path))
		}
		break
	}
	return nil
}

// Check the entire batch before installing any host. Each binding claims
// its original subtree, even when an arrangement hides the children from CSS.
func (p *PreparedSnapshot) interiorBindings(root Box, interiors []PreparedInterior) ([]interiorBinding, error) {
	doc := p.Document()
	if doc == nil || !root.Valid() || doc.Residual().Root != root {
		return nil, fitFailure(root, fmt.Errorf("%w: interiors require the residual main root", ErrInvalidPreparation))
	}
	paths := doc.newHostPaths(StageFitting)
	bindings := make([]interiorBinding, len(interiors))
	claims := make(interiorClaims, len(interiors))
	keys := make(map[layout.Capability]bool)
	for i, in := range interiors {
		if !in.Valid() || in.preparation != p.ID() || !p.Covers(in.host) || in.panel != (Box{}) {
			owner := in.host
			if !owner.Valid() {
				owner = root
			}
			return nil, fitFailure(owner, fmt.Errorf("%w: invalid or foreign interior %d", ErrInvalidPreparation, i))
		}
		path, err := paths.forBox(in.host)
		if err != nil {
			return nil, err
		}
		if err := claims.add(path); err != nil {
			return nil, err
		}
		if a := in.arrangement; a != nil {
			key := a.block.Capability()
			if _, loaded := root.owner.containers[key]; loaded || keys[key] {
				return nil, fitFailure(in.host, &layout.ExtensionError{Capability: key, Op: "bind",
					Err: fmt.Errorf("%w: formatter already bound to another host", layout.ErrInvalidCapability)})
			}
			keys[key] = true
		}
		if err := in.checkSubtree(p); err != nil {
			return nil, fitFailure(in.host, err)
		}
		bindings[i] = interiorBinding{in, path}
	}
	return bindings, nil
}

func (in PreparedInterior) checkSubtree(p *PreparedSnapshot) error {
	if prefix := p.data.prefixes.byHost[in.host]; prefix.owner != in.prefix || prefix.panel != in.panel {
		return &InteriorChildError{Ordinal: 0, Err: fmt.Errorf("%w: missing or conflicting paragraph prefix", ErrInvalidPreparation)}
	}
	// Prefixes have no slot in the authored tree but count in diagnostics.
	fail := func(i int, message string) error {
		if in.prefix.Valid() {
			i++
		}
		return &InteriorChildError{Ordinal: i, Err: fmt.Errorf("%w: %s", ErrInvalidPreparation, message)}
	}
	nodes := in.host.node().Children
	count := len(in.children)
	if in.arrangement != nil {
		count = len(in.arrangement.children)
	}
	for i, n := range nodes {
		if i >= count {
			return fail(i, "missing subtree")
		}
		if a := in.arrangement; a != nil {
			want := Box{in.host.owner, in.host.tree, n.BoxID}
			child := a.children[i]
			if child.root != want || child.root.node() != n {
				return fail(i, "conflicting arrangement subtree")
			}
			if err := child.checkSequence(p, in.host, i); err != nil {
				return &InteriorChildError{Ordinal: i, Err: err}
			}
		} else if in.children[i] == nil || in.children[i].BoxID != n.BoxID {
			return fail(i, "conflicting sequence subtree")
		}
	}
	if count > len(nodes) {
		return fail(len(nodes), "extra subtree")
	}
	return nil
}

// interiorRoot checks every declaration before copying any part of the tree.
func (p *PreparedSnapshot) interiorRoot(root Box, interiors []PreparedInterior) (*fitTree, error) {
	bindings, err := p.interiorBindings(root, interiors)
	if err != nil {
		return nil, err
	}
	return p.installInteriors(root, bindings)
}

// installInteriors takes disjoint, checked paths. Graft each host from
// the bottom up, stopping at the first ancestor already copied for another
// host. Never put these ordinary ancestors in fitTree.hosts. Their child
// identities and ordinals are unchanged.
func (p *PreparedSnapshot) installInteriors(root Box, bindings []interiorBinding) (*fitTree, error) {
	main := *root.node()
	main.Children = slices.Clone(main.Children)
	tree := &fitTree{root: &main}
	copies := map[Box]*layout.LayoutNode{root: &main}
	for _, binding := range bindings {
		in := binding.PreparedInterior
		var node *layout.LayoutNode
		if in.arrangement != nil {
			// Only the formatter can place these children. CSS sees one
			// contained leaf with the original identity, style and edges.
			host := *in.host.node()
			host.Children = nil
			host.Box, host.FC, host.EstablishesBFC = layout.BoxCustom, layout.FCBlock, true
			host.Custom = in.arrangement.block
			tree.addArrangement(in, &host)
			node = &host
		} else {
			var err error
			node, err = tree.installSequence(p, in)
			if err != nil {
				return nil, err
			}
		}
		for path := binding.path; path.parent != nil; path = path.parent {
			parent := path.parent.box
			if copied := copies[parent]; copied != nil {
				copied.Children[path.ordinal] = node
				break
			}
			ancestor := *parent.node()
			ancestor.Children = slices.Clone(ancestor.Children)
			ancestor.Children[path.ordinal] = node
			copies[parent] = &ancestor
			node = &ancestor
		}
	}
	return tree, nil
}
