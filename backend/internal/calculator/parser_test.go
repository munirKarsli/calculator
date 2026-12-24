package calculator

import (
	"reflect"
	"testing"
)

// TestParseAST proves precedence, associativity, and grouping by rendering the
// parsed AST as a fully parenthesized string. It never evaluates an
// expression.
func TestParseAST(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want string
	}{
		{name: "addition", expr: "1+2", want: "(1 + 2)"},
		{name: "multiplication binds tighter than addition", expr: "1+2*3", want: "(1 + (2 * 3))"},
		{name: "parentheses override precedence", expr: "(1+2)*3", want: "((1 + 2) * 3)"},
		{name: "subtraction is left associative", expr: "10-3-2", want: "((10 - 3) - 2)"},
		{name: "division is left associative", expr: "8/4/2", want: "((8 / 4) / 2)"},
		{name: "mixed term operators are left associative", expr: "8/4*2", want: "((8 / 4) * 2)"},
		{name: "mixed term operators reverse", expr: "8/2*4", want: "((8 / 2) * 4)"},
		{name: "addition and subtraction are left associative", expr: "1-2+3", want: "((1 - 2) + 3)"},
		{name: "power is right associative", expr: "2^3^2", want: "(2 ^ (3 ^ 2))"},
		{name: "power is right associative reversed", expr: "2^2^3", want: "(2 ^ (2 ^ 3))"},
		{name: "explicit power grouping", expr: "2^(3^2)", want: "(2 ^ (3 ^ 2))"},
		{name: "left grouped power", expr: "(2^3)^2", want: "((2 ^ 3) ^ 2)"},
		{name: "unary minus binds looser than power", expr: "-2^2", want: "(-(2 ^ 2))"},
		{name: "explicit negative of power", expr: "-(2^2)", want: "(-(2 ^ 2))"},
		{name: "parenthesized negative base", expr: "(-2)^2", want: "((-2) ^ 2)"},
		{name: "negative exponent", expr: "2^-3", want: "(2 ^ (-3))"},
		{name: "unary minus with negative exponent", expr: "-2^-2", want: "(-(2 ^ (-2)))"},
		{name: "negative exponent over power", expr: "2^-3^2", want: "(2 ^ (-(3 ^ 2)))"},
		{name: "negative power exponent", expr: "2^-2^3", want: "(2 ^ (-(2 ^ 3)))"},
		{name: "double negative exponent", expr: "2^--3", want: "(2 ^ (-(-3)))"},
		{name: "chained unary minus", expr: "--5", want: "(-(-5))"},
		{name: "triple unary minus", expr: "---5", want: "(-(-(-5)))"},
		{name: "unary minus after subtraction", expr: "2--3", want: "(2 - (-3))"},
		{name: "unary minus after addition", expr: "2+-3", want: "(2 + (-3))"},
		{name: "unary minus in product", expr: "-2*3", want: "((-2) * 3)"},
		{name: "unary minus on right operand", expr: "2*-3", want: "(2 * (-3))"},
		{name: "unary minus around power in term", expr: "-2^2*3", want: "((-(2 ^ 2)) * 3)"},
		{name: "unary minus and negative power in term", expr: "2/-2^2", want: "(2 / (-(2 ^ 2)))"},
		{name: "unary minus on group", expr: "-(2+3)", want: "(-(2 + 3))"},
		{name: "postfix percent", expr: "50%", want: "percent(50)"},
		{name: "chained percent is left to right", expr: "50%%", want: "percent(percent(50))"},
		{name: "percent on parenthesized expression", expr: "(50)%", want: "percent(50)"},
		{name: "percent on group expression", expr: "(50 + 50)%", want: "percent((50 + 50))"},
		{name: "unary minus applies outside percent", expr: "-50%", want: "(-percent(50))"},
		{name: "percent applied to negative group", expr: "(-50)%", want: "percent((-50))"},
		{name: "percent binds tighter than power on the left", expr: "50%^2", want: "(percent(50) ^ 2)"},
		{name: "percent binds tighter than power on the right", expr: "2^3%", want: "(2 ^ percent(3))"},
		{name: "percent exponent", expr: "2^50%", want: "(2 ^ percent(50))"},
		{name: "percent of power result requires parentheses", expr: "(2^3)%", want: "percent((2 ^ 3))"},
		{name: "unary minus with power and percent", expr: "-2^2%", want: "(-(2 ^ percent(2)))"},
		{name: "sqrt call", expr: "sqrt(9)", want: "sqrt(9)"},
		{name: "sqrt of expression", expr: "sqrt(1+2)", want: "sqrt((1 + 2))"},
		{name: "sqrt raised to power", expr: "sqrt(16)^2", want: "(sqrt(16) ^ 2)"},
		{name: "unary minus on sqrt", expr: "-sqrt(4)", want: "(-sqrt(4))"},
		{name: "percent after sqrt", expr: "sqrt(16)%", want: "percent(sqrt(16))"},
		{name: "nested sqrt", expr: "sqrt(sqrt(16))", want: "sqrt(sqrt(16))"},
		{name: "sqrt of percent", expr: "sqrt(25%)", want: "sqrt(percent(25))"},
		{name: "sqrt with spaces", expr: "sqrt ( 9 )", want: "sqrt(9)"},
		{name: "combined precedence", expr: "2 * (3 + 4) ^ 2 - sqrt(16) / 2", want: "((2 * ((3 + 4) ^ 2)) - (sqrt(16) / 2))"},
		{name: "nested parentheses", expr: "((1+2)*(3+4))", want: "((1 + 2) * (3 + 4))"},
		{name: "transparent single parentheses", expr: "(1)", want: "1"},
		{name: "parentheses around piece", expr: "1 + (2)", want: "(1 + 2)"},
		{name: "redundant nested parentheses", expr: "((((1))))", want: "1"},
		{name: "whitespace ignored", expr: "  1  +  2 * 3 ", want: "(1 + (2 * 3))"},
		{name: "spaced operators", expr: "2 ^ 3 ^ 2", want: "(2 ^ (3 ^ 2))"},
		{name: "decimal forms", expr: "0.5 + 5. + .5", want: "((0.5 + 5) + 0.5)"},
		{name: "sqrt addition and percent", expr: "sqrt(9) + 50%", want: "(sqrt(9) + percent(50))"},
		{name: "sqrt of grouped expression", expr: "sqrt((3+1)*4)", want: "sqrt(((3 + 1) * 4))"},
		{name: "power of grouped sum", expr: "(2 + 3) ^ 2", want: "((2 + 3) ^ 2)"},
		{name: "standard arithmetic chain", expr: "1+2*3-4/2", want: "((1 + (2 * 3)) - (4 / 2))"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast := parseForTest(t, tt.expr)
			if got := formatAST(ast); got != tt.want {
				t.Errorf("parse(%q) AST = %s, want %s", tt.expr, got, tt.want)
			}
		})
	}
}

