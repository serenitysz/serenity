package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoDeferInLoop reports a defer in a loop that can run it more than once.
func NoDeferInLoop(runner *rules.Runner, node ast.Node) {
	if runner.LoopDepth > 0 && !leavesLoops(runner) {
		runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.CurrentFunctionName(runner)})
	}
}
