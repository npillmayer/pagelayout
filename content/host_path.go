package content

import (
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// A hostPath is one verified edge of the residual tree. Paths share
// ordinary ancestors. The root has no parent and ordinal -1.
type hostPath struct {
	parent  *hostPath
	box     Box
	ordinal int
}

// hostPaths is scratch for a single preflight or binding operation.
// Keep it off the document and preparation. Only parents on requested
// paths need an index of their normalized children.
type hostPaths struct {
	document SourceID
	root     Box
	stage    PreparationStage
	resolved map[layout.NodeID]*hostPath
	slots    map[Box]map[layout.NodeID]hostSlot
}

type hostSlot struct {
	ordinal   int
	duplicate bool
}

func (d *Document) newHostPaths(stage PreparationStage) *hostPaths {
	return &hostPaths{document: d.SourceID(), root: d.Residual().Root, stage: stage}
}

// forSource qualifies a declaration before any preparation handles exist.
// The caller checks the final role (paragraphs, panel or panel child).
func (h *hostPaths) forSource(document SourceID, ref SourceRef) (*hostPath, error) {
	s := document.source
	if !document.Valid() || document != h.document {
		return nil, h.failure(Box{}, ref, -1, ErrInvalidPreparation, "invalid or foreign document")
	}
	if ref.NodeID == 0 || uint64(ref.NodeID) >= uint64(len(s.sources)) || s.sources[ref.NodeID].Source != ref {
		return nil, h.failure(Box{}, ref, -1, ErrInvalidPreparation, "invalid host source")
	}
	root := h.root.node()
	if root == nil {
		return nil, h.failure(Box{}, ref, -1, layout.ErrUnsupportedCapability, "missing residual root")
	}
	if ref.NodeID == root.NodeID {
		return nil, h.failure(h.root, ref, -1, layout.ErrUnsupportedCapability, "residual root cannot be a host")
	}
	if h.resolved == nil {
		h.resolved = map[layout.NodeID]*hostPath{root.NodeID: {box: h.root, ordinal: -1}}
		h.slots = make(map[Box]map[layout.NodeID]hostSlot)
	}

	// Follow the repaired source tree up to a known ancestor. Prove the
	// same edges in the opposite direction, without skipping inline splits
	// or substituting an anonymous block with the right source context.
	var pending []layout.NodeID
	id := ref.NodeID
	for h.resolved[id] == nil {
		if id == 0 || uint64(id) >= uint64(len(s.sources)) || len(pending) >= len(s.sources) {
			return nil, h.failure(Box{}, ref, -1, ErrInvalidPreparation, "invalid source ancestry")
		}
		src := &s.sources[id]
		if src.Source.NodeID != id {
			return nil, h.failure(Box{}, ref, -1, ErrInvalidPreparation, "inconsistent ancestor source")
		}
		if src.Classification != SourceResidual || src.Tree != h.root.tree || src.Channel != "main" || src.BranchRoot != root.NodeID {
			return nil, h.failure(Box{}, src.Source, -1, layout.ErrUnsupportedCapability, "expected a main-flow source")
		}
		pending = append(pending, id)
		id = src.Parent
	}
	path := h.resolved[id]
	for _, child := range slices.Backward(pending) {
		next, err := h.step(path, s.sources[child].Source)
		if err != nil {
			return nil, err
		}
		h.resolved[child] = next
		path = next
	}
	return path, nil
}

// forBox additionally requires the exact normalized occurrence supplied
// by the caller. Preparation identity and whole-input checks belong to
// the binding operation.
func (h *hostPaths) forBox(box Box) (*hostPath, error) {
	n := box.node()
	if n == nil || box.owner != h.document.source {
		return nil, h.failure(Box{}, SourceRef{}, -1, ErrInvalidPreparation, "invalid or foreign host box")
	}
	if n.NodeID == 0 {
		return nil, h.failure(box, SourceRef{}, -1, layout.ErrUnsupportedCapability, "expected an authored host")
	}
	if uint64(n.NodeID) >= uint64(len(box.owner.sources)) || box.owner.sources[n.NodeID].Source.NodeID != n.NodeID {
		return nil, h.failure(box, SourceRef{}, -1, ErrInvalidPreparation, "invalid box source")
	}
	ref := box.owner.sources[n.NodeID].Source
	path, err := h.forSource(h.document, ref)
	if err != nil {
		return nil, err
	}
	if path.box != box {
		return nil, h.failure(box, ref, path.ordinal, ErrInvalidPreparation, "host does not match normalized occurrence")
	}
	return path, nil
}

func (h *hostPaths) step(parent *hostPath, ref SourceRef) (*hostPath, error) {
	box := parent.box
	children := box.node().Children
	slots := h.slots[box]
	if slots == nil {
		slots = make(map[layout.NodeID]hostSlot)
		for i, n := range children {
			if n == nil || n.NodeID == 0 {
				continue
			}
			// Retain the first conflicting ordinal even for a third occurrence.
			if prev, seen := slots[n.NodeID]; !prev.duplicate {
				slots[n.NodeID] = hostSlot{ordinal: i, duplicate: seen}
			}
		}
		h.slots[box] = slots
	}
	slot, ok := slots[ref.NodeID]
	if !ok {
		return nil, h.failure(box, ref, -1, layout.ErrUnsupportedCapability, "missing direct normalized child")
	}
	if slot.duplicate {
		return nil, h.failure(box, ref, slot.ordinal, ErrInvalidPreparation, "ambiguous normalized child")
	}
	n := children[slot.ordinal]
	child := Box{box.owner, box.tree, n.BoxID}
	if child.node() != n {
		return nil, h.failure(box, ref, slot.ordinal, ErrInvalidPreparation, "unrecognized normalized child")
	}
	if !authoredBlockUnder(child, box) || !staticFlowBlock(n) {
		return nil, h.failure(box, ref, slot.ordinal, layout.ErrUnsupportedCapability, "expected a static authored block")
	}
	return &hostPath{parent: parent, box: child, ordinal: slot.ordinal}, nil
}

func staticFlowBlock(n *layout.LayoutNode) bool {
	return n.FC == layout.FCBlock && !n.Custom.Valid() &&
		(n.Style == nil || n.Style.Position == layout.PositionStatic && n.Style.Fixed == nil && n.Style.Table == nil)
}

// The ordinal is in the normalized parent, before any prefix is added.
// InteriorChildError instead counts inputs in a submitted interior.
func (h *hostPaths) failure(owner Box, ref SourceRef, ordinal int, cause error, message string) error {
	if ordinal >= 0 {
		message = fmt.Sprintf("%s at normalized slot %d", message, ordinal)
	}
	return &PreparationError{Stage: h.stage, Owner: owner, Source: ref, Err: fmt.Errorf("%w: %s", cause, message)}
}