// TestBinaryOpString covers the operator symbols used for AST rendering and
// the fallback for an unknown operator value.
func TestBinaryOpString(t *testing.T) {
	tests := []struct {
		op   binaryOp
		want string
	}{
		{op: opAdd, want: "+"},
		{op: opSub, want: "-"},
		{op: opMul, want: "*"},
		{op: opDiv, want: "/"},
		{op: opPow, want: "^"},
		{op: binaryOp(99), want: "?"},
	}
	for _, tt := range tests {
		if got := tt.op.String(); got != tt.want {
			t.Errorf("binaryOp(%d).String() = %q, want %q", int(tt.op), got, tt.want)
		}
	}
}

// TestParseRecordsPositions checks the exact AST nodes and source positions
// that the evaluator later uses for runtime error reporting.
func TestParseRecordsPositions(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want node
	}{
		{
			name: "addition with multiplication",
			expr: "1+2*3",
			want: &binaryNode{
				op: opAdd, pos: 2,
				left: &numberNode{value: 1, pos: 1},
				right: &binaryNode{
					op: opMul, pos: 4,
					left:  &numberNode{value: 2, pos: 3},
					right: &numberNode{value: 3, pos: 5},
				},
			},
		},
		{
			name: "unary minus around power",
			expr: "-2^2",
			want: &unaryNode{
				pos: 1,
				operand: &binaryNode{
					op: opPow, pos: 3,
					left:  &numberNode{value: 2, pos: 2},
					right: &numberNode{value: 2, pos: 4},
				},
			},
		},
		{
			name: "chained subtraction",
			expr: "10-3-2",
			want: &binaryNode{
				op: opSub, pos: 5,
				left: &binaryNode{
					op: opSub, pos: 3,
					left:  &numberNode{value: 10, pos: 1},
					right: &numberNode{value: 3, pos: 4},
				},
				right: &numberNode{value: 2, pos: 6},
			},
		},
		{
			name: "right associative power",
			expr: "2^3^2",
			want: &binaryNode{
				op: opPow, pos: 2,
				left: &numberNode{value: 2, pos: 1},
				right: &binaryNode{
					op: opPow, pos: 4,
					left:  &numberNode{value: 3, pos: 3},
					right: &numberNode{value: 2, pos: 5},
				},
			},
		},
		{
			name: "percent position",
			expr: "50%",
			want: &percentNode{
				operand: &numberNode{value: 50, pos: 1},
				pos:     3,
			},
		},
		{
			name: "sqrt position is the identifier position",
			expr: "sqrt(9)",
			want: &sqrtNode{
				operand: &numberNode{value: 9, pos: 6},
				pos:     1,
			},
		},
		{
			name: "spaced binary operator position",
			expr: "2 * 3",
			want: &binaryNode{
				op: opMul, pos: 3,
				left:  &numberNode{value: 2, pos: 1},
				right: &numberNode{value: 3, pos: 5},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseForTest(t, tt.expr)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parse(%q) AST =\n  %#v\nwant\n  %#v", tt.expr, got, tt.want)
			}
		})
	}
}

