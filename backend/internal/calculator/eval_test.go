package calculator

import (
	"math"
	"strings"
	"testing"
)

func TestEvaluateArithmetic(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "1+2", want: 3},
		{expr: "5-3", want: 2},
		{expr: "4*3", want: 12},
		{expr: "8/2", want: 4},
		{expr: "10/4", want: 2.5},
		{expr: "7-10", want: -3},
		{expr: "1+2*3", want: 7},
		{expr: "(1+2)*3", want: 9},
		{expr: "2+3*4-5", want: 9},
		{expr: "10-3-2", want: 5},
		{expr: "10-(3-2)", want: 9},
		{expr: "1-2-3", want: -4},
		{expr: "1-2+3", want: 2},
		{expr: "8/4/2", want: 1},
		{expr: "8/(4/2)", want: 4},
		{expr: "8/4*2", want: 4},
		{expr: "8/2*4", want: 16},
		{expr: "2*3/4", want: 1.5},
		{expr: "2*3+4*5", want: 26},
		{expr: "10/2-3", want: 2},
		{expr: "10-2*3", want: 4},
		{expr: "(10-2)*3", want: 24},
		{expr: "1+2*3^2", want: 19},
		{expr: "2*3^2", want: 18},
		{expr: "2^3*2", want: 16},
		{expr: "2*2^3", want: 16},
		{expr: "1+2*3^2-4/2", want: 17},
		{expr: "10/(2+3)", want: 2},
		{expr: "1/(2+3)*10", want: 2},
		{expr: "1/3", want: 1.0 / 3.0},
		{expr: "1/3*3", want: 1},
		{expr: "(1+2)/(3+4)", want: 3.0 / 7.0},
		{expr: "2+3*4", want: 14},
		{expr: "2*3+4", want: 10},
		{expr: "20/5/2", want: 2},
		{expr: "(2+3)*(4+5)", want: 45},
		{expr: "1-(2-(3-(4-5)))", want: 3},
		{expr: "(2+3)*(4-1)^2", want: 45},
		{expr: "((2+3)*(4-1))/5", want: 3},
		{expr: "1 + 2 * 3 - 4 / 2 + 5", want: 10},
		{expr: "2 + 3 * 4", want: 14},
		{expr: "(2 + 3) * 4", want: 20},
		{expr: "2 * 3 ^ 2", want: 18},
	})
}

func TestEvaluatePower(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "2^3", want: 8},
		{expr: "2^3^2", want: 512},
		{expr: "2^2^3", want: 256},
		{expr: "2^2^2", want: 16},
		{expr: "(2^3)^2", want: 64},
		{expr: "2^(3^2)", want: 512},
		{expr: "10^2", want: 100},
		{expr: "10^-2", want: 0.01},
		{expr: "-2^2", want: -4},
		{expr: "-(2^2)", want: -4},
		{expr: "(-2)^2", want: 4},
		{expr: "(-2)^3", want: -8},
		{expr: "-2^3", want: -8},
		{expr: "(-(2))^2", want: 4},
		{expr: "-(2)^2", want: -4},
		{expr: "-2^2^2", want: -16},
		{expr: "-2^3^2", want: -512},
		{expr: "(-2)^2^2", want: 16},
		{expr: "(-2)^3^2", want: -512},
		{expr: "(-0.5)^2", want: 0.25},
		{expr: "2^-3", want: 0.125},
		{expr: "-2^-2", want: -0.25},
		{expr: "2^--3", want: 8},
		{expr: "2^-3^2", want: 0.001953125},
		{expr: "(-2)^0", want: 1},
		{expr: "(-2)^-2", want: 0.25},
		{expr: "(-2)^-3", want: -0.125},
		{expr: "(-2)^2.0", want: 4},
		{expr: "(-2)^(2/2)", want: -2},
		{expr: "(-2)^(0.5+0.5)", want: -2},
		{expr: "(-2)^1023", want: -8.98846567431158e307},
		{expr: "(-8)^1", want: -8},
		{expr: "(-8)^2", want: 64},
		{expr: "(-8)^3", want: -512},
		{expr: "(-8)^4", want: 4096},
		{expr: "0^0", want: 1},
		{expr: "0^0.0", want: 1},
		{expr: "0^1", want: 0},
		{expr: "0^2", want: 0},
		{expr: "0^2.5", want: 0},
		{expr: "0^0.5", want: 0},
		{expr: "0.0^0", want: 1},
		{expr: "(-0)^0", want: 1},
		{expr: "(-0)^2", want: 0},
		{expr: "2^0", want: 1},
		{expr: "(-1)^0", want: 1},
		{expr: "(-1)^1", want: -1},
		{expr: "(-1)^2", want: 1},
		{expr: "(-1)^3", want: -1},
		{expr: "(-1)^-1", want: -1},
		{expr: "(-1)^-2", want: 1},
		{expr: "(-1)^999999", want: -1},
		{expr: "2^0.5", want: math.Sqrt2},
		{expr: "4^0.5", want: 2},
		{expr: "4^(1/2)", want: 2},
		{expr: "8^(1/3)", want: 2},
		{expr: "9^0.5", want: 3},
		{expr: "10^308", want: 1e308},
		{expr: "10^308/10", want: 1e307},
		{expr: "10^308*0.1", want: 1e307},
		{expr: "10^308*10%", want: 1e307},
		{expr: "10^308*1.5", want: 1.5e308},
		{expr: "2^1023", want: 8.98846567431158e307},
		{expr: "10^-308", want: 1e-308},
		{expr: "1^999999", want: 1},
		{expr: "3*2^2^1", want: 12},
		{expr: "(-2)^2 + 2^-3", want: 4.125},
		{expr: "2^-3 * 8", want: 1},
		{expr: "(-2)^2 + (-2)^3", want: -4},
		{expr: "(-2)^(3)", want: -8},
	})
}

