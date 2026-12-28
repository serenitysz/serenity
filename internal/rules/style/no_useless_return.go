package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// NoUselessReturn reports a return at the end of a function without results, which ends there without it
// too.
func NoUselessReturn(runner *rules.Runner, node ast.Node) {
	ret := node.(*ast.ReturnStmt)
	if len(ret.Results) > 0 || runner.CurrentFunc.HasNamedResults {
		return
	}

	switch runner.Ancestor(rules.Grandparent).(type) {
	case *ast.FuncDecl, *ast.FuncLit:
	default:
		return
	}

	if list := flow.List(runner.Parent); list[len(list)-1] == ast.Stmt(ret) && isReached(runner, list) {
		runner.ReportFixable(ret.Pos(), rules.Issue{}, dropLast(runner, ret))
	}
}
