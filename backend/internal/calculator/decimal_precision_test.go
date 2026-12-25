package calculator

import (
	"encoding/json"
	"math"
	"math/big"
	"testing"
)

// Defined precision contract for decimal, division, root, and exponent results.
//
// Exact decimals (terminating decimal arithmetic, terminating division,
// perfect-square roots, and integer-valued roots/powers) are asserted as exact
// normalized decimal strings. Non-terminating division, irrational roots, and
// non-integer exponentiation are normalized to 15 significant digits and must
// stay within a defined relative tolerance of 1e-14 of a high-precision
// reference (1e-14 absolute when the reference is zero). Rounding to 15
// significant digits alone bounds the relative error by 5e-15; the 1e-14 test
// tolerance leaves margin for the one-ulp float64 operation error (for example
// 2^-0.5 vs sqrt(0.5)) and for the reference conversion to float64.
const (
	decimalRelativeTolerance = 1e-14
	decimalAbsoluteTolerance = 1e-14
)

func mustRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("invalid rational %q", s)
	}
	return r
}

func ratReference(t *testing.T, r *big.Rat) float64 {
	t.Helper()
	v, _ := new(big.Float).SetPrec(256).SetRat(r).Float64()
	return v
}

func bigFloatReference(t *testing.T, s string) float64 {
	t.Helper()
	f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		t.Fatalf("ParseFloat(%q): %v", s, err)
	}
	v, _ := f.Float64()
	return v
}

func sqrtReference(t *testing.T, s string) float64 {
	t.Helper()
	x, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		t.Fatalf("ParseFloat(%q): %v", s, err)
	}
	v, _ := new(big.Float).SetPrec(256).Sqrt(x).Float64()
	return v
}

func bigIntReference(t *testing.T, base, exp int64) float64 {
	t.Helper()
	n := new(big.Int).Exp(big.NewInt(base), big.NewInt(exp), nil)
	v, _ := new(big.Float).SetPrec(512).SetInt(n).Float64()
	return v
}

// normalizedJSON evaluates expr and returns the JSON number string produced by
// the HTTP API's normalization path.
func normalizedJSON(t *testing.T, expr string) string {
	t.Helper()
	got, err := Evaluate(expr)
	if err != nil {
		t.Fatalf("Evaluate(%q) error = %v", expr, err)
	}
	body, err := json.Marshal(NormalizeResult(got))
	if err != nil {
		t.Fatalf("json.Marshal(NormalizeResult(%q)): %v", expr, err)
	}
	return string(body)
}

// assertWithinDefinedTolerance compares a normalized result with a reference.
// For non-zero references the allowed error is 1e-14 relative; for a zero
// reference it is 1e-14 absolute.
func assertWithinDefinedTolerance(t *testing.T, expr string, got, reference float64) {
	t.Helper()
	allowed := decimalAbsoluteTolerance
	kind := "absolute"
	if reference != 0 {
		allowed = decimalRelativeTolerance * math.Abs(reference)
		kind = "relative"
	}
	diff := math.Abs(got - reference)
	if math.IsNaN(diff) || diff > allowed {
		t.Errorf("%s = %.17g, reference %.17g: |diff| = %g exceeds defined %s tolerance %g", expr, got, reference, diff, kind, allowed)
	}
}

