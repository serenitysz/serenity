package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxFuncLines returns the check for functions with more lines than limit.
func MaxFuncLines(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		fn := node.(*ast.FuncDecl)
		if fn.Body == nil {
			return
		}

		if lines := runner.Lines(fn); lines > limit {
			runner.Report(fn.Pos(), rules.Issue{ArgStr1: fn.Name.Name, ArgInt1: uint32(limit), ArgInt2: uint32(lines)})
		}
	}
}
