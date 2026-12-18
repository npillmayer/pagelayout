package content

import (
	"context"

	"github.com/npillmayer/css-box-layout/layout"
)

// ContainerDeclaration binds a formatter to immutable source obligations.
// It retains no prepared content, execution state or callback.
type ContainerDeclaration struct {
	block  layout.CustomBlock
	inputs []paragraphObligation
}

type paragraphObligation struct {
	group, owner layout.BoxSourceRef
	end          uint64 // processed UTF-8 bytes
}

// NewContainerDeclaration admits distinct, whole standalone generated paragraphs.
// Preparing a document paragraph independently preserves its document ownership.
func NewContainerDeclaration(key layout.Capability, inputs ...PreparedInput) (ContainerDeclaration, error) {
	if len(inputs) == 0 {
		return ContainerDeclaration{}, layout.ErrUnsupportedCapability
	}
	refs := make([]layout.BoxSourceRef, len(inputs))
	obligations := make([]paragraphObligation, len(inputs))
	seen := make(map[layout.BoxSourceRef]bool)
	for i, in := range inputs {
		g, ok := in.prepared.Input(in.root)
		if !ok || !g.Group.owner.standalone || !g.Generated.Valid() || !in.from.Valid() {
			return ContainerDeclaration{}, layout.ErrUnsupportedCapability
		}
		pos := in.from.core.Info()
		if pos.Complete || pos.Paragraph != (layout.ParagraphPosition{}) {
			return ContainerDeclaration{}, layout.ErrUnsupportedCapability
		}
		ref := g.Group.SourceIdentity()
		if seen[ref] {
			return ContainerDeclaration{}, &CoverageError{Source: ref}
		}
		seen[ref] = true
		refs[i] = ref
		obligations[i] = paragraphObligation{ref, g.Owner.SourceIdentity(), uint64(len(g.Text))}
	}
	block, err := layout.FormattedBlock(key, refs...)
	if err != nil {
		return ContainerDeclaration{}, err
	}
	return ContainerDeclaration{block, obligations}, nil
}

func (d ContainerDeclaration) reserve(claims map[layout.BoxSourceRef][]boxClaim) error {
	for _, input := range d.inputs {
		for _, ref := range []layout.BoxSourceRef{input.group, input.owner} {
			if len(claims[ref]) != 0 {
				return &CoverageError{Source: ref}
			}
			claims[ref] = []boxClaim{{source: ref, kind: claimReservation}}
		}
	}
	return nil
}

// compose checks each speculative result independently of facade issuance checks.
func (d ContainerDeclaration) compose(ctx context.Context, executor layout.ContainerExecutor, req layout.ContainerRequest) (layout.Box, error) {
	if nilInterface(executor) || !d.block.Capability().Valid() {
		return layout.Box{}, layout.ErrInvalidCapability
	}
	box, err := executor.ComposeContainer(ctx, d.block.Capability(), req)
	if err != nil {
		return layout.Box{}, err
	}
	if box.Fragmentation().Valid() {
		return layout.Box{}, layout.ErrUnsupportedCapability
	}
	if err = ValidateBox(box); err != nil {
		return layout.Box{}, err
	}
	pending := make(map[layout.BoxSourceRef]int, len(d.inputs))
	for i, input := range d.inputs {
		pending[input.group] = i
	}
	err = layout.WalkBox(box, func(v layout.BoxVisit) error {
		p, err := nativePayload(v.Box)
		if err != nil || p == nil {
			return err
		}
		bad := &CompositionCoverageError{Input: -1, Path: v.Occurrence.Path()}
		if p.fragment == nil || p.table != nil || p.header != nil || len(p.fragment.paragraphs) != 1 {
			return bad
		}
		para := p.fragment.paragraphs[0]
		ref := para.Group.SourceIdentity()
		i, ok := pending[ref]
		if !ok {
			return bad
		}
		input := d.inputs[i]
		if para.Owner.SourceIdentity() != input.owner || para.From != (layout.ParagraphPosition{}) || !para.Complete || para.To.Offset != input.end {
			return bad
		}
		// Fitting the owner can additionally emit its opening and closing edges.
		var opened, closed bool
		for _, claim := range p.claims {
			switch {
			case claim.source == ref && (claim.kind == claimParagraphRange || claim.kind == claimParagraphCompletion):
			case claim.source == input.owner && claim.kind == claimOpening:
				opened = true
			case claim.source == input.owner && claim.kind == claimClosing:
				closed = true
			default:
				return bad
			}
		}
		if opened != closed {
			return bad
		}
		delete(pending, ref)
		return nil
	})
	if err != nil {
		return layout.Box{}, err
	}
	for i, input := range d.inputs {
		if _, missing := pending[input.group]; missing {
			return layout.Box{}, &CompositionCoverageError{Input: i}
		}
	}
	return box, nil
}
