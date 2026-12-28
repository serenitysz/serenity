package errs

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseErrorf reports errors.New(fmt.Sprintf(...)), and the methods of a test that get a Sprintf too.
func UseErrorf(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	printed, isNew := formatsFirst(runner, call)
	if printed == nil {
		return
	}

	name := rules.ExprName(call.Fun)
	instead, lost := name+"f", "fmt"

	if isNew {
		instead, lost = rules.ExprName(printed.Fun.(*ast.SelectorExpr).X)+".Errorf", "errors"
	}

	fix := runner.Replace(call.Pos(), printed.Lparen, instead).Then(runner.Replace(printed.End(), call.End(), ""))
	if !imports.CanDrop(runner, lost) {
		fix = nil
	}

	runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: rules.PackContext2(instead, name)}, fix)
}

// formatsFirst returns the fmt.Sprintf that is the only argument of a call which has a form that formats,
// or nil, and whether that is errors.New.
func formatsFirst(runner *rules.Runner, call *ast.CallExpr) (printed *ast.CallExpr, isNew bool) {
	if len(call.Args) != 1 {
		return nil, false
	}

	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}

	printed, ok = call.Args[0].(*ast.CallExpr)
	if !ok || !scope.Is(runner, printed.Fun, "fmt", "Sprintf") {
		return nil, false
	}

	switch fn.Sel.Name {
	case "New":
		if scope.Is(runner, fn, "errors", "New") {
			return printed, true
		}
	case "Error", "Fatal", "Log", "Skip":
		if scope.IsTesting(runner, fn.X) {
			return printed, false
		}
	}

	return nil, false
}
