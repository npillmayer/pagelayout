package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
)

// PreparedInput is an immutable prepared scope at the engine boundary.
// It carries no service or callback. Copy the value to preserve its exact
// checkpoint or the child sequence checked by [BindSequenceChild].
type PreparedInput struct {
	prepared PreparedSnapshot
	root     Box
	from     FitContinuation
	sequence *childSequence
}

// NewPreparedInput validates the root, preparation and checkpoint and copies
// the snapshot wrapper. With a zero checkpoint it always selects the original
// source, even if a separate input for that root carries a child sequence.
// It performs no backend work or source advancement.
func NewPreparedInput(p *PreparedSnapshot, root Box, from FitContinuation) (PreparedInput, error) {
	if _, err := p.Children(root, from); err != nil {
		return PreparedInput{}, err
	}
	return PreparedInput{prepared: *p, root: root, from: from}, nil
}

// Valid reports whether i holds a checked prepared scope.
func (i PreparedInput) Valid() bool { return i.prepared.ID().Valid() }

// A binding that stores only a root must preserve all the input's meaning.
func (i PreparedInput) unboundWhole() bool {
	return i.Valid() && i.from.isZero() && i.sequence == nil
}

// Prepared returns an independent handle to the immutable preparation.
func (i PreparedInput) Prepared() *PreparedSnapshot { p := i.prepared; return &p }

// Root identifies the source block or paragraph of the prepared scope.
// The same root can have several distinct sequence bindings and checkpoints.
// Pass the original input to [NewFitterForInput] to preserve them.
func (i PreparedInput) Root() Box { return i.root }

// Continuation returns the exact checkpoint, or zero for a whole block.
func (i PreparedInput) Continuation() FitContinuation { return i.from }

// ProducerExecutor is the engine-owned production hook. The application supplies
// an adapter with per-run bindings; no production engine imports the facade.
// A successful result is prepared before measurement, with resources retained by
// the adapter's explicitly configured execution owner.
type ProducerExecutor interface {
	ProduceContent(context.Context, layout.Capability) (PreparedInput, error)
}

// ErrIncompleteComposition identifies missing required content or unissued output.
var ErrIncompleteComposition = errors.New("formatter omitted or substituted required content")

// CompositionCoverageError reports a missing required input (Input >= 0), or
// unissued retained output (Input == -1, with its placement path).
type CompositionCoverageError struct {
	Input int
	Path  []int
}

// Error reports the input index and placement path.
func (e *CompositionCoverageError) Error() string {
	return fmt.Sprintf("%v: input %d at %v", ErrIncompleteComposition, e.Input, e.Path)
}

// Unwrap identifies the failure as [ErrIncompleteComposition].
func (e *CompositionCoverageError) Unwrap() error { return ErrIncompleteComposition }

// ValidateComposition checks that output places one complete issued trial for
// every required input, including empty inputs. Each entry holds alternative
// complete Boxes for one input. Optional issued Boxes may also appear. Native
// output must be placed intact; manual source-less geometry may wrap it. Merely
// copying an attachment does not establish an issued selection. Ordinary source
// overlap checks still apply, including lower-level assemblies and zero size.
func ValidateComposition(output layout.Box, required [][]layout.Box, optional []layout.Box) error {
	if err := ValidateBox(output); err != nil {
		return err
	}
	allowed := make(map[layout.Box]bool)
	for _, choices := range required {
		for _, box := range choices {
			allowed[box] = true
		}
	}
	for _, box := range optional {
		allowed[box] = true
	}
	var seen []layout.Box
	var visit func(layout.Box, []int, bool) error
	visit = func(box layout.Box, path []int, trusted bool) error {
		if allowed[box] {
			seen = append(seen, box)
			trusted = true
		}
		a, err := box.Attachment()
		if err != nil {
			return err
		}
		if !trusted && (a.Payload != nil || len(a.Allocations) > 0 || len(a.Paragraphs) > 0) {
			return &CompositionCoverageError{Input: -1, Path: append([]int(nil), path...)}
		}
		for i, child := range box.Children() {
			if err := visit(child.Box, append(append([]int(nil), path...), i), trusted); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(output, nil, false); err != nil {
		return err
	}
	// Match distinct placed occurrences, so duplicate required inputs cannot be
	// discharged by a single selected Box. Alternative sets may overlap.
	matched := make([]int, len(seen))
	for j := range matched {
		matched[j] = -1
	}
	var assign func(int, []bool) bool
	assign = func(input int, visited []bool) bool {
		for j, box := range seen {
			eligible := false
			for _, choice := range required[input] {
				eligible = eligible || choice == box
			}
			if !eligible || visited[j] {
				continue
			}
			visited[j] = true
			if matched[j] < 0 || assign(matched[j], visited) {
				matched[j] = input
				return true
			}
		}
		return false
	}
	for i := range required {
		if !assign(i, make([]bool, len(seen))) {
			return &CompositionCoverageError{Input: i}
		}
	}
	return nil
}
