package naming

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseImportAliasPattern returns the check for import aliases that do not match pattern, or that match one of deny.
func UseImportAliasPattern(pattern string, deny rules.Patterns) rules.Check {
	allowed := compilePattern(pattern)

	return func(runner *rules.Runner, node ast.Node) {
		spec := node.(*ast.ImportSpec)

		// _ and . are not names: they import a package for its effects or into the file's scope.
		if spec.Name == nil || spec.Name.Name == "_" || spec.Name.Name == "." {
			return
		}

		var denied uint32 // 1 picks the part of the message about it

		if allowed.match(spec.Name.Name) {
			if !deny.Match(spec.Name.Name) {
				return
			}

			denied = 1
		}

		runner.Report(spec.Pos(), rules.Issue{
			ArgStr1: rules.PackContext2(spec.Name.Name, rules.ImportPath(spec)), ArgInt1: denied,
		})
	}
}
