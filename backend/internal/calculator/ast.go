package calculator

// node is implemented by every AST node. The interface is sealed to this
// package; the evaluator switches over the concrete node types.
type node interface {
	node()
}

// binaryOp is an infix arithmetic operator.
type binaryOp int

const (
	opAdd binaryOp = iota
	opSub
	opMul
	opDiv
	opPow
)

// String returns the operator symbol.
func (op binaryOp) String() string {
	switch op {
	case opAdd:
		return "+"
	case opSub:
		return "-"
	case opMul:
		return "*"
	case opDiv:
		return "/"
	case opPow:
		return "^"
	default:
		return "?"
	}
}

// numberNode is a numeric literal. value is already validated as finite by the
// tokenizer; pos is the 1-based rune position of its first digit or point.
type numberNode struct {
	value float64
	pos   int
}

// unaryNode is a unary minus applied to operand. pos is the '-' position.
type unaryNode struct {
	operand node
	pos     int
}

// percentNode divides its operand by 100. pos is the '%' position.
type percentNode struct {
	operand node
	pos     int
}

// sqrtNode is the square root of operand. pos is the 1-based rune position of
// the 'sqrt' identifier, which is the position reported for domain errors.
type sqrtNode struct {
	operand node
	pos     int
}

// binaryNode joins two operands with an infix operator. pos is the operator
// position, used for runtime error reporting.
type binaryNode struct {
	op    binaryOp
	left  node
	right node
	pos   int
}

func (*numberNode) node()  {}
func (*unaryNode) node()   {}
func (*percentNode) node() {}
func (*sqrtNode) node()    {}
func (*binaryNode) node()  {}
