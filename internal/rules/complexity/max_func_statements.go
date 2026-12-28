package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// CountStatements counts those of a block or of a clause. One with a body counts too, as do those in it.
func CountStatements(runner *rules.Runner, node ast.Node) {
	switch runner.Parent.(type) {
	case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt: // the block has clauses
	default:
		runner.Size.Statements += len(flow.List(node))
	}
}

// MaxFuncStatements returns the check for functions with more statements than limit.
func MaxFuncStatements(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		report(runner, node.(*ast.FuncDecl), runner.Size.Statements, limit)
	}
}
