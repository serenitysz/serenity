package correctness

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoIdenticalOperands reports an operator that has the same on both sides, which leaves nothing for it to
// do. In a chain of && or ||, it is enough that two of the operands are the same.
func NoIdenticalOperands(runner *rules.Runner, node ast.Node) {
	n := node.(*ast.BinaryExpr)

	switch n.Op {
	case token.EQL, token.NEQ, token.SUB, token.QUO:
		if !runner.IsSameCode(n.X, n.Y) || isLiteral(n.X) || mayBeFloat(runner, n.X) {
			return
		}
	case token.LSS, token.GTR, token.LEQ, token.GEQ, token.REM, token.AND, token.OR, token.XOR, token.AND_NOT:
		if !runner.IsSameCode(n.X, n.Y) {
			return
		}
	case token.LAND, token.LOR:
		if !isInChain(runner, n) {
			return
		}
	default:
		return
	}

	// What is between two operands of a chain can change them.
	if scope.IsPure(runner, n) {
		runner.Report(n.Y.Pos(), rules.Issue{ArgStr1: n.Op.String()})
	}
}

// isInChain reports whether the right side of a && or a || is also one of the operands before it.
func isInChain(runner *rules.Runner, n *ast.BinaryExpr) bool {
	for left := n.X; ; {
		chain, ok := left.(*ast.BinaryExpr)
		if !ok || chain.Op != n.Op {
			return runner.IsSameCode(left, n.Y)
		}

		if runner.IsSameCode(chain.Y, n.Y) {
			return true
		}

		left = chain.X
	}
}

// isLiteral reports whether an operand has no name. Two of them say that a type is comparable, or show how a
// number comes about.
func isLiteral(x ast.Expr) bool {
	switch ast.Unparen(x).(type) {
	case *ast.BasicLit, *ast.CompositeLit:
		return true
	}

	return false
}

// mayBeFloat reports whether an operand can be a floating-point number: one that is not equal to itself is
// not a number, and one minus itself is zero unless it is infinite.
func mayBeFloat(runner *rules.Runner, x ast.Expr) bool {
	types := scope.Types{Runner: runner}
	if name := types.Basic(runner.Stack, x); name != "" {
		return strings.HasPrefix(name, "float") || strings.HasPrefix(name, "complex")
	}

	types = scope.Types{Runner: runner}

	switch types.Underlying(types.Of(runner.Stack, x)).(type) {
	case nil:
		_, isCall := x.(*ast.CallExpr) // a pure one is nearly always about a text
		return !isCall
	case *ast.Ident, *ast.SelectorExpr: // a type parameter, or a type of another package
		return true
	default:
		return false
	}
}