// checkParseError tokenizes and parses input, expecting a syntax error with
// the given message and position. Only inputs that tokenize cleanly belong
// here; lexical errors are covered by the tokenizer and Evaluate tests.
func checkParseError(t *testing.T, input, message string, pos int) {
	t.Helper()

	tokens, err := tokenize(input)
	if err != nil {
		t.Fatalf("tokenize(%q) unexpectedly failed: %v", input, err)
	}
	ast, err := parse(tokens)
	if err == nil {
		t.Fatalf("parse(%q) = %s, want error %q at position %d", input, formatAST(ast), message, pos)
	}
	assertError(t, err, CodeInvalidExpression, message, pos)
}

func TestParseEmpty(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "empty", input: ""},
		{name: "spaces", input: "   "},
		{name: "tabs and newlines", input: "\t\n"},
		{name: "unicode whitespace", input: "\u00a0\u2003"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Expression is empty", 0)
		})
	}
}

func TestParseIncompleteExpressions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		pos   int
	}{
		{name: "trailing plus", input: "1+", pos: 3},
		{name: "trailing minus", input: "1-", pos: 3},
		{name: "trailing star", input: "1*", pos: 3},
		{name: "trailing slash", input: "1/", pos: 3},
		{name: "trailing caret", input: "1^", pos: 3},
		{name: "lone minus", input: "-", pos: 2},
		{name: "lone open paren", input: "(", pos: 2},
		{name: "open paren with operator", input: "(1+", pos: 4},
		{name: "incomplete negative exponent", input: "2^-", pos: 4},
		{name: "sqrt with open paren only", input: "sqrt(", pos: 6},
		{name: "trailing operator after space", input: "1+ ", pos: 4},
		{name: "operator chain at end", input: "1+-", pos: 4},
		{name: "sqrt argument operator at end", input: "sqrt(2+", pos: 8},
		{name: "division then open paren", input: "10 / (", pos: 7},
		{name: "multiplication then open paren", input: "2*(", pos: 4},
		{name: "operator after sqrt call", input: "sqrt(9)+", pos: 9},
		{name: "spaced lone minus", input: "  -  ", pos: 6},
		{name: "spaced trailing caret", input: "2 ^", pos: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Unexpected end of expression", tt.pos)
		})
	}
}

