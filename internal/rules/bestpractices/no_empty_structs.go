package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoEmptyStructsRule struct {
	Severity rules.Severity
}

func (a *NoEmptyStructsRule) Name() string {
	return "no-empty-structs"
}

func (a *NoEmptyStructsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.TypeSpec)(nil)}
}

func (a *NoEmptyStructsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	t := node.(*ast.TypeSpec)
	st, ok := t.Type.(*ast.StructType)

	if !ok {
		return
	}

	if st.Fields == nil || len(st.Fields.List) == 0 {
		runner.Report(st.Pos(), rules.Issue{
			ID:       rules.NoEmptyStructsID,
			Severity: a.Severity,
			ArgStr1:  t.Name.Name,
		})
	}
}
