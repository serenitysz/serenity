package comments

import (
	"bytes"
	"go/ast"
	"regexp"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseFileHeader returns the check for files without a text above the package clause that matches a pattern, whose
// ^ and $ are the ends of a line.
func UseFileHeader(pattern string) rules.Check {
	header := regexp.MustCompile("(?m)" + pattern)

	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		above := bytes.TrimPrefix(runner.Src[:runner.Offset(file.Package)], []byte("\ufeff"))
		if bytes.IndexByte(above, '\r') >= 0 {
			above = bytes.ReplaceAll(above, []byte("\r\n"), []byte("\n"))
		}

		if !header.Match(above) {
			runner.Report(file.FileStart, rules.Issue{})
		}
	}
}
