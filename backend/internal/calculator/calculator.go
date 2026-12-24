package calculator

// Evaluate tokenizes, parses, and evaluates an arithmetic expression.
//
// On success it returns a finite float64. Negative zero is normalized to +0,
// so callers never observe a signed zero from expressions such as "-0" or
// "0 * -1". Every failure on client input is a *Error (see Error and the Code*
// constants); Evaluate never returns NaN or ±Inf and never panics on malformed
// input.
//
// Evaluate is a pure function: it holds no state and is safe for concurrent
// use.
func Evaluate(expression string) (float64, error) {
	tokens, err := tokenize(expression)
	if err != nil {
		return 0, err
	}

	ast, err := parse(tokens)
	if err != nil {
		return 0, err
	}

	result, err := evaluate(ast)
	if err != nil {
		return 0, err
	}

	if result == 0 {
		// Normalize IEEE 754 negative zero to +0 (the comparison is true for
		// -0, and assigning the untyped constant 0 yields positive zero).
		result = 0
	}
	return result, nil
}
