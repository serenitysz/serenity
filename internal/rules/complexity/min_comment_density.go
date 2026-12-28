package complexity

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// MinCommentDensity returns the check for files where less than limit percent of the lines have a comment. Blank
// lines do not count.
func MinCommentDensity(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)
		if !declares(file) {
			return
		}

		const whole = 100

		lines := countLines(runner, file.FileStart, file.FileEnd)
		density := whole * (lines.comments + lines.both) / (lines.comments + lines.code)

		if density < limit {
			runner.Report(file.Package, rules.Issue{ArgInt1: uint32(limit), ArgInt2: uint32(density)})
		}
	}
}

// declares reports whether a file has more than a package clause and imports.
func declares(file *ast.File) bool {
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); !ok || gen.Tok != token.IMPORT {
			return true
		}
	}

	return false
}
