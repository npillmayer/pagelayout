package template

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

// ConstraintLoader creates a session for one template from borrowed source access
// and copied CSS preferences. BeginTemplate creates all frame boxes before the
// source-ordered hooks, permitting forward references. Returning nil, nil abstains:
// loading uses a declaration, if present, or fixed CSS geometry. A nonnil finished
// system conflicts with a declaration. Errors take precedence over returned values.
// Callbacks run sequentially within a load; shared loader state needs caller
// synchronization across loads. Do not retain input or source handles after loading.
type ConstraintLoader interface {
	BeginTemplate(ConstraintInput) (ConstraintSession, error)
}

// ConstraintSession contributes equations in frame source order, then finishes
// the system. Every callback must propagate construction/submission errors,
// including boxeq.Constraints.Err(). Any error stops subsequent callbacks;
// Finish is not cleanup. Finish returning nil, nil abstains from contributing.
type ConstraintSession interface {
	LoadFrame(FrameID) error
	Finish() (*ConstraintSystem, error)
}

// ConstraintSystem is borrowed from the loader only until loading returns.
// Each frame must have its own box in Solver; a non-nil system requests constraint
// resolution even when it contains only the boxes' alignment equations. Coordinates
// use CSS pixels and boxes denote border rectangles. Loading clones the solver
// and rebinds each box; subsequent caller mutation cannot change a catalog.
// No concurrent mutation may overlap loading; construction belongs in callbacks.
// A programmatic system supplies its own fixed-edge equations: the implicit CSS
// anchors used for HTML declarations are not added to a Go loader's contribution.
type ConstraintSystem struct {
	Solver *polyn.LinEqSolver
	Boxes  map[FrameID]*boxeq.Box
}

// constraintBase is an exclusively owned snapshot. Treat it as immutable: all
// additional equations go into a fresh clone. It retains neither loading views
// nor callbacks, and its solver does not retain the loader's variable resolver.
type constraintBase struct {
	solver *polyn.LinEqSolver
	boxes  map[FrameID]*boxeq.Box
	order  []FrameID
}

type compiledDeclaration struct {
	system *ConstraintSystem
	source sourceRef
}

// loadConstraints selects one contribution before snapshotting it. Programmatic
// callbacks run even with a declaration; abstention, conflict and error are
// distinct outcomes. The returned base excludes default-height completion.
func loadConstraints(loader ConstraintLoader, in ConstraintInput, declaration *compiledDeclaration) (*constraintBase, error) {
	system, err := collectConstraints(loader, in)
	if err != nil {
		return nil, err
	}
	if declaration != nil {
		if system != nil {
			return nil, constraintError(declaration.source, codeConstraintsSystem, "HTML and Go constraints both contribute to this template", nil)
		}
		system = declaration.system
	}
	if system == nil {
		return nil, missingConstraintSystem(in.data.geometry.frames)
	}
	ref := in.data.source.sources[in.data.definition.element]
	return snapshotConstraints(system, in.data.geometry.frames, ref)
}

// collectConstraints executes one session sequentially, without snapshotting or
// choosing a fallback. Errors dominate returned values and stop later callbacks.
func collectConstraints(loader ConstraintLoader, in ConstraintInput) (*ConstraintSystem, error) {
	ref := in.data.source.sources[in.data.definition.element]
	var system *ConstraintSystem
	if loader != nil {
		session, err := loader.BeginTemplate(in)
		if err != nil {
			return nil, constraintError(ref, codeConstraintsLoader, "cannot begin template constraints", err)
		}
		if session != nil {
			for _, f := range in.data.geometry.frames {
				if err := session.LoadFrame(FrameID(f.id)); err != nil {
					return nil, constraintError(f.source, codeConstraintsLoader, "cannot load frame constraints", err)
				}
			}
			system, err = session.Finish()
			if err != nil {
				return nil, constraintError(ref, codeConstraintsLoader, "cannot finish template constraints", err)
			}
		}
	}
	return system, nil
}

func missingConstraintSystem(frames []frameGeometry) error {
	var ds []diagnostic
	for _, f := range frames {
		if f.sizing.contentHeight {
			ds = append(ds, diagnostic{stage: stageConstraints, code: codeConstraintsMissing, source: f.source,
				message: "content-height sizing requires a constraint system"})
		}
	}
	if len(ds) != 0 {
		return orderedSourceError(ds)
	}
	return nil
}

func snapshotConstraints(system *ConstraintSystem, frames []frameGeometry, ref sourceRef) (*constraintBase, error) {
	solver, err := system.Solver.Clone()
	if err != nil {
		return nil, constraintError(ref, codeConstraintsSystem, "cannot snapshot constraint solver", err)
	}
	base := &constraintBase{solver: solver, boxes: make(map[FrameID]*boxeq.Box)}
	known := make(map[FrameID]bool, len(frames))
	seen := make(map[boxeq.Box]FrameID, len(frames))
	var ds []diagnostic
	for _, f := range frames {
		id := FrameID(f.id)
		known[id] = true
		box, present := system.Boxes[id]
		var rebound *boxeq.Box
		if !present {
			err = fmt.Errorf("missing box for frame %d", id)
		} else {
			// This fresh clone can only accept boxes owned by the returned
			// solver. Ancestor, sibling and unrelated handles fail Rebind.
			rebound, err = box.Rebind(solver)
		}
		if err == nil {
			if earlier, duplicate := seen[*rebound]; duplicate {
				err = fmt.Errorf("frames %d and %d share one box", earlier, id)
			} else {
				seen[*rebound] = id
			}
		}
		if err != nil {
			ds = append(ds, diagnostic{stage: stageConstraints, code: codeConstraintsSystem, source: f.source,
				message: "invalid frame constraint association", cause: err})
			continue
		}
		base.boxes[id] = rebound
		base.order = append(base.order, id)
	}
	for _, id := range slices.Sorted(maps.Keys(system.Boxes)) {
		if !known[id] {
			ds = append(ds, diagnostic{stage: stageConstraints, code: codeConstraintsSystem, source: ref,
				message: fmt.Sprintf("unexpected box association for frame %d", id)})
		}
	}
	if len(ds) != 0 {
		return nil, orderedSourceError(ds)
	}
	return base, nil
}

// clone returns mutable scratch with a new association map and box handles bound
// to the immediate solver clone. Concurrent calls may read an unchanged base;
// each returned system is used sequentially and may be discarded after failure.
func (base *constraintBase) clone(ctx context.Context) (*ConstraintSystem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	solver, err := base.solver.Clone()
	if err != nil {
		return nil, err
	}
	result := &ConstraintSystem{Solver: solver, Boxes: make(map[FrameID]*boxeq.Box, len(base.boxes))}
	for _, id := range base.order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		box, err := base.boxes[id].Rebind(solver)
		if err != nil {
			return nil, err
		}
		result.Boxes[id] = box
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func constraintError(source sourceRef, code diagnosticCode, message string, cause error) error {
	return newLoadError([]diagnostic{{stage: stageConstraints, code: code, source: source, message: message, cause: cause}})
}
