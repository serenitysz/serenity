package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxFuncLines returns the check for functions with more lines than limit.
func MaxFuncLines(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if fn := node.(*ast.FuncDecl); fn.Body != nil {
			report(runner, fn, runner.Lines(fn), limit)
		}
	}
}
