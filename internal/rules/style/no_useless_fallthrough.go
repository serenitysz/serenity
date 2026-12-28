package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// maxCaseWidth is how long a line with the values of several cases can get before the next one goes below.
const maxCaseWidth = 100

// NoUselessFallthrough reports a case that only falls through to the next one, which can list the values of
// both. With a comment, it says something of its own values, and the conditions of a switch without a value
// may be easier to read apart.
func NoUselessFallthrough(runner *rules.Runner, node ast.Node) {
	stmt := node.(*ast.SwitchStmt)
	if stmt.Tag == nil {
		return
	}

	var (
		above *ast.CaseClause
		width int // of the line of the values up to here
	)

	for _, s := range stmt.Body.List {
		clause := s.(*ast.CaseClause)
		values := int(clause.Colon - clause.Case)

		between := ", "
		if width += values; above == nil || width > maxCaseWidth {
			between, width = ","+runner.LineBreak(), values
		}

		if above != nil && clause.List != nil {
			if fix := joinCases(runner, above, clause, between); fix != nil {
				runner.ReportFixable(above.Body[0].Pos(), rules.Issue{}, fix)
			}
		}

		if above = nil; clause.List != nil && len(clause.Body) == 1 && flow.FallsThrough(clause.Body) {
			above = clause
		}
	}
}

// joinCases returns the edit that makes one case of two, or nil when there is a comment in the first one.
func joinCases(runner *rules.Runner, first, second *ast.CaseClause, between string) *rules.Edit {
	if rules.HasComment(runner.Text(first.Pos(), first.Colon)) {
		return nil
	}

	return runner.Replace(first.Colon, second.List[0].Pos(), between)
}
