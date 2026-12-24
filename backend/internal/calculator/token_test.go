package calculator

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
)

func TestTokenizeValid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []token
	}{
		{
			name:  "empty input is only EOF at position 1",
			input: "",
			want:  []token{{kind: tokenEOF, pos: 1}},
		},
		{
			name:  "spaces only end EOF after the last rune",
			input: "   ",
			want:  []token{{kind: tokenEOF, pos: 4}},
		},
		{
			name:  "tabs and newlines are whitespace",
			input: "\t\n ",
			want:  []token{{kind: tokenEOF, pos: 4}},
		},
		{
			name:  "unicode whitespace only",
			input: "\u00a0\u2003",
			want:  []token{{kind: tokenEOF, pos: 3}},
		},
		{
			name:  "integer",
			input: "42",
			want: []token{
				{kind: tokenNumber, text: "42", value: 42, pos: 1},
				{kind: tokenEOF, pos: 3},
			},
		},
		{
			name:  "decimal",
			input: "3.14",
			want: []token{
				{kind: tokenNumber, text: "3.14", value: 3.14, pos: 1},
				{kind: tokenEOF, pos: 5},
			},
		},
		{
			name:  "trailing decimal point",
			input: "5.",
			want: []token{
				{kind: tokenNumber, text: "5.", value: 5, pos: 1},
				{kind: tokenEOF, pos: 3},
			},
		},
		{
			name:  "leading decimal point",
			input: ".5",
			want: []token{
				{kind: tokenNumber, text: ".5", value: 0.5, pos: 1},
				{kind: tokenEOF, pos: 3},
			},
		},
		{
			name:  "each operator and percent",
			input: "1+2*3/4^5%-6",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 1},
				{kind: tokenPlus, text: "+", pos: 2},
				{kind: tokenNumber, text: "2", value: 2, pos: 3},
				{kind: tokenStar, text: "*", pos: 4},
				{kind: tokenNumber, text: "3", value: 3, pos: 5},
				{kind: tokenSlash, text: "/", pos: 6},
				{kind: tokenNumber, text: "4", value: 4, pos: 7},
				{kind: tokenCaret, text: "^", pos: 8},
				{kind: tokenNumber, text: "5", value: 5, pos: 9},
				{kind: tokenPercent, text: "%", pos: 10},
				{kind: tokenMinus, text: "-", pos: 11},
				{kind: tokenNumber, text: "6", value: 6, pos: 12},
				{kind: tokenEOF, pos: 13},
			},
		},
		{
			name:  "whitespace is skipped but counted in positions",
			input: " 1 + 2 ",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 2},
				{kind: tokenPlus, text: "+", pos: 4},
				{kind: tokenNumber, text: "2", value: 2, pos: 6},
				{kind: tokenEOF, pos: 8},
			},
		},
		{
			name:  "parentheses",
			input: "(1)",
			want: []token{
				{kind: tokenLParen, text: "(", pos: 1},
				{kind: tokenNumber, text: "1", value: 1, pos: 2},
				{kind: tokenRParen, text: ")", pos: 3},
				{kind: tokenEOF, pos: 4},
			},
		},
		{
			name:  "nested grouping tokens",
			input: "(1+2)*3",
			want: []token{
				{kind: tokenLParen, text: "(", pos: 1},
				{kind: tokenNumber, text: "1", value: 1, pos: 2},
				{kind: tokenPlus, text: "+", pos: 3},
				{kind: tokenNumber, text: "2", value: 2, pos: 4},
				{kind: tokenRParen, text: ")", pos: 5},
				{kind: tokenStar, text: "*", pos: 6},
				{kind: tokenNumber, text: "3", value: 3, pos: 7},
				{kind: tokenEOF, pos: 8},
			},
		},
		{
			name:  "sqrt is an identifier token",
			input: "sqrt(9)",
			want: []token{
				{kind: tokenIdent, text: "sqrt", pos: 1},
				{kind: tokenLParen, text: "(", pos: 5},
				{kind: tokenNumber, text: "9", value: 9, pos: 6},
				{kind: tokenRParen, text: ")", pos: 7},
				{kind: tokenEOF, pos: 8},
			},
		},
		{
			name:  "bare sqrt identifier",
			input: "sqrt",
			want: []token{
				{kind: tokenIdent, text: "sqrt", pos: 1},
				{kind: tokenEOF, pos: 5},
			},
		},
		{
			name:  "chained percent tokens",
			input: "50%%",
			want: []token{
				{kind: tokenNumber, text: "50", value: 50, pos: 1},
				{kind: tokenPercent, text: "%", pos: 3},
				{kind: tokenPercent, text: "%", pos: 4},
				{kind: tokenEOF, pos: 5},
			},
		},
		{
			name:  "identifier may contain digits",
			input: "sqrt2",
			want: []token{
				{kind: tokenIdent, text: "sqrt2", pos: 1},
				{kind: tokenEOF, pos: 6},
			},
		},
		{
			name:  "scientific-looking input splits into number and identifier",
			input: "1e3",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 1},
				{kind: tokenIdent, text: "e3", pos: 2},
				{kind: tokenEOF, pos: 4},
			},
		},
		{
			name:  "implicit multiplication splits into number, sqrt, parens",
			input: "2sqrt(9)",
			want: []token{
				{kind: tokenNumber, text: "2", value: 2, pos: 1},
				{kind: tokenIdent, text: "sqrt", pos: 2},
				{kind: tokenLParen, text: "(", pos: 6},
				{kind: tokenNumber, text: "9", value: 9, pos: 7},
				{kind: tokenRParen, text: ")", pos: 8},
				{kind: tokenEOF, pos: 9},
			},
		},
		{
			name:  "unicode identifier and rune positions",
			input: "π+1",
			want: []token{
				{kind: tokenIdent, text: "π", pos: 1},
				{kind: tokenPlus, text: "+", pos: 2},
				{kind: tokenNumber, text: "1", value: 1, pos: 3},
				{kind: tokenEOF, pos: 4},
			},
		},
		{
			name:  "EOF position counts runes, not bytes",
			input: "é",
			want: []token{
				{kind: tokenIdent, text: "é", pos: 1},
				{kind: tokenEOF, pos: 2},
			},
		},
		{
			name:  "multibyte identifier after operators",
			input: "1+é",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 1},
				{kind: tokenPlus, text: "+", pos: 2},
				{kind: tokenIdent, text: "é", pos: 3},
				{kind: tokenEOF, pos: 4},
			},
		},
		{
			name:  "unicode whitespace is skipped between tokens",
			input: "1\u00a0+\u20032",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 1},
				{kind: tokenPlus, text: "+", pos: 3},
				{kind: tokenNumber, text: "2", value: 2, pos: 5},
				{kind: tokenEOF, pos: 6},
			},
		},
		{
			name:  "underscore identifier",
			input: "_x1",
			want: []token{
				{kind: tokenIdent, text: "_x1", pos: 1},
				{kind: tokenEOF, pos: 4},
			},
		},
		{
			name:  "allowed decimal forms with spaces",
			input: "5. + .5",
			want: []token{
				{kind: tokenNumber, text: "5.", value: 5, pos: 1},
				{kind: tokenPlus, text: "+", pos: 4},
				{kind: tokenNumber, text: ".5", value: 0.5, pos: 6},
				{kind: tokenEOF, pos: 8},
			},
		},
		{
			name:  "percent after number",
			input: "1+2%",
			want: []token{
				{kind: tokenNumber, text: "1", value: 1, pos: 1},
				{kind: tokenPlus, text: "+", pos: 2},
				{kind: tokenNumber, text: "2", value: 2, pos: 3},
				{kind: tokenPercent, text: "%", pos: 4},
				{kind: tokenEOF, pos: 5},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tokenize(tt.input)
			if err != nil {
				t.Fatalf("tokenize(%q) error = %v", tt.input, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("tokenize(%q) =\n  %+v\nwant\n  %+v", tt.input, got, tt.want)
			}
		})
	}
}

