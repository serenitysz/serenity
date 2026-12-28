package correctness

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// mayBeInterface reports whether expr has an interface type, from the declarations of the
// package, or is the result of another package's function, whose type nothing here tells:
// v == true does not simplify to v then, since an interface is not a condition.
func mayBeInterface(runner *rules.Runner, expr ast.Expr) bool {
	types := scope.Types{Runner: runner}

	switch t := types.Underlying(types.Of(runner.Stack, expr)).(type) {
	case *ast.InterfaceType:
		return true
	case nil:
		return types.Foreign
	default:
		_, qualified := t.(*ast.SelectorExpr)
		return qualified
	}
}
