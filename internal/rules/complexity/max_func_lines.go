package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxFuncLines returns the check for functions with more lines than limit, without the kinds of lines in skip.
func MaxFuncLines(limit int, skip []string) rules.Check {
	without := namesOf(skip)

	return func(runner *rules.Runner, node ast.Node) {
		fn := node.(*ast.FuncDecl)
		if fn.Body == nil {
			return
		}

		count := runner.Lines(fn)
		if count > limit && len(skip) > 0 {
			count = linesWithout(skip, countLines(runner, fn.Pos(), fn.End()))
		}

		if count > limit {
			runner.Report(fn.Pos(), rules.Issue{
				ArgStr1: rules.PackContext2(fn.Name.Name, without), ArgInt1: uint32(limit), ArgInt2: uint32(count),
			})
		}
	}
}
