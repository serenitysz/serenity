package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseConst reports the variables that the runner has as candidates for a constant.
func UseConst(runner *rules.Runner, node ast.Node) {
	if len(runner.ConstCandidates) == 0 {
		return
	}

	spec := node.(*ast.ValueSpec)

	for i, name := range spec.Names[:min(len(spec.Names), len(spec.Values))] {
		if _, ok := spec.Values[i].(*ast.BasicLit); !ok {
			continue
		}

		if _, ok := runner.ConstCandidates[name]; ok {
			runner.Report(name.Pos(), rules.Issue{
				ArgStr1: rules.PackContext2(name.Name, rules.CurrentFunctionName(runner)),
			})
		}
	}
}
