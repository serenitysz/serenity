package correctness

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// NoUnreachableCode reports the first statement of a block, or of a clause, that nothing gets to.
func NoUnreachableCode(runner *rules.Runner, node ast.Node) {
	list := flow.List(node)

	for i := 1; i < len(list); i++ {
		end := flow.Of(runner, list[i-1])
		if end == flow.None || isReached(runner, list[i], end) {
			continue
		}

		issue := rules.Issue{ArgInt1: uint32(end - flow.Return)}
		if end == flow.Panic || end == flow.Exit {
			issue.ArgStr1 = flow.Called(list[i-1])
		}

		runner.Report(list[i].Pos(), issue)

		return
	}
}

// isReached reports whether next can run after a statement with an end, or has to be there.
func isReached(runner *rules.Runner, next ast.Stmt, end flow.End) bool {
	switch s := next.(type) {
	case *ast.LabeledStmt, *ast.EmptyStmt:
		return true
	case *ast.ReturnStmt:
		return !end.Known()
	case *ast.ExprStmt:
		return !end.Known() && flow.Of(runner, s) == flow.Panic
	}

	return false
}
