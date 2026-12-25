package content

import (
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// PreparedInterior binds a prepared host to its ordered children and optional
// paragraph keeps. The binding is immutable and retains the original source
// tree and preparation identity, without a session, backend or callback.
// The zero value is invalid.
type PreparedInterior struct {
	preparation PreparationID
	host        Box
	children    []*layout.LayoutNode
	keeps       []layout.ParagraphKeep
}

// Valid reports whether the interior was successfully bound.
func (b PreparedInterior) Valid() bool { return b.preparation.Valid() }

// BindSequence binds a nonempty sequence of whole authored paragraph blocks
// to a whole block directly under the document's residual root. Each normalized
// child must occur exactly once in its original position, from the host's own
// document preparation. Each child owns a single inline group, which may have
// mixed text styles or be empty. Hosts and children with visible list markers
// are unsupported. Routed and suppressed elements have no position here.
//
// Binding performs no layout, consumes no input and needs no live session.
// Failure returns the zero value and a [PreparationError] identifying the host.
// Invalid inputs wrap [ErrInvalidPreparation]. Unsupported block shapes wrap
// [layout.ErrUnsupportedCapability]. Child ordinals are zero-based.
func BindSequence(host PreparedInput, children ...PreparedInput) (PreparedInterior, error) {
	return BindSequenceWithKeeps(host, nil, children...)
}

// BindSequenceWithKeeps applies the same checks as [BindSequence] and copies
// the supplied [layout.ParagraphKeep] ranges. Each half-open range indexes
// the participating children of this host, including empty paragraph blocks.
// Paragraphs wrap independently, but the fitter can only break outside each
// range. Adjacent ranges allow a break at their shared boundary.
//
// An empty list of ranges gives the same binding as [BindSequence]. Invalid
// ranges return a zero binding and a [PreparationError] at the host wrapping
// both [ErrInvalidPreparation] and the cause from [layout.ValidateParagraphKeeps].
func BindSequenceWithKeeps(host PreparedInput, keeps []layout.ParagraphKeep, children ...PreparedInput) (PreparedInterior, error) {
	fail := func(ordinal int, cause error, message string) (PreparedInterior, error) {
		info, _ := host.root.Info()
		source := info.Source
		if source.NodeID == 0 {
			source = info.Context
		}
		err := fmt.Errorf("%w: %s", cause, message)
		if ordinal >= 0 {
			err = fmt.Errorf("sequence child %d: %w", ordinal, err)
		}
		return PreparedInterior{}, &PreparationError{Stage: StageAccess, Owner: host.root, Source: source, Err: err}
	}
	p := &host.prepared
	doc := p.Document()
	if doc == nil || !p.Covers(host.root) || host.from.Valid() {
		return fail(-1, ErrInvalidPreparation, "sequence requires a whole host from a document preparation")
	}
	main := doc.Residual().Root
	if !authoredBlockUnder(host.root, main) || !slices.Contains(main.node().Children, host.root.node()) {
		return fail(-1, layout.ErrUnsupportedCapability, "host must be a direct authored block of the residual root")
	}
	if len(children) == 0 {
		return fail(0, ErrInvalidPreparation, "empty sequence")
	}

	// Derive obligations from the unconsumed source, independently of the
	// returned list. Check the first differing position even when lengths differ.
	required, err := p.Children(host.root, FitContinuation{})
	if err != nil {
		return PreparedInterior{}, err
	}
	for i, want := range required {
		if i >= len(children) {
			return fail(i, ErrInvalidPreparation, "missing required block")
		}
		got := children[i]
		if got.prepared.ID() != p.ID() || !p.Covers(got.root) {
			return fail(i, ErrInvalidPreparation, "expected a block from the host's preparation")
		}
		if got.from.Valid() || got.root != want.Box || want.Ordinal != i || want.Continued {
			return fail(i, ErrInvalidPreparation, "expected the whole original block at this position")
		}
		if !authoredBlockUnder(got.root, host.root) || !p.ownsAuthoredParagraph(got.root) {
			return fail(i, layout.ErrUnsupportedCapability, "expected a direct authored paragraph block")
		}
	}
	if len(children) > len(required) {
		return fail(len(required), ErrInvalidPreparation, "unexpected extra block")
	}
	if err := layout.ValidateParagraphKeeps(keeps, len(children)); err != nil {
		return fail(-1, fmt.Errorf("%w: %w", ErrInvalidPreparation, err), "invalid paragraph keeps")
	}

	// Preserve the submitted roots in private storage. The nodes themselves
	// belong to the immutable document and keep their original group owners.
	nodes := make([]*layout.LayoutNode, len(children))
	for i, child := range children {
		nodes[i] = child.root.node()
	}
	return PreparedInterior{preparation: p.ID(), host: host.root, children: nodes, keeps: slices.Clone(keeps)}, nil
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

func (p *PreparedSnapshot) ownsAuthoredParagraph(block Box) bool {
	children := block.node().Children
	if len(children) != 1 || children[0].Box != layout.BoxAnonymousInline {
		return false
	}
	group := Box{block.owner, block.tree, children[0].BoxID}
	index, ok := p.data.index[group]
	if !ok {
		return false
	}
	input := &p.data.inputs[index]
	return input.Owner == block && !input.Generated.Valid()
}

// interiorRoot installs each accepted sequence at its original host slot.
// Only the root and bound hosts need private child slices for the snapshot.
func (p *PreparedSnapshot) interiorRoot(root Box, interiors []PreparedInterior) (*layout.LayoutNode, error) {
	doc := p.Document()
	if doc == nil || doc.Residual().Root != root {
		return nil, fitFailure(root, fmt.Errorf("%w: interiors require the residual main root", ErrInvalidPreparation))
	}
	pending := make(map[Box]PreparedInterior, len(interiors))
	for i, in := range interiors {
		if in.preparation != p.ID() || !p.Covers(in.host) || len(in.children) == 0 {
			return nil, fitFailure(root, fmt.Errorf("%w: interior %d does not belong to this preparation", ErrInvalidPreparation, i))
		}
		if _, exists := pending[in.host]; exists {
			return nil, fitFailure(in.host, fmt.Errorf("%w: duplicate interior for host", ErrInvalidPreparation))
		}
		pending[in.host] = in
	}

	main := *root.node()
	main.Children = slices.Clone(main.Children)
	for i, child := range main.Children {
		box := Box{root.owner, root.tree, child.BoxID}
		in, ok := pending[box]
		if !ok {
			continue
		}
		host := *child
		if len(in.keeps) == 0 {
			host.Children = slices.Clone(in.children)
			main.Children[i] = &host
		} else {
			// WithParagraphKeeps checks and copies the submitted list.
			// Its ordinals must refer to the accepted paragraph owners.
			host.Children = in.children
			kept, err := layout.WithParagraphKeeps(&host, in.keeps)
			if err != nil {
				return nil, fitFailure(in.host, err)
			}
			main.Children[i] = kept
		}
		delete(pending, box)
	}
	// Diagnose the first unused binding in caller order.
	if len(pending) != 0 {
		for _, in := range interiors {
			if _, unused := pending[in.host]; unused {
				return nil, fitFailure(in.host, fmt.Errorf("%w: interior host is not a direct child of the main root", ErrInvalidPreparation))
			}
		}
	}
	return &main, nil
}
