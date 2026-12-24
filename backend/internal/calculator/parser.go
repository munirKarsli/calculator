package calculator

import "fmt"

// sqrtName is the only identifier the language recognises: the square root
// function. Identifiers are matched case-sensitively.
const sqrtName = "sqrt"

// parse turns a token stream (terminated by tokenEOF) into an expression AST.
//
// The grammar, from lowest to highest precedence, is:
//
//	expression := term (('+' | '-') term)*
//	term       := unary (('*' | '/') unary)*
//	unary      := '-' unary | power
//	power      := postfix ('^' unary)?
//	postfix    := primary ('%')*
//	primary    := NUMBER | '(' expression ')' | 'sqrt' '(' expression ')'
//
// The parser performs no arithmetic. Empty input and all syntax errors are
// reported as *Error values with a 1-based rune position (0 for empty input).
func parse(tokens []token) (node, error) {
	p := &parser{tokens: tokens}
	return p.parseRoot()
}

// parser is a recursive-descent parser over a token slice that ends in
// tokenEOF.
type parser struct {
	tokens []token
	pos    int
}

// peek returns the current token without consuming it.
func (p *parser) peek() token {
	return p.tokens[p.pos]
}

// advance consumes and returns the current token. The parser never calls
// advance on the EOF token, so pos always indexes a valid token.
func (p *parser) advance() token {
	tok := p.tokens[p.pos]
	p.pos++
	return tok
}

// parseRoot parses a complete expression and requires the input to be
// exhausted after it. An empty token stream is an "Expression is empty" error
// with position 0.
func (p *parser) parseRoot() (node, error) {
	if p.peek().kind == tokenEOF {
		return nil, newError(CodeInvalidExpression, "Expression is empty", 0)
	}

	expr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}

	if tok := p.peek(); tok.kind != tokenEOF {
		return nil, unexpectedTokenError(tok)
	}
	return expr, nil
}

// parseExpression parses additive terms, left-associatively:
//
//	expression := term (('+' | '-') term)*
func (p *parser) parseExpression() (node, error) {
	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for {
		tok := p.peek()
		if tok.kind != tokenPlus && tok.kind != tokenMinus {
			return left, nil
		}
		p.advance()

		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		op := opAdd
		if tok.kind == tokenMinus {
			op = opSub
		}
		left = &binaryNode{op: op, left: left, right: right, pos: tok.pos}
	}
}

// parseTerm parses multiplicative operands, left-associatively:
//
//	term := unary (('*' | '/') unary)*
func (p *parser) parseTerm() (node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		tok := p.peek()
		if tok.kind != tokenStar && tok.kind != tokenSlash {
			return left, nil
		}
		p.advance()

		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		op := opMul
		if tok.kind == tokenSlash {
			op = opDiv
		}
		left = &binaryNode{op: op, left: left, right: right, pos: tok.pos}
	}
}

// parseUnary parses a unary-minus chain or a power expression:
//
//	unary := '-' unary | power
//
// Unary minus binds looser than '^', so -2^2 is -(2^2). Because the right-hand
// side is itself a unary, chains such as --5 and -2^-2 are accepted.
func (p *parser) parseUnary() (node, error) {
	tok := p.peek()
	if tok.kind != tokenMinus {
		return p.parsePower()
	}
	p.advance()

	operand, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	return &unaryNode{operand: operand, pos: tok.pos}, nil
}

// parsePower parses exponentiation:
//
//	power := postfix ('^' unary)?
//
// The exponent is parsed as a unary expression, which makes '^' right-
// associative (2^3^2 is 2^(3^2)) and allows a negated exponent (2^-3).
func (p *parser) parsePower() (node, error) {
	base, err := p.parsePostfix()
	if err != nil {
		return nil, err
	}
	tok := p.peek()
	if tok.kind != tokenCaret {
		return base, nil
	}
	p.advance()

	exponent, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	return &binaryNode{op: opPow, left: base, right: exponent, pos: tok.pos}, nil
}

// parsePostfix parses a primary followed by zero or more postfix percent
// operators, applied left to right:
//
//	postfix := primary ('%')*
func (p *parser) parsePostfix() (node, error) {
	operand, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		tok := p.peek()
		if tok.kind != tokenPercent {
			return operand, nil
		}
		p.advance()
		operand = &percentNode{operand: operand, pos: tok.pos}
	}
}

// parsePrimary parses a number, a parenthesized expression, or a sqrt call:
//
//	primary := NUMBER | '(' expression ')' | 'sqrt' '(' expression ')'
//
// An identifier other than "sqrt" is an unknown-function error at the
// identifier position. A bare 'sqrt' must be followed by '('.
func (p *parser) parsePrimary() (node, error) {
	tok := p.peek()
	switch tok.kind {
	case tokenNumber:
		p.advance()
		return &numberNode{value: tok.value, pos: tok.pos}, nil

	case tokenLParen:
		p.advance()
		expr, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if err := p.expectRParen(); err != nil {
			return nil, err
		}
		return expr, nil

	case tokenIdent:
		p.advance()
		if tok.text != sqrtName {
			return nil, newError(CodeInvalidExpression, fmt.Sprintf("Unknown function or identifier '%s'", tok.text), tok.pos)
		}
		if next := p.peek(); next.kind != tokenLParen {
			return nil, newError(CodeInvalidExpression, "Expected '(' after 'sqrt'", next.pos)
		}
		p.advance() // consume '('

		operand, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if err := p.expectRParen(); err != nil {
			return nil, err
		}
		return &sqrtNode{operand: operand, pos: tok.pos}, nil

	case tokenEOF:
		return nil, newError(CodeInvalidExpression, "Unexpected end of expression", tok.pos)

	default:
		return nil, unexpectedTokenError(tok)
	}
}

// expectRParen consumes the closing parenthesis after a parenthesized
// expression or sqrt argument, or reports "Expected ')'" at the current token
// (which may be EOF).
func (p *parser) expectRParen() error {
	tok := p.peek()
	if tok.kind != tokenRParen {
		return newError(CodeInvalidExpression, "Expected ')'", tok.pos)
	}
	p.advance()
	return nil
}

// unexpectedTokenError reports a token that cannot appear at the current
// position. It is never called with the EOF token; incomplete expressions
// report "Unexpected end of expression" instead.
func unexpectedTokenError(tok token) *Error {
	return newError(CodeInvalidExpression, fmt.Sprintf("Unexpected token '%s'", tok.text), tok.pos)
}
