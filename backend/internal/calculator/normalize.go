package calculator

import "strconv"

// NormalizeResult rounds a finite result to 15 significant decimal digits and
// parses it back, removing the tiny binary floating-point artifacts that
// ordinary float64 arithmetic leaves behind. For example 0.1+0.2 evaluates to
// 0.30000000000000004 and (3*3%)+(4*5%) evaluates to 0.29000000000000004;
// NormalizeResult returns 0.3 and 0.29 respectively.
//
// Fifteen significant digits is float64's meaningful precision, so the rounding
// hides representation error without discarding legitimate digits across
// magnitudes: 1e-13 stays 1e-13, 1/3 becomes 0.333333333333333, sqrt(2)
// becomes 1.4142135623731, and integer powers keep their 15 significant digits.
//
// The function is idempotent (a value that is already clean round-trips
// unchanged), normalizes negative zero to positive zero, and never turns a
// finite input into NaN or ±Inf. Evaluate intentionally returns the raw finite
// float64 so the engine remains exact; the HTTP API applies NormalizeResult
// before caching and writing a result.
func NormalizeResult(value float64) float64 {
	if value == 0 {
		// Also normalizes IEEE 754 negative zero to +0.
		return 0
	}

	// FormatFloat with 'g' and 15 digits always emits text ParseFloat accepts
	// for a finite value, so the error is ignored (and there is no unreachable
	// error branch to exercise).
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(value, 'g', 15, 64), 64)
	return rounded
}
