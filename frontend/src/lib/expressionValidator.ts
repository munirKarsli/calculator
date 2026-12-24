/**
 * Syntax-only expression validator for the calculator.
 *
 * This mirrors `backend/internal/calculator` (tokenizer + parser) so the
 * browser can reject malformed input before making a request, with the same
 * error codes, messages, and 1-based Unicode code point positions as the Go
 * API. It never evaluates arithmetic: division by zero, domain errors, and
 * exponentiation overflow are left for the backend. The only non-syntax check
 * is a numeric literal outside the finite float64 range, which the Go
 * tokenizer reports as `numeric_overflow` before parsing.
 *
 * The Go grammar is:
 *   primary    := NUMBER | "(" expression ")" | "sqrt" "(" expression ")"
 *   postfix    := primary ("%")*
 *   power      := postfix ("^" unary)?
 *   unary      := "-" unary | power
 *   term       := unary (("*" | "/") unary)*
 *   expression := term (("+" | "-") term)*
 *
 * Precedence and associativity only matter for evaluation, so syntax validity
 * is decided by an iterative pushdown state machine (expect-operand /
 * after-operand + open-group depth) rather than recursive descent. This stays
 * O(n) and stack-safe for deep inputs (thousands of nested parentheses, unary
 * minuses, sqrt calls, or terms) while reproducing Go's messages and positions
 * exactly, including Go's error precedence.
 *
 * The tokenizer scans the whole input before parsing, so a lexical error
 * anywhere takes precedence over an earlier syntax error, exactly like Go.
 */

export type ExpressionValidationCode = 'invalid_expression' | 'numeric_overflow'

export interface ExpressionValidationIssue {
  code: ExpressionValidationCode
  /** Go-style message, with ` at position N` appended when position > 0. */
  message: string
  /** 1-based Unicode code point position; 0 for an empty expression. */
  position: number
}

/** UTF-16 selection range for a textarea `setSelectionRange` call. */
export interface ExpressionSelection {
  start: number
  end: number
}

interface Rune {
  cp: number
  text: string
}

const WHITESPACE_RE = /^\p{White_Space}$/u
const LETTER_RE = /^\p{L}$/u
const DIGIT_RE = /^\p{Nd}$/u
const PRINT_RE = /^[\p{L}\p{M}\p{N}\p{P}\p{S} ]$/u

/**
 * Go's unicode.IsPrint set: categories L, M, N, P, S plus ASCII space. Used to
 * reproduce Go's `%q` quoting for invalid characters.
 */

const REPLACEMENT_CHARACTER = 0xfffd

type TokenKind =
  | 'number'
  | 'identifier'
  | 'plus'
  | 'minus'
  | 'star'
  | 'slash'
  | 'caret'
  | 'percent'
  | 'lparen'
  | 'rparen'
  | 'eof'

interface Token {
  kind: TokenKind
  text: string
  position: number
}

const SINGLE_CHAR_TOKENS = new Map<number, TokenKind>([
  [0x2b, 'plus'], // +
  [0x2d, 'minus'], // -
  [0x2a, 'star'], // *
  [0x2f, 'slash'], // /
  [0x5e, 'caret'], // ^
  [0x25, 'percent'], // %
  [0x28, 'lparen'], // (
  [0x29, 'rparen'], // )
])

class ValidationFailure extends Error {
  readonly issue: ExpressionValidationIssue

  constructor(issue: ExpressionValidationIssue) {
    super(issue.message)
    this.name = 'ValidationFailure'
    this.issue = issue
  }
}

function fail(code: ExpressionValidationCode, rawMessage: string, position: number): never {
  const message = position > 0 ? `${rawMessage} at position ${position}` : rawMessage
  throw new ValidationFailure({ code, message, position })
}

/**
 * Converts the JS string to Unicode code points (Go runes). Unpaired
 * surrogates become U+FFFD, matching how Go's JSON decoder sees them after a
 * JSON round-trip, so positions and quoted characters stay in parity.
 */
function toRunes(input: string): Rune[] {
  const runes: Rune[] = []
  for (const character of input) {
    const cp = character.codePointAt(0) ?? REPLACEMENT_CHARACTER
    if (cp >= 0xd800 && cp <= 0xdfff) {
      runes.push({ cp: REPLACEMENT_CHARACTER, text: '\ufffd' })
    } else {
      runes.push({ cp, text: character })
    }
  }
  return runes
}