// TestExactDecimalArithmetic asserts exact normalized decimal strings for
// terminating decimal addition, subtraction, multiplication, and division, and
// also checks each result against its exact rational reference.
func TestExactDecimalArithmetic(t *testing.T) {
	cases := []struct {
		expr     string
		exactRat string
		want     string
	}{
		{"0.1+0.2", "3/10", "0.3"},
		{"0.1+0.7", "4/5", "0.8"},
		{"0.3+0.6", "9/10", "0.9"},
		{"0.1+0.2+0.3", "3/5", "0.6"},
		{"1.1+2.2", "33/10", "3.3"},
		{"1.005+2.005", "301/100", "3.01"},
		{"0.05+0.05", "1/10", "0.1"},
		{"0.1-0.3", "-1/5", "-0.2"},
		{"1.0-0.9", "1/10", "0.1"},
		{"0.1*0.2", "1/50", "0.02"},
		{"0.1*0.1", "1/100", "0.01"},
		{"1.1*1.1", "121/100", "1.21"},
		{"3*0.1", "3/10", "0.3"},
		{"0.1*0.2*0.3", "3/500", "0.006"},
		{"1.25/0.5", "5/2", "2.5"},
		{"1/8", "1/8", "0.125"},
		{"7/2", "7/2", "3.5"},
		{"1/100", "1/100", "0.01"},
		{"6/4", "3/2", "1.5"},
		{"3/8", "3/8", "0.375"},
		{"100/8", "25/2", "12.5"},
	}

	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			if got := normalizedJSON(t, tc.expr); got != tc.want {
				t.Errorf("normalized JSON = %s, want exact decimal %s", got, tc.want)
			}
			exact := mustRat(t, tc.exactRat)
			// The expected decimal string must denote the same exact value.
			if wantRat, ok := new(big.Rat).SetString(tc.want); !ok || wantRat.Cmp(exact) != 0 {
				t.Fatalf("test fixture mismatch: want %q does not equal exact rational %s", tc.want, tc.exactRat)
			}
			got, err := Evaluate(tc.expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v", tc.expr, err)
			}
			assertWithinDefinedTolerance(t, tc.expr, NormalizeResult(got), ratReference(t, exact))
		})
	}
}

// TestRepeatingDivisionTolerance asserts both the 15-significant-digit
// normalized output and the defined tolerance against exact rationals for
// non-terminating division.
func TestRepeatingDivisionTolerance(t *testing.T) {
	cases := []struct {
		expr     string
		exactRat string
		want     string
	}{
		{"1/3", "1/3", "0.333333333333333"},
		{"2/3", "2/3", "0.666666666666667"},
		{"1/7", "1/7", "0.142857142857143"},
		{"10/3", "10/3", "3.33333333333333"},
		{"1/6", "1/6", "0.166666666666667"},
		{"22/7", "22/7", "3.14285714285714"},
		{"1/9", "1/9", "0.111111111111111"},
		{"1/11", "1/11", "0.0909090909090909"},
		{"7/9", "7/9", "0.777777777777778"},
	}

	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			gotJSON := normalizedJSON(t, tc.expr)
			if gotJSON != tc.want {
				t.Errorf("normalized JSON = %s, want %s (15 significant digits)", gotJSON, tc.want)
			}
			got, err := Evaluate(tc.expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v", tc.expr, err)
			}
			assertWithinDefinedTolerance(t, tc.expr, NormalizeResult(got), ratReference(t, mustRat(t, tc.exactRat)))
		})
	}
}

// knownNormalized pins the user-facing normalized strings for representative
// approximations while the tolerance checks establish accuracy against
// independent high-precision references. Other cases only need tolerance.
var knownNormalized = map[string]string{
	"sqrt(2)":   "1.4142135623731",
	"sqrt(3)":   "1.73205080756888",
	"2^0.5":     "1.4142135623731",
	"10^0.5":    "3.16227766016838",
	"2^0.1":     "1.07177346253629",
	"10^0.1":    "1.25892541179417",
	"2^(1/3)":   "1.25992104989487",
	"2^100":     "1.26765060022823e+30",
	"10^308":    "1e+308",
	"2^-0.5":    "0.707106781186547",
	"2^1.5":     "2.82842712474619",
	"sqrt(0.5)": "0.707106781186548",
}

