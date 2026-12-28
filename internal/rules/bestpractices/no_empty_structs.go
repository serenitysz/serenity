package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoEmptyStructs reports a named struct without fields.
func NoEmptyStructs(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.TypeSpec)

	if st, ok := spec.Type.(*ast.StructType); ok && len(st.Fields.List) == 0 {
		runner.Report(st.Pos(), rules.Issue{ArgStr1: spec.Name.Name})
	}
}
