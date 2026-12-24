package calculator

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestErrorCodeConstants(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "CodeInvalidExpression", got: CodeInvalidExpression, want: "invalid_expression"},
		{name: "CodeDivisionByZero", got: CodeDivisionByZero, want: "division_by_zero"},
		{name: "CodeDomainError", got: CodeDomainError, want: "domain_error"},
		{name: "CodeNumericOverflow", got: CodeNumericOverflow, want: "numeric_overflow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}

func TestErrorFormatting(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "not positional",
			err:  &Error{Code: CodeInvalidExpression, Message: "Expression is empty"},
			want: "Expression is empty",
		},
		{
			name: "position one",
			err:  &Error{Code: CodeInvalidExpression, Message: "Unexpected token ')'", Position: 1},
			want: "Unexpected token ')' at position 1",
		},
		{
			name: "multi digit position",
			err:  &Error{Code: CodeDivisionByZero, Message: "Division by zero", Position: 42},
			want: "Division by zero at position 42",
		},
		{
			name: "negative position is treated as not positional",
			err:  &Error{Code: CodeDomainError, Message: "Boom", Position: -3},
			want: "Boom",
		},
		{
			name: "nil receiver",
			err:  nil,
			want: "<nil>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorIsReturnedThroughErrorsAs(t *testing.T) {
	_, err := Evaluate("1 / 0")
	if err == nil {
		t.Fatal("Evaluate(\"1 / 0\") error = nil, want *Error")
	}
	wrapped := fmt.Errorf("calculate: %w", err)

	var calcErr *Error
	if !errors.As(wrapped, &calcErr) {
		t.Fatalf("errors.As(%v) = false, want *Error", wrapped)
	}
	if calcErr.Code != CodeDivisionByZero {
		t.Errorf("Code = %q, want %q", calcErr.Code, CodeDivisionByZero)
	}
}

func TestEvaluateEmptyExpression(t *testing.T) {
	runErrorCases(t, []errorCase{
		{name: "empty string", expr: "", code: CodeInvalidExpression, message: "Expression is empty", pos: 0},
		{name: "spaces", expr: "   ", code: CodeInvalidExpression, message: "Expression is empty", pos: 0},
		{name: "tabs and newlines", expr: "\t\n", code: CodeInvalidExpression, message: "Expression is empty", pos: 0},
		{name: "unicode whitespace", expr: "\u00a0\u2003", code: CodeInvalidExpression, message: "Expression is empty", pos: 0},
		{name: "near body-limit whitespace", expr: strings.Repeat(" ", 16000), code: CodeInvalidExpression, message: "Expression is empty", pos: 0},
	})
}

func TestEvaluateInvalidCharacters(t *testing.T) {
	tests := []errorCase{
		{name: "at sign", expr: "@", code: CodeInvalidExpression, message: "Invalid character '@'", pos: 1},
		{name: "at sign between numbers", expr: "1@2", code: CodeInvalidExpression, message: "Invalid character '@'", pos: 2},
		{name: "ampersand", expr: "2 & 3", code: CodeInvalidExpression, message: "Invalid character '&'", pos: 3},
		{name: "dollar sign", expr: "1 + $", code: CodeInvalidExpression, message: "Invalid character '$'", pos: 5},
		{name: "comma separator", expr: "1,000", code: CodeInvalidExpression, message: "Invalid character ','", pos: 2},
		{name: "equals sign", expr: "1 = 2", code: CodeInvalidExpression, message: "Invalid character '='", pos: 3},
		{name: "unicode multiplication sign", expr: "2 × 3", code: CodeInvalidExpression, message: "Invalid character '×'", pos: 3},
		{name: "unicode radical sign", expr: "√9", code: CodeInvalidExpression, message: "Invalid character '√'", pos: 1},
		{name: "rune position after multibyte rune", expr: "é + @", code: CodeInvalidExpression, message: "Invalid character '@'", pos: 5},
		{name: "single quote", expr: "1 + '", code: CodeInvalidExpression, message: `Invalid character '\''`, pos: 5},
		{name: "double quote", expr: `1 + "`, code: CodeInvalidExpression, message: `Invalid character '"'`, pos: 5},
		{name: "control character", expr: "1 + \x01", code: CodeInvalidExpression, message: `Invalid character '\x01'`, pos: 5},
		{name: "NUL byte", expr: "1\x002", code: CodeInvalidExpression, message: `Invalid character '\x00'`, pos: 2},
		{name: "invalid UTF-8 byte", expr: "1 \xff 1", code: CodeInvalidExpression, message: "Invalid character '\ufffd'", pos: 3},
		{name: "invalid UTF-8 byte alone", expr: "\xff", code: CodeInvalidExpression, message: "Invalid character '\ufffd'", pos: 1},
		{name: "non-ASCII digit is not a number", expr: "\uff11", code: CodeInvalidExpression, message: "Invalid character '\uff11'", pos: 1},
		{name: "later operator mix", expr: "1 + 2 & 3", code: CodeInvalidExpression, message: "Invalid character '&'", pos: 7},
	}
	runErrorCases(t, tests)
}

func TestEvaluateInvalidNumbers(t *testing.T) {
	const invalid = "Invalid number"
	const multiple = "Invalid number: multiple decimal points"
	runErrorCases(t, []errorCase{
		{name: "lone decimal point", expr: ".", code: CodeInvalidExpression, message: invalid, pos: 1},
		{name: "spaced lone decimal point", expr: " .", code: CodeInvalidExpression, message: invalid, pos: 2},
		{name: "decimal point after operator", expr: "1+.", code: CodeInvalidExpression, message: invalid, pos: 3},
		{name: "decimal point before space", expr: "1 + . ", code: CodeInvalidExpression, message: invalid, pos: 5},
		{name: "decimal point before identifier", expr: ".x", code: CodeInvalidExpression, message: invalid, pos: 1},
		{name: "two decimal points", expr: "1.2.3", code: CodeInvalidExpression, message: multiple, pos: 4},
		{name: "consecutive decimal points", expr: "3..2", code: CodeInvalidExpression, message: multiple, pos: 3},
		{name: "only decimal points", expr: "..", code: CodeInvalidExpression, message: multiple, pos: 2},
		{name: "trailing second decimal point", expr: "1.2.", code: CodeInvalidExpression, message: multiple, pos: 4},
		{name: "leading dot with second dot", expr: ".5.5", code: CodeInvalidExpression, message: multiple, pos: 3},
		{name: "double dot in expression", expr: "5..5", code: CodeInvalidExpression, message: multiple, pos: 3},
		{name: "second dot deep in expression", expr: "1 + 2.3.4", code: CodeInvalidExpression, message: multiple, pos: 8},
		{name: "second dot after operator", expr: "1+2.3.4", code: CodeInvalidExpression, message: multiple, pos: 6},
		{name: "multiple extra dots", expr: "1.2.3.4", code: CodeInvalidExpression, message: multiple, pos: 4},
	})
}

func TestEvaluateLiteralOverflow(t *testing.T) {
	const msg = "Number is out of range for float64"
	longLiteral := strings.Repeat("9", 400)

	t.Run("largest finite-length literal still succeeds", func(t *testing.T) {
		expr := strings.Repeat("9", 308)
		got, err := Evaluate(expr)
		if err != nil {
			t.Fatalf("Evaluate(308 nines) error = %v, want success", err)
		}
		assertNear(t, "308 nines", got, 1e308)
	})

	runErrorCases(t, []errorCase{
		{name: "huge integer literal", expr: longLiteral, code: CodeNumericOverflow, message: msg, pos: 1},
		{name: "309-digit literal", expr: strings.Repeat("9", 309), code: CodeNumericOverflow, message: msg, pos: 1},
		{name: "huge literal after operator", expr: "1+" + longLiteral, code: CodeNumericOverflow, message: msg, pos: 3},
		{name: "huge literal after operator and spaces", expr: "1 + " + longLiteral, code: CodeNumericOverflow, message: msg, pos: 5},
		{name: "huge literal inside parentheses", expr: "(" + longLiteral + ")", code: CodeNumericOverflow, message: msg, pos: 2},
		{name: "huge literal after spaces", expr: "  " + longLiteral, code: CodeNumericOverflow, message: msg, pos: 3},
		{name: "huge literal after unary minus", expr: "-" + longLiteral, code: CodeNumericOverflow, message: msg, pos: 2},
		{name: "huge fractional literal", expr: longLiteral + ".5", code: CodeNumericOverflow, message: msg, pos: 1},
		{name: "near body-limit literal", expr: strings.Repeat("9", 16000), code: CodeNumericOverflow, message: msg, pos: 1},
	})
}

func TestEvaluateSyntaxErrors(t *testing.T) {
	const (
		end        = "Unexpected end of expression"
		missing    = "Expected ')'"
		sqrtOpen   = "Expected '(' after 'sqrt'"
		unknownFoo = "Unknown function or identifier 'foo'"
		unknownSin = "Unknown function or identifier 'sin'"
	)
	tests := []errorCase{
		// Mismatched and missing parentheses.
		{name: "mismatched open parenthesis", expr: "(1 + 2", code: CodeInvalidExpression, message: missing, pos: 7},
		{name: "unclosed outer parenthesis", expr: "((1 + 2) * 3", code: CodeInvalidExpression, message: missing, pos: 13},
		{name: "unclosed nested parenthesis", expr: "((1)", code: CodeInvalidExpression, message: missing, pos: 5},
		{name: "extra closing parenthesis", expr: "1 + 2)", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 6},
		{name: "extra closing parenthesis after group", expr: "(1+2))", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 6},
		{name: "lone closing parenthesis", expr: ")", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 1},
		{name: "only opening parenthesis", expr: "(", code: CodeInvalidExpression, message: end, pos: 2},
		{name: "empty parentheses", expr: "()", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 2},
		{name: "number instead of close parenthesis", expr: "(1 2)", code: CodeInvalidExpression, message: missing, pos: 4},
		{name: "identifier instead of close parenthesis", expr: "(1 foo)", code: CodeInvalidExpression, message: missing, pos: 4},

		// Incomplete expressions.
		{name: "trailing plus", expr: "2 +", code: CodeInvalidExpression, message: end, pos: 4},
		{name: "trailing caret", expr: "2 ^", code: CodeInvalidExpression, message: end, pos: 4},
		{name: "lone minus", expr: "-", code: CodeInvalidExpression, message: end, pos: 2},
		{name: "trailing star", expr: "1*", code: CodeInvalidExpression, message: end, pos: 3},
		{name: "trailing slash", expr: "1/", code: CodeInvalidExpression, message: end, pos: 3},
		{name: "incomplete negative exponent", expr: "2^-", code: CodeInvalidExpression, message: end, pos: 4},
		{name: "sqrt with open paren only", expr: "sqrt(", code: CodeInvalidExpression, message: end, pos: 6},
		{name: "incomplete sqrt argument", expr: "sqrt(2+", code: CodeInvalidExpression, message: end, pos: 8},
		{name: "unclosed group after operator", expr: "1 + (2", code: CodeInvalidExpression, message: missing, pos: 7},

		// Invalid operator sequences.
		{name: "spaced add then multiply", expr: "2 + * 3", code: CodeInvalidExpression, message: "Unexpected token '*'", pos: 5},
		{name: "double multiply", expr: "2 ** 3", code: CodeInvalidExpression, message: "Unexpected token '*'", pos: 4},
		{name: "double power", expr: "2 ^ ^ 3", code: CodeInvalidExpression, message: "Unexpected token '^'", pos: 5},
		{name: "double plus", expr: "2++3", code: CodeInvalidExpression, message: "Unexpected token '+'", pos: 3},
		{name: "minus then plus", expr: "2-+3", code: CodeInvalidExpression, message: "Unexpected token '+'", pos: 3},
		{name: "operator chain at end", expr: "1+*", code: CodeInvalidExpression, message: "Unexpected token '*'", pos: 3},
		{name: "double star", expr: "1**2", code: CodeInvalidExpression, message: "Unexpected token '*'", pos: 3},
		{name: "double slash", expr: "1//2", code: CodeInvalidExpression, message: "Unexpected token '/'", pos: 3},
		{name: "double caret", expr: "1^^2", code: CodeInvalidExpression, message: "Unexpected token '^'", pos: 3},
		{name: "leading operator", expr: "* 2", code: CodeInvalidExpression, message: "Unexpected token '*'", pos: 1},
		{name: "leading percent", expr: "% 50", code: CodeInvalidExpression, message: "Unexpected token '%'", pos: 1},

		// Unary plus is not supported.
		{name: "unary plus", expr: "+5", code: CodeInvalidExpression, message: "Unexpected token '+'", pos: 1},
		{name: "unary plus in exponent", expr: "2^+3", code: CodeInvalidExpression, message: "Unexpected token '+'", pos: 3},

		// Implicit multiplication is not supported.
		{name: "implicit multiplication via parentheses", expr: "2(3)", code: CodeInvalidExpression, message: "Unexpected token '('", pos: 2},
		{name: "implicit multiplication via sqrt", expr: "2sqrt(9)", code: CodeInvalidExpression, message: "Unexpected token 'sqrt'", pos: 2},
		{name: "implicit multiplication after space", expr: "2 (3)", code: CodeInvalidExpression, message: "Unexpected token '('", pos: 3},
		{name: "implicit multiplication after group", expr: "(1)(2)", code: CodeInvalidExpression, message: "Unexpected token '('", pos: 4},
		{name: "implicit multiplication with decimal", expr: "2 .5", code: CodeInvalidExpression, message: "Unexpected token '.5'", pos: 3},
		{name: "implicit multiplication with identifier", expr: "2 pi", code: CodeInvalidExpression, message: "Unexpected token 'pi'", pos: 3},
		{name: "missing operator between numbers", expr: "1 2", code: CodeInvalidExpression, message: "Unexpected token '2'", pos: 3},

		// Scientific notation is not supported.
		{name: "scientific notation", expr: "1e3", code: CodeInvalidExpression, message: "Unexpected token 'e3'", pos: 2},
		{name: "scientific notation decimal", expr: "1.5e3", code: CodeInvalidExpression, message: "Unexpected token 'e3'", pos: 4},
		{name: "scientific notation integer", expr: "2e3", code: CodeInvalidExpression, message: "Unexpected token 'e3'", pos: 2},

		// Percent is not modulo.
		{name: "modulo unsupported tight", expr: "5%2", code: CodeInvalidExpression, message: "Unexpected token '2'", pos: 3},
		{name: "modulo unsupported spaced", expr: "5 % 2", code: CodeInvalidExpression, message: "Unexpected token '2'", pos: 5},

		// sqrt syntax.
		{name: "sqrt missing parentheses", expr: "sqrt 9", code: CodeInvalidExpression, message: sqrtOpen, pos: 6},
		{name: "sqrt bare", expr: "sqrt", code: CodeInvalidExpression, message: sqrtOpen, pos: 5},
		{name: "sqrt followed by operator", expr: "sqrt+1", code: CodeInvalidExpression, message: sqrtOpen, pos: 5},
		{name: "sqrt followed by identifier", expr: "sqrt foo", code: CodeInvalidExpression, message: sqrtOpen, pos: 6},
		{name: "sqrt empty argument", expr: "sqrt()", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 6},
		{name: "sqrt missing closing parenthesis", expr: "sqrt(9", code: CodeInvalidExpression, message: missing, pos: 7},
		{name: "sqrt extra closing parenthesis", expr: "sqrt(9))", code: CodeInvalidExpression, message: "Unexpected token ')'", pos: 8},
		{name: "sqrt argument trailing number", expr: "sqrt(9 8)", code: CodeInvalidExpression, message: missing, pos: 8},

		// Unknown identifiers and functions.
		{name: "unknown identifier", expr: "foo", code: CodeInvalidExpression, message: unknownFoo, pos: 1},
		{name: "unknown function", expr: "sin(1)", code: CodeInvalidExpression, message: unknownSin, pos: 1},
		{name: "uppercase sqrt", expr: "SQRT(9)", code: CodeInvalidExpression, message: "Unknown function or identifier 'SQRT'", pos: 1},
		{name: "sqrt prefix identifier", expr: "sqrtx(9)", code: CodeInvalidExpression, message: "Unknown function or identifier 'sqrtx'", pos: 1},
		{name: "sqrt with digit suffix", expr: "sqrt2", code: CodeInvalidExpression, message: "Unknown function or identifier 'sqrt2'", pos: 1},
		{name: "unicode identifier", expr: "1 + π", code: CodeInvalidExpression, message: "Unknown function or identifier 'π'", pos: 5},
		{name: "identifier after operator", expr: "1+foo", code: CodeInvalidExpression, message: unknownFoo, pos: 3},
		{name: "identifier in parentheses", expr: "(foo)", code: CodeInvalidExpression, message: unknownFoo, pos: 2},
		{name: "identifier in sqrt argument", expr: "sqrt(foo)", code: CodeInvalidExpression, message: unknownFoo, pos: 6},
		{name: "trailing identifier", expr: "2foo", code: CodeInvalidExpression, message: "Unexpected token 'foo'", pos: 2},
		{name: "trailing function call", expr: "2sin(1)", code: CodeInvalidExpression, message: "Unexpected token 'sin'", pos: 2},
		{name: "trailing identifier after expression", expr: "1 foo", code: CodeInvalidExpression, message: "Unexpected token 'foo'", pos: 3},
	}

	runErrorCases(t, tests)
}

// TestEvaluateErrorInvariants checks the public error contract across a mix of
// failure categories: every error is a *Error with one of the exported codes,
// a valid 1-based position, matching Error() formatting, and no value.
func TestEvaluateErrorInvariants(t *testing.T) {
	inputs := []string{
		"", "   ", ".", "1.2.3", "1@2", "2 × 3", "1e3", "2(3)", "2sqrt(9)", "+5",
		"2++3", "5%2", "1+", "2 ^", "(", ")", "()", "(1 + 2", "1 + 2)", "sqrt",
		"sqrt 9", "sqrt()", "sqrt(9", "foo", "sin(1)", "1 foo", "2foo", "1/0",
		"1/-0", "sqrt(-1)", "(-2)^0.5", "0^-1", "10^309", "10^308*10",
		strings.Repeat("9", 400), "1.2.3.4", "(1 foo)", "2 + * 3", "1+*2",
		"(1+)", "((1)", "1e3 + 2", "-", "2^-", "sqrt(-1)+1/0",
	}

	validCodes := map[string]bool{
		CodeInvalidExpression: true,
		CodeDivisionByZero:    true,
		CodeDomainError:       true,
		CodeNumericOverflow:   true,
	}

	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got, err := Evaluate(input)
			if err == nil {
				t.Fatalf("Evaluate(%q) error = nil, want *Error", input)
			}
			var calcErr *Error
			if !errors.As(err, &calcErr) {
				t.Fatalf("Evaluate(%q) error type = %T, want *Error", input, err)
			}
			if calcErr.Code == "" || calcErr.Message == "" {
				t.Errorf("Evaluate(%q) error = %+v, want non-empty Code and Message", input, calcErr)
			}
			if !validCodes[calcErr.Code] {
				t.Errorf("Evaluate(%q) Code = %q, want one of the exported Code* constants", input, calcErr.Code)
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
				t.Errorf("Evaluate(%q) = %v on error, want 0", input, got)
			}
		})
	}
}