func TestTokenizeNumberBoundaries(t *testing.T) {
	t.Run("308-digit literal stays finite", func(t *testing.T) {
		input := strings.Repeat("9", 308)
		tokens, err := tokenize(input)
		if err != nil {
			t.Fatalf("tokenize(308 nines) error = %v", err)
		}
		if len(tokens) != 2 || tokens[0].kind != tokenNumber {
			t.Fatalf("tokenize(308 nines) = %+v, want number followed by EOF", tokens)
		}
		if tokens[0].value != 1e308 {
			t.Errorf("tokenize(308 nines) value = %v, want 1e308", tokens[0].value)
		}
	})

	t.Run("309-digit literal overflows", func(t *testing.T) {
		tokens, err := tokenize(strings.Repeat("9", 309))
		if tokens != nil {
			t.Errorf("tokens = %v, want nil on error", tokens)
		}
		assertError(t, err, CodeNumericOverflow, "Number is out of range for float64", 1)
	})

	t.Run("tiny literal underflows to zero without error", func(t *testing.T) {
		// strconv.ParseFloat reports no ErrRange for underflow to zero, so the
		// literal is accepted as 0; only overflow is a numeric_overflow error.
		input := "0." + strings.Repeat("0", 400) + "1"
		tokens, err := tokenize(input)
		if err != nil {
			t.Fatalf("tokenize(tiny literal) error = %v", err)
		}
		if tokens[0].kind != tokenNumber || tokens[0].value != 0 {
			t.Errorf("tokenize(tiny literal)[0] = %+v, want number value 0", tokens[0])
		}
	})

	t.Run("fractional literal overflow at number start", func(t *testing.T) {
		input := strings.Repeat("9", 309) + ".5"
		tokens, err := tokenize(input)
		if tokens != nil {
			t.Errorf("tokens = %v, want nil on error", tokens)
		}
		assertError(t, err, CodeNumericOverflow, "Number is out of range for float64", 1)
	})

	t.Run("overflow position follows leading whitespace", func(t *testing.T) {
		input := "1 + " + strings.Repeat("9", 400)
		_, err := tokenize(input)
		assertError(t, err, CodeNumericOverflow, "Number is out of range for float64", 5)
	})
}

func TestTokenizeErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		message string
		pos     int
	}{
		{name: "at sign", input: "@", message: "Invalid character '@'", pos: 1},
		{name: "invalid character between numbers", input: "2 & 3", message: "Invalid character '&'", pos: 3},
		{name: "unicode multiplication sign", input: "2 × 3", message: "Invalid character '×'", pos: 3},
		{name: "unicode radical sign", input: "√9", message: "Invalid character '√'", pos: 1},
		{name: "comma thousands separator", input: "1,000", message: "Invalid character ','", pos: 2},
		{name: "equals sign", input: "1 = 2", message: "Invalid character '='", pos: 3},
		{name: "dollar sign", input: "1 + $", message: "Invalid character '$'", pos: 5},
		{name: "single quote is quoted with %q", input: "1 + '", message: `Invalid character '\''`, pos: 5},
		{name: "double quote is quoted with %q", input: `1 + "`, message: `Invalid character '"'`, pos: 5},
		{name: "control character is escaped", input: "\x01", message: `Invalid character '\x01'`, pos: 1},
		{name: "rune position after multibyte rune", input: "é + @", message: "Invalid character '@'", pos: 5},
		{name: "lone decimal point", input: ".", message: "Invalid number", pos: 1},
		{name: "spaced lone decimal point", input: " .", message: "Invalid number", pos: 2},
		{name: "decimal point after operator", input: "1+.", message: "Invalid number", pos: 3},
		{name: "decimal point before space", input: "1 + . ", message: "Invalid number", pos: 5},
		{name: "decimal point before identifier", input: ".x", message: "Invalid number", pos: 1},
		{name: "two decimal points", input: "1.2.3", message: "Invalid number: multiple decimal points", pos: 4},
		{name: "consecutive decimal points", input: "3..2", message: "Invalid number: multiple decimal points", pos: 3},
		{name: "only decimal points", input: "..", message: "Invalid number: multiple decimal points", pos: 2},
		{name: "trailing second decimal point", input: "1.2.", message: "Invalid number: multiple decimal points", pos: 4},
		{name: "leading dot with second dot", input: ".5.5", message: "Invalid number: multiple decimal points", pos: 3},
		{name: "second dot deep in expression", input: "1 + 2.3.4", message: "Invalid number: multiple decimal points", pos: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens, err := tokenize(tt.input)
			if tokens != nil {
				t.Errorf("tokens = %v, want nil on error", tokens)
			}
			assertError(t, err, CodeInvalidExpression, tt.message, tt.pos)
		})
	}
}

