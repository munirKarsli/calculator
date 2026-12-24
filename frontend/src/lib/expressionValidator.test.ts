import { describe, expect, it } from 'vitest'
import { getIssueSelection, validateExpressionSyntax } from './expressionValidator'
import type { ExpressionValidationCode } from './expressionValidator'

interface InvalidCase {
  name?: string
  input: string
  code?: ExpressionValidationCode
  message: string
  position: number
}

function expectInvalid({ input, code = 'invalid_expression', message, position }: InvalidCase) {
  // Go's Error() appends " at position N" whenever the position is non-zero.
  const expectedMessage = position > 0 ? `${message} at position ${position}` : message
  expect(validateExpressionSyntax(input), `input: ${JSON.stringify(input)}`).toEqual({
    code,
    message: expectedMessage,
    position,
  })
}

describe('valid expressions pass the syntax validator', () => {
  it.each([
    '1+2',
    '1+2*3',
    '(1+2)*3',
    '10-3-2',
    '8/4/2',
    '1+2*3-4/2',
    '2^3^2',
    '-2^2',
    '(-2)^2',
    '2^-3',
    '2^--3',
    '--5',
    '---5',
    '2--3',
    '2+-3',
    '-2*3',
    '2*-3',
    '-(2+3)',
    '50%',
    '50%%',
    '(50)%',
    '-50%',
    '50%^2',
    '2^3%',
    'sqrt(9)',
    'sqrt ( 9 )',
    'sqrt(1+2)',
    'sqrt(16)^2',
    '-sqrt(4)',
    'sqrt(16)%',
    'sqrt(sqrt(16))',
    'sqrt(25%)',
    '((((1))))',
    '(1)',
    '1 + (2)',
    '2 * (3 + 4) ^ 2 - sqrt(16) / 2',
    '0.5 + 5. + .5',
    '.5',
    '5.',
    '0.1 + 0.2',
    ' 1 + 2 ',
    '1\t+\n2',
    '1\u00a0+\u20032',
    '1\u2003*\u30002',
    '1\u2028+\u20292',
    '(5 + 3) * 2',
    '10 / (2 + 3)',
    'sqrt(25) + 5',
    '2 ^ 3 + 10',
    '(15 + 5) / 2',
    '2 * sqrt(9)',
    '2 ^ (3) ^ 2',
    'sqrt((3+1)*4)',
  ])('accepts %j', (expression) => {
    expect(validateExpressionSyntax(expression)).toBeNull()
  })
})

describe('semantically invalid but syntactically valid expressions pass to the backend', () => {
  it.each([
    '1 / 0',
    '1/0',
    'sqrt(-4)',
    'sqrt(-1)',
    '10 ^ 309',
    '10^309',
    '0 ^ -1',
    '0^-1',
    '(-8) ^ (1/3)',
    '(-2) ^ 0.5',
    'sqrt(1-2)',
    '2 ^ 1024',
    '1/(0.1-0.1)',
    '10 ^ 308 * 10',
  ])('returns null for %j (backend evaluates it)', (expression) => {
    expect(validateExpressionSyntax(expression)).toBeNull()
  })
})

describe('empty expressions', () => {
  it.each([
    { name: 'empty string', input: '' },
    { name: 'spaces', input: '   ' },
    { name: 'tabs and newlines', input: '\t\n' },
    { name: 'unicode whitespace', input: '\u00a0\u2003' },
  ])('rejects $name as "Expression is empty" at position 0', ({ input }) => {
    expectInvalid({ input, message: 'Expression is empty', position: 0 })
  })
})