func TestEvaluateUnaryMinus(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "-5", want: -5},
		{expr: "--5", want: 5},
		{expr: "---5", want: -5},
		{expr: "- -5", want: 5},
		{expr: "-(2+3)", want: -5},
		{expr: "-(2)*3", want: -6},
		{expr: "2*-3", want: -6},
		{expr: "2--3", want: 5},
		{expr: "2+-3", want: -1},
		{expr: "2+-3^2", want: -7},
		{expr: "-2*3", want: -6},
		{expr: "-8/4", want: -2},
		{expr: "8/-4", want: -2},
		{expr: "-2*-3", want: 6},
		{expr: "-5+-5", want: -10},
		{expr: "-5--5", want: 0},
		{expr: "-5*-5", want: 25},
		{expr: "-5/-5", want: 1},
		{expr: "2/-2^2", want: -0.5},
		{expr: "-2^2*3", want: -12},
		{expr: "--2^2", want: 4},
		{expr: "-sqrt(9)", want: -3},
		{expr: "-0.5", want: -0.5},
	})
}

func TestEvaluateDecimals(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "0.1+0.2", want: 0.3},
		{expr: "5.", want: 5},
		{expr: ".5", want: 0.5},
		{expr: "5.5", want: 5.5},
		{expr: "1.5*2", want: 3},
		{expr: "2.5+2.5", want: 5},
		{expr: ".25*4", want: 1},
		{expr: "1.25-0.25", want: 1},
		{expr: "0.0001*10000", want: 1},
		{expr: "1./2", want: 0.5},
		{expr: ".5+.5", want: 1},
		{expr: "5. + .5", want: 5.5},
		{expr: "0.5*0.5", want: 0.25},
		{expr: "123.456", want: 123.456},
		{expr: "0.0", want: 0},
		{expr: "0.1*3", want: 0.3},
		{expr: "10.0/4.0", want: 2.5},
		{expr: "6/4", want: 1.5},
		{expr: "3.14", want: 3.14},
		{expr: "0.5 + 0.25 * 2", want: 1},
		{expr: "10000000000000000 * 10000000000000000", want: 1e32},
		{expr: "007", want: 7},
		{expr: "00.5", want: 0.5},
	})
}

