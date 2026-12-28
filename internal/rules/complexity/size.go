package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// Start forgets what the rules counted before a function declaration, such as the literal of a variable of
// the package.
func Start(runner *rules.Runner, _ ast.Node) { runner.Size = rules.Size{} }

// report reports a function declaration that has more than limit of something.
func report(runner *rules.Runner, fn *ast.FuncDecl, count, limit int) {
	if count > limit {
		runner.Report(fn.Pos(), rules.Issue{ArgStr1: fn.Name.Name, ArgInt1: uint32(limit), ArgInt2: uint32(count)})
	}
}
