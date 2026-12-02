package dsl

import "strings"

// Parse parses complete physical lines into an exclusively owned flat document.
// It requires at least one equation; blank lines and # comments are allowed.
// The zero Options value selects DefaultLimits. It returns nil and *Error on
// any failure. Syntax recovery resumes at the next
// newline and reports at most one syntax diagnostic per line; a work limit stops
// immediately. Invalid UTF-8 is rejected, including inside comments.
//
// Frame-name spelling is checked with ValidFrameID, but frame existence,
// properties, units and numeric ranges require subsequent binding checks.
// Parse preserves spellings without floating-point conversion, CSS handling or
// solver access. Locations describe the supplied bytes, including any prior HTML
// repair. A successful parse does not establish a valid template arrangement.
func Parse(source string, options Options) (*Document, error) {
	limits, invalid := options.Limits.Normalize()
	if invalid != nil {
		return nil, invalid
	}
	if len(source) > limits.InputBytes {
		return nil, &Error{diagnostics: []Diagnostic{*limit(Span{Line: 1, Column: 1}, "InputBytes", limits.InputBytes)}}
	}
	b := budget{limits: limits}
	doc := &Document{}
	var diagnostics []Diagnostic
	// This function bounds the returned list without allocating an excess slot.
	report := func(d *Diagnostic) bool {
		if len(diagnostics) == limits.Diagnostics {
			if d.Kind != LimitDiagnostic {
				d = limit(d.Span, "Diagnostics", limits.Diagnostics)
			}
			diagnostics[len(diagnostics)-1] = *d
		} else {
			diagnostics = append(diagnostics, *d)
		}
		doc.Statements = nil
		return d.Kind == LimitDiagnostic
	}
	offset, line := 0, 1
	eof := Span{Line: 1, Column: 1}
	for offset < len(source) {
		end := offset
		for end < len(source) && source[end] != '\r' && source[end] != '\n' {
			if end-offset == limits.LineBytes {
				report(limit(Span{Start: end, End: end + 1, Line: line, Column: end - offset + 1}, "LineBytes", limits.LineBytes))
				return nil, &Error{diagnostics: diagnostics}
			}
			end++
		}
		p := lineParser{lexer: lexer{source: source[offset:end], base: offset, line: line, budget: &b}}
		statement, err := p.statement()
		if err != nil {
			if report(err) {
				return nil, &Error{diagnostics: diagnostics}
			}
		} else if statement != nil && len(diagnostics) == 0 {
			doc.Statements = append(doc.Statements, *statement)
		}
		eof = Span{Start: end, End: end, Line: line, Column: end - offset + 1}
		if end == len(source) {
			break
		}
		next := end + 1
		if source[end] == '\r' && next < len(source) && source[next] == '\n' {
			next++
		}
		newline := eof
		newline.End = next
		if d := b.token(newline); d != nil {
			report(d)
			return nil, &Error{diagnostics: diagnostics}
		}
		offset, line = next, line+1
		eof = Span{Start: offset, End: offset, Line: line, Column: 1}
	}
	if len(diagnostics) == 0 && len(doc.Statements) == 0 {
		report(syntax(eof, "at least one equation is required"))
	}
	if len(diagnostics) != 0 {
		return nil, &Error{diagnostics: diagnostics}
	}
	return doc, nil
}

type lineParser struct {
	lexer lexer
	look  token
	ready bool
	fatal *Diagnostic
}

func (p *lineParser) peek() token {
	if !p.ready {
		p.look = p.lexer.next()
		p.ready = true
		if p.look.issue != nil && p.look.issue.Kind == LimitDiagnostic {
			p.fatal = p.look.issue
		}
	}
	return p.look
}

func (p *lineParser) take() token {
	t := p.peek()
	p.ready = false
	return t
}

func (p *lineParser) problem(t token, message string) *Diagnostic {
	if p.fatal != nil {
		return p.fatal
	}
	if t.issue != nil {
		return t.issue
	}
	return syntax(t.span, message)
}

func cover(first, last Span) Span {
	first.End = last.End
	return first
}