func TestEvaluateWhitespace(t *testing.T) {
	runSuccessCases(t, []successCase{
		{name: "spaces around expression", expr: " 1 + 2 ", want: 3},
		{name: "tabs, newline, carriage return", expr: "\t1\n+\r2\t", want: 3},
		{name: "non-breaking and em space", expr: "1\u00a0+\u20032", want: 3},
		{name: "em spaces only", expr: "1\u2003+\u20032", want: 3},
		{name: "space inside grouping", expr: " ( 5 + 3 ) * ( 10 - 2 ) / 4 ", want: 16},
		{name: "extra outer spaces", expr: "  ( 5 + 3 ) * ( 10 - 2 ) / 4  ", want: 16},
		{name: "space between sqrt and paren", expr: "sqrt ( 9 )", want: 3},
		{name: "spaced operators", expr: "2 ^ 3 ^ 2", want: 512},
		{name: "spaced multiplication", expr: "1 + 2 * 3", want: 7},
		{name: "tabs and newlines between terms", expr: "\t2 +\n3 *\t4", want: 14},
		{name: "tabs around plus", expr: "1\t+\t2", want: 3},
	})
}

func TestEvaluateSqrt(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "sqrt(9)", want: 3},
		{expr: "sqrt(16)", want: 4},
		{expr: "sqrt(0)", want: 0},
		{expr: "sqrt(2)", want: math.Sqrt2},
		{expr: "sqrt(0.25)", want: 0.5},
		{expr: "sqrt(1/4)", want: 0.5},
		{expr: "sqrt(16)^2", want: 16},
		{expr: "sqrt(2)^2", want: 2},
		{expr: "sqrt(9)+sqrt(16)", want: 7},
		{expr: "sqrt((3+1)*4)", want: 4},
		{expr: "sqrt(((9)))", want: 3},
		{expr: "sqrt(sqrt(16))", want: 2},
		{expr: "2*sqrt(9)", want: 6},
		{expr: "sqrt(9)*sqrt(16)", want: 12},
		{expr: "sqrt(9)%", want: 0.03},
		{expr: "sqrt(2+2)", want: 2},
		{expr: "sqrt(10^2)", want: 10},
		{expr: "sqrt(1)", want: 1},
		{expr: "sqrt(100)", want: 10},
		{expr: "sqrt(-0)", want: 0},
		{expr: "sqrt(4)^2", want: 4},
		{expr: "sqrt(9)^2", want: 9},
		{expr: "sqrt(16 + 9)", want: 5},
		{expr: "-sqrt(9)", want: -3},
		{expr: "sqrt(10^308)", want: 1e154},
		{expr: "sqrt(9) + 50%", want: 3.5},
		{expr: "sqrt(16) / 2", want: 2},
		{expr: "sqrt(0.0001)", want: 0.01},
	})
}

func TestEvaluatePercent(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "50%", want: 0.5},
		{expr: "200*10%", want: 20},
		{expr: "10%*200", want: 20},
		{expr: "5+50%", want: 5.5},
		{expr: "200-10%", want: 199.9},
		{expr: "10-3%", want: 9.97},
		{expr: "50%%", want: 0.005},
		{expr: "50%%%", want: 0.00005},
		{expr: "-50%", want: -0.5},
		{expr: "(-50)%", want: -0.5},
		{expr: "-2%", want: -0.02},
		{expr: "100%", want: 1},
		{expr: "0%", want: 0},
		{expr: "50%+50%", want: 1},
		{expr: "50%*50%", want: 0.25},
		{expr: "200*(10%)", want: 20},
		{expr: "50%/2", want: 0.25},
		{expr: "1/50%", want: 2},
		{expr: "5-50%", want: 4.5},
		{expr: "5*50%", want: 2.5},
		{expr: "5/50%", want: 10},
		{expr: "5+50%*2", want: 6},
		{expr: "100/10%", want: 1000},
		{expr: "50%^2", want: 0.25},
		{expr: "100^50%", want: 10},
		{expr: "100%^2", want: 1},
		{expr: "0.1%", want: 0.001},
		{expr: "(50)%%", want: 0.005},
		{expr: "10%*10%", want: 0.01},
		{expr: "1+10%%", want: 1.001},
		{expr: "2^3%", want: math.Pow(2, 0.03)},
		{expr: "2^50%", want: math.Sqrt2},
		{expr: "(1+2)%", want: 0.03},
		{expr: "(1+2)%*100", want: 3},
		{expr: "sqrt(25)%", want: 0.05},
		{expr: "(50 + 50)%", want: 1},
	})
}

