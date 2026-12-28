package naming

import (
	"go/ast"
	"path/filepath"
	"regexp"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseFileNamePattern returns the check for files whose name does not match a pattern.
func UseFileNamePattern(pattern string) rules.Check {
	re := regexp.MustCompile(pattern)

	return func(runner *rules.Runner, node ast.Node) {
		if name := filepath.Base(runner.TokenFile().Name()); !re.MatchString(name) {
			runner.Report(node.(*ast.File).Package, rules.Issue{ArgStr1: name})
		}
	}
}
