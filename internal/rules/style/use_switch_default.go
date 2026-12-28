package style

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// UseSwitchDefault reports a switch that does not say what happens when no case matches. When every case
// leaves, that is what the code after the switch is for, and one with a single case is an if.
func UseSwitchDefault(runner *rules.Runner, node ast.Node) {
	body := switchBody(node)

	if len(body.List) > 1 && !slices.ContainsFunc(body.List, isDefault) &&
		!flow.EveryCaseEnds(runner, body, labelOf(runner)) {
		runner.Report(node.Pos(), rules.Issue{})
	}
}

func isDefault(clause ast.Stmt) bool { return clause.(*ast.CaseClause).List == nil }
