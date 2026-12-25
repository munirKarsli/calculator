// Package calculator implements a pure, dependency-free arithmetic expression
// engine: tokenization, recursive-descent parsing into an AST, and float64
// evaluation.
//
// # Grammar
//
// Expressions follow this grammar, written from lowest to highest precedence:
//
//	expression := term (('+' | '-') term)*
//	term       := unary (('*' | '/') unary)*
//	unary      := '-' unary | power
//	power      := postfix ('^' unary)?
//	postfix    := primary ('%')*
//	primary    := NUMBER | '(' expression ')' | 'sqrt' '(' expression ')'
//
// Consequences:
//   - '*' and '/' are left-associative and bind tighter than '+' and '-'.
//   - '^' is right-associative: 2^3^2 is 2^(3^2) = 512.
//   - Unary minus binds looser than '^': -2^2 is -(2^2) = -4, and chaining is
//     allowed: --5 is 5.
//   - The exponent of '^' may be unary-negated: 2^-3 = 0.125, -2^-2 = -0.25.
//   - '%' is a postfix operator that divides its operand by 100. It binds
//     tighter than '^': 50% = 0.5, 50%% = 0.005, 50%^2 = 0.25, and
//     2^3% = 2^(0.03).
//   - 'sqrt' is the only function, is case-sensitive, and requires
//     parentheses: sqrt(9) = 3. Its argument is a full expression.
//
// There is no implicit multiplication, no unary plus, no scientific notation,
// no modulo operator, and no functions or constants other than sqrt.
//
// # Numbers and whitespace
//
// Numbers are plain decimal literals with an optional fraction: 42, 3.14, .5,
// and 5. are valid, while a second decimal point is an error. Scientific
// notation, hex literals, and thousands separators are not supported. Unicode
// whitespace is ignored anywhere in the input.
//
// # Semantics
//
// Arithmetic uses float64 and the standard math package: math.Pow for '^' and
// math.Sqrt for sqrt. 0^0 is 1. A negative base requires an integer-valued
// exponent ((-2)^3 = -8); a non-integer exponent such as (-2)^0.5 or (-8)^(1/3)
// is a domain error. Odd roots of negative numbers are real but are not
// supported here (math.Pow only accepts integer exponents for negative bases).
// Zero raised to a negative power is a division-by-zero error. Any divisor
// equal to zero, including -0, is a division-by-zero error.
//
// Evaluate never returns NaN, ±Inf, or negative zero. Non-finite outcomes are
// reported as numeric_overflow or domain_error, and -0 is normalized to +0.
//
// Evaluate returns the raw finite float64 (IEEE 754 arithmetic). Integer
// +, -, *, /, and postfix % are guarded for exactness below 1e21: an operation
// whose exact integer result is not representable (for example 2^53+1:
// 9007199254740992+1) returns CodeInexactResult instead of a silently rounded
// integer. Integer-valued literals below 1e21 must also parse exactly; for
// example 9007199254740993 is rejected while 9007199254740992 and
// 9007199254740994 are accepted. Integers with |n| <= 2^53 are exact; some
// larger integers are representable and accepted. Values at or above 1e21, and
// power/root/inexact division results, follow float64 approximation as before
// (2^100, 10^308).
//
// The HTTP API normalizes successful results with NormalizeResult before
// caching and responding: non-integers are rounded to 15 significant digits
// (0.1+0.2 → 0.30000000000000004 becomes 0.3), while exact integers below 1e21
// are preserved digit for digit.
//
// The decimal precision contract distinguishes exact results from
// approximations. Terminating decimal arithmetic, terminating division,
// perfect-square roots, and integer-valued roots/powers are tested as exact
// normalized decimal strings (0.1+0.2 = 0.3; 1/8 = 0.125; sqrt(0.25) = 0.5;
// sqrt(2)^2 = 2). Repeating division, irrational roots, and non-integer
// exponents are tested against high-precision big.Rat/big.Float references
// within a defined relative tolerance of 1e-14 (1e-14 absolute for a zero
// reference); rounding to 15 significant digits bounds the relative error by
// about 5e-15. Equivalent forms can differ by one unit in the final normalized
// digit (2^-0.5 = 0.707106781186547 while sqrt(0.5) = 0.707106781186548) and are
// checked within that tolerance rather than for string equality.
//
// # Errors
//
// Malformed input and arithmetic failures are reported as *Error values with a
// stable Code, a human-readable Message, and a 1-based rune Position (0 when
// the problem is not tied to a position, such as an empty expression). See the
// Code* constants. Callers can inspect errors with errors.As:
//
//	value, err := calculator.Evaluate("1 / 0")
//	var calcErr *calculator.Error
//	if errors.As(err, &calcErr) {
//		// calcErr.Code == calculator.CodeDivisionByZero
//		// calcErr.Position == 3
//	}
//
// Every client-input failure is a *Error; Evaluate does not return plain
// errors and never panics on malformed input.
//
// # Implementation
//
// The package keeps the pipeline stages separate:
//
//   - token.go: runes to tokens, with positions and lexical errors.
//   - ast.go: plain AST node types (number, unary, binary, percent, sqrt).
//   - parser.go: tokens to AST, enforcing precedence, associativity, and
//     syntax; it performs no arithmetic.
//   - eval.go: AST walk with float64 and domain/overflow checks.
//   - errors.go: the Error type and the stable Code* constants.
//   - calculator.go: Compile (tokenize -> parse), (*Compiled).Evaluate
//     (evaluate + normalize negative zero), and Evaluate, the convenience
//     wrapper equivalent to Compile followed by (*Compiled).Evaluate.
//
// Compile performs only lexical and syntax validation; expressions that are
// syntactically valid but mathematically invalid (such as "1 / 0") compile
// successfully and report their error from Evaluate. A Compiled is immutable
// and may be evaluated repeatedly and concurrently.
//
// The package imports only the standard library and has no HTTP, JSON, auth,
// or configuration concerns. Compile, Compiled.Evaluate, and Evaluate are pure
// and safe for concurrent use.
package calculator
