package imports

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoDuplicateImports reports an import of a package that the file has already under another name.
func NoDuplicateImports(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ImportSpec)
	path := rules.ImportPath(spec)

	// Each import "C" has C code of its own.
	if path == "C" || !isNamed(spec) {
		return
	}

	for _, first := range runner.File.Imports {
		if first == spec {
			return
		}

		if rules.ImportPath(first) == path && isNamed(first) {
			name := ""
			if first.Name != nil {
				name = first.Name.Name
			}

			runner.Report(spec.Path.ValuePos, rules.Issue{ArgStr1: rules.PackContext2(path, name)})

			return
		}
	}
}

// isNamed reports whether an import gives the package a name. The others do something else: one with _ runs the
// package, and one with a dot takes its names.
func isNamed(spec *ast.ImportSpec) bool {
	return spec.Name == nil || spec.Name.Name != "_" && spec.Name.Name != "."
}