func TestTokenKindString(t *testing.T) {
	tests := []struct {
		kind tokenKind
		want string
	}{
		{tokenEOF, "eof"},
		{tokenNumber, "number"},
		{tokenIdent, "identifier"},
		{tokenPlus, "+"},
		{tokenMinus, "-"},
		{tokenStar, "*"},
		{tokenSlash, "/"},
		{tokenCaret, "^"},
		{tokenPercent, "%"},
		{tokenLParen, "("},
		{tokenRParen, ")"},
		{tokenKind(99), "tokenKind(99)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("tokenKind(%d).String() = %q, want %q", int(tt.kind), got, tt.want)
		}
	}
}

// TestTokenizeMaxFloat64Boundary pins the exact finite boundary for numeric
// literals. strconv.ParseFloat rounds to nearest-even: MaxFloat64 and values
// just below the halfway point to 2^1024 stay finite, while the halfway point
// itself is a tie that rounds to even (2^1024, infinite) and must be rejected as
// numeric_overflow rather than silently becoming +Inf.
func TestTokenizeMaxFloat64Boundary(t *testing.T) {
	// MaxFloat64 = (2^53 - 1) * 2^971; the next representable float64 is
	// 2^1024. Their rounding boundary is (2^54 - 1) * 2^970.
	maxExact := new(big.Int).Lsh(new(big.Int).SetUint64(1<<53-1), 971)
	boundary := new(big.Int).Lsh(new(big.Int).SetUint64(1<<54-1), 970)
	shortest := "17976931348623157" + strings.Repeat("0", 292) // shortest round-trip literal for MaxFloat64

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "exact MaxFloat64 integer literal", input: maxExact.String()},
		{name: "shortest round-trip literal", input: shortest},
		{name: "one below the rounding boundary", input: new(big.Int).Sub(boundary, big.NewInt(1)).String()},
		{name: "exact rounding boundary overflows", input: boundary.String(), wantErr: true},
		{name: "shortest literal plus one in its last digit overflows", input: "17976931348623159" + strings.Repeat("0", 292), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens, err := tokenize(tt.input)
			if tt.wantErr {
				if tokens != nil {
					t.Errorf("tokens = %v, want nil on error", tokens)
				}
				assertError(t, err, CodeNumericOverflow, "Number is out of range for float64", 1)
				return
			}
			if err != nil {
				t.Fatalf("tokenize error = %v, want success", err)
			}
			if len(tokens) != 2 || tokens[0].kind != tokenNumber {
				t.Fatalf("tokens = %+v, want number followed by EOF", tokens)
			}
			if tokens[0].value != math.MaxFloat64 {
				t.Errorf("value = %v, want math.MaxFloat64 (%v)", tokens[0].value, math.MaxFloat64)
			}
		})
	}

	t.Run("leading whitespace keeps the literal position", func(t *testing.T) {
		input := "  " + shortest
		tokens, err := tokenize(input)
		if err != nil {
			t.Fatalf("tokenize error = %v, want success", err)
		}
		if len(tokens) != 2 || tokens[0].value != math.MaxFloat64 || tokens[0].pos != 3 {
			t.Errorf("tokens = %+v, want number MaxFloat64 at position 3", tokens)
		}
	})
}
