package correctness

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The messages of NoRedundantBoolIf.
const (
	returnsCondition = iota
	returnsOpposite
	assignsCondition
	assignsOpposite
)

// anyBool stands for the type of a comparison, which is the one that is asked for.
const anyBool = "any bool type"

// NoRedundantBoolIf reports an if that gives true when its condition is true and false when it is not, or
// the other way around.
func NoRedundantBoolIf(runner *rules.Runner, node ast.Node) {
	stmt := node.(*ast.IfStmt)

	choice, ok := flow.BoolChoice(runner, stmt)
	if !ok {
		return
	}

	kind, code, exact := returnsCondition, runner.Code(ast.Unparen(stmt.Cond)), true
	if !choice.Value {
		kind = returnsOpposite
		code, exact = flow.Opposite(runner, stmt.Cond)
	}

	from, to := boolType(runner, stmt.Cond), ""
	if choice.To == nil {
		code, to = "return "+code, resultType(runner)
	} else {
		kind += assignsCondition
		code, to = runner.Code(choice.To)+" = "+code, boolType(runner, choice.To)
	}

	issue, fix := rules.Issue{ArgInt1: uint32(kind)}, runner.Replace(stmt.Pos(), choice.End, code)
	fits := from == anyBool || from == to && to != ""

	switch {
	case fits && exact && keepsOrder(runner, stmt.Cond, choice.To):
		runner.ReportFixable(stmt.Pos(), issue, fix)
	case fits || from == "" || to == "":
		runner.ReportUnsafeFixable(stmt.Pos(), issue, fix)
	default:
		runner.Report(stmt.Pos(), issue) // it needs a conversion
	}
}

// boolType returns the name of the type of a condition, or of a variable that can have the value of one. It
// is "" when the code does not tell.
func boolType(runner *rules.Runner, expr ast.Expr) string {
	expr = ast.Unparen(expr)
	if e, ok := expr.(*ast.BinaryExpr); ok && e.Op.Precedence() == token.EQL.Precedence() {
		return anyBool
	}

	if isBool(runner.Stack, expr) {
		return "bool"
	}

	if not, ok := expr.(*ast.UnaryExpr); ok && not.Op == token.NOT {
		expr = not.X
	}

	types := scope.Types{Runner: runner}

	return rules.ExprName(types.Of(runner.Stack, expr))
}

// resultType returns the name of the type that the function around the node being visited returns, or "" for
// more than one.
func resultType(runner *rules.Runner) string {
	for _, node := range slices.Backward(runner.Stack) {
		var results *ast.FieldList

		switch fn := node.(type) {
		case *ast.FuncDecl:
			results = fn.Type.Results
		case *ast.FuncLit:
			results = fn.Type.Results
		default:
			continue
		}

		if results.NumFields() == 1 {
			return rules.ExprName(results.List[0].Type)
		}

		break
	}

	return ""
}

// keepsOrder reports whether nothing changes when a condition, which came before the variable that gets its
// value, now comes after the index in list[i], for one. The variable is nil for a return.
func keepsOrder(runner *rules.Runner, cond, to ast.Expr) bool {
	_, isName := to.(*ast.Ident)
	return to == nil || isName || scope.IsPure(runner, to) && scope.IsPure(runner, cond)
}
