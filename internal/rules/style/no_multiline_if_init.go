package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoMultilineIfInit reports an if whose first part, up to the semicolon, takes more than one line. That of an
// else if has no place above it to go to.
func NoMultilineIfInit(runner *rules.Runner, node ast.Node) {
	stmt := node.(*ast.IfStmt)
	if stmt.Init == nil {
		return
	}

	if above, ok := runner.Parent.(*ast.IfStmt); ok && above.Else == ast.Stmt(stmt) {
		return
	}

	if lines := runner.Lines(stmt.Init); lines > 1 {
		runner.Report(stmt.Init.Pos(), rules.Issue{ArgInt1: uint32(lines)})
	}
}
