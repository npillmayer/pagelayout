package dsl

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	// ErrSyntax identifies invalid tokens, malformed equations and empty input.
	ErrSyntax = errors.New("dsl: invalid syntax")
	// ErrLimit identifies exhausted parsing work, never geometric infeasibility.
	ErrLimit = errors.New("dsl: work limit exceeded")
	// ErrOptions identifies invalid limit configuration.
	ErrOptions = errors.New("dsl: invalid options")
)

// DiagnosticKind distinguishes malformed input, exhausted work and invalid
// configuration. These are parser categories, not HTML-loader diagnostic codes.
type DiagnosticKind string

const (
	// SyntaxDiagnostic identifies malformed or empty equation text.
	SyntaxDiagnostic DiagnosticKind = "syntax"
	// LimitDiagnostic identifies exhaustion of a configured parsing budget.
	LimitDiagnostic DiagnosticKind = "limit"
	// OptionsDiagnostic identifies invalid limit configuration.
	OptionsDiagnostic DiagnosticKind = "options"
)

// Diagnostic is a detached error value. Limit identifies a Limits field for
// limit/options failures; Maximum records that field's configured value.
// Span is relative to the supplied equation text, not an enclosing HTML file.
// Message is explanatory prose, not a machine-readable identifier.
type Diagnostic struct {
	Kind    DiagnosticKind
	Span    Span
	Message string
	Limit   string
	Maximum int
}

// Error formats the location, category and explanatory message.
func (d Diagnostic) Error() string {
	return fmt.Sprintf("dsl %d:%d [%s]: %s", d.Span.Line, d.Span.Column, d.Kind, d.Message)
}

// Unwrap identifies the error category for errors.Is.
func (d Diagnostic) Unwrap() error {
	switch d.Kind {
	case SyntaxDiagnostic:
		return ErrSyntax
	case LimitDiagnostic:
		return ErrLimit
	case OptionsDiagnostic:
		return ErrOptions
	}
	return nil
}

// Error contains source-ordered diagnostics and retains no source string.
// Parse returns it with a nil document on every failure, including recovery
// across otherwise valid lines.
type Error struct {
	diagnostics []Diagnostic
}

// Error joins the formatted diagnostics with newlines.
func (e *Error) Error() string {
	var text strings.Builder
	for i, d := range e.diagnostics {
		if i != 0 {
			text.WriteByte('\n')
		}
		text.WriteString(d.Error())
	}
	return text.String()
}

// Diagnostics returns an independent copy. If the diagnostic cap would be
// exceeded, its last slot becomes a limit diagnostic and parsing stops.
func (e *Error) Diagnostics() []Diagnostic { return slices.Clone(e.diagnostics) }

// Unwrap exposes detached diagnostic values to errors.Is and errors.As.
func (e *Error) Unwrap() []error {
	children := make([]error, len(e.diagnostics))
	for i, d := range e.diagnostics {
		children[i] = d
	}
	return children
}

func syntax(span Span, message string) *Diagnostic {
	return &Diagnostic{Kind: SyntaxDiagnostic, Span: span, Message: message}
}

func limit(span Span, name string, maximum int) *Diagnostic {
	return &Diagnostic{Kind: LimitDiagnostic, Span: span, Limit: name, Maximum: maximum,
		Message: fmt.Sprintf("%s exceeds the limit of %d", name, maximum)}
}
