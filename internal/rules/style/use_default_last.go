package style

import (
	"bytes"
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// UseDefaultLast reports a default with cases after it, unless a fallthrough needs it to be there.
func UseDefaultLast(runner *rules.Runner, node ast.Node) {
	body := switchBody(node)

	i := slices.IndexFunc(body.List, isDefault)
	if i < 0 || i == len(body.List)-1 || flow.FallsThrough(flow.List(body.List[i])) ||
		i > 0 && flow.FallsThrough(flow.List(body.List[i-1])) {
		return
	}

	runner.ReportFixable(body.List[i].Pos(), rules.Issue{}, moveLast(runner, body, i))
}

// moveLast returns the edits that put a clause after the last one, or nil when there is a comment around it
// or at the end: it may be about either of two clauses.
func moveLast(runner *rules.Runner, body *ast.BlockStmt, i int) *rules.Edit {
	clause, next, last := body.List[i], body.List[i+1], body.List[len(body.List)-1]

	above := body.Lbrace
	if i > 0 {
		above = body.List[i-1].End()
	}

	gap := runner.Text(clause.End(), next.Pos())
	if !bytes.Contains(gap, []byte("\n")) || rules.HasComment(gap) ||
		rules.HasComment(runner.Text(above, clause.Pos())) || rules.HasComment(runner.Text(last.End(), body.Rbrace)) {
		return nil
	}

	end := runner.Offset(last.End())

	return &rules.Edit{
		Start: runner.Offset(clause.Pos()), End: runner.Offset(next.Pos()),
		Next: &rules.Edit{Text: string(gap) + runner.Code(clause), Start: end, End: end},
	}
}