function isWhitespace(rune: Rune): boolean {
  return WHITESPACE_RE.test(rune.text)
}

function isLetter(rune: Rune): boolean {
  return LETTER_RE.test(rune.text)
}

function isDigit(rune: Rune): boolean {
  return DIGIT_RE.test(rune.text)
}

function isAsciiDigit(cp: number): boolean {
  return cp >= 0x30 && cp <= 0x39
}

function isIdentStart(rune: Rune): boolean {
  return isLetter(rune) || rune.cp === 0x5f // _
}

function isIdentPart(rune: Rune): boolean {
  return isLetter(rune) || isDigit(rune) || rune.cp === 0x5f
}

function hex(value: number, width: number): string {
  return value.toString(16).padStart(width, '0')
}

/**
 * Formats a rune the way Go's `%q` does in `fmt.Sprintf("Invalid character %q", r)`:
 * single-quoted when printable, with Go's escape sequences otherwise.
 */
function quoteGoRune(rune: Rune): string {
  const { cp, text } = rune
  if (cp === 0x27) return "'\\''" // '
  if (cp === 0x5c) return "'\\\\'" // \
  if (PRINT_RE.test(text)) return `'${text}'`
  switch (cp) {
    case 0x07:
      return "'\\a'"
    case 0x08:
      return "'\\b'"
    case 0x0c:
      return "'\\f'"
    case 0x0a:
      return "'\\n'"
    case 0x0d:
      return "'\\r'"
    case 0x09:
      return "'\\t'"
    case 0x0b:
      return "'\\v'"
    default:
      if (cp < 0x20 || cp === 0x7f) return `'\\x${hex(cp, 2)}'`
      if (cp < 0x10000) return `'\\u${hex(cp, 4)}'`
      return `'\\U${hex(cp, 8)}'`
  }
}

function tokenize(input: string): Token[] {
  const runes = toRunes(input)
  const tokens: Token[] = []
  let index = 0

  while (index < runes.length) {
    const rune = runes[index]
    if (!rune) break

    if (isWhitespace(rune)) {
      index += 1
      continue
    }

    const start = index
    const position = start + 1

    if (isAsciiDigit(rune.cp) || rune.cp === 0x2e) {
      let seenDot = false
      let seenDigit = false
      while (index < runes.length) {
        const current = runes[index]
        if (!current) break
        if (isAsciiDigit(current.cp)) {
          seenDigit = true
          index += 1
          continue
        }
        if (current.cp === 0x2e) {
          if (seenDot) {
            fail('invalid_expression', 'Invalid number: multiple decimal points', index + 1)
          }
          seenDot = true
          index += 1
          continue
        }
        break
      }
      if (!seenDigit) {
        fail('invalid_expression', 'Invalid number', position)
      }
      const text = runes
        .slice(start, index)
        .map((item) => item.text)
        .join('')
      if (!Number.isFinite(Number(text))) {
        fail('numeric_overflow', 'Number is out of range for float64', position)
      }
      tokens.push({ kind: 'number', text, position })
      continue
    }

    if (isIdentStart(rune)) {
      index += 1
      while (index < runes.length) {
        const current = runes[index]
        if (!current || !isIdentPart(current)) break
        index += 1
      }
      tokens.push({
        kind: 'identifier',
        text: runes
          .slice(start, index)
          .map((item) => item.text)
          .join(''),
        position,
      })
      continue
    }

    const kind = SINGLE_CHAR_TOKENS.get(rune.cp)
    if (kind) {
      tokens.push({ kind, text: rune.text, position })
      index += 1
      continue
    }

    fail('invalid_expression', `Invalid character ${quoteGoRune(rune)}`, position)
  }

  tokens.push({ kind: 'eof', text: '', position: runes.length + 1 })
  return tokens
}

function isBinaryOperator(kind: TokenKind): boolean {
  return kind === 'plus' || kind === 'minus' || kind === 'star' || kind === 'slash' || kind === 'caret'
}

