package bestpractices

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// NoUnusedParams returns the check for the parameters that a function does not use, but for those whose
// name matches a pattern in allow.
func NoUnusedParams(allow []string) rules.Check {
	allowed := rules.CompilePatterns(allow)

	return func(runner *rules.Runner, node ast.Node) {
		id := node.(*ast.Ident)

		if fn, ok := runner.Parent.(*ast.FuncDecl); ok && isReceiver(fn, id) || isUnwritten(runner) ||
			allowed.Match(id.Name) {
			return
		}

		runner.Report(id.Pos(), rules.Issue{ArgStr1: id.Name})
	}
}

func isReceiver(fn *ast.FuncDecl, id *ast.Ident) bool {
	return fn.Recv != nil && slices.ContainsFunc(fn.Recv.List, func(f *ast.Field) bool {
		return slices.Contains(f.Names, id)
	})
}

// isUnwritten reports whether the function that is the parent of the node being visited only panics,
// which says that its code is still to come.
func isUnwritten(runner *rules.Runner) bool {
	var body *ast.BlockStmt

	switch fn := runner.Parent.(type) {
	case *ast.FuncDecl:
		body = fn.Body
	case *ast.FuncLit:
		body = fn.Body
	}

	return len(body.List) == 1 && flow.Of(runner, body.List[0]) == flow.Panic
}