func TestParseUnexpectedTokens(t *testing.T) {
	tests := []struct {
		name  string
		input string
		token string
		pos   int
	}{
		{name: "lone closing paren", input: ")", token: ")", pos: 1},
		{name: "empty parens", input: "()", token: ")", pos: 2},
		{name: "empty parens with space", input: "( )", token: ")", pos: 3},
		{name: "leading star", input: "*2", token: "*", pos: 1},
		{name: "leading slash", input: "/2", token: "/", pos: 1},
		{name: "leading caret", input: "^2", token: "^", pos: 1},
		{name: "leading percent", input: "%2", token: "%", pos: 1},
		{name: "leading plus", input: "+5", token: "+", pos: 1},
		{name: "double plus", input: "2++3", token: "+", pos: 3},
		{name: "minus then plus", input: "2-+3", token: "+", pos: 3},
		{name: "plus exponent", input: "2^+3", token: "+", pos: 3},
		{name: "plus then star at end", input: "1+*", token: "*", pos: 3},
		{name: "plus then star", input: "1+*2", token: "*", pos: 3},
		{name: "double star", input: "1**2", token: "*", pos: 3},
		{name: "double slash", input: "1//2", token: "/", pos: 3},
		{name: "double caret", input: "1^^2", token: "^", pos: 3},
		{name: "star then slash", input: "2*/3", token: "/", pos: 3},
		{name: "spaced add then multiply", input: "2 + * 3", token: "*", pos: 5},
		{name: "spaced double multiply", input: "2 ** 3", token: "*", pos: 4},
		{name: "spaced double power", input: "2 ^ ^ 3", token: "^", pos: 5},
		{name: "number then number", input: "1 2", token: "2", pos: 3},
		{name: "three numbers", input: "2 3 4", token: "3", pos: 3},
		{name: "number then number after operator", input: "1 + 2 3", token: "3", pos: 7},
		{name: "implicit multiplication paren", input: "2(3)", token: "(", pos: 2},
		{name: "implicit multiplication paren expression", input: "2(3+4)", token: "(", pos: 2},
		{name: "implicit multiplication spaced paren", input: "2 (3)", token: "(", pos: 3},
		{name: "implicit multiplication after group", input: "(1)(2)", token: "(", pos: 4},
		{name: "implicit multiplication sqrt", input: "2sqrt(9)", token: "sqrt", pos: 2},
		{name: "implicit multiplication spaced sqrt", input: "2 sqrt(9)", token: "sqrt", pos: 3},
		{name: "implicit multiplication after sqrt call", input: "sqrt(9)sqrt(4)", token: "sqrt", pos: 8},
		{name: "trailing identifier", input: "2foo", token: "foo", pos: 2},
		{name: "scientific notation", input: "1e3", token: "e3", pos: 2},
		{name: "scientific notation decimal", input: "1.5e3", token: "e3", pos: 4},
		{name: "number then identifier", input: "2pi", token: "pi", pos: 2},
		{name: "number then function call", input: "2sin(1)", token: "sin", pos: 2},
		{name: "spaced number then function call", input: "2 sin(1)", token: "sin", pos: 3},
		{name: "extra closing paren", input: "1)", token: ")", pos: 2},
		{name: "extra closing paren after group", input: "(1+2))", token: ")", pos: 6},
		{name: "spaced extra closing paren", input: "1 + 2)", token: ")", pos: 6},
		{name: "modulo unsupported", input: "5%2", token: "2", pos: 3},
		{name: "spaced modulo unsupported", input: "5 % 2", token: "2", pos: 5},
		{name: "percent then number tight", input: "10%3", token: "3", pos: 4},
		{name: "percent then spaced number", input: "1% 2", token: "2", pos: 4},
		{name: "number after sqrt call", input: "sqrt(9) 2", token: "2", pos: 9},
		{name: "sqrt trailing close paren", input: "sqrt(9))", token: ")", pos: 8},
		{name: "sqrt empty argument", input: "sqrt()", token: ")", pos: 6},
		{name: "sqrt trailing plus", input: "sqrt(9+)", token: ")", pos: 8},
		{name: "sqrt leading star", input: "sqrt(*9)", token: "*", pos: 6},
		{name: "sqrt lone minus", input: "sqrt(-)", token: ")", pos: 7},
		{name: "group trailing plus", input: "(1+)", token: ")", pos: 4},
		{name: "group trailing plus then number", input: "(1+)2", token: ")", pos: 4},
		{name: "spaced add then close paren", input: "2 + )", token: ")", pos: 5},
		{name: "number then leading-dot decimal", input: "2 .5", token: ".5", pos: 3},
		{name: "number then decimal number", input: "2 3.5", token: "3.5", pos: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Unexpected token '"+tt.token+"'", tt.pos)
		})
	}
}

func TestParseParenthesisErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		pos   int
	}{
		{name: "unclosed paren", input: "(1", pos: 3},
		{name: "unclosed expression", input: "(1 + 2", pos: 7},
		{name: "unclosed outer paren", input: "((1 + 2) * 3", pos: 13},
		{name: "unclosed nested paren", input: "((1)", pos: 5},
		{name: "unclosed paren after operator", input: "1 + (2", pos: 7},
		{name: "unclosed sqrt argument", input: "sqrt(9", pos: 7},
		{name: "unclosed nested sqrt argument", input: "sqrt((9)", pos: 9},
		{name: "unclosed spaced sqrt argument", input: "sqrt (9", pos: 8},
		{name: "unclosed paren around sqrt", input: "(sqrt(9)", pos: 9},
		{name: "unclosed paren after percent", input: "(50%", pos: 5},
		{name: "number instead of close paren", input: "(1 2)", pos: 4},
		{name: "number instead of close paren after operator", input: "(1+2 3)", pos: 6},
		{name: "spaced number instead of close paren", input: "(1 + 2 3)", pos: 8},
		{name: "identifier instead of close paren", input: "(1 foo)", pos: 4},
		{name: "number after sqrt argument", input: "sqrt(9 8)", pos: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Expected ')'", tt.pos)
		})
	}
}

func TestParseSqrtSyntaxErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		pos   int
	}{
		{name: "bare sqrt at end", input: "sqrt", pos: 5},
		{name: "sqrt followed by number", input: "sqrt 9", pos: 6},
		{name: "sqrt followed by number and expression", input: "sqrt 9 + 1", pos: 6},
		{name: "sqrt followed by number then paren", input: "sqrt 9(3)", pos: 6},
		{name: "sqrt followed by plus", input: "sqrt+1", pos: 5},
		{name: "sqrt followed by close paren", input: "sqrt)", pos: 5},
		{name: "sqrt followed by identifier", input: "sqrt foo", pos: 6},
		{name: "sqrt followed by sqrt", input: "sqrt sqrt(9)", pos: 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Expected '(' after 'sqrt'", tt.pos)
		})
	}
}

// TestParseUnknownIdentifiers covers identifiers where a value is expected
// (start of an expression, after an operator, or inside parentheses/sqrt).
// Identifiers left over after a complete expression are unexpected tokens and
// are covered by TestParseUnexpectedTokens (for example 2foo and 2pi).
func TestParseUnknownIdentifiers(t *testing.T) {
	tests := []struct {
		name  string
		input string
		ident string
		pos   int
	}{
		{name: "bare identifier", input: "x", ident: "x", pos: 1},
		{name: "word identifier", input: "foo", ident: "foo", pos: 1},
		{name: "unknown function call", input: "sin(1)", ident: "sin", pos: 1},
		{name: "uppercase sqrt", input: "SQRT(9)", ident: "SQRT", pos: 1},
		{name: "mixed case sqrt", input: "Sqrt(9)", ident: "Sqrt", pos: 1},
		{name: "sqrt prefix identifier", input: "sqrtx(9)", ident: "sqrtx", pos: 1},
		{name: "sqrt with digit suffix", input: "sqrt2", ident: "sqrt2", pos: 1},
		{name: "unicode identifier", input: "π", ident: "π", pos: 1},
		{name: "underscore identifier", input: "_x", ident: "_x", pos: 1},
		{name: "identifier with digits", input: "log10(100)", ident: "log10", pos: 1},
		{name: "identifier then call", input: "foo(1)+2", ident: "foo", pos: 1},
		{name: "identifier after addition", input: "1+foo", ident: "foo", pos: 3},
		{name: "identifier after spaced addition", input: "2 + foo", ident: "foo", pos: 5},
		{name: "identifier in parentheses", input: "(foo)", ident: "foo", pos: 2},
		{name: "identifier after operator in group", input: "(1 + pi)", ident: "pi", pos: 6},
		{name: "identifier in sqrt argument", input: "sqrt(foo)", ident: "foo", pos: 6},
		{name: "identifier after operator in sqrt argument", input: "sqrt(1+foo)", ident: "foo", pos: 8},
		{name: "unicode identifier in sqrt argument", input: "sqrt(π)", ident: "π", pos: 6},
		{name: "identifier as power exponent", input: "2^foo", ident: "foo", pos: 3},
		{name: "function call as power exponent", input: "2^sin(1)", ident: "sin", pos: 3},
		{name: "identifier nested in sqrt", input: "sqrt(sin(1))", ident: "sin", pos: 6},
		{name: "identifier after leading spaces", input: "  2 + bar", ident: "bar", pos: 7},
		{name: "single letter e", input: "e", ident: "e", pos: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkParseError(t, tt.input, "Unknown function or identifier '"+tt.ident+"'", tt.pos)
		})
	}
}
