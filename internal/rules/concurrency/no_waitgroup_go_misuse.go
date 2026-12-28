package concurrency

import (
	"cmp"
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// goMinor is the version of Go that brought WaitGroup.Go.
const goMinor = 25

// The messages of NoWaitgroupGoMisuse.
const (
	callsDone = iota
	panics
	misuses // how many there are
)

// NoWaitgroupGoMisuse reports a function given to the Go method of a sync.WaitGroup that calls Done, which Go
// does for it, or that panics, which it must not.
func NoWaitgroupGoMisuse(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Go" || len(call.Args) != 1 {
		return
	}

	lit, ok := call.Args[0].(*ast.FuncLit)
	if !ok || !runner.HasGo(goMinor) || !isWaitGroup(runner, sel.X) {
		return
	}

	var (
		wrong    [misuses]*ast.CallExpr
		deferred ast.Expr // the function of the last defer
		recovers bool
	)

	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return ast.Expr(n) == deferred // the others may run somewhere else
		case *ast.DeferStmt:
			deferred = n.Call.Fun
		case *ast.CallExpr:
			switch {
			case scope.IsNamed(n.Fun, "recover"):
				recovers = true
			case flow.Panics(runner, n):
				wrong[panics] = cmp.Or(wrong[panics], n)
			case isMethodOf(runner, n, sel.X, "Done"):
				wrong[callsDone] = cmp.Or(wrong[callsDone], n)
			}
		}

		return true
	})

	if recovers {
		wrong[panics] = nil
	}

	for kind, call := range wrong {
		if call != nil {
			runner.Report(call.Pos(), rules.Issue{ArgInt1: uint32(kind), ArgStr1: string(runner.Text(sel.X.Pos(), sel.X.End()))})
		}
	}
}

// isMethodOf reports whether an expression is a call of a method of x.
func isMethodOf(runner *rules.Runner, expr, x ast.Expr, name string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)

	return ok && sel.Sel.Name == name && runner.IsSameCode(sel.X, x)
}

func isWaitGroup(runner *rules.Runner, x ast.Expr) bool {
	return scope.IsOf(runner, x, "sync", "WaitGroup")
}
