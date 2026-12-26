package linter

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// constUse is a set of the ways a variable is used that decide whether it can be a constant.
type constUse uint8

const (
	// usedChanged: assigned, incremented, addressed or the receiver of a method.
	usedChanged constUse = 1 << iota
	// The others matter for some values only. Go computes a constant expression when it
	// compiles, and rejects one that divides by zero, overflows its type or cuts a fraction.
	usedNegated
	usedAsDivisor
	usedInArithmetic
	usedAsInt
	usedAsSmallInt
)

// maxSmallInt is the largest value that every integer type holds.
const maxSmallInt = 127

// allows reports whether c compiles as a constant, given how the package uses it.
func (c *constCand) allows(uses constUse) bool {
	if uses&usedChanged != 0 {
		return false
	}

	value, isNumber := rules.NumberValue(c.value)
	if !isNumber {
		return true
	}

	switch {
	case uses&usedAsDivisor != 0 && value == 0,
		uses&usedAsInt != 0 && value != float64(int64(value)),
		uses&usedAsSmallInt != 0 && value > maxSmallInt:
		return false
	}

	return uses&(usedNegated|usedInArithmetic) == 0 || c.typ == nil || hasWideType(c.typ)
}

// hasWideType reports whether typ is a type that arithmetic on small numbers, negative ones
// included, does not overflow.
func hasWideType(typ ast.Expr) bool {
	id, ok := typ.(*ast.Ident)
	if !ok {
		return false
	}

	switch id.Name {
	case "int", "int32", "int64", "rune", "float32", "float64":
		return true
	}

	return false
}

// unary walks &x, which may change x, -x and the other operators.
func (w *constWalker) unary(e *ast.UnaryExpr) {
	if e.Op == token.AND {
		w.mutateExpr(e.X)
		return
	}

	if e.Op == token.SUB {
		w.useOperand(e.X, usedNegated)
	}

	w.expr(e.X)
}

// binary records how a binary expression uses the variables that are its operands.
func (w *constWalker) binary(e *ast.BinaryExpr) {
	switch e.Op {
	case token.QUO, token.REM:
		w.useOperand(e.Y, usedAsDivisor)
	case token.ADD, token.SUB, token.MUL, token.SHL:
		// The result is a constant only when the other operand is one too.
		if mayBeConstant(e.Y) {
			w.useOperand(e.X, usedInArithmetic)
		}

		if mayBeConstant(e.X) {
			w.useOperand(e.Y, usedInArithmetic)
		}
	}
}

func mayBeConstant(expr ast.Expr) bool {
	switch ast.Unparen(expr).(type) {
	case *ast.BasicLit, *ast.Ident:
		return true
	}

	return false
}

// conversion records the variable that call converts to an integer type, if it does.
func (w *constWalker) conversion(call *ast.CallExpr) {
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || len(call.Args) != 1 {
		return
	}

	switch fn.Name {
	case "int", "int64", "uint", "uint64", "uintptr":
		w.useOperand(call.Args[0], usedAsInt)
	case "int8", "int16", "int32", "rune", "uint8", "uint16", "uint32", "byte":
		w.useOperand(call.Args[0], usedAsInt|usedAsSmallInt)
	}
}

func (w *constWalker) useOperand(expr ast.Expr, how constUse) {
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok {
		w.use(id, how)
	}
}
