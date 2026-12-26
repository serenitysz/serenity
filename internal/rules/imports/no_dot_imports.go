package imports

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoDotImportsRule struct {
	Severity rules.Severity
}

func (r *NoDotImportsRule) Name() string {
	return "no-dot-imports"
}

func (r *NoDotImportsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ImportSpec)(nil)}
}

func (r *NoDotImportsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	importSpec := node.(*ast.ImportSpec)

	if importSpec.Name != nil && importSpec.Name.Name == "." {
		runner.Report(importSpec.Name.NamePos, rules.Issue{
			ArgStr1:  rules.ImportPath(importSpec),
			ID:       rules.NoDotImportsID,
			Severity: r.Severity,
		})
	}
}