describe('lexical errors: invalid characters', () => {
  it.each<InvalidCase>([
    { name: 'at sign', input: '@', message: "Invalid character '@'", position: 1 },
    { name: 'ampersand between numbers', input: '2 & 3', message: "Invalid character '&'", position: 3 },
    { name: 'unicode multiplication sign', input: '2 × 3', message: "Invalid character '×'", position: 3 },
    { name: 'unicode radical sign', input: '√9', message: "Invalid character '√'", position: 1 },
    { name: 'comma thousands separator', input: '1,000', message: "Invalid character ','", position: 2 },
    { name: 'equals sign', input: '1 = 2', message: "Invalid character '='", position: 3 },
    { name: 'dollar sign', input: '1 + $', message: "Invalid character '$'", position: 5 },
    { name: 'single quote uses Go %q escaping', input: "1 + '", message: `Invalid character '\\''`, position: 5 },
    { name: 'double quote uses Go %q quoting', input: '1 + "', message: `Invalid character '"'`, position: 5 },
    { name: 'backslash is escaped', input: '\\', message: `Invalid character '\\\\'`, position: 1 },
    { name: 'control character is escaped', input: '\x01', message: `Invalid character '\\x01'`, position: 1 },
    { name: 'DEL is escaped', input: '\x7f', message: `Invalid character '\\x7f'`, position: 1 },
    { name: 'zero-width space is escaped', input: '\u200b', message: `Invalid character '\\u200b'`, position: 1 },
    { name: 'BOM is not Go whitespace', input: '\ufeff', message: `Invalid character '\\ufeff'`, position: 1 },
    { name: 'rune position after multibyte rune', input: 'é + @', message: "Invalid character '@'", position: 5 },
    { name: 'unicode symbol after operator', input: '1 + 😀', message: "Invalid character '😀'", position: 5 },
    { name: 'astral rune is one position', input: '😀', message: "Invalid character '😀'", position: 1 },
    { name: 'tokenizer error beats earlier identifier error', input: 'π + @', message: "Invalid character '@'", position: 5 },
    { name: 'combining mark is printable but invalid', input: 'e\u0301', message: "Invalid character '\u0301'", position: 2 },
    { name: 'non-ASCII digit cannot start a number', input: '٣', message: "Invalid character '٣'", position: 1 },
    {
      name: 'lone surrogate becomes U+FFFD like the JSON round-trip',
      input: '\ud800',
      message: "Invalid character '\ufffd'",
      position: 1,
    },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('lexical errors: invalid numbers', () => {
  it.each<InvalidCase>([
    { name: 'lone decimal point', input: '.', message: 'Invalid number', position: 1 },
    { name: 'spaced lone decimal point', input: ' .', message: 'Invalid number', position: 2 },
    { name: 'decimal point after operator', input: '1+.', message: 'Invalid number', position: 3 },
    { name: 'decimal point before space', input: '1 + . ', message: 'Invalid number', position: 5 },
    { name: 'decimal point before identifier', input: '.x', message: 'Invalid number', position: 1 },
    {
      name: 'two decimal points',
      input: '1.2.3',
      message: 'Invalid number: multiple decimal points',
      position: 4,
    },
    {
      name: 'consecutive decimal points',
      input: '3..2',
      message: 'Invalid number: multiple decimal points',
      position: 3,
    },
    {
      name: 'only decimal points',
      input: '..',
      message: 'Invalid number: multiple decimal points',
      position: 2,
    },
    {
      name: 'trailing second decimal point',
      input: '1.2.',
      message: 'Invalid number: multiple decimal points',
      position: 4,
    },
    {
      name: 'leading dot with second dot',
      input: '.5.5',
      message: 'Invalid number: multiple decimal points',
      position: 3,
    },
    {
      name: 'second dot deep in expression',
      input: '1 + 2.3.4',
      message: 'Invalid number: multiple decimal points',
      position: 8,
    },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('numeric literal range (float64)', () => {
  it('accepts a 308-digit literal', () => {
    expect(validateExpressionSyntax('9'.repeat(308))).toBeNull()
  })

  it.each<InvalidCase>([
    {
      name: '309-digit integer overflows at the number start',
      input: '9'.repeat(309),
      code: 'numeric_overflow',
      message: 'Number is out of range for float64',
      position: 1,
    },
    {
      name: 'fractional literal overflow reports the number start',
      input: `${'9'.repeat(309)}.5`,
      code: 'numeric_overflow',
      message: 'Number is out of range for float64',
      position: 1,
    },
    {
      name: 'overflow position follows leading whitespace',
      input: `1 + ${'9'.repeat(400)}`,
      code: 'numeric_overflow',
      message: 'Number is out of range for float64',
      position: 5,
    },
    {
      name: '1e309 written out overflows',
      input: `1${'0'.repeat(309)}`,
      code: 'numeric_overflow',
      message: 'Number is out of range for float64',
      position: 1,
    },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })

  it('accepts a tiny literal that underflows to zero without error', () => {
    expect(validateExpressionSyntax(`0.${'0'.repeat(400)}1`)).toBeNull()
  })
})

describe('syntax errors: unexpected end of expression', () => {
  it.each<InvalidCase>([
    { name: 'trailing plus', input: '1+', message: 'Unexpected end of expression', position: 3 },
    { name: 'trailing minus', input: '1-', message: 'Unexpected end of expression', position: 3 },
    { name: 'trailing star', input: '1*', message: 'Unexpected end of expression', position: 3 },
    { name: 'trailing slash', input: '1/', message: 'Unexpected end of expression', position: 3 },
    { name: 'trailing caret', input: '1^', message: 'Unexpected end of expression', position: 3 },
    { name: 'lone minus', input: '-', message: 'Unexpected end of expression', position: 2 },
    { name: 'lone open paren', input: '(', message: 'Unexpected end of expression', position: 2 },
    { name: 'open paren with operator', input: '(1+', message: 'Unexpected end of expression', position: 4 },
    { name: 'incomplete negative exponent', input: '2^-', message: 'Unexpected end of expression', position: 4 },
    { name: 'sqrt with open paren only', input: 'sqrt(', message: 'Unexpected end of expression', position: 6 },
    { name: 'trailing operator after space', input: '1+ ', message: 'Unexpected end of expression', position: 4 },
    { name: 'operator chain at end', input: '1+-', message: 'Unexpected end of expression', position: 4 },
    { name: 'sqrt argument operator at end', input: 'sqrt(2+', message: 'Unexpected end of expression', position: 8 },
    { name: 'division then open paren', input: '10 / (', message: 'Unexpected end of expression', position: 7 },
    { name: 'multiplication then open paren', input: '2*(', message: 'Unexpected end of expression', position: 4 },
    { name: 'operator after sqrt call', input: 'sqrt(9)+', message: 'Unexpected end of expression', position: 9 },
    { name: 'spaced lone minus', input: '  -  ', message: 'Unexpected end of expression', position: 6 },
    { name: 'spaced trailing caret', input: '2 ^', message: 'Unexpected end of expression', position: 4 },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('syntax errors: unexpected tokens', () => {
  it.each<InvalidCase>([
    { name: 'lone closing paren', input: ')', message: "Unexpected token ')'", position: 1 },
    { name: 'empty parens', input: '()', message: "Unexpected token ')'", position: 2 },
    { name: 'empty parens with space', input: '( )', message: "Unexpected token ')'", position: 3 },
    { name: 'leading star', input: '*2', message: "Unexpected token '*'", position: 1 },
    { name: 'leading slash', input: '/2', message: "Unexpected token '/'", position: 1 },
    { name: 'leading caret', input: '^2', message: "Unexpected token '^'", position: 1 },
    { name: 'leading percent', input: '%2', message: "Unexpected token '%'", position: 1 },
    { name: 'leading plus', input: '+5', message: "Unexpected token '+'", position: 1 },
    { name: 'double plus', input: '2++3', message: "Unexpected token '+'", position: 3 },
    { name: 'minus then plus', input: '2-+3', message: "Unexpected token '+'", position: 3 },
    { name: 'plus exponent', input: '2^+3', message: "Unexpected token '+'", position: 3 },
    { name: 'plus then star at end', input: '1+*', message: "Unexpected token '*'", position: 3 },
    { name: 'double star', input: '1**2', message: "Unexpected token '*'", position: 3 },
    { name: 'double slash', input: '1//2', message: "Unexpected token '/'", position: 3 },
    { name: 'double caret', input: '1^^2', message: "Unexpected token '^'", position: 3 },
    { name: 'spaced add then multiply', input: '2 + * 3', message: "Unexpected token '*'", position: 5 },
    { name: 'spaced double multiply', input: '2 ** 3', message: "Unexpected token '*'", position: 4 },
    { name: 'spaced double power', input: '2 ^ ^ 3', message: "Unexpected token '^'", position: 5 },
    { name: 'number then number', input: '1 2', message: "Unexpected token '2'", position: 3 },
    { name: 'three numbers', input: '2 3 4', message: "Unexpected token '3'", position: 3 },
    { name: 'number then number after operator', input: '1 + 2 3', message: "Unexpected token '3'", position: 7 },
    { name: 'implicit multiplication paren', input: '2(3)', message: "Unexpected token '('", position: 2 },
    { name: 'implicit multiplication spaced paren', input: '2 (3)', message: "Unexpected token '('", position: 3 },
    { name: 'implicit multiplication after group', input: '(1)(2)', message: "Unexpected token '('", position: 4 },
    { name: 'implicit multiplication sqrt', input: '2sqrt(9)', message: "Unexpected token 'sqrt'", position: 2 },
    { name: 'implicit multiplication spaced sqrt', input: '2 sqrt(9)', message: "Unexpected token 'sqrt'", position: 3 },
    {
      name: 'implicit multiplication after sqrt call',
      input: 'sqrt(9)sqrt(4)',
      message: "Unexpected token 'sqrt'",
      position: 8,
    },
    { name: 'trailing identifier', input: '2foo', message: "Unexpected token 'foo'", position: 2 },
    { name: 'scientific notation', input: '1e3', message: "Unexpected token 'e3'", position: 2 },
    { name: 'scientific notation decimal', input: '1.5e3', message: "Unexpected token 'e3'", position: 4 },
    { name: 'number then function call', input: '2sin(1)', message: "Unexpected token 'sin'", position: 2 },
    { name: 'spaced number then function call', input: '2 sin(1)', message: "Unexpected token 'sin'", position: 3 },
    { name: 'extra closing paren', input: '1)', message: "Unexpected token ')'", position: 2 },
    { name: 'extra closing paren after group', input: '(1+2))', message: "Unexpected token ')'", position: 6 },
    { name: 'spaced extra closing paren', input: '1 + 2)', message: "Unexpected token ')'", position: 6 },
    { name: 'modulo unsupported', input: '5%2', message: "Unexpected token '2'", position: 3 },
    { name: 'spaced modulo unsupported', input: '5 % 2', message: "Unexpected token '2'", position: 5 },
    { name: 'percent then spaced number', input: '1% 2', message: "Unexpected token '2'", position: 4 },
    { name: 'number after sqrt call', input: 'sqrt(9) 2', message: "Unexpected token '2'", position: 9 },
    { name: 'sqrt trailing close paren', input: 'sqrt(9))', message: "Unexpected token ')'", position: 8 },
    { name: 'sqrt empty argument', input: 'sqrt()', message: "Unexpected token ')'", position: 6 },
    { name: 'sqrt trailing plus', input: 'sqrt(9+)', message: "Unexpected token ')'", position: 8 },
    { name: 'sqrt leading star', input: 'sqrt(*9)', message: "Unexpected token '*'", position: 6 },
    { name: 'sqrt lone minus', input: 'sqrt(-)', message: "Unexpected token ')'", position: 7 },
    { name: 'group trailing plus', input: '(1+)', message: "Unexpected token ')'", position: 4 },
    { name: 'spaced add then close paren', input: '2 + )', message: "Unexpected token ')'", position: 5 },
    { name: 'number then leading-dot decimal', input: '2 .5', message: "Unexpected token '.5'", position: 3 },
    { name: 'number then decimal number', input: '2 3.5', message: "Unexpected token '3.5'", position: 3 },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('syntax errors: parentheses', () => {
  it.each<InvalidCase>([
    { name: 'unclosed paren', input: '(1', message: "Expected ')'", position: 3 },
    { name: 'unclosed expression', input: '(1 + 2', message: "Expected ')'", position: 7 },
    { name: 'unclosed outer paren', input: '((1 + 2) * 3', message: "Expected ')'", position: 13 },
    { name: 'unclosed nested paren', input: '((1)', message: "Expected ')'", position: 5 },
    { name: 'unclosed paren after operator', input: '1 + (2', message: "Expected ')'", position: 7 },
    { name: 'unclosed sqrt argument', input: 'sqrt(9', message: "Expected ')'", position: 7 },
    { name: 'unclosed nested sqrt argument', input: 'sqrt((9)', message: "Expected ')'", position: 9 },
    { name: 'unclosed spaced sqrt argument', input: 'sqrt (9', message: "Expected ')'", position: 8 },
    { name: 'unclosed paren around sqrt', input: '(sqrt(9)', message: "Expected ')'", position: 9 },
    { name: 'unclosed paren after percent', input: '(50%', message: "Expected ')'", position: 5 },
    { name: 'number instead of close paren', input: '(1 2)', message: "Expected ')'", position: 4 },
    { name: 'number instead of close paren after operator', input: '(1+2 3)', message: "Expected ')'", position: 6 },
    { name: 'spaced number instead of close paren', input: '(1 + 2 3)', message: "Expected ')'", position: 8 },
    { name: 'identifier instead of close paren', input: '(1 foo)', message: "Expected ')'", position: 4 },
    { name: 'number after sqrt argument', input: 'sqrt(9 8)', message: "Expected ')'", position: 8 },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('syntax errors: sqrt call', () => {
  it.each<InvalidCase>([
    { name: 'bare sqrt at end', input: 'sqrt', message: "Expected '(' after 'sqrt'", position: 5 },
    { name: 'sqrt followed by number', input: 'sqrt 9', message: "Expected '(' after 'sqrt'", position: 6 },
    { name: 'sqrt followed by expression', input: 'sqrt 9 + 1', message: "Expected '(' after 'sqrt'", position: 6 },
    { name: 'sqrt followed by number then paren', input: 'sqrt 9(3)', message: "Expected '(' after 'sqrt'", position: 6 },
    { name: 'sqrt followed by plus', input: 'sqrt+1', message: "Expected '(' after 'sqrt'", position: 5 },
    { name: 'sqrt followed by close paren', input: 'sqrt)', message: "Expected '(' after 'sqrt'", position: 5 },
    { name: 'sqrt followed by identifier', input: 'sqrt foo', message: "Expected '(' after 'sqrt'", position: 6 },
    { name: 'sqrt followed by sqrt', input: 'sqrt sqrt(9)', message: "Expected '(' after 'sqrt'", position: 6 },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('unknown functions and identifiers', () => {
  it.each<InvalidCase>([
    { name: 'bare identifier', input: 'x', message: "Unknown function or identifier 'x'", position: 1 },
    { name: 'word identifier', input: 'foo', message: "Unknown function or identifier 'foo'", position: 1 },
    { name: 'unknown function call', input: 'sin(1)', message: "Unknown function or identifier 'sin'", position: 1 },
    { name: 'uppercase sqrt', input: 'SQRT(9)', message: "Unknown function or identifier 'SQRT'", position: 1 },
    { name: 'mixed case sqrt', input: 'Sqrt(9)', message: "Unknown function or identifier 'Sqrt'", position: 1 },
    { name: 'sqrt prefix identifier', input: 'sqrtx(9)', message: "Unknown function or identifier 'sqrtx'", position: 1 },
    { name: 'sqrt with digit suffix', input: 'sqrt2', message: "Unknown function or identifier 'sqrt2'", position: 1 },
    { name: 'unicode identifier pi', input: 'π', message: "Unknown function or identifier 'π'", position: 1 },
    { name: 'underscore identifier', input: '_x', message: "Unknown function or identifier '_x'", position: 1 },
    { name: 'identifier with digits', input: 'log10(100)', message: "Unknown function or identifier 'log10'", position: 1 },
    { name: 'identifier then call', input: 'foo(1)+2', message: "Unknown function or identifier 'foo'", position: 1 },
    { name: 'identifier after addition', input: '1+foo', message: "Unknown function or identifier 'foo'", position: 3 },
    { name: 'identifier after spaced addition', input: '2 + foo', message: "Unknown function or identifier 'foo'", position: 5 },
    { name: 'identifier in parentheses', input: '(foo)', message: "Unknown function or identifier 'foo'", position: 2 },
    { name: 'identifier after operator in group', input: '(1 + pi)', message: "Unknown function or identifier 'pi'", position: 6 },
    { name: 'identifier in sqrt argument', input: 'sqrt(foo)', message: "Unknown function or identifier 'foo'", position: 6 },
    {
      name: 'identifier after operator in sqrt argument',
      input: 'sqrt(1+foo)',
      message: "Unknown function or identifier 'foo'",
      position: 8,
    },
    { name: 'unicode identifier in sqrt argument', input: 'sqrt(π)', message: "Unknown function or identifier 'π'", position: 6 },
    { name: 'identifier as power exponent', input: '2^foo', message: "Unknown function or identifier 'foo'", position: 3 },
    { name: 'function call as power exponent', input: '2^sin(1)', message: "Unknown function or identifier 'sin'", position: 3 },
    { name: 'identifier nested in sqrt', input: 'sqrt(sin(1))', message: "Unknown function or identifier 'sin'", position: 6 },
    { name: 'identifier after leading spaces', input: '  2 + bar', message: "Unknown function or identifier 'bar'", position: 7 },
    { name: 'single letter e', input: 'e', message: "Unknown function or identifier 'e'", position: 1 },
    { name: 'unicode letter e acute', input: 'é', message: "Unknown function or identifier 'é'", position: 1 },
    {
      name: 'unicode letter after operator',
      input: '1+é',
      message: "Unknown function or identifier 'é'",
      position: 3,
    },
    {
      name: 'identifier may continue with unicode digits',
      input: 'x٣',
      message: "Unknown function or identifier 'x٣'",
      position: 1,
    },
  ])('$name', (testCase) => {
    expectInvalid(testCase)
  })
})

describe('positions count unicode code points', () => {
  it('counts a multibyte identifier as one rune before a syntax error', () => {
    expect(validateExpressionSyntax('π+1')).toEqual({
      code: 'invalid_expression',
      message: "Unknown function or identifier 'π' at position 1",
      position: 1,
    })
  })

  it('reports the rune position of a multibyte identifier after an operator', () => {
    expect(validateExpressionSyntax('1 + π 2')).toEqual({
      code: 'invalid_expression',
      message: "Unknown function or identifier 'π' at position 5",
      position: 5,
    })
  })

  it('reports a position after an astral symbol', () => {
    expect(validateExpressionSyntax('😀 + 1')).toEqual({
      code: 'invalid_expression',
      message: "Invalid character '😀' at position 1",
      position: 1,
    })
  })
})

describe('deep inputs stay stack-safe (iterative validation)', () => {
  it('accepts 8,000 nested parentheses', () => {
    expect(validateExpressionSyntax(`${'('.repeat(8000)}1${')'.repeat(8000)}`)).toBeNull()
  })

  it('accepts 16,000 unary minuses before an operand', () => {
    expect(validateExpressionSyntax(`${'-'.repeat(16000)}5`)).toBeNull()
  })

  it('accepts 1,000 nested sqrt calls', () => {
    expect(validateExpressionSyntax(`${'sqrt('.repeat(1000)}1${')'.repeat(1000)}`)).toBeNull()
  })

  it('accepts 8,000 additive terms', () => {
    expect(validateExpressionSyntax(Array.from({ length: 8000 }, () => '1').join(' + '))).toBeNull()
  })

  it('accepts a 400-operator percent chain', () => {
    expect(validateExpressionSyntax(`1${'%'.repeat(400)}`)).toBeNull()
  })

  it('rejects 2,000 unclosed parens at EOF without overflowing the stack', () => {
    expectInvalid({
      input: '('.repeat(2000),
      message: 'Unexpected end of expression',
      position: 2001,
    })
  })

  it('rejects 16,000 unary minuses with a missing operand at EOF', () => {
    expectInvalid({
      input: '-'.repeat(16000),
      message: 'Unexpected end of expression',
      position: 16001,
    })
  })

  it('rejects 1,000 unclosed sqrt groups around an operand', () => {
    expectInvalid({
      input: `${'sqrt('.repeat(1000)}1`,
      message: "Expected ')'",
      position: 5002,
    })
  })

  it('rejects 1,000 nested sqrt calls missing a final close paren', () => {
    expectInvalid({
      input: `${'sqrt('.repeat(1000)}1${')'.repeat(999)}`,
      message: "Expected ')'",
      position: 6001,
    })
  })
})

describe('corpus edge cases (Go whitespace, identifiers, literals)', () => {
  it.each([
    { name: 'NEL (U+0085) is Go whitespace and yields an empty expression', input: '\u0085' },
    { name: 'line separator (U+2028) is Go whitespace', input: '\u2028' },
    { name: 'paragraph separator (U+2029) is Go whitespace', input: '\u2029' },
    { name: 'narrow no-break space (U+202F) is Go whitespace', input: '\u202f' },
    { name: 'medium mathematical space (U+205F) is Go whitespace', input: '\u205f' },
    { name: 'ogham space mark (U+1680) is Go whitespace', input: '\u1680' },
  ])('$name', ({ input }) => {
    expectInvalid({ input, message: 'Expression is empty', position: 0 })
  })

  it('accepts Go whitespace between tokens, including NEL and no-break space', () => {
    expect(validateExpressionSyntax('1\u0085+\u00a02')).toBeNull()
  })

  it('treats U+180E as an invalid character, not whitespace', () => {
    expectInvalid({
      input: '\u180e',
      message: "Invalid character '\\u180e'",
      position: 1,
    })
  })

  it('treats a leading-zero literal as a valid number', () => {
    expect(validateExpressionSyntax(`${'0'.repeat(400)}1`)).toBeNull()
  })

  it('reads 0x10 as number 0 followed by identifier x10', () => {
    expectInvalid({ input: '0x10', message: "Unexpected token 'x10'", position: 2 })
  })

  it('reads 1_000 as number 1 followed by identifier _000', () => {
    expectInvalid({ input: '1_000', message: "Unexpected token '_000'", position: 2 })
  })

  it('reports the rune position of @ after an astral identifier', () => {
    expectInvalid({
      input: '𝕏 + @',
      message: "Invalid character '@'",
      position: 5,
    })
  })

  it('reports lexical errors before earlier parser errors', () => {
    expectInvalid({ input: '2 + * @', message: "Invalid character '@'", position: 7 })
    expectInvalid({
      input: 'foo 1.2.3',
      message: 'Invalid number: multiple decimal points',
      position: 8,
    })
    expectInvalid({
      input: `foo ${'9'.repeat(309)}`,
      message: 'Number is out of range for float64',
      position: 5,
      code: 'numeric_overflow',
    })
  })

  it('keeps percent postfix valid after numbers and groups', () => {
    for (const expression of ['1/0%', '(1/0)%', '200 * 10%', '(50)%', 'sqrt(16)%', '2^3%']) {
      expect(validateExpressionSyntax(expression), expression).toBeNull()
    }
  })
})

describe('getIssueSelection maps rune positions to UTF-16 selection ranges', () => {
  it('selects the offending rune after an astral symbol (rune 5 -> UTF-16 index 5)', () => {
    const expression = '𝕏 + @'
    expect(expression.length).toBe(6)
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    expect(issue.position).toBe(5)
    expect(getIssueSelection(expression, issue)).toEqual({ start: 5, end: 6 })
    expect(expression.slice(5, 6)).toBe('@')
  })

  it('selects an astral rune with both surrogate units', () => {
    const expression = '😀 + 1'
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    expect(getIssueSelection(expression, issue)).toEqual({ start: 0, end: 2 })
  })

  it('collapses the caret at the end for EOF errors', () => {
    const expression = '1 + ('
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    expect(issue.position).toBe(6)
    expect(getIssueSelection(expression, issue)).toEqual({ start: 5, end: 5 })
  })

  it('collapses the caret at the end for empty/whitespace input', () => {
    expect(getIssueSelection('', { code: 'invalid_expression', message: 'Expression is empty', position: 0 })).toEqual({
      start: 0,
      end: 0,
    })
    expect(
      getIssueSelection('   ', { code: 'invalid_expression', message: 'Expression is empty', position: 0 }),
    ).toEqual({ start: 3, end: 3 })
  })

  it('selects a lone surrogate as one UTF-16 unit', () => {
    const expression = '\ud800'
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    expect(issue.position).toBe(1)
    expect(getIssueSelection(expression, issue)).toEqual({ start: 0, end: 1 })
  })

  it('maps a BMP rune after an astral rune correctly', () => {
    const expression = '𝕏 + 2 + @'
    // runes: 𝕏(1) space(2) +(3) space(4) 2(5) space(6) +(7) space(8) @(9)
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    expect(issue.position).toBe(9)
    expect(getIssueSelection(expression, issue)).toEqual({ start: 9, end: 10 })
    expect(expression.slice(9, 10)).toBe('@')
  })
})