/**
 * Iterative grammar-equivalent parser: a two-state pushdown machine tracking
 * whether an operand or an operator is expected and how many `(` / `sqrt(`
 * groups are still open. No recursion, no AST, no evaluation.
 */
function parseTokens(tokens: Token[]): void {
  // A token stream with only EOF means empty or Go-whitespace-only input.
  if (tokens.length === 1) {
    fail('invalid_expression', 'Expression is empty', 0)
  }

  const eofToken = tokens[tokens.length - 1] ?? { kind: 'eof', text: '', position: 1 }
  let index = 0
  let groups = 0
  let expectOperand = true
  const peek = (): Token => tokens[index] ?? eofToken

  for (;;) {
    const token = peek()

    if (expectOperand) {
      if (token.kind === 'eof') {
        // Includes unclosed groups whose innermost expression has no operand,
        // e.g. "(((" or "sqrt(": Go reports "Unexpected end of expression".
        fail('invalid_expression', 'Unexpected end of expression', token.position)
      }
      if (token.kind === 'minus') {
        // Unary minus chains: stay in the operand-expecting state.
        index += 1
        continue
      }
      if (token.kind === 'number') {
        index += 1
        // Postfix percent operators bind to the primary; consume them now so
        // the "after operand" state never sees a stray '%'.
        while (peek().kind === 'percent') {
          index += 1
        }
        expectOperand = false
        continue
      }
      if (token.kind === 'lparen') {
        index += 1
        groups += 1
        continue
      }
      if (token.kind === 'identifier') {
        if (token.text !== 'sqrt') {
          fail('invalid_expression', `Unknown function or identifier '${token.text}'`, token.position)
        }
        const open = tokens[index + 1] ?? eofToken
        if (open.kind !== 'lparen') {
          fail('invalid_expression', "Expected '(' after 'sqrt'", open.position)
        }
        index += 2
        groups += 1
        continue
      }
      // '+', '*', '/', '^', '%', ')' at operand position.
      fail('invalid_expression', `Unexpected token '${token.text}'`, token.position)
    }

    // After a complete primary (number/sqrt/paren plus any postfix '%').
    if (token.kind === 'eof') {
      if (groups === 0) {
        return
      }
      fail('invalid_expression', "Expected ')'", token.position)
    }
    if (token.kind === 'rparen') {
      if (groups === 0) {
        fail('invalid_expression', "Unexpected token ')'", token.position)
      }
      groups -= 1
      index += 1
      // A completed group is a primary and may carry postfix '%'.
      while (peek().kind === 'percent') {
        index += 1
      }
      continue
    }
    if (isBinaryOperator(token.kind)) {
      index += 1
      expectOperand = true
      continue
    }
    // Any other token after an operand is a syntax error. Inside a group this
    // is where Go's expectRParen fires (e.g. "(1 2)" -> Expected ')'); at the
    // top level the expression is complete and the token is left over.
    if (groups > 0) {
      fail('invalid_expression', "Expected ')'", token.position)
    }
    fail('invalid_expression', `Unexpected token '${token.text}'`, token.position)
  }
}

/**
 * Validates expression syntax without evaluating anything.
 *
 * Returns `null` when the expression is syntactically valid for the Go engine
 * (including semantically invalid expressions such as `1 / 0` or `sqrt(-4)`,
 * which the backend must evaluate). Otherwise returns a Go-compatible issue.
 */
export function validateExpressionSyntax(expression: string): ExpressionValidationIssue | null {
  try {
    parseTokens(tokenize(expression))
    return null
  } catch (error) {
    if (error instanceof ValidationFailure) {
      return error.issue
    }
    throw error
  }
}

/**
 * Maps a validation issue's 1-based rune position to a UTF-16 selection range
 * for a textarea. The offending rune is selected; EOF/empty issues collapse
 * the caret at the end of the field.
 */
export function getIssueSelection(
  expression: string,
  issue: ExpressionValidationIssue,
): ExpressionSelection {
  const runes = Array.from(expression)
  if (issue.position <= 0 || issue.position > runes.length) {
    return { start: expression.length, end: expression.length }
  }
  const target = runes[issue.position - 1]
  if (target === undefined) {
    return { start: expression.length, end: expression.length }
  }
  const start = runes.slice(0, issue.position - 1).join('').length
  return { start, end: start + target.length }
}
