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
	prefix      Box                    // optional generated owner, separate from the authored children
	children    []*layout.LayoutNode   // original paragraph owners in source order
	keeps       []layout.ParagraphKeep // ordinals include the prefix when present
}

// Valid reports whether the interior was successfully bound.
func (b PreparedInterior) Valid() bool { return b.preparation.Valid() }

// BindSequence binds a nonempty sequence of whole authored paragraph blocks
// to a whole block directly under the document's residual root. Each normalized
// child must occur exactly once in its original position, from the host's own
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
	p := &host.prepared
	prefix, prefixed := p.Prefix(host.root)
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
		detail := &PreparationError{Stage: StageAccess, Owner: host.root, Source: source, Err: err}
		if prefixed {
			heading, _ := prefix.root.Info()
			detail.Generated = heading.Generated
		}
		return PreparedInterior{}, detail
	}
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

	// Prefix membership comes from this preparation. The original source
	// list starts at zero regardless of the prefix's place in the result.
	firstAuthored := 0
	if prefixed {
		got := children[0]
		if got.prepared.ID() != p.ID() || got.root != prefix.root || !p.Covers(got.root) || got.from.Valid() {
			return fail(0, ErrInvalidPreparation, "expected the whole prefix prepared for this host")
		}
		firstAuthored = 1
	}

	// Derive obligations from the unconsumed source, independently of the
	// returned list. Check the first differing position even when lengths differ.
	required, err := p.Children(host.root, FitContinuation{})
	if err != nil {
		return PreparedInterior{}, err
	}
	for ordinal, want := range required {
		i := firstAuthored + ordinal
		if i >= len(children) {
			return fail(i, ErrInvalidPreparation, "missing required block")
		}
		got := children[i]
		if got.prepared.ID() != p.ID() || !p.Covers(got.root) {
			return fail(i, ErrInvalidPreparation, "expected a block from the host's preparation")
		}
		if got.from.Valid() || got.root != want.Box || want.Ordinal != ordinal || want.Continued {
			return fail(i, ErrInvalidPreparation, "expected the whole original block at this position")
		}
		if !p.ownsAuthoredParagraph(got.root, host.root) {
			return fail(i, layout.ErrUnsupportedCapability, "expected a direct authored paragraph block")
		}
	}
	if count := firstAuthored + len(required); len(children) > count {
		return fail(count, ErrInvalidPreparation, "unexpected extra block")
	}
	if err := layout.ValidateParagraphKeeps(keeps, len(children)); err != nil {
		return fail(-1, fmt.Errorf("%w: %w", ErrInvalidPreparation, err), "invalid paragraph keeps")
	}
	if prefixed && (len(keeps) == 0 || keeps[0].Start != 0 || keeps[0].End < 2) {
		return fail(0, ErrInvalidPreparation, "keep the prefix with the first authored paragraph")
	}

	// Keep the generated source separate from the authored nodes. The
	// fitter installs it once, using the combined ordinals checked above.
	body := children[firstAuthored:]
	nodes := make([]*layout.LayoutNode, len(body))
	for i, child := range body {
		nodes[i] = child.root.node()
	}
	return PreparedInterior{preparation: p.ID(), host: host.root, prefix: prefix.root, children: nodes, keeps: slices.Clone(keeps)}, nil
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

func (p *PreparedSnapshot) ownsAuthoredParagraph(block, parent Box) bool {
	if !authoredParagraphUnder(block, parent) {
		return false
	}
	group := Box{block.owner, block.tree, block.node().Children[0].BoxID}
	index, ok := p.data.index[group]
	if !ok {
		return false
	}
	input := &p.data.inputs[index]
	return input.Owner == block && !input.Generated.Valid()
}

// interiorRoot installs each accepted sequence at its original host slot.
// Only the root and bound hosts need private child slices for the snapshot.
func (p *PreparedSnapshot) interiorRoot(root Box, interiors []PreparedInterior) (*fitTree, error) {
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
	tree := &fitTree{root: &main}
	for i, child := range main.Children {
		box := Box{root.owner, root.tree, child.BoxID}
		in, ok := pending[box]
		if !ok {
			continue
		}
		host := *child
		host.Children = in.children
		switch {
		case in.prefix != (Box{}):
			kept, err := tree.addPrefix(p, in, &host)
			if err != nil {
				return nil, err
			}
			main.Children[i] = kept
		case len(in.keeps) == 0:
			host.Children = slices.Clone(in.children)
			main.Children[i] = &host
		default:
			// WithParagraphKeeps checks and copies the submitted list.
			// Its ordinals must refer to the accepted paragraph owners.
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
	return tree, nil
}