// TestRootAndExponentTolerance checks exact root/exponent results as decimal
// strings and checks irrational/non-integer cases against high-precision
// references within the defined tolerance.
func TestRootAndExponentTolerance(t *testing.T) {
	t.Run("exact roots and integer-valued exponents", func(t *testing.T) {
		exact := []struct{ expr, want string }{
			{"sqrt(0.25)", "0.5"},
			{"sqrt(16)", "4"},
			{"sqrt(2)^2", "2"},
			{"sqrt(2)*sqrt(2)", "2"},
			{"4^0.5", "2"},
			{"9^0.5", "3"},
			{"16^0.5", "4"},
			{"2^3", "8"},
			{"2^-3", "0.125"},
			{"2^0", "1"},
			{"1.5^2", "2.25"},
			{"0.5^2", "0.25"},
			{"(-2)^2", "4"},
			{"(-2)^3", "-8"},
		}
		for _, tc := range exact {
			t.Run(tc.expr, func(t *testing.T) {
				if got := normalizedJSON(t, tc.expr); got != tc.want {
					t.Errorf("normalized JSON = %s, want exact decimal %s", got, tc.want)
				}
				got, err := Evaluate(tc.expr)
				if err != nil {
					t.Fatalf("Evaluate(%q) error = %v", tc.expr, err)
				}
				assertWithinDefinedTolerance(t, tc.expr, NormalizeResult(got), ratReference(t, mustRat(t, tc.want)))
			})
		}
	})

	t.Run("irrational roots and non-integer exponents within tolerance", func(t *testing.T) {
		cases := []struct {
			expr      string
			reference float64
		}{
			{"sqrt(2)", sqrtReference(t, "2")},
			{"sqrt(3)", sqrtReference(t, "3")},
			{"sqrt(5)", sqrtReference(t, "5")},
			{"sqrt(10)", sqrtReference(t, "10")},
			{"sqrt(0.5)", sqrtReference(t, "0.5")},
			{"2^0.5", sqrtReference(t, "2")},
			{"3^0.5", sqrtReference(t, "3")},
			{"10^0.5", sqrtReference(t, "10")},
			{"2^(1/2)", sqrtReference(t, "2")},
			{"2^1.5", 2 * sqrtReference(t, "2")},
			{"2^-0.5", 1 / sqrtReference(t, "2")},
			{"3^2.5", 9 * sqrtReference(t, "3")},
			{"2^0.1", bigFloatReference(t, "1.071773462536293164213006325023342022906384604977556783482780668144245")},
			{"10^0.1", bigFloatReference(t, "1.258925411794167210423954106395800606093617409466931069107923019526648")},
			{"2^(1/3)", bigFloatReference(t, "1.259921049894873164767210607278228350570251464701507980081975112155300")},
			{"2^100", bigIntReference(t, 2, 100)},
			{"10^308", bigIntReference(t, 10, 308)},
		}
		for _, tc := range cases {
			t.Run(tc.expr, func(t *testing.T) {
				got, err := Evaluate(tc.expr)
				if err != nil {
					t.Fatalf("Evaluate(%q) error = %v", tc.expr, err)
				}
				if want, ok := knownNormalized[tc.expr]; ok {
					if jsonValue := normalizedJSON(t, tc.expr); jsonValue != want {
						t.Errorf("normalized JSON = %s, want %s", jsonValue, want)
					}
				}
				assertWithinDefinedTolerance(t, tc.expr, NormalizeResult(got), tc.reference)
			})
		}
	})
}

// TestRootExponentConsistencyWithinTolerance checks equivalent forms within the
// defined tolerance. It deliberately does not require identical normalized
// strings: one-ulp differences can round to different 15th digits (for example
// 2^-0.5 ends in ...547 while sqrt(0.5) ends in ...548).
func TestRootExponentConsistencyWithinTolerance(t *testing.T) {
	pairs := [][2]string{
		{"sqrt(2)", "2^0.5"},
		{"sqrt(3)", "3^0.5"},
		{"sqrt(10)", "10^0.5"},
		{"sqrt(0.5)", "2^-0.5"},
		{"sqrt(0.5)", "0.5^0.5"},
		{"2^1.5", "2*sqrt(2)"},
		{"3^2.5", "9*sqrt(3)"},
		{"2^(1/2)", "sqrt(2)"},
		{"sqrt(2)^2", "2"},
		{"sqrt(2)*sqrt(2)", "2"},
		{"1/3*3", "1"},
		{"0.1+0.2", "0.3"},
	}
	for _, pair := range pairs {
		t.Run(pair[0]+" vs "+pair[1], func(t *testing.T) {
			a, err := Evaluate(pair[0])
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v", pair[0], err)
			}
			b, err := Evaluate(pair[1])
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v", pair[1], err)
			}
			na, nb := NormalizeResult(a), NormalizeResult(b)
			// Use the larger magnitude as the reference for relative tolerance.
			reference := nb
			if math.Abs(na) > math.Abs(reference) {
				reference = na
			}
			assertWithinDefinedTolerance(t, pair[0]+" vs "+pair[1], na, reference)
			assertWithinDefinedTolerance(t, pair[0]+" vs "+pair[1], nb, reference)
		})
	}
}
