package dsl

import "unicode/utf8"

type tokenKind uint8

const (
	tokEnd tokenKind = iota
	tokName
	tokPage
	tokNumber
	tokLength
	tokDot
	tokEqual
	tokPlus
	tokMinus
	tokStar
	tokInvalid
)

type token struct {
	kind      tokenKind
	text      string
	span      Span
	numberEnd int // Byte length of the numeric part of a number/dimension.
	issue     *Diagnostic
}

// lexer scans one bounded physical line. Newlines are handled by Parse and
// charged to the same budget, even for blank, comment-only or recovered lines.
type lexer struct {
	source            string
	base, line, index int
	budget            *budget
}

func (l *lexer) span(start, end int) Span {
	return Span{Start: l.base + start, End: l.base + end, Line: l.line, Column: start + 1}
}

func letter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func digit(b byte) bool  { return b >= '0' && b <= '9' }

func (l *lexer) next() token {
	for l.index < len(l.source) {
		switch l.source[l.index] {
		case ' ', '\t':
			l.index++
		case '#':
			for l.index < len(l.source) {
				_, width := utf8.DecodeRuneInString(l.source[l.index:])
				if width == 1 && l.source[l.index] >= utf8.RuneSelf {
					start := l.index
					l.index++
					t := token{kind: tokInvalid, text: l.source[start:l.index], span: l.span(start, l.index)}
					if d := l.budget.token(t.span); d != nil {
						t.issue = d
					} else {
						t.issue = syntax(t.span, "invalid UTF-8 byte in comment")
					}
					return t
				}
				l.index += width
			}
		default:
			return l.scan()
		}
	}
	return token{kind: tokEnd, span: l.span(l.index, l.index)}
}

func (l *lexer) scan() token {
	start := l.index
	if d := l.budget.token(l.span(start, start+1)); d != nil {
		return token{kind: tokInvalid, span: d.Span, issue: d}
	}
	b := l.source[l.index]
	kind, numberEnd, message := tokInvalid, 0, "unsupported token"
	switch {
	case letter(b):
		for l.index < len(l.source) && (letter(l.source[l.index]) || digit(l.source[l.index])) {
			l.index++
		}
		kind = tokName
	case b == '@':
		l.index++
		for l.index < len(l.source) && (letter(l.source[l.index]) || digit(l.source[l.index])) {
			l.index++
		}
		if l.source[start:l.index] == "@page" {
			kind = tokPage
		} else {
			message = "the reserved namespace is @page"
		}
	case digit(b) || b == '.' && l.index+1 < len(l.source) && digit(l.source[l.index+1]):
		kind, numberEnd, message = l.number()
	default:
		_, width := utf8.DecodeRuneInString(l.source[l.index:])
		l.index += width
		switch b {
		case '.':
			kind = tokDot
		case '=':
			kind = tokEqual
		case '+':
			kind = tokPlus
		case '-':
			kind = tokMinus
		case '*':
			kind = tokStar
		default:
			if width == 1 && b >= utf8.RuneSelf {
				message = "invalid UTF-8 byte"
			}
		}
	}
	t := token{kind: kind, text: l.source[start:l.index], span: l.span(start, l.index), numberEnd: numberEnd}
	if kind == tokInvalid {
		t.issue = syntax(t.span, message)
	}
	return t
}

// number recognizes spelling only. In particular, 1em has a unit rather than
// a broken exponent, whereas 1e-2mm has an exponent followed by a unit.
func (l *lexer) number() (tokenKind, int, string) {
	start := l.index
	for l.index < len(l.source) && digit(l.source[l.index]) {
		l.index++
	}
	if l.index < len(l.source) && l.source[l.index] == '.' {
		l.index++
		if l.index == len(l.source) || !digit(l.source[l.index]) {
			return tokInvalid, 0, "a decimal point requires following digits"
		}
		for l.index < len(l.source) && digit(l.source[l.index]) {
			l.index++
		}
	}
	if l.index+1 < len(l.source) && (l.source[l.index] == 'e' || l.source[l.index] == 'E') &&
		(digit(l.source[l.index+1]) || l.source[l.index+1] == '+' || l.source[l.index+1] == '-') {
		l.index++
		if l.source[l.index] == '+' || l.source[l.index] == '-' {
			l.index++
		}
		if l.index == len(l.source) || !digit(l.source[l.index]) {
			return tokInvalid, 0, "an exponent requires digits"
		}
		for l.index < len(l.source) && digit(l.source[l.index]) {
			l.index++
		}
	}
	numberEnd := l.index - start
	for l.index < len(l.source) && letter(l.source[l.index]) {
		l.index++
	}
	if l.index < len(l.source) && l.source[l.index] == '%' {
		l.index++
		return tokInvalid, 0, "percentages are not absolute lengths"
	}
	if l.index-start > numberEnd {
		return tokLength, numberEnd, ""
	}
	return tokNumber, numberEnd, ""
}

// ValidFrameID reports whether name consists of one or more ASCII letters
// followed by optional digits. Empty strings are invalid. This checks an
// identifier's spelling, not its existence in a template.
func ValidFrameID(name string) bool {
	digits := false
	for i := 0; i < len(name); i++ {
		if digit(name[i]) {
			digits = true
		} else if !letter(name[i]) || digits {
			return false
		}
	}
	return len(name) != 0 && letter(name[0])
}

// A very small nonzero number is not a unitless zero, even when a floating-point
// conversion would underflow. The tokenizer has already checked its grammar.
func spelledZero(number string) bool {
	for i := 0; i < len(number) && number[i] != 'e' && number[i] != 'E'; i++ {
		if number[i] != '0' && number[i] != '.' {
			return false
		}
	}
	return true
}
