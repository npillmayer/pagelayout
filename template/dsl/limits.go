package dsl

import "fmt"

// Options controls one Parse call. The zero value selects DefaultLimits.
type Options struct {
	Limits Limits
}

// Limits bounds parsing work. Zero fields select defaults; negative fields are
// invalid. There is no unlimited sentinel. Counts are local to one Parse call.
type Limits struct {
	InputBytes  int // Entire source, including comments and line terminators.
	LineBytes   int // One physical line, excluding its terminator.
	Tokens      int // Scanned tokens and newlines; excludes comments, spaces and EOF.
	Equations   int // Equality separators reached by parsing, including failed lines.
	Diagnostics int // Maximum returned diagnostics, including a limit diagnostic.
}

// DefaultLimits returns an independent value containing the default work caps.
// They are adjustable work limits, not geometric or mathematical restrictions.
// Defaults are 64 KiB of input, 4 KiB per line, 8,192 tokens, 256 authored
// equalities and 32 diagnostics. Their numerical values are working hypotheses.
func DefaultLimits() Limits {
	return Limits{InputBytes: 64 * 1024, LineBytes: 4 * 1024, Tokens: 8192, Equations: 256, Diagnostics: 32}
}

// Normalize returns a copy with zero fields filled from DefaultLimits. A negative
// field returns zero Limits and *Error wrapping ErrOptions. It allocates no work
// counters and can validate configuration even when there is no source to parse.
func (l Limits) Normalize() (Limits, error) {
	defaults := DefaultLimits()
	for _, field := range []struct {
		name     string
		value    *int
		fallback int
	}{
		{"InputBytes", &l.InputBytes, defaults.InputBytes},
		{"LineBytes", &l.LineBytes, defaults.LineBytes},
		{"Tokens", &l.Tokens, defaults.Tokens},
		{"Equations", &l.Equations, defaults.Equations},
		{"Diagnostics", &l.Diagnostics, defaults.Diagnostics},
	} {
		if *field.value < 0 {
			return Limits{}, &Error{diagnostics: []Diagnostic{{Kind: OptionsDiagnostic, Span: Span{Line: 1, Column: 1},
				Limit: field.name, Maximum: *field.value, Message: fmt.Sprintf("%s must not be negative", field.name)}}}
		}
		if *field.value == 0 {
			*field.value = field.fallback
		}
	}
	return l, nil
}

type budget struct {
	limits            Limits
	tokens, equations int
}

func (b *budget) token(span Span) *Diagnostic {
	if b.tokens >= b.limits.Tokens {
		return limit(span, "Tokens", b.limits.Tokens)
	}
	b.tokens++
	return nil
}

func (b *budget) equation(span Span) *Diagnostic {
	if b.equations >= b.limits.Equations {
		return limit(span, "Equations", b.limits.Equations)
	}
	b.equations++
	return nil
}
