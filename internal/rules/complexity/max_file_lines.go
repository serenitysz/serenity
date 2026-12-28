package complexity

import (
	"go/ast"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// SkipComments is the value of skip that asks for the comments of a file.
const SkipComments = "comments"

// MaxFileLines returns the check for files with more lines than limit, without the kinds of lines in skip.
func MaxFileLines(limit int, skip []string) rules.Check {
	without := strings.ReplaceAll(strings.Join(skip, " and "), "-", " ")
	comments, blank := slices.Contains(skip, SkipComments), slices.Contains(skip, "blank-lines")

	return func(runner *rules.Runner, node ast.Node) {
		count := runner.TokenFile().LineCount()
		if count <= limit {
			return
		}

		if len(skip) > 0 {
			lines := countLines(runner)

			switch {
			case comments && blank:
				count = lines.code
			case comments:
				count -= lines.comments + lines.gaps
			default:
				count = lines.code + lines.comments
			}
		}

		if count > limit {
			runner.Report(node.(*ast.File).Package, rules.Issue{
				ArgStr1: without, ArgInt1: uint32(limit), ArgInt2: uint32(count),
			})
		}
	}
}
