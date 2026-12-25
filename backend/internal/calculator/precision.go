package calculator

import (
	"math"
	"math/big"
	"strings"
)

// exactIntegerLimit is the exclusive magnitude below which integer results are
// expected to be exact and are serialized as full integer digits. JavaScript
// switches to exponential notation at 1e21, so values at or above that magnitude
// keep the existing float64/scientific approximation behavior (for example
// 2^100, 10^308, and 10000000000000000 * 10000000000000000).
//
// Within this range, all integers with |n| <= 2^53 are exactly representable;
// some larger integers are too (for example 2^53+2). Integer arithmetic that
// would silently produce an inexact result returns CodeInexactResult instead.
const exactIntegerLimit = 1e21

const (
	inexactLiteralMessage = "Integer literal is not exactly representable in float64"
	inexactResultMessage  = "Exact integer result is not representable in float64"
)

// isIntegerValue reports whether value is a finite integer-valued float64.
func isIntegerValue(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && math.Trunc(value) == value
}

// isGuardedInteger reports whether value is an integer in the exact-integer
// range used by the precision guards.
func isGuardedInteger(value float64) bool {
	return math.Abs(value) < exactIntegerLimit && isIntegerValue(value)
}

// checkIntegerLiteralExact rejects integer-valued literals below the
// exact-integer limit whose exact integer value differs from the parsed float's
// exact integer value. The comparison uses big.Int rather than shortest-decimal
// formatting: "9007199254740993" parses as 9007199254740992 and is rejected,
// "9007199254740992" and "9007199254740994" are accepted, and a large exact
// literal whose shortest decimal form differs from its exact digits (for
// example 100000000000000016384) is still accepted. Literals at or above the
// limit keep the existing large-float approximation behavior, as do literals
// with a non-zero fractional part.
func checkIntegerLiteralExact(text string, value float64, pos int) error {
	if math.Abs(value) >= exactIntegerLimit || !isIntegerValue(value) {
		return nil
	}
	if !literalIsInteger(text) {
		return nil
	}
	literal, ok := new(big.Int).SetString(canonicalIntegerLiteral(text), 10)
	if !ok {
		// Unreachable for the scanner's digits-only grammar; fail closed.
		return newError(CodeInexactResult, inexactLiteralMessage, pos)
	}
	exact, _ := new(big.Float).SetPrec(200).SetFloat64(value).Int(nil)
	if literal.Cmp(exact) != 0 {
		return newError(CodeInexactResult, inexactLiteralMessage, pos)
	}
	return nil
}

// literalIsInteger reports whether the tokenizer's numeric text denotes an
// integer (fractional digits absent or all zero). The scanner admits only
// digits and at most one decimal point.
func literalIsInteger(text string) bool {
	dot := strings.IndexByte(text, '.')
	if dot < 0 {
		return true
	}
	for _, r := range text[dot+1:] {
		if r != '0' {
			return false
		}
	}
	return true
}

// canonicalIntegerLiteral returns the literal's integer part without leading
// zeros ("0005.00" -> "5", ".0" -> "0").
func canonicalIntegerLiteral(text string) string {
	if dot := strings.IndexByte(text, '.'); dot >= 0 {
		text = text[:dot]
	}
	text = strings.TrimLeft(text, "0")
	if text == "" {
		return "0"
	}
	return text
}

// twoSum returns the rounded sum and the exact rounding error: sum + err is
// exactly a + b for finite inputs.
func twoSum(a, b float64) (sum, err float64) {
	sum = a + b
	bVirtual := sum - a
	return sum, (a - (sum - bVirtual)) + (b - bVirtual)
}

// guardIntegerSum rejects an inexact integer addition/subtraction result below
// the exact-integer limit. For subtraction, callers pass -right.
func guardIntegerSum(left, right, result float64, pos int) error {
	if !isGuardedInteger(left) || !isGuardedInteger(right) || math.Abs(result) >= exactIntegerLimit {
		return nil
	}
	if _, errPart := twoSum(left, right); errPart != 0 {
		return newError(CodeInexactResult, inexactResultMessage, pos)
	}
	return nil
}

// guardIntegerProduct rejects an inexact integer product below the
// exact-integer limit. math.FMA computes the exact rounding error of the
// product in one rounding; for integer operands a non-zero error is an integer,
// so there is no underflow ambiguity.
func guardIntegerProduct(left, right, result float64, pos int) error {
	if !isGuardedInteger(left) || !isGuardedInteger(right) || math.Abs(result) >= exactIntegerLimit {
		return nil
	}
	if math.FMA(left, right, -result) != 0 {
		return newError(CodeInexactResult, inexactResultMessage, pos)
	}
	return nil
}

// guardIntegerQuotient rejects an integer-valued division result below the
// exact-integer limit that is not the exact quotient of the two integer
// operands. Non-integer quotients remain float64 approximations (for example
// 1/3 or 9007199254740992/3).
func guardIntegerQuotient(left, right, result float64, pos int) error {
	if !isGuardedInteger(left) || !isGuardedInteger(right) || !isGuardedInteger(result) {
		return nil
	}
	if math.FMA(result, right, -left) != 0 {
		return newError(CodeInexactResult, inexactResultMessage, pos)
	}
	return nil
}

// guardIntegerPercent rejects an integer-valued percent result below the
// exact-integer limit that is not exactly value/100. Non-integer percent
// results remain float64 approximations (for example 1% = 0.01).
func guardIntegerPercent(value, result float64, pos int) error {
	if !isGuardedInteger(value) || !isGuardedInteger(result) {
		return nil
	}
	if math.FMA(result, 100, -value) != 0 {
		return newError(CodeInexactResult, inexactResultMessage, pos)
	}
	return nil
}
