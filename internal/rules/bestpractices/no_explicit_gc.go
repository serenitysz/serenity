package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoExplicitGC reports a call of runtime.GC. A test can need one, to see what is left after it.
func NoExplicitGC(runner *rules.Runner, node ast.Node) {
	if call := node.(*ast.CallExpr); scope.Is(runner, call.Fun, "runtime", "GC") && !runner.IsTest() {
		runner.Report(call.Pos(), rules.Issue{})
	}
}
