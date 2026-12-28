package errs

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseErrorLast reports a function that returns an error before other results. A bool can follow it: it
// says whether there was an error to get, as in v, ok := m[k].
func UseErrorLast(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)
	if fn.Type.Results.NumFields() == 0 {
		return
	}

	results := fn.Type.Results.List

	last := len(results) - 1
	if last > 0 && scope.IsNamed(results[last].Type, "bool") && len(results[last].Names) <= 1 {
		last--
	}

	if scope.IsNamed(results[last].Type, "error") {
		return
	}

	for _, result := range results[:last] {
		if scope.IsNamed(result.Type, "error") {
			runner.Report(result.Type.Pos(), rules.Issue{ArgStr1: fn.Name.Name})
			return
		}
	}
}
