package naming

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoRestrictedCharacters returns the check for the names, that of the package among them, with one of some
// characters.
func NoRestrictedCharacters(characters []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		id, ok := node.(*ast.Ident)
		if !ok {
			id = node.(*ast.File).Name
		}

		for _, character := range characters {
			if strings.Contains(id.Name, character) {
				runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, character)})
				return
			}
		}
	}
}
