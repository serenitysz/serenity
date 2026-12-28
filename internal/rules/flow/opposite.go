package flow

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// opposites has the operators of a condition and those of its opposite.
var opposites = map[token.Token]string{
	token.EQL: "!=", token.NEQ: "==", token.LSS: ">=", token.LEQ: ">", token.GTR: "<=", token.GEQ: "<",
	token.LAND: "||", token.LOR: "&&",
}

// Opposite returns the code of a condition, a part of the node being visited, turned around. It is "" for
// one that would need both && and ||, which is harder to read. It is not exact when both can be false: with
// numbers that may be NaN, x < y does not tell whether x >= y.
func Opposite(runner *rules.Runner, cond ast.Expr) (code string, exact bool) {
	cond = ast.Unparen(cond)

	switch c := cond.(type) {
	case *ast.UnaryExpr:
		if c.Op == token.NOT {
			return runner.Code(ast.Unparen(c.X)), true
		}
	case *ast.BinaryExpr:
		x, y, op := runner.Code(c.X), runner.Code(c.Y), opposites[c.Op]

		switch {
		case op == "":
			return "", false // the code does not compile
		case IsLogical(c):
			var exactX, exactY bool

			x, exactX = Opposite(runner, c.X)
			y, exactY = Opposite(runner, c.Y)
			exact = exactX && exactY

			if x == "" || y == "" || isGroup(c.X, c.Op) || isGroup(c.Y, c.Op) {
				return "", false
			}
		case c.Op == token.EQL || c.Op == token.NEQ:
			exact = true
		default:
			exact = isLen(c.X) || isLen(c.Y) || isNeverNaN(runner, c.X) || isNeverNaN(runner, c.Y)

			if c.Op == token.GTR && isLen(c.X) && y == "0" {
				op = "=="
			}
		}

		after := c.OpPos + token.Pos(len(c.Op.String()))

		return x + string(runner.Text(c.X.End(), c.OpPos)) + op + string(runner.Text(after, c.Y.Pos())) + y, exact
	}

	return "!" + runner.Code(cond), true
}

// IsLogical reports whether an expression joins two others with && or ||.
func IsLogical(expr ast.Expr) bool {
	e, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	return ok && (e.Op == token.LAND || e.Op == token.LOR)
}

// isGroup reports whether an operand of && or || is one of the other operator, or turns into one.
func isGroup(operand ast.Expr, op token.Token) bool {
	operand = ast.Unparen(operand)

	if not, ok := operand.(*ast.UnaryExpr); ok && not.Op == token.NOT {
		return IsLogical(not.X)
	}

	e, ok := operand.(*ast.BinaryExpr)

	return ok && e.Op != op && IsLogical(e)
}

// isNeverNaN reports whether an operand certainly has a type without NaN, which the other one has too.
func isNeverNaN(runner *rules.Runner, expr ast.Expr) bool {
	types := scope.Types{Runner: runner}
	typ, ok := types.Of(runner.Stack, expr).(*ast.Ident)

	return ok && rules.IsBasicType(typ.Name) && !strings.HasPrefix(typ.Name, "float")
}

// isLen reports whether an expression is a call of len or cap.
func isLen(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	return ok && (scope.IsNamed(call.Fun, "len") || scope.IsNamed(call.Fun, "cap"))
}
