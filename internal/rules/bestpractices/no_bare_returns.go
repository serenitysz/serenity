package bestpractices

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoBareReturns returns the check for returns without the values of the named results. Functions of up
// to limit lines can have them.
func NoBareReturns(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		ret := node.(*ast.ReturnStmt)
		if !runner.CurrentFunc.HasNamedResults || len(ret.Results) > 0 ||
			limit > 0 && runner.Lines(currentFunc(runner)) <= limit {
			return
		}

		runner.Report(ret.Pos(), rules.Issue{ArgStr1: rules.CurrentFunctionName(runner)})
	}
}

// currentFunc returns the declaration or the literal of the function that has the node being visited.
func currentFunc(runner *rules.Runner) ast.Node {
	for _, node := range slices.Backward(runner.Stack) {
		switch node.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return node
		}
	}

	return runner.File
}
