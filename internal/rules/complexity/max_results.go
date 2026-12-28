package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxResults returns the check for functions with more results than limit.
func MaxResults(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if fn := node.(*ast.FuncDecl); !isAskedFor(fn) {
			report(runner, fn, fn.Type.Results.NumFields(), limit)
		}
	}
}

// isAskedFor reports whether fn is a method that an interface of the standard library asks for, with its results:
// that of a color.Color, and that of a decimal for database/sql.
func isAskedFor(fn *ast.FuncDecl) bool {
	return fn.Recv != nil && (fn.Name.Name == "RGBA" || fn.Name.Name == "Decompose")
}
