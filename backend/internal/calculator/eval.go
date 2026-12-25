package calculator

import "math"

// evaluate walks an expression AST and returns its finite float64 value or a
// *Error. Evaluation is eager and left to right; the first error encountered
// wins. All non-finite outcomes are mapped to domain_error (NaN) or
// numeric_overflow (±Inf) before being returned.
func evaluate(n node) (float64, error) {
	switch n := n.(type) {
	case *numberNode:
		// The tokenizer guarantees literal values are finite.
		return n.value, nil

	case *unaryNode:
		value, err := evaluate(n.operand)
		if err != nil {
			return 0, err
		}
		return finiteResult(-value, n.pos)

	case *percentNode:
		value, err := evaluate(n.operand)
		if err != nil {
			return 0, err
		}
		result, err := finiteResult(value/100, n.pos)
		if err != nil {
			return 0, err
		}
		if err := guardIntegerPercent(value, result, n.pos); err != nil {
			return 0, err
		}
		return result, nil

	case *sqrtNode:
		value, err := evaluate(n.operand)
		if err != nil {
			return 0, err
		}
		if value < 0 {
			return 0, newError(CodeDomainError, "Square root of a negative number", n.pos)
		}
		return finiteResult(math.Sqrt(value), n.pos)

	case *binaryNode:
		left, err := evaluate(n.left)
		if err != nil {
			return 0, err
		}
		right, err := evaluate(n.right)
		if err != nil {
			return 0, err
		}
		return evaluateBinary(n.op, left, right, n.pos)

	default:
		// Unreachable for trees built by parse; kept so evaluate never panics
		// on a foreign node implementation.
		return 0, newError(CodeInvalidExpression, "Invalid expression", 0)
	}
}

// evaluateBinary applies an infix operator to two finite operands. pos is the
// operator position reported on error.
func evaluateBinary(op binaryOp, left, right float64, pos int) (float64, error) {
	switch op {
	case opAdd:
		result, err := finiteResult(left+right, pos)
		if err != nil {
			return 0, err
		}
		if err := guardIntegerSum(left, right, result, pos); err != nil {
			return 0, err
		}
		return result, nil
	case opSub:
		result, err := finiteResult(left-right, pos)
		if err != nil {
			return 0, err
		}
		if err := guardIntegerSum(left, -right, result, pos); err != nil {
			return 0, err
		}
		return result, nil
	case opMul:
		result, err := finiteResult(left*right, pos)
		if err != nil {
			return 0, err
		}
		if err := guardIntegerProduct(left, right, result, pos); err != nil {
			return 0, err
		}
		return result, nil
	case opDiv:
		if right == 0 {
			return 0, newError(CodeDivisionByZero, "Division by zero", pos)
		}
		result, err := finiteResult(left/right, pos)
		if err != nil {
			return 0, err
		}
		if err := guardIntegerQuotient(left, right, result, pos); err != nil {
			return 0, err
		}
		return result, nil
	case opPow:
		return evaluatePower(left, right, pos)
	default:
		return 0, newError(CodeInvalidExpression, "Invalid expression", pos)
	}
}

// evaluatePower computes left^right with the language's real-number rules:
//
//   - Zero raised to a negative power is division by zero. This is checked
//     before math.Pow so 0^-1 and 0^-0.5 report division_by_zero rather than
//     overflowing to +Inf.
//   - A negative base requires an integer-valued exponent; (-2)^3 = -8 is
//     allowed, while (-2)^0.5 and (-8)^(1/3) are domain errors. Odd roots of
//     negative numbers are real but intentionally unsupported here because
//     math.Pow only accepts integer exponents for negative bases.
//   - 0^0 is 1, as defined by math.Pow and the language contract.
//   - Any remaining NaN or ±Inf from math.Pow is mapped by finiteResult.
func evaluatePower(base, exponent float64, pos int) (float64, error) {
	if base == 0 && exponent < 0 {
		return 0, newError(CodeDivisionByZero, "Division by zero: zero raised to a negative power", pos)
	}
	if base < 0 && exponent != math.Trunc(exponent) {
		return 0, newError(CodeDomainError, "Negative base requires an integer exponent", pos)
	}
	return finiteResult(math.Pow(base, exponent), pos)
}

// finiteResult converts a non-finite arithmetic result into a client error:
// NaN becomes a domain error and ±Inf a numeric overflow. Finite values,
// including negative zero, pass through unchanged. pos is the position of the
// operator that produced the value.
func finiteResult(value float64, pos int) (float64, error) {
	switch {
	case math.IsNaN(value):
		return 0, newError(CodeDomainError, "Result is not a real number", pos)
	case math.IsInf(value, 0):
		return 0, newError(CodeNumericOverflow, "Numeric overflow", pos)
	default:
		return value, nil
	}
}