func (p *lineParser) statement() (*Statement, *Diagnostic) {
	if p.peek().kind == tokEnd {
		return nil, nil
	}
	first, err := p.sum()
	if err != nil {
		return nil, err
	}
	statement := &Statement{Sums: []Sum{first}, Span: first.Span}
	if p.peek().kind != tokEqual {
		return nil, p.problem(p.peek(), "an equality is required")
	}
	for p.peek().kind == tokEqual {
		equal := p.peek()
		if d := p.lexer.budget.equation(equal.span); d != nil {
			return nil, d
		}
		p.take()
		next, err := p.sum()
		if err != nil {
			return nil, err
		}
		statement.Equals = append(statement.Equals, equal.span)
		statement.Sums = append(statement.Sums, next)
		statement.Span = cover(statement.Span, next.Span)
	}
	if p.peek().kind != tokEnd {
		return nil, p.problem(p.peek(), "unexpected token after an equality")
	}
	return statement, nil
}

func (p *lineParser) sum() (Sum, *Diagnostic) {
	first, err := p.term()
	if err != nil {
		return Sum{}, err
	}
	first.Operator = Add
	sum := Sum{Terms: []Term{first}, Span: first.Span}
	for p.peek().kind == tokPlus || p.peek().kind == tokMinus {
		op := p.take()
		next, err := p.term()
		if err != nil {
			return Sum{}, err
		}
		next.Operator = Add
		if op.kind == tokMinus {
			next.Operator = Subtract
		}
		next.OperatorSpan = op.span
		sum.Terms = append(sum.Terms, next)
		sum.Span = cover(sum.Span, next.Span)
	}
	return sum, nil
}

func (p *lineParser) term() (Term, *Diagnostic) {
	first := p.peek()
	switch first.kind {
	case tokName, tokPage:
		q, err := p.quantity()
		if err != nil {
			return Term{}, err
		}
		term := Term{Kind: QuantityTerm, Quantity: q, Span: q.Span}
		if p.peek().kind == tokStar {
			term.ScaleSpan = p.take().span
			number := p.peek()
			if number.kind != tokNumber {
				// Report the whole unwanted quantity, not merely its first name.
				if number.kind == tokName || number.kind == tokPage {
					other, err := p.quantity()
					if err != nil {
						return Term{}, err
					}
					number.span = other.Span
				}
				return Term{}, p.problem(number, "a quantity can only be scaled by a unitless numeric literal")
			}
			coefficient := literal(p.take())
			term.Coefficient = &coefficient
			term.Span = cover(term.Span, number.span)
		}
		return term, nil
	case tokNumber:
		p.take()
		if p.peek().kind == tokStar {
			star := p.take()
			q, err := p.quantity()
			if err != nil {
				return Term{}, err
			}
			coefficient := literal(first)
			return Term{Kind: QuantityTerm, Quantity: q, Coefficient: &coefficient, CoefficientFirst: true,
				ScaleSpan: star.span, Span: cover(first.span, q.Span)}, nil
		}
		if !spelledZero(first.text) {
			return Term{}, p.problem(first, "a standalone nonzero length requires a unit")
		}
		return Term{Kind: ZeroTerm, Literal: literal(first), Span: first.span}, nil
	case tokLength:
		p.take()
		return Term{Kind: LengthTerm, Literal: literal(first), Span: first.span}, nil
	default:
		return Term{}, p.problem(first, "expected a quantity, length or unitless zero")
	}
}

func (p *lineParser) quantity() (Quantity, *Diagnostic) {
	name := p.peek()
	if name.kind != tokName && name.kind != tokPage {
		return Quantity{}, p.problem(name, "expected a frame or page quantity")
	}
	if name.kind == tokName && !ValidFrameID(name.text) {
		return Quantity{}, p.problem(name, "a frame ID must be ASCII letters followed by optional digits")
	}
	p.take()
	dot := p.peek()
	if dot.kind != tokDot {
		if dot.kind == tokEnd {
			return Quantity{}, p.problem(name, "a quantity requires a dot and property")
		}
		return Quantity{}, p.problem(dot, "a quantity requires a dot and property")
	}
	p.take()
	property := p.peek()
	if property.kind != tokName {
		return Quantity{}, p.problem(property, "expected a property name")
	}
	p.take()
	return Quantity{Name: strings.Clone(name.text), Property: strings.Clone(property.text),
		NameSpan: name.span, DotSpan: dot.span, PropertySpan: property.span, Span: cover(name.span, property.span)}, nil
}

func literal(t token) Literal {
	value := Literal{Number: strings.Clone(t.text[:t.numberEnd]), Span: t.span, NumberSpan: t.span}
	value.NumberSpan.End = t.span.Start + t.numberEnd
	if t.numberEnd < len(t.text) {
		value.Unit = strings.Clone(t.text[t.numberEnd:])
		value.UnitSpan = t.span
		value.UnitSpan.Start += t.numberEnd
		value.UnitSpan.Column += t.numberEnd
	}
	return value
}
