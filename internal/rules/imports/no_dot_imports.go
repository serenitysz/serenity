package imports

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoDotImports returns the check for an import of all the names of a package into the file. The packages in
// allow can have one.
func NoDotImports(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		spec := node.(*ast.ImportSpec)
		if spec.Name == nil || spec.Name.Name != "." {
			return
		}

		if path := rules.ImportPath(spec); rules.ClosestImport(allow, path) == "" {
			runner.Report(spec.Name.NamePos, rules.Issue{ArgStr1: path})
		}
	}
}
