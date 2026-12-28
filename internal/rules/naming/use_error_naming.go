package naming

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseErrorNaming reports a package-level error whose name does not start with Err, or with err when only
// the package can use it.
func UseErrorNaming(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ValueSpec)
	if runner.CurrentFunc.Name != "" || len(spec.Values) != len(spec.Names) {
		return
	}

	for i, id := range spec.Names {
		call, ok := spec.Values[i].(*ast.CallExpr)
		if !ok || id.Name == "_" || !rules.IsErrorConstructor(call) {
			continue
		}

		prefix := "err"
		if id.IsExported() {
			prefix = "Err"
		}

		if strings.HasPrefix(id.Name, prefix) {
			continue
		}

		name := strings.TrimLeft(id.Name, "_")
		name = strings.TrimSuffix(strings.TrimSuffix(name, "Error"), "Err")

		runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, prefix+title(name))})
	}
}
