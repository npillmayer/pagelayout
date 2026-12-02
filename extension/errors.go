package extension

import (
	"errors"
	"fmt"

	"github.com/npillmayer/pagelayout/content"
)

var (
	// ErrInvalidContent indicates invalid, uncovered or foreign content.
	ErrInvalidContent = errors.New("invalid extension content")
	// ErrInvalidRequest indicates a missing context, unsupported policy or
	// dimensions that are negative or nonfinite.
	ErrInvalidRequest = errors.New("invalid extension fill request")
	// ErrClosedService indicates a nil, zero or closed LayoutService.
	ErrClosedService = errors.New("extension layout service is closed")
	// ErrServiceBusy indicates reentrant use of a LayoutService.
	ErrServiceBusy = errors.New("extension layout service is in use")
)

// Error identifies a failed operation and its source root when available.
// Err preserves the original cause, including preparation/backend errors,
// cancellation, fitting interruption and work limits. Use errors.Is/As.
type Error struct {
	Op   string
	Root content.Box
	Err  error
}

func (e *Error) Error() string { return fmt.Sprintf("extension %s: %v", e.Op, e.Err) }
func (e *Error) Unwrap() error { return e.Err }

func failure(op string, root content.Box, err error) error {
	return &Error{Op: op, Root: root, Err: err}
}
