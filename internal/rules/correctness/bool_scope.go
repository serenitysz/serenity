package correctness

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules/scope"
)

// maxBoolDepth bounds how many declarations isBool follows from one operand. It also stops
// cycles such as var a = !b; var b = !a, which do not compile but still parse.
const maxBoolDepth = 8

// isBool reports whether expr certainly has the predeclared type bool, from syntax alone.
// stack is the path from the file down to the node that contains expr.
//
// A comparison always yields an untyped bool. !x, x && y and x || y take the type of their
// operands, which may be a named type such as type B bool, so they are bool only when their
// operands are. An identifier is bool when the declaration it refers to says so.
func isBool(stack []ast.Node, expr ast.Expr) bool {
	return isBoolAt(stack, expr, 0)
}

func isBoolAt(stack []ast.Node, expr ast.Expr, depth int) bool {
	if depth > maxBoolDepth {
		return false
	}

	switch e := expr.(type) {
	case *ast.ParenExpr:
		return isBoolAt(stack, e.X, depth)
	case *ast.UnaryExpr:
		return e.Op == token.NOT && isBoolAt(stack, e.X, depth)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return true
		case token.LAND, token.LOR:
			return isBoolAt(stack, e.X, depth) && isBoolAt(stack, e.Y, depth)
		}
	case *ast.Ident:
		if e.Name == "true" || e.Name == "false" {
			return true
		}

		return identIsBool(stack, e, depth+1)
	}

	return false
}

// identIsBool reports whether the declaration ident refers to gives it type bool. It answers
// false when the declaration is not in the file or its type cannot be told without type
// checking.
func identIsBool(stack []ast.Node, ident *ast.Ident, depth int) bool {
	d, at := scope.Find(stack, ident)

	return d != nil && declaresBool(d, stack[:at+1], depth)
}

func declaresBool(d *scope.Declaration, stack []ast.Node, depth int) bool {
	switch {
	case d.CommaOk:
		return true
	case d.Type != nil:
		return scope.IsNamed(d.Type, "bool")
	case d.Value != nil:
		return isBoolAt(stack, d.Value, depth)
	}

	return false
}
