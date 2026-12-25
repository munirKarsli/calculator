package calculator

import "fmt"

// Error codes returned in Error.Code. They are stable identifiers intended for
// callers such as API handlers, which map them to transport-level responses.
const (
	// CodeInvalidExpression reports malformed input: an invalid character or
	// number, a syntax error, an unknown identifier, or an incomplete
	// expression.
	CodeInvalidExpression = "invalid_expression"
	// CodeDivisionByZero reports division by zero, including zero raised to a
	// negative power.
	CodeDivisionByZero = "division_by_zero"
	// CodeDomainError reports a mathematical operation outside the engine's
	// real-valued domain, such as the square root of a negative value, a
	// negative base with a non-integer exponent (odd roots of negative numbers
	// are not supported), or any other non-real result.
	CodeDomainError = "domain_error"
	// CodeNumericOverflow reports a numeric literal or an intermediate result
	// that cannot be represented as a finite float64.
	CodeNumericOverflow = "numeric_overflow"
	// CodeInexactResult reports an integer literal or integer arithmetic result
	// in the exact-integer range (|value| < 1e21) whose exact value cannot be
	// represented in float64, such as 9007199254740992 + 1 (2^53 + 1). The
	// engine returns an explicit error instead of a silently rounded integer.
	CodeInexactResult = "inexact_result"
)

// Error is a client-facing calculation error.
//
// Code is one of the Code* constants. Message is a human-readable description
// with no internal details. Position is the 1-based rune position in the input
// expression where the problem was detected, or 0 when the problem is not tied
// to a position (for example, an empty expression).
type Error struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Position int    `json:"position,omitempty"`
}

// Error implements the error interface. It returns Message, followed by
// " at position N" when Position is positive.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Position > 0 {
		return fmt.Sprintf("%s at position %d", e.Message, e.Position)
	}
	return e.Message
}

// newError builds a positional client error. position is a 1-based rune
// position, or 0 when the error is not tied to a position.
func newError(code, message string, position int) *Error {
	return &Error{Code: code, Message: message, Position: position}
}
