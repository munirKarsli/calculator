package calculator

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode"
)

// tokenKind identifies the lexical category of a token.
type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenNumber
	tokenIdent
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
	tokenCaret
	tokenPercent
	tokenLParen
	tokenRParen
)

// String returns a readable name for the token kind. It is used in tests and
// debugging output.
func (k tokenKind) String() string {
	switch k {
	case tokenEOF:
		return "eof"
	case tokenNumber:
		return "number"
	case tokenIdent:
		return "identifier"
	case tokenPlus:
		return "+"
	case tokenMinus:
		return "-"
	case tokenStar:
		return "*"
	case tokenSlash:
		return "/"
	case tokenCaret:
		return "^"
	case tokenPercent:
		return "%"
	case tokenLParen:
		return "("
	case tokenRParen:
		return ")"
	default:
		return fmt.Sprintf("tokenKind(%d)", int(k))
	}
}

// token is a single lexical element.
//
// text is the exact source lexeme, used in error messages. value is populated
// for numbers only. pos is the 1-based rune position of the token's first
// rune; for tokenEOF it is the rune count of the input plus one.
type token struct {
	kind  tokenKind
	text  string
	value float64
	pos   int
}

// tokenize converts an expression into a token stream terminated by tokenEOF.
//
// Unicode whitespace is skipped. Identifiers are scanned generically (letters,
// digits, and underscores after the first character); the parser decides which
// identifiers are meaningful. Numbers are validated with strconv.ParseFloat,
// so a literal outside the finite float64 range is a numeric_overflow error.
// All errors returned by tokenize are *Error values.
func tokenize(input string) ([]token, error) {
	runes := []rune(input)
	tokens := make([]token, 0, len(runes)+1)

	for i := 0; i < len(runes); {
		r := runes[i]
		if unicode.IsSpace(r) {
			i++
			continue
		}

		pos := i + 1
		switch {
		case isASCIIDigit(r) || r == '.':
			tok, next, err := scanNumber(runes, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, tok)
			i = next
		case isIdentStart(r):
			start := i
			i++
			for i < len(runes) && isIdentPart(runes[i]) {
				i++
			}
			tokens = append(tokens, token{kind: tokenIdent, text: string(runes[start:i]), pos: pos})
		default:
			kind, ok := singleCharToken(r)
			if !ok {
				return nil, newError(CodeInvalidExpression, fmt.Sprintf("Invalid character %q", r), pos)
			}
			tokens = append(tokens, token{kind: kind, text: string(r), pos: pos})
			i++
		}
	}

	tokens = append(tokens, token{kind: tokenEOF, pos: len(runes) + 1})
	return tokens, nil
}

// isASCIIDigit reports whether r is an ASCII decimal digit. Only ASCII digits
// form numeric literals.
func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isIdentStart reports whether r can begin an identifier.
func isIdentStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_'
}

// isIdentPart reports whether r can continue an identifier.
func isIdentPart(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// singleCharToken maps a single-character operator or parenthesis to its token
// kind. It reports false for any other rune.
func singleCharToken(r rune) (tokenKind, bool) {
	switch r {
	case '+':
		return tokenPlus, true
	case '-':
		return tokenMinus, true
	case '*':
		return tokenStar, true
	case '/':
		return tokenSlash, true
	case '^':
		return tokenCaret, true
	case '%':
		return tokenPercent, true
	case '(':
		return tokenLParen, true
	case ')':
		return tokenRParen, true
	default:
		return 0, false
	}
}

// scanNumber scans a decimal number starting at start and returns the token
// plus the index of the first rune after the number.
//
// A number is a run of ASCII digits with at most one decimal point; the digits
// may be absent on one side of the point ("5." and ".5" are valid, "." is not).
// A second decimal point is reported at the position of that point. Values
// outside the finite float64 range are numeric_overflow at the number start.
func scanNumber(runes []rune, start int) (token, int, error) {
	i := start
	sawDot := false
	sawDigit := false

scan:
	for i < len(runes) {
		switch r := runes[i]; {
		case isASCIIDigit(r):
			sawDigit = true
			i++
		case r == '.':
			if sawDot {
				return token{}, 0, newError(CodeInvalidExpression, "Invalid number: multiple decimal points", i+1)
			}
			sawDot = true
			i++
		default:
			break scan
		}
	}

	if !sawDigit {
		return token{}, 0, newError(CodeInvalidExpression, "Invalid number", start+1)
	}

	text := string(runes[start:i])
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			return token{}, 0, newError(CodeNumericOverflow, "Number is out of range for float64", start+1)
		}
		// The scanner admits only digits and at most one dot, so a syntax
		// error should be unreachable. Report it as an invalid number anyway.
		return token{}, 0, newError(CodeInvalidExpression, "Invalid number", start+1)
	}
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return token{}, 0, newError(CodeNumericOverflow, "Number is out of range for float64", start+1)
	}
	if err := checkIntegerLiteralExact(text, value, start+1); err != nil {
		return token{}, 0, err
	}

	return token{kind: tokenNumber, text: text, value: value, pos: start + 1}, i, nil
}
