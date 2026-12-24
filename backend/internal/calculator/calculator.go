package calculator

// Compiled is a syntax-checked expression ready to evaluate. It is immutable
// after Compile, so a single Compiled may be evaluated repeatedly and
// concurrently.
type Compiled struct {
	root node
}

// Compile tokenizes and parses expression without evaluating it. It reports
// lexical and syntax errors as *Error (code invalid_expression, except
// numeric_overflow for a numeric literal outside float64), using the same
// positions as Evaluate.
//
// Expressions that are syntactically valid but mathematically invalid (for
// example "1 / 0", "sqrt(-4)", or "10 ^ 309") compile successfully; their
// errors are reported by Evaluate, not by Compile. Callers that want to reject
// malformed input before doing other work (such as a cache lookup) can Compile
// first and Evaluate the same Compiled afterwards, avoiding a second parse with
// identical results to Evaluate.
//
// Compile is a pure function and safe for concurrent use.
func Compile(expression string) (*Compiled, error) {
	tokens, err := tokenize(expression)
	if err != nil {
		return nil, err
	}

	ast, err := parse(tokens)
	if err != nil {
		return nil, err
	}

	return &Compiled{root: ast}, nil
}

// Evaluate evaluates the compiled expression.
//
// On success it returns a finite float64. Negative zero is normalized to +0,
// so callers never observe a signed zero from expressions such as "-0" or
// "0 * -1". Every failure on compiled input is a *Error (see Error and the
// Code* constants); Evaluate returns 0 alongside the error and never returns
// NaN or ±Inf. A nil *Compiled or one with no parsed expression reports
// invalid_expression instead of panicking.
//
// Evaluate does not mutate the receiver and is safe for concurrent use.
func (c *Compiled) Evaluate() (float64, error) {
	if c == nil || c.root == nil {
		return 0, newError(CodeInvalidExpression, "Invalid expression", 0)
	}

	result, err := evaluate(c.root)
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

// Evaluate tokenizes, parses, and evaluates an arithmetic expression.
//
// It is equivalent to Compile(expression) followed by (*Compiled).Evaluate() and
// preserves that contract exactly: on success it returns a finite float64 with
// negative zero normalized to +0; every failure on client input is a *Error
// (see Error and the Code* constants); Evaluate never returns NaN or ±Inf and
// never panics on malformed input.
//
// Evaluate is a pure function: it holds no state and is safe for concurrent
// use. Callers that need to validate syntax before other work (such as a cache
// lookup) should use Compile and Compiled.Evaluate directly.
func Evaluate(expression string) (float64, error) {
	compiled, err := Compile(expression)
	if err != nil {
		return 0, err
	}
	return compiled.Evaluate()
}
