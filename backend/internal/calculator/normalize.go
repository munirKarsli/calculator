package calculator

import (
	"math"
	"strconv"
)

// NormalizeResult removes binary floating-point noise from a finite result.
// Non-integer values are rounded to 15 significant decimal digits (0.1+0.2 →
// 0.3, (3*3%)+(4*5%) → 0.29, 1/3 → 0.333333333333333). Exact integers with
// magnitude below 1e21 are returned unchanged so 16-digit and larger integer
// results (for example 9007199254740992, 9007199254740994, 1234567890123456)
// keep every digit; rounding those to 15 significant digits would corrupt them.
// Integer-valued results at or above 1e21 (2^100, 10^308) keep the existing
// 15-significant-digit scientific approximation.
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
	if math.Abs(value) < exactIntegerLimit && isIntegerValue(value) {
		return value
	}

	// FormatFloat with 'g' and 15 digits always emits text ParseFloat accepts
	// for a finite value, so the error is ignored (and there is no unreachable
	// error branch to exercise).
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(value, 'g', 15, 64), 64)
	return rounded
}
