package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoUnusedReceivers returns the check for the receivers that a method does not use, but for those whose
// name matches a pattern in allow.
func NoUnusedReceivers(allow []string) rules.Check {
	allowed := rules.CompilePatterns(allow)

	return func(runner *rules.Runner, node ast.Node) {
		id := node.(*ast.Ident)

		fn, ok := runner.Parent.(*ast.FuncDecl)
		if !ok || !isReceiver(fn, id) || isUnwritten(runner) || allowed.Match(id.Name) {
			return
		}

		fix := runner.Replace(id.Pos(), fn.Recv.List[0].Type.Pos(), "")

		for _, stmt := range fn.Body.List {
			if assign, ok := stmt.(*ast.AssignStmt); ok && declares(assign, id.Name) {
				fix = nil // without the receiver, the name would get its type from the new value
			}
		}

		runner.ReportFixable(id.Pos(), rules.Issue{ArgStr1: id.Name}, fix)
	}
}
