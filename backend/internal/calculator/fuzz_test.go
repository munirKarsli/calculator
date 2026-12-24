package calculator

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzEvaluate checks the Evaluate contract on arbitrary input:
//
//   - it never panics;
//   - every error is a *Error with a known code, a non-empty message, and a
//     valid 1-based position (0 only when not positional);
//   - every successful result is finite and never negative zero.
//
// The seed corpus runs as part of ordinary `go test`; the same invariants are
// also asserted by the deterministic error and result tables.
func FuzzEvaluate(f *testing.F) {
	seeds := []string{
		// Valid expressions.
		"", " ", "1", "1+2*3", "(5 + 3) * (10 - 2) / 4", "2 + 3 * (4 - 1) ^ 2",
		"2 * (3 + 4) ^ 2 - sqrt(16) / 2", "2^3^2", "-2^2", "(-2)^2", "2^-3",
		"-2^-2", "sqrt(16)^2", "200*10%", "50%%", "-50%", "5+50%", "0.1+0.2",
		"0^0", "(-2)^3", "sqrt(sqrt(16))", "--5", "2--3", "2+-3", "5.", ".5",
		" 1 + 2 ", "\t1\n+\r2\t", "1\u00a0+\u20032", "((((1))))", "-0",
		"0 * -1", "sqrt(-0)", "(-2)^1023", "10^308", "10^-308", "1/3",
		strings.Repeat("9", 308),
		strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100),
		// Runtime errors.
		"(-2)^0.5", "(-8)^(1/3)", "0^-1", "1/0", "1/-0", "sqrt(-1)", "10^309",
		"10^308*10", "10^308+10^308", "2^1024", strings.Repeat("9", 400),
		strings.Repeat("9", 309),
		// Lexical and syntax errors.
		"1.2.3", "3..2", ".", "1e3", "2(3)", "2sqrt(9)", "+5", "2++3", "5%2",
		"sqrt 9", "sqrt", "sqrt()", "sqrt(9", "()", "(", ")", "1+", "2 ^",
		"foo", "sin(1)", "1 foo", "2foo", "1@2", "2 × 3", "1 + π", "√9",
		"2 & 3", "1.2.", "..", "sqrt foo", "(1 foo)", "1 + '",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		got, err := Evaluate(input)

		if err != nil {
			var calcErr *Error
			if !errors.As(err, &calcErr) {
				t.Fatalf("Evaluate(%q) error type = %T (%v), want *Error", input, err, err)
			}
			if calcErr == nil {
				t.Fatalf("Evaluate(%q) error = (*Error)(nil)", input)
			}
			if calcErr.Code == "" || calcErr.Message == "" {
				t.Fatalf("Evaluate(%q) error = %+v, want non-empty Code and Message", input, calcErr)
			}
			switch calcErr.Code {
			case CodeInvalidExpression, CodeDivisionByZero, CodeDomainError, CodeNumericOverflow:
			default:
				t.Errorf("Evaluate(%q) Code = %q, want an exported Code* constant", input, calcErr.Code)
			}
			if calcErr.Position < 0 {
				t.Errorf("Evaluate(%q) Position = %d, want >= 0", input, calcErr.Position)
			}
			if maxPos := utf8.RuneCountInString(input) + 1; calcErr.Position > maxPos {
				t.Errorf("Evaluate(%q) Position = %d, want <= %d", input, calcErr.Position, maxPos)
			}
			wantText := calcErr.Message
			if calcErr.Position > 0 {
				wantText = fmt.Sprintf("%s at position %d", calcErr.Message, calcErr.Position)
			}
			if gotText := calcErr.Error(); gotText != wantText {
				t.Errorf("Evaluate(%q) Error() = %q, want %q", input, gotText, wantText)
			}
			if got != 0 {
				t.Errorf("Evaluate(%q) = %v alongside error, want 0", input, got)
			}
			return
		}

		if math.IsNaN(got) || math.IsInf(got, 0) {
			t.Fatalf("Evaluate(%q) = %v, want a finite result", input, got)
		}
		if got == 0 && math.Signbit(got) {
			t.Errorf("Evaluate(%q) = -0, want +0", input)
		}
	})
}