// TestEvaluateNeverReturnsNonFinite exercises successful and failing
// near-boundary expressions and checks that no NaN, ±Inf, or negative zero
// ever leaves Evaluate.
func TestEvaluateNeverReturnsNonFinite(t *testing.T) {
	expressions := []string{
		"10^308", "2^1023", "sqrt(10^308)", "1/(10^-308)", "10^308*1.5",
		"10^-308", "0.1+0.2", "(-2)^1023", "50%%%", "1/3",
		"10^309", "10^308*10", "2^1024", "sqrt(-1)", "(-2)^0.5", "0^-1", "1/0",
	}
	for _, expr := range expressions {
		t.Run(expr, func(t *testing.T) {
			got, err := Evaluate(expr)
			if err != nil {
				var calcErr *Error
				if !errors.As(err, &calcErr) {
					t.Fatalf("Evaluate(%q) error type = %T, want *Error", expr, err)
				}
				return
			}
			if math.IsNaN(got) || math.IsInf(got, 0) {
				t.Errorf("Evaluate(%q) = %v, want finite result or error", expr, got)
			}
			if got == 0 && math.Signbit(got) {
				t.Errorf("Evaluate(%q) = -0, want +0", expr)
			}
		})
	}
}

// TestEvaluateDeepNesting exercises inputs near the 16 KiB HTTP body limit to
// confirm recursion depth and long token streams are handled without panicking
// or exhausting the stack.
func TestEvaluateDeepNesting(t *testing.T) {
	runSuccessCases(t, []successCase{
		{name: "8000 nested parentheses", expr: strings.Repeat("(", 8000) + "2 + 2" + strings.Repeat(")", 8000), want: 4},
		{name: "16000 unary minuses", expr: strings.Repeat("-", 16000) + "5", want: 5},
		{name: "1000 nested square roots", expr: strings.Repeat("sqrt(", 1000) + "1" + strings.Repeat(")", 1000), want: 1},
		{name: "8000 left-associative terms", expr: strings.Repeat("1 + ", 8000) + "1", want: 8001},
		{name: "long percent chain underflows to zero", expr: "1" + strings.Repeat("%", 400), want: 0},
	})
}

