package imports

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoDotImports reports an import of all the names of a package into the file.
func NoDotImports(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ImportSpec)

	if spec.Name != nil && spec.Name.Name == "." {
		runner.Report(spec.Name.NamePos, rules.Issue{ArgStr1: rules.ImportPath(spec)})
	}
}
