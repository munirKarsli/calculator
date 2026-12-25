package calculator

import (
	"math"
	"strconv"
	"testing"
)

// parseFloat parses a decimal string as a float64 exactly the way the tokenizer
// does for numeric literals, so test inputs match engine arithmetic.
func parseFloat(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("ParseFloat(%q): %v", s, err)
	}
	return v
}

func TestNormalizeResult(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want float64
	}{
		{name: "binary sum noise", in: parseFloat(t, "0.1") + parseFloat(t, "0.2"), want: parseFloat(t, "0.3")},
		{name: "percent sum noise", in: (parseFloat(t, "3")*parseFloat(t, "3"))/100 + (parseFloat(t, "4")*parseFloat(t, "5"))/100, want: parseFloat(t, "0.29")},
		{name: "multiplication noise", in: parseFloat(t, "3") * parseFloat(t, "0.1"), want: parseFloat(t, "0.3")},
		{name: "square noise", in: parseFloat(t, "0.1") * parseFloat(t, "0.1"), want: parseFloat(t, "0.01")},
		{name: "repeating decimal", in: parseFloat(t, "1") / parseFloat(t, "3"), want: parseFloat(t, "0.333333333333333")},
		{name: "irrational sqrt", in: math.Sqrt(2), want: parseFloat(t, "1.4142135623731")},
		{name: "seventh", in: parseFloat(t, "1") / parseFloat(t, "7"), want: parseFloat(t, "0.142857142857143")},
		{name: "small magnitude preserved", in: parseFloat(t, "1e-13"), want: parseFloat(t, "1e-13")},
		{name: "tiny power preserved", in: math.Pow(parseFloat(t, "0.1"), 13), want: parseFloat(t, "1e-13")},
		{name: "integer power", in: math.Pow(2, 100), want: parseFloat(t, "1.26765060022823e30")},
		{name: "exact 2^53-1 preserved", in: parseFloat(t, "9007199254740991"), want: parseFloat(t, "9007199254740991")},
		{name: "exact 2^53 preserved", in: parseFloat(t, "9007199254740992"), want: parseFloat(t, "9007199254740992")},
		{name: "exact 2^53+2 preserved", in: parseFloat(t, "9007199254740994"), want: parseFloat(t, "9007199254740994")},
		{name: "exact 16-digit integer preserved", in: parseFloat(t, "1234567890123456"), want: parseFloat(t, "1234567890123456")},
		{name: "exact 1e20 preserved", in: parseFloat(t, "100000000000000000000"), want: parseFloat(t, "100000000000000000000")},
		{name: "exact value unchanged", in: parseFloat(t, "0.25"), want: parseFloat(t, "0.25")},
		{name: "percent subtraction", in: parseFloat(t, "200") - parseFloat(t, "10")/100, want: parseFloat(t, "199.9")},
		{name: "negative noise", in: -(parseFloat(t, "0.1") + parseFloat(t, "0.2")), want: parseFloat(t, "-0.3")},
		{name: "positive zero", in: 0, want: 0},
		{name: "negative zero", in: math.Copysign(0, -1), want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeResult(tt.in)
			if math.IsNaN(got) || math.IsInf(got, 0) {
				t.Fatalf("NormalizeResult(%v) = %v, want finite", tt.in, got)
			}
			if got != tt.want {
				t.Errorf("NormalizeResult(%v) = %v, want %v", tt.in, got, tt.want)
			}
			if again := NormalizeResult(got); again != got {
				t.Errorf("NormalizeResult is not idempotent: NormalizeResult(%v) = %v, want %v", got, again, got)
			}
		})
	}
}

func TestNormalizeResultZeroSignBit(t *testing.T) {
	got := NormalizeResult(math.Copysign(0, -1))
	if got != 0 {
		t.Errorf("NormalizeResult(-0) = %v, want 0", got)
	}
	if math.Signbit(got) {
		t.Errorf("NormalizeResult(-0) = %v has a negative zero sign bit", got)
	}
}
