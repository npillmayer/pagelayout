package dsl

// Span identifies the half-open byte range [Start, End) in the supplied source,
// using zero-based offsets. Line and Column locate Start using one-based line
// and UTF-8-byte coordinates. CRLF counts as
// one newline. A zero Span means absent; an EOF span has Start == End and a
// positive Line and Column.
type Span struct {
	Start, End   int
	Line, Column int
}

// Document owns source-ordered statements and their nested slices. Callers may
// modify them; separate Parse calls never share mutable storage. Retained strings
// are copied spellings, not references into the complete input string.
// A Document describes syntax only; it contains no bound frame identities, CSS
// geometry or solved values. Keep the input separately to use its source spans.
type Document struct {
	Statements []Statement
}

// Statement is an equality chain. Adjacent Sums form equalities in source order.
// Equals contains the corresponding equals-sign spans, one fewer than Sums.
// Span excludes leading/trailing whitespace and comments.
type Statement struct {
	Sums   []Sum
	Equals []Span
	Span   Span
}

// Sum owns a nonempty ordered list of terms, without nested expressions.
type Sum struct {
	Terms []Term
	Span  Span
}

// Operator is the binary operation preceding a term. The first term uses Add
// with an absent OperatorSpan; it does not have a unary operator.
type Operator string

const (
	// Add adds a term, and is also used for the first term of a sum.
	Add Operator = "+"
	// Subtract subtracts a term from the preceding sum.
	Subtract Operator = "-"
)

// TermKind selects the populated payload in Term.
type TermKind string

const (
	// QuantityTerm selects Quantity and an optional literal Coefficient.
	QuantityTerm TermKind = "quantity"
	// LengthTerm selects a Literal with a unit suffix, not yet validated.
	LengthTerm TermKind = "length"
	// ZeroTerm selects a unitless Literal whose spelling denotes zero.
	ZeroTerm TermKind = "zero"
)

// Term is a literal length/zero or a possibly scaled quantity. QuantityTerm uses
// Quantity; LengthTerm and ZeroTerm use Literal. Coefficient is present only for
// scaled quantities and has no unit. CoefficientFirst records its authored side
// of the star. ScaleSpan is absent unless Coefficient is present.
//
// Span covers the complete term, including internal whitespace, but excludes
// its preceding binary operator. No numeric spelling is converted or simplified.
type Term struct {
	Operator         Operator
	OperatorSpan     Span
	Kind             TermKind
	Quantity         Quantity
	Literal          Literal
	Coefficient      *Literal
	CoefficientFirst bool
	ScaleSpan        Span
	Span             Span
}

// Quantity names a frame or the reserved @page namespace and a property.
// Properties retain their case and spelling for the caller's binding checks.
// Parse does not enforce the HTML loader's top/bottom/height frame allowlist.
// Name obeys [A-Za-z]+[0-9]* or is exactly @page. A frame named page is distinct
// from @page. DotSpan preserves the separator independently of surrounding space.
type Quantity struct {
	Name, Property                  string
	NameSpan, DotSpan, PropertySpan Span
	Span                            Span
}

// Literal retains an unsigned numeric spelling and its immediately adjacent
// unit suffix, if any. Signs inside exponents are part of Number. An absent unit
// has a zero UnitSpan. Number is never converted to floating point: the caller
// must check numeric range, coefficients and its unit allowlist.
type Literal struct {
	Number, Unit               string
	NumberSpan, UnitSpan, Span Span
}