func TestEvaluateCombined(t *testing.T) {
	runSuccessCases(t, []successCase{
		{expr: "(5 + 3) * (10 - 2) / 4", want: 16},
		{expr: "2 + 3 * (4 - 1) ^ 2", want: 29},
		{expr: "2 * (3 + 4) ^ 2 - sqrt(16) / 2", want: 96},
		{expr: "2^3^2", want: 512},
		{expr: "-2^2", want: -4},
		{expr: "sqrt(16)^2", want: 16},
		{expr: "200*10%", want: 20},
		{expr: "0^0", want: 1},
		{expr: "(-2)^3", want: -8},
		{expr: "((((1))))", want: 1},
		{expr: "((1+2)*(3+4))", want: 21},
		{expr: "(2+(3*(4+5)))", want: 29},
		{expr: "((2+3)*(4-1))^2", want: 225},
		{expr: "(((((2)))))", want: 2},
		{expr: "(1+(2+(3+(4+5))))", want: 15},
		{expr: "((10 - 2) * (5 + 3)) / 4 + sqrt(9)", want: 19},
		{expr: "2 ^ (3 ^ 2) - sqrt(81)", want: 503},
		{expr: "100 * (1 + 50%)", want: 150},
		{expr: "(50% + 50%) * 100", want: 100},
		{expr: "1 / (50%)", want: 2},
		{expr: "200*10% + 5+50%", want: 25.5},
		{expr: "(1 + 2) % * 100", want: 3},
		{expr: "sqrt(9) + 2 ^ 3 ^ 2", want: 515},
		{expr: "((1 + 2) * (3 + 4)) ^ 2", want: 441},
		{expr: "2*(3+4)-sqrt(16)/2", want: 12},
		{expr: "10 - 2 ^ 3", want: 2},
		{expr: "(10 - 2) ^ 3", want: 512},
		{expr: "3 * 2 ^ 2 ^ 1", want: 12},
		{expr: "2^-3 * 8", want: 1},
		{expr: "(-2)^2 + (-2)^3", want: -4},
		{expr: "-2^2 + (-2)^2", want: 0},
		{expr: "sqrt(2^2 + 3^2)", want: math.Sqrt(13)},
		{expr: "1 - 2 + 3 * 4 / 2 ^ 2", want: 2},
		{expr: "(1/3)*3 + 1/3*3", want: 2},
		{expr: "((((2 + 3)))) * ((((4))))", want: 20},
		{expr: "1 + 2 * (3 + 4) ^ 2 - sqrt(16) / 2", want: 97},
	})
}

