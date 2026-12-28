package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoDeferredCallChains reports a defer of what a call returns, as in defer f()(): f runs at once.
func NoDeferredCallChains(runner *rules.Runner, node ast.Node) {
	if first, ok := ast.Unparen(node.(*ast.DeferStmt).Call.Fun).(*ast.CallExpr); ok {
		runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.ExprName(first.Fun)})
	}
}
