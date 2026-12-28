package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxParams returns the check for functions with more parameters than limit.
func MaxParams(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		fn := node.(*ast.FuncDecl)

		if count := fn.Type.Params.NumFields(); count > limit {
			runner.Report(fn.Pos(), rules.Issue{ArgStr1: fn.Name.Name, ArgInt1: uint32(limit), ArgInt2: uint32(count)})
		}
	}
}