func TestEvaluateDivisionByZero(t *testing.T) {
	const msg = "Division by zero"
	runErrorCases(t, []errorCase{
		{name: "literal zero divisor", expr: "1/0", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "decimal zero divisor", expr: "1/0.0", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "negative zero divisor", expr: "1/-0", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "spaced division", expr: "1 / 0", code: CodeDivisionByZero, message: msg, pos: 3},
		{name: "zero over zero", expr: "0/0", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "negative numerator", expr: "-1/0", code: CodeDivisionByZero, message: msg, pos: 3},
		{name: "grouped zero divisor", expr: "1/(2-2)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "subtraction zero divisor", expr: "10/(5-5)", code: CodeDivisionByZero, message: msg, pos: 3},
		{name: "spaced subtraction zero divisor", expr: "10 / (5 - 5)", code: CodeDivisionByZero, message: msg, pos: 4},
		{name: "product zero divisor", expr: "6/(2*0)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "sqrt numerator", expr: "sqrt(4)/(2-2)", code: CodeDivisionByZero, message: msg, pos: 8},
		{name: "percent zero divisor", expr: "1/0%", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "float subtraction zero", expr: "1/(0.1-0.1)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "underflow to zero divisor", expr: "1/(10^-308*10^-308)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "mid expression division", expr: "2 + 1/(3-3)", code: CodeDivisionByZero, message: msg, pos: 6},
		{name: "negative zero group", expr: "1/(-0.0)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "temporary negative zero", expr: "1/(0*-1)", code: CodeDivisionByZero, message: msg, pos: 2},
	})
}

func TestEvaluateZeroToNegativePower(t *testing.T) {
	const msg = "Division by zero: zero raised to a negative power"
	runErrorCases(t, []errorCase{
		{name: "zero to minus one", expr: "0^-1", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "grouped negative exponent", expr: "0^(-1)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "zero to minus two", expr: "0^-2", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "zero to negative fraction", expr: "0^-0.5", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "zero to negative grouped fraction", expr: "0^(-0.25)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "decimal zero", expr: "0.0^-1", code: CodeDivisionByZero, message: msg, pos: 4},
		{name: "computed zero base", expr: "(1-1)^-2", code: CodeDivisionByZero, message: msg, pos: 6},
		{name: "computed zero base grouped", expr: "(2-2)^(-3)", code: CodeDivisionByZero, message: msg, pos: 6},
		{name: "grouped negative fraction", expr: "0^(-2/1)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "negative zero base", expr: "(-0)^-1", code: CodeDivisionByZero, message: msg, pos: 5},
		{name: "unary minus before zero base", expr: "-0^-1", code: CodeDivisionByZero, message: msg, pos: 3},
		{name: "negative power expression", expr: "0^-1^2", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "negative grouped exponent", expr: "0^-(1+1)", code: CodeDivisionByZero, message: msg, pos: 2},
		{name: "zero base in product", expr: "2*0^-1", code: CodeDivisionByZero, message: msg, pos: 4},
		{name: "spaced zero negative power", expr: "0 ^ -1", code: CodeDivisionByZero, message: msg, pos: 3},
		{name: "zero to negative hundred", expr: "0^-100", code: CodeDivisionByZero, message: msg, pos: 2},
	})
}

func TestEvaluateSqrtDomainErrors(t *testing.T) {
	const msg = "Square root of a negative number"
	runErrorCases(t, []errorCase{
		{name: "sqrt of minus one", expr: "sqrt(-1)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of negative decimal", expr: "sqrt(-0.5)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of tiny negative", expr: "sqrt(-0.0001)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt after addition", expr: "1+sqrt(-4)", code: CodeDomainError, message: msg, pos: 3},
		{name: "sqrt after multiplication", expr: "2*sqrt(-9)", code: CodeDomainError, message: msg, pos: 3},
		{name: "sqrt of computed negative", expr: "sqrt(1-2)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of subtraction", expr: "sqrt(2-3)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt raised to power", expr: "sqrt(-1)^2", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of negated group", expr: "sqrt(-(2+2))", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of zero minus one", expr: "sqrt(0-1)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of negative quotient", expr: "sqrt(-1/2)", code: CodeDomainError, message: msg, pos: 1},
		{name: "innermost sqrt position", expr: "sqrt(sqrt(-1))", code: CodeDomainError, message: msg, pos: 6},
		{name: "first error wins", expr: "sqrt(-4)+sqrt(-9)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt in product", expr: "sqrt(-4)*sqrt(4)", code: CodeDomainError, message: msg, pos: 1},
		{name: "spaced negative argument", expr: "sqrt(  -  1  )", code: CodeDomainError, message: msg, pos: 1},
		{name: "negated sqrt of negative", expr: "-sqrt(-1)", code: CodeDomainError, message: msg, pos: 2},
		{name: "sqrt of negative power", expr: "sqrt(-2^2)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of difference", expr: "sqrt(1 - 9)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of negative literal", expr: "sqrt(-4)", code: CodeDomainError, message: msg, pos: 1},
		{name: "sqrt of negative quotient then divide", expr: "sqrt(-16)/2", code: CodeDomainError, message: msg, pos: 1},
	})
}

func TestEvaluateNonRealPowerErrors(t *testing.T) {
	const msg = "Negative base requires an integer exponent"
	runErrorCases(t, []errorCase{
		{name: "negative base half", expr: "(-2)^0.5", code: CodeDomainError, message: msg, pos: 5},
		{name: "spaced negative base half", expr: "(-2) ^ 0.5", code: CodeDomainError, message: msg, pos: 6},
		{name: "negative base one half", expr: "(-2)^(1/2)", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative eight cube root", expr: "(-8)^(1/3)", code: CodeDomainError, message: msg, pos: 5},
		{name: "spaced negative eight cube root", expr: "(-8) ^ (1 / 3)", code: CodeDomainError, message: msg, pos: 6},
		{name: "negative base minus half", expr: "(-2)^-0.5", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base tenth", expr: "(-2)^0.1", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative four half", expr: "(-4)^(1/2)", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base three halves", expr: "(-2)^1.5", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base quarter", expr: "(-2)^(1/4)", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base two point five", expr: "(-2)^2.5", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base in product", expr: "2*(-2)^0.5", code: CodeDomainError, message: msg, pos: 7},
		{name: "computed half exponent", expr: "(-2)^(0.25+0.25)", code: CodeDomainError, message: msg, pos: 5},
		{name: "computed three halves exponent", expr: "(-2)^(3/2)", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative half exponent", expr: "(-2)^(-1/2)", code: CodeDomainError, message: msg, pos: 5},
		{name: "nested negative base half", expr: "((-2)^0.5)^2", code: CodeDomainError, message: msg, pos: 6},
		{name: "negative one half", expr: "(-1)^0.5", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base plus one", expr: "(-2)^0.5 + 1", code: CodeDomainError, message: msg, pos: 5},
		{name: "negative base one third", expr: "(-2)^(1/3)", code: CodeDomainError, message: msg, pos: 5},
	})
}

func TestEvaluateOverflowErrors(t *testing.T) {
	const msg = "Numeric overflow"
	hugeExponent := "(-2)^1" + strings.Repeat("0", 308) // exponent 1e308, integer-valued
	runErrorCases(t, []errorCase{
		{name: "power overflow", expr: "10^309", code: CodeNumericOverflow, message: msg, pos: 3},
		{name: "power overflow two", expr: "2^1024", code: CodeNumericOverflow, message: msg, pos: 2},
		{name: "right associative power overflow", expr: "10^308^2", code: CodeNumericOverflow, message: msg, pos: 3},
		{name: "negative base power overflow", expr: "(-2)^1024", code: CodeNumericOverflow, message: msg, pos: 5},
		{name: "negative base huge exponent", expr: hugeExponent, code: CodeNumericOverflow, message: msg, pos: 5},
		{name: "multiplication overflow", expr: "10^308*10", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "multiplication overflow factor two", expr: "10^308*2", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "addition overflow", expr: "10^308+10^308", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "subtraction overflow", expr: "10^308-(-10^308)", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "division overflow", expr: "10^308/0.1", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "division overflow small divisor", expr: "10^308/0.5", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "division overflow hundredth divisor", expr: "10^308/0.01", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "overflow after addition", expr: "1+2^1024", code: CodeNumericOverflow, message: msg, pos: 4},
		{name: "overflow before addition", expr: "10^308*10+1", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "overflow with leading addition", expr: "1+10^308*10", code: CodeNumericOverflow, message: msg, pos: 9},
		{name: "overflow inside sqrt argument", expr: "sqrt(10^308*10)", code: CodeNumericOverflow, message: msg, pos: 12},
		{name: "overflow under unary minus", expr: "-(10^309)", code: CodeNumericOverflow, message: msg, pos: 5},
		{name: "overflow after earlier terms", expr: "10^308+10^308-10^308", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "boundary power overflow by doubling", expr: "2^1023*2", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "power overflow with trailing term", expr: "10^309 + 1", code: CodeNumericOverflow, message: msg, pos: 3},
		{name: "spaced power overflow", expr: "1 + 10^309", code: CodeNumericOverflow, message: msg, pos: 7},
		{name: "spaced multiplication overflow", expr: "10 ^ 308 * 10", code: CodeNumericOverflow, message: msg, pos: 10},
		{name: "spaced addition overflow", expr: "10 ^ 308 + 10 ^ 308", code: CodeNumericOverflow, message: msg, pos: 10},
	})
}

func TestEvaluateErrorPrecedence(t *testing.T) {
	runErrorCases(t, []errorCase{
		{name: "left division error wins", expr: "1/0 + sqrt(-1)", code: CodeDivisionByZero, message: "Division by zero", pos: 2},
		{name: "left sqrt error wins", expr: "sqrt(-1) + 1/0", code: CodeDomainError, message: "Square root of a negative number", pos: 1},
		{name: "left overflow wins", expr: "10^309 + 1/0", code: CodeNumericOverflow, message: "Numeric overflow", pos: 3},
		{name: "left overflow beats right sqrt", expr: "10^309 * sqrt(-1)", code: CodeNumericOverflow, message: "Numeric overflow", pos: 3},
		{name: "left sqrt beats right overflow", expr: "sqrt(-1) * 10^309", code: CodeDomainError, message: "Square root of a negative number", pos: 1},
		{name: "division error in first group", expr: "(1/0) + (2/0)", code: CodeDivisionByZero, message: "Division by zero", pos: 3},
		{name: "domain error in first group", expr: "(-2)^0.5 + 1/0", code: CodeDomainError, message: "Negative base requires an integer exponent", pos: 5},
		{name: "zero negative power before sqrt", expr: "0^-1 + sqrt(-1)", code: CodeDivisionByZero, message: "Division by zero: zero raised to a negative power", pos: 2},
		{name: "right side evaluated errors even with zero left", expr: "0 * (1/0)", code: CodeDivisionByZero, message: "Division by zero", pos: 7},
		{name: "division error in group before addition", expr: "1 + (2/0)", code: CodeDivisionByZero, message: "Division by zero", pos: 7},
		{name: "sqrt operand error before power", expr: "sqrt(-1) ^ 2", code: CodeDomainError, message: "Square root of a negative number", pos: 1},
		{name: "error after successful left term", expr: "sqrt(9) + 1/0", code: CodeDivisionByZero, message: "Division by zero", pos: 12},
	})
}

func TestFiniteResult(t *testing.T) {
	tests := []struct {
		name        string
		value       float64
		wantErr     bool
		wantCode    string
		wantMessage string
		wantSignbit bool
	}{
		{name: "finite positive passes through", value: 42},
		{name: "finite negative passes through", value: -1.5, wantSignbit: true},
		{name: "negative zero passes through", value: math.Copysign(0, -1), wantSignbit: true},
		{name: "NaN becomes generic domain error", value: math.NaN(), wantErr: true, wantCode: CodeDomainError, wantMessage: "Result is not a real number"},
		{name: "positive infinity becomes overflow", value: math.Inf(1), wantErr: true, wantCode: CodeNumericOverflow, wantMessage: "Numeric overflow"},
		{name: "negative infinity becomes overflow", value: math.Inf(-1), wantErr: true, wantCode: CodeNumericOverflow, wantMessage: "Numeric overflow"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := finiteResult(tt.value, 7)
			if tt.wantErr {
				assertError(t, err, tt.wantCode, tt.wantMessage, 7)
				if got != 0 {
					t.Errorf("value = %v on error, want 0", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("finiteResult(%v) error = %v, want nil", tt.value, err)
			}
			if got != tt.value {
				t.Errorf("value = %v, want %v", got, tt.value)
			}
			if math.Signbit(got) != tt.wantSignbit {
				t.Errorf("Signbit = %v, want %v", math.Signbit(got), tt.wantSignbit)
			}
		})
	}
}

func TestEvaluateNormalizesNegativeZero(t *testing.T) {
	expressions := []string{
		"-0",
		"(-0)",
		"-0.0",
		"--0",
		"0 * -1",
		"-1 * 0",
		"0 / -5",
		"-0 / 5",
		"sqrt(-0)",
		"-sqrt(0)",
		"-0 ^ 2",
		"(-0)^2",
		"(-0)^3",
		"-0%",
		"(-0)%",
		"0 * 0",
		"0.0",
	}
	for _, expr := range expressions {
		t.Run(expr, func(t *testing.T) {
			got, err := Evaluate(expr)
			if err != nil {
				t.Fatalf("Evaluate(%q) error = %v, want success", expr, err)
			}
			if got != 0 {
				t.Errorf("Evaluate(%q) = %v, want 0", expr, got)
			}
			if math.Signbit(got) {
				t.Errorf("Evaluate(%q) = -0, want +0", expr)
			}
		})
	}
}

// TestEvaluatePercentOperandErrors checks that errors raised while evaluating
// a percent operand propagate unchanged with the inner operator's position.
func TestEvaluatePercentOperandErrors(t *testing.T) {
	runErrorCases(t, []errorCase{
		{name: "division by zero inside percent", expr: "(1/0)%", code: CodeDivisionByZero, message: "Division by zero", pos: 3},
		{name: "domain error inside percent", expr: "sqrt(-1)%", code: CodeDomainError, message: "Square root of a negative number", pos: 1},
		{name: "parenthesized domain error inside percent", expr: "(sqrt(-1))%", code: CodeDomainError, message: "Square root of a negative number", pos: 2},
		{name: "overflow inside percent", expr: "(10^309)%", code: CodeNumericOverflow, message: "Numeric overflow", pos: 4},
	})
}

// foreignNode is an AST node the parser never produces. It verifies that the
// evaluator fails closed with a *Error rather than panicking if a future node
// type is added without updating the evaluator's type switch.
type foreignNode struct{}

func (*foreignNode) node() {}

func TestEvaluateDefensiveDefaults(t *testing.T) {
	t.Run("unknown AST node", func(t *testing.T) {
		got, err := evaluate(&foreignNode{})
		assertError(t, err, CodeInvalidExpression, "Invalid expression", 0)
		if got != 0 {
			t.Errorf("value = %v on error, want 0", got)
		}
	})

	t.Run("unknown binary operator", func(t *testing.T) {
		got, err := evaluateBinary(binaryOp(99), 1, 2, 5)
		assertError(t, err, CodeInvalidExpression, "Invalid expression", 5)
		if got != 0 {
			t.Errorf("value = %v on error, want 0", got)
		}
	})
}

// TestEvaluateMaxFloat64Boundaries pins arithmetic at the finite float64 limit
// using the exact MaxFloat64 literal: identity and shrinking operations keep
// the value finite, while any operation that rounds past MaxFloat64 reports
// numeric_overflow at the operator that produced it. One is far below the ULP
// at MaxFloat64, so MaxFloat64 + 1 rounds back to MaxFloat64 rather than
// overflowing.
func TestEvaluateMaxFloat64Boundaries(t *testing.T) {
	maxLiteral := "17976931348623157" + strings.Repeat("0", 292) // parses to MaxFloat64
	max := math.MaxFloat64

	t.Run("finite operations at the boundary", func(t *testing.T) {
		runSuccessCases(t, []successCase{
			{expr: maxLiteral, want: max},
			{expr: maxLiteral + " * 1", want: max},
			{expr: maxLiteral + " + 1", want: max},
			{expr: maxLiteral + " / 2", want: max / 2},
			{expr: maxLiteral + " - " + maxLiteral, want: 0},
			{expr: "-" + maxLiteral, want: -max},
			{expr: "sqrt(" + maxLiteral + ")", want: math.Sqrt(max)},
			{expr: maxLiteral + " ^ 1", want: max},
			{expr: maxLiteral + " * 0", want: 0},
		})
	})

	t.Run("operations past MaxFloat64 overflow", func(t *testing.T) {
		const msg = "Numeric overflow"
		opPos := len(maxLiteral) + 2 // "<max> <op> ..." operator position
		runErrorCases(t, []errorCase{
			{name: "addition", expr: maxLiteral + " + " + maxLiteral, code: CodeNumericOverflow, message: msg, pos: opPos},
			{name: "multiplication by two", expr: maxLiteral + " * 2", code: CodeNumericOverflow, message: msg, pos: opPos},
			{name: "multiplication by one and a half", expr: maxLiteral + " * 1.5", code: CodeNumericOverflow, message: msg, pos: opPos},
			{name: "division by half", expr: maxLiteral + " / 0.5", code: CodeNumericOverflow, message: msg, pos: opPos},
			{name: "power of two", expr: maxLiteral + " ^ 2", code: CodeNumericOverflow, message: msg, pos: opPos},
			{name: "overflow inside sqrt argument", expr: "sqrt(" + maxLiteral + " * 2)", code: CodeNumericOverflow, message: msg, pos: len("sqrt(") + len(maxLiteral) + 2},
		})
	})
}
