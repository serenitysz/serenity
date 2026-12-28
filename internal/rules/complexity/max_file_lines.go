package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxFileLines returns the check for files with more lines than limit, without the kinds of lines in skip.
func MaxFileLines(limit int, skip []string) rules.Check {
	without := namesOf(skip)

	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		count := runner.TokenFile().LineCount()
		if count > limit && len(skip) > 0 {
			count = linesWithout(skip, runner, file.FileStart, file.FileEnd)
		}

		if count > limit {
			runner.Report(file.Package, rules.Issue{
				ArgStr1: without, ArgInt1: uint32(limit), ArgInt2: uint32(count),
			})
		}
	}
}
