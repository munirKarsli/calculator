package calculator

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"
)

// TestExactIntegerBoundary walks consecutive integers from 2^53. Every even
// delta is exactly representable and returned digit for digit; every odd delta
// is not representable and must return a defined inexact_result error instead
// of silently rounding.
func TestExactIntegerBoundary(t *testing.T) {
	const base = "9007199254740992" // 2^53
	baseInt := new(big.Int).Lsh(big.NewInt(1), 53)

	for delta := 0; delta <= 10; delta++ {
		expr := fmt.Sprintf("%s+%d", base, delta)
		t.Run(expr, func(t *testing.T) {
			got, err := Evaluate(expr)
			wantBig := new(big.Int).Add(baseInt, big.NewInt(int64(delta)))

			if delta%2 == 1 {
				var calcErr *Error
				if !errors.As(err, &calcErr) {
					t.Fatalf("Evaluate(%q) error = %v (value %v), want *Error %q", expr, err, got, CodeInexactResult)
				}
				if calcErr.Code != CodeInexactResult {
					t.Errorf("Code = %q, want %q", calcErr.Code, CodeInexactResult)
				}
				if calcErr.Message != inexactResultMessage {
					t.Errorf("Message = %q, want %q", calcErr.Message, inexactResultMessage)
				}
				if wantPos := len(base) + 1; calcErr.Position != wantPos {
					t.Errorf("Position = %d, want %d", calcErr.Position, wantPos)
				}
				if got != 0 {
					t.Errorf("value on error = %v, want 0", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v, want exact result %s", expr, err, wantBig.String())
			}
			body, marshalErr := json.Marshal(NormalizeResult(got))
			if marshalErr != nil {
				t.Fatalf("json.Marshal: %v", marshalErr)
			}
			if string(body) != wantBig.String() {
				t.Errorf("normalized JSON = %s, want exact integer %s", body, wantBig.String())
			}
		})
	}
}

// TestExactIntegerLiteralBoundary covers integer literals around 2^53 and the
// 1e21 scientific-approximation boundary, including integer-valued decimals.
func TestExactIntegerLiteralBoundary(t *testing.T) {
	exact := []struct{ expr, want string }{
		{"9007199254740991", "9007199254740991"},
		{"9007199254740992", "9007199254740992"},
		{"9007199254740994", "9007199254740994"},
		{"9007199254740996", "9007199254740996"},
		{"9007199254740992.000", "9007199254740992"},
		{"0009007199254740992", "9007199254740992"},
		{"1234567890123456", "1234567890123456"},
		{"10000000000000000", "10000000000000000"},
		{"100000000000000000000", "100000000000000000000"},
	}
	for _, tc := range exact {
		t.Run("exact "+tc.expr, func(t *testing.T) {
			got, err := Evaluate(tc.expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v", tc.expr, err)
			}
			body, marshalErr := json.Marshal(NormalizeResult(got))
			if marshalErr != nil {
				t.Fatalf("json.Marshal: %v", marshalErr)
			}
			if string(body) != tc.want {
				t.Errorf("normalized JSON = %s, want %s", body, tc.want)
			}
		})
	}

	inexact := []struct {
		expr string
		pos  int
	}{
		{"9007199254740993", 1},
		{"9007199254740995", 1},
		{"9007199254740993.0", 1},
		{"9007199254740993.", 1},
		{"10000000000000001", 1},
		{"1 + 9007199254740993", 5},
		{"(9007199254740993)", 2},
		{"100000000000000020000", 1},
	}
	for _, tc := range inexact {
		t.Run("literal "+tc.expr, func(t *testing.T) {
			assertEvaluateError(t, tc.expr, CodeInexactResult, inexactLiteralMessage, tc.pos)
		})
	}

	// A literal can be an exact integer even when its shortest round-trip decimal
	// is shorter: 100000000000000016384 is exactly the float value whose shortest
	// decimal is 100000000000000020000. Accept it based on exact integer equality.
	t.Run("exact large literal with different shortest decimal", func(t *testing.T) {
		expr := "100000000000000016384"
		got, err := Evaluate(expr)
		if err != nil {
			t.Fatalf("Evaluate(%q) error = %v, want exact literal accepted", expr, err)
		}
		if got != parseFloat(t, expr) {
			t.Errorf("Evaluate(%q) = %.0f, want %.0f", expr, got, parseFloat(t, expr))
		}
		if NormalizeResult(got) != got {
			t.Errorf("NormalizeResult(%q) = %.0f, want exact integer unchanged", expr, NormalizeResult(got))
		}
	})

	// Above the exact-integer limit, the pre-existing large-float behavior is
	// preserved: representable approximations (MaxFloat64, huge powers and
	// products) stay finite instead of becoming inexact_result errors.
	for _, expr := range []string{
		"17976931348623157" + strings.Repeat("0", 292),
		strings.Repeat("9", 308),
		"2^100",
		"10^308",
	} {
		if _, err := Evaluate(expr); err != nil {
			t.Errorf("Evaluate(%.24q...) error = %v, want large-float approximation success", expr, err)
		}
	}
}

// TestExactIntegerArithmetic covers exact integer +, -, *, /, and % below the
// exact-integer limit, and the corresponding inexact_result errors.
func TestExactIntegerArithmetic(t *testing.T) {
	exact := []struct{ expr, want string }{
		{"9007199254740991+1", "9007199254740992"},
		{"9007199254740992+0", "9007199254740992"},
		{"9007199254740992+2", "9007199254740994"},
		{"9007199254740992+4", "9007199254740996"},
		{"9007199254740992-1", "9007199254740991"},
		{"18014398509481984+4", "18014398509481988"},
		{"9007199254740992*2", "18014398509481984"},
		{"9007199254740992*3", "27021597764222976"},
		{"9007199254740992*0", "0"},
		{"10000000000000000+2", "10000000000000002"},
		{"9007199254740994/2", "4503599627370497"},
		{"100000000000000000000%", "1000000000000000000"},
	}
	for _, tc := range exact {
		t.Run(tc.expr, func(t *testing.T) {
			got, err := Evaluate(tc.expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v, want exact %s", tc.expr, err, tc.want)
			}
			body, marshalErr := json.Marshal(NormalizeResult(got))
			if marshalErr != nil {
				t.Fatalf("json.Marshal: %v", marshalErr)
			}
			if string(body) != tc.want {
				t.Errorf("normalized JSON = %s, want exact %s", body, tc.want)
			}
		})
	}

	inexact := []struct {
		expr string
		pos  int
	}{
		{"9007199254740992+1", 17},
		{"9007199254740992+3", 17},
		{"18014398509481984+2", 18},
		{"-9007199254740992-1", 18},
		{"9007199254740991*3", 17},
		{"9007199254740992*3+1", 19},
		{"10000000000000000+1", 18},
		{"2^53+1", 5},
		// Integer-valued division and percent results can round to an integer
		// without being exact near 1e20: both guards report inexact_result.
		{"100000000000000016384/3", 22},
		{"100000000000000016384%", 22},
	}
	for _, tc := range inexact {
		t.Run("inexact "+tc.expr, func(t *testing.T) {
			assertEvaluateError(t, tc.expr, CodeInexactResult, inexactResultMessage, tc.pos)
		})
	}

	// Non-integer division/percent and value-level approximations remain float64
	// approximations, including values at or above the exact-integer limit.
	for _, expr := range []string{
		"1/3",
		"9007199254740992/3",
		"10000000000000000 * 10000000000000000",
		"2^100+1",
	} {
		if _, err := Evaluate(expr); err != nil {
			t.Errorf("Evaluate(%q) error = %v, want approximation success", expr, err)
		}
	}
}

func TestExactIntegerArithmeticFromEvalMatchesNormalizedJSON(t *testing.T) {
	// A quick consistency check: raw Evaluate and NormalizeResult agree for
	// exact integer values, and 1e16*1e16 stays an approximation.
	for _, tc := range []struct {
		expr string
		raw  float64
	}{
		{"9007199254740992", 9007199254740992},
		{"9007199254740994", 9007199254740994},
		{"9007199254740992+2", 9007199254740994},
		{"9007199254740992*3", 27021597764222976},
	} {
		got, err := Evaluate(tc.expr)
		if err != nil {
			t.Fatalf("Evaluate(%q): %v", tc.expr, err)
		}
		if got != tc.raw {
			t.Errorf("Evaluate(%q) = %.0f, want %.0f", tc.expr, got, tc.raw)
		}
		if NormalizeResult(got) != tc.raw {
			t.Errorf("NormalizeResult(Evaluate(%q)) = %.0f, want %.0f", tc.expr, NormalizeResult(got), tc.raw)
		}
	}
}
