package calculator

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

// errorCase is a table row for tests that expect an error with a specific
// code, message, and position.
type errorCase struct {
	name    string
	expr    string
	code    string
	message string
	pos     int
}

// assertError checks that err is a *Error with the expected fields and that
// Error() formats the position as documented.
func assertError(t *testing.T, err error, code, message string, pos int) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want *Error{%q, %q, %d}", code, message, pos)
	}
	var calcErr *Error
	if !errors.As(err, &calcErr) {
		t.Fatalf("error type = %T (%v), want *Error", err, err)
	}
	if calcErr.Code != code {
		t.Errorf("Code = %q, want %q", calcErr.Code, code)
	}
	if calcErr.Message != message {
		t.Errorf("Message = %q, want %q", calcErr.Message, message)
	}
	if calcErr.Position != pos {
		t.Errorf("Position = %d, want %d", calcErr.Position, pos)
	}

	wantText := message
	if pos > 0 {
		wantText = fmt.Sprintf("%s at position %d", message, pos)
	}
	if got := calcErr.Error(); got != wantText {
		t.Errorf("Error() = %q, want %q", got, wantText)
	}
}

// assertEvaluateError runs Evaluate and checks both the error and that no
// value is returned alongside it.
func assertEvaluateError(t *testing.T, expr, code, message string, pos int) {
	t.Helper()

	got, err := Evaluate(expr)
	assertError(t, err, code, message, pos)
	if got != 0 {
		t.Errorf("Evaluate(%q) value = %v, want 0 on error", expr, got)
	}
}

// runErrorCases runs a table of Evaluate error expectations.
func runErrorCases(t *testing.T, cases []errorCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertEvaluateError(t, tc.expr, tc.code, tc.message, tc.pos)
		})
	}
}

// parseForTest tokenizes and parses input, failing the test on any error.
func parseForTest(t *testing.T, input string) node {
	t.Helper()

	tokens, err := tokenize(input)
	if err != nil {
		t.Fatalf("tokenize(%q) error = %v", input, err)
	}
	ast, err := parse(tokens)
	if err != nil {
		t.Fatalf("parse(%q) error = %v", input, err)
	}
	return ast
}

// formatAST renders an AST as a fully parenthesized expression so tests can
// assert precedence and associativity without evaluating anything.
func formatAST(n node) string {
	switch n := n.(type) {
	case *numberNode:
		return fmt.Sprintf("%g", n.value)
	case *unaryNode:
		return "(-" + formatAST(n.operand) + ")"
	case *percentNode:
		return "percent(" + formatAST(n.operand) + ")"
	case *sqrtNode:
		return "sqrt(" + formatAST(n.operand) + ")"
	case *binaryNode:
		return "(" + formatAST(n.left) + " " + n.op.String() + " " + formatAST(n.right) + ")"
	default:
		return "<invalid>"
	}
}

// successCase is a table row for expressions that evaluate successfully. The
// optional name overrides the expression as the subtest name (useful for
// expressions that differ only in invisible whitespace).
type successCase struct {
	name string
	expr string
	want float64
}

// tolerance returns the allowed absolute difference for want. It is relative
// for normal magnitudes and tiny for values near zero, so a result that
// wrongly underflows to zero still fails.
func tolerance(want float64) float64 {
	if want == 0 {
		return 1e-12
	}
	return math.Max(1e-9*math.Abs(want), 1e-320)
}

// assertNear checks that got is finite and within tolerance of want.
func assertNear(t *testing.T, expr string, got, want float64) {
	t.Helper()

	if math.IsNaN(got) || math.IsInf(got, 0) {
		t.Fatalf("Evaluate(%q) = %v, want finite %v", expr, got, want)
	}
	if diff := math.Abs(got - want); diff > tolerance(want) {
		t.Errorf("Evaluate(%q) = %v, want %v (diff %g > tolerance %g)", expr, got, want, diff, tolerance(want))
	}
}

// runSuccessCases evaluates each expression and checks the result is finite,
// close to the expectation, and not negative zero.
func runSuccessCases(t *testing.T, cases []successCase) {
	t.Helper()
	for _, tc := range cases {
		name := tc.name
		if name == "" {
			name = tc.expr
		}
		t.Run(name, func(t *testing.T) {
			got, err := Evaluate(tc.expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v, want success", tc.expr, err)
			}
			if math.IsNaN(got) || math.IsInf(got, 0) {
				t.Fatalf("Evaluate(%q) = %v, want a finite float64", tc.expr, got)
			}
			assertNear(t, tc.expr, got, tc.want)
			if got == 0 && math.Signbit(got) {
				t.Errorf("Evaluate(%q) = -0, want +0", tc.expr)
			}
		})
	}
}