// TestContractExamples locks the assignment's documented examples end to end.
func TestContractExamples(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "(5 + 3) * (10 - 2) / 4", want: 16},
		{expr: "2 + 3 * (4 - 1) ^ 2", want: 29},
		{expr: "2 * (3 + 4) ^ 2 - sqrt(16) / 2", want: 96},
		{expr: "2^3^2", want: 512},
		{expr: "-2^2", want: -4},
		{expr: "(-2)^2", want: 4},
		{expr: "2^3", want: 8},
		{expr: "2^-3", want: 0.125},
		{expr: "-2^-2", want: -0.25},
		{expr: "sqrt(16)^2", want: 16},
		{expr: "200*10%", want: 20},
		{expr: "50%", want: 0.5},
		{expr: "5+50%", want: 5.5},
		{expr: "50%%", want: 0.005},
		{expr: "-50%", want: -0.5},
		{expr: "0^0", want: 1},
		{expr: "(-2)^3", want: -8},
		{expr: "0.1+0.2", want: 0.3},
	})
}

func ExampleEvaluate() {
	value, err := Evaluate("(5 + 3) * (10 - 2) / 4")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(value)
	// Output: 16
}

func ExampleEvaluate_error() {
	_, err := Evaluate("1 / 0")

	var calcErr *Error
	if errors.As(err, &calcErr) {
		fmt.Println(calcErr.Error())
		fmt.Printf("code=%s position=%d\n", calcErr.Code, calcErr.Position)
	}
	// Output:
	// Division by zero at position 3
	// code=division_by_zero position=3
}
