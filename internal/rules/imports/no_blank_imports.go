package imports

import (
	"bytes"
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoBlankImports reports an import of _ that nothing explains. In package main and in tests, everyone
// knows that it is there for its effects.
func NoBlankImports(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ImportSpec)

	if spec.Name == nil || spec.Name.Name != "_" || !runner.Importable() || followsBlank(runner, spec) ||
		isExplained(runner, spec) {
		return
	}

	runner.Report(spec.Pos(), rules.Issue{ArgStr1: rules.ImportPath(spec)})
}

// followsBlank reports whether the import in the line before is blank too: a comment is for them all.
func followsBlank(runner *rules.Runner, spec *ast.ImportSpec) bool {
	i := slices.Index(runner.File.Imports, spec)
	if i <= 0 {
		return false
	}

	before := runner.File.Imports[i-1]

	return before.Name != nil && before.Name.Name == "_" && !hasDirective(runner, before) &&
		bytes.Count(runner.Text(before.End(), spec.Pos()), []byte("\n")) == 1
}

// isExplained reports whether a comment, or what the file does, says why it has the import.
func isExplained(runner *rules.Runner, spec *ast.ImportSpec) bool {
	if hasDirective(runner, spec) {
		return true
	}

	start := spec.Pos()
	if gen, ok := runner.Parent.(*ast.GenDecl); ok && !gen.Lparen.IsValid() {
		start = gen.Pos()
	}

	return isReason(runner.RestOfLine(spec.End())) || isReason(runner.LineAbove(start))
}

// isReason reports whether a line has a comment, other than one that suppresses an issue.
func isReason(line []byte) bool {
	line = bytes.TrimSpace(line)

	return (rules.HasComment(line) || bytes.HasSuffix(line, []byte("*/"))) &&
		!bytes.Contains(line, []byte(rules.SuppressionMarker))
}

// hasDirective reports whether the file has a comment for the compiler that needs the import.
func hasDirective(runner *rules.Runner, spec *ast.ImportSpec) bool {
	directive := "//go:build tools" // the file is there to keep the tools of a module in its go.mod

	switch rules.ImportPath(spec) {
	case "embed":
		directive = "//go:embed "
	case "unsafe":
		directive = "//go:linkname "
	}

	return bytes.Contains(runner.Src, []byte(directive))
}
