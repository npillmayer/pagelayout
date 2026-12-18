package content

import (
	"errors"
	"fmt"

	boxtext "github.com/npillmayer/css-box-layout/text"
)

// Preparation failures support errors.Is in addition to source diagnostics.
var (
	// ErrInvalidPreparation identifies an invalid input or mismatched preparation.
	ErrInvalidPreparation = errors.New("invalid preparation or source identity")
	// ErrPreparationProtocol indicates a violation of the backend contract.
	ErrPreparationProtocol = errors.New("preparer protocol violation")
	// ErrClosedSession indicates a nil, zero or closed preparation session.
	ErrClosedSession = errors.New("preparation session is closed")
	// ErrSessionBusy indicates reentrant use of an active session.
	ErrSessionBusy = errors.New("preparation session is in use")
)

// PreparationStage locates a failure in the neutral lifecycle or a backend.
type PreparationStage string

// Stages distinguish input validation, backend execution and lifecycle failures.
const (
	StageExtraction  PreparationStage = "extraction"
	StagePreflight   PreparationStage = "preflight"
	StagePreparation PreparationStage = "preparation"
	StageAccess      PreparationStage = "access"
	StageExecution   PreparationStage = "execution"
	StageMeasurement PreparationStage = "measurement"
	StageLayout      PreparationStage = "layout"
	StageFitting     PreparationStage = "fitting"
	StageRelease     PreparationStage = "release"
)

// PreparationError identifies the failed stage and wraps the original cause.
// For generated text, Generated names the paragraph and Source identifies its
// HTML host, if any. Range addresses UTF-8 bytes before whitespace processing
// in the original supplied string or the decoded HTML text node.
// Check HasRange before slicing. Failures
// before group construction or during session access can lack box identities.
//
// A backend may return a PreparationError with matching Group and Owner to
// report a more precise stage or source location.
type PreparationError struct {
	Generated    GeneratedOrigin
	Stage        PreparationStage
	Group, Owner Box
	Source       SourceRef
	Range        boxtext.TextRange
	HasRange     bool
	Err          error
}

// Error formats the preparation stage and original cause.
func (e *PreparationError) Error() string {
	where := e.Source.Name
	if e.Generated.Valid() {
		where = e.Generated.Name
	}
	if e.Source.Path != "" {
		where += ": " + e.Source.Path
	}
	if where != "" {
		where += ": "
	}
	return fmt.Sprintf("%scontent %s: %v", where, e.Stage, e.Err)
}

// Unwrap returns the original cause, including any joined cleanup failures.
func (e *PreparationError) Unwrap() error { return e.Err }

func extractionFailure(err error) *PreparationError {
	var e *extractionError
	if errors.As(err, &e) {
		return &PreparationError{Stage: StageExtraction, Group: e.Group, Owner: e.Owner,
			Source: e.Source, Generated: e.Generated, Range: e.Range, HasRange: e.HasRange, Err: err}
	}
	return &PreparationError{Stage: StageExtraction, Err: err}
}

func preparationFailure(stage PreparationStage, info GroupInfo, err error) *PreparationError {
	e := &PreparationError{Stage: stage, Group: info.Group, Owner: info.Owner, Source: info.Source, Generated: info.Generated, Err: err}
	var detail *PreparationError
	if errors.As(err, &detail) && detail.Group == info.Group && detail.Owner == info.Owner {
		if detail.Stage != "" && stage != StageRelease {
			e.Stage = detail.Stage
		}
		// Accept only a location in this group's source tree. Backend errors
		// without such a location fall back to the owner context.
		if r := info.Group.generatedSource(); r != nil {
			// A generated span can omit the host. Its bytes always address
			// this occurrence's supplied string, even when names repeat.
			if detail.Generated == r.Origin && (detail.Source == (SourceRef{}) || detail.Source == info.Source) &&
				detail.HasRange && validByteRange(r.Text, detail.Range.Start, detail.Range.End) {
				e.Range, e.HasRange = detail.Range, true
			}
			return e
		}
		s := info.Group.owner
		id := detail.Source.NodeID
		if id > 0 && uint64(id) < uint64(len(s.sources)) && s.sources[id].Tree == info.Group.tree && s.sources[id].Source == detail.Source {
			e.Source = detail.Source
			if text, ok := s.texts[boxtext.TextSourceID(id)]; detail.HasRange && ok && validByteRange(text.Text, detail.Range.Start, detail.Range.End) {
				e.Range, e.HasRange = detail.Range, true
			}
		}
	}
	return e
}
