package style

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

type PreferIncDecRule struct {
	Severity rules.Severity
}

func (r *PreferIncDecRule) Name() string {
	return "prefer-inc-dec"
}

func (r *PreferIncDecRule) Targets() []ast.Node {
	return []ast.Node{(*ast.AssignStmt)(nil)}
}

func (r *PreferIncDecRule) Run(runner *rules.Runner, node ast.Node) {
	stmt := node.(*ast.AssignStmt)

	// Only x += 1 and x -= 1 have an ++ or -- form; x = 1 and x := 1 set a value.
	var op string

	switch stmt.Tok {
	case token.ADD_ASSIGN:
		op = "++"
	case token.SUB_ASSIGN:
		op = "--"
	default:
		return
	}

	if len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
		return
	}

	lit, ok := stmt.Rhs[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.INT || lit.Value != "1" {
		return
	}

	if runner.Stopped() {
		return
	}

	issue := rules.Issue{
		ArgStr1:  rules.PackContext2(rules.ExprName(stmt.Lhs[0]), rules.CurrentFunctionName(runner)),
		ID:       rules.PreferIncDecID,
		Severity: r.Severity,
	}

	runner.ReportFixable(stmt.Pos(), issue, runner.Replace(stmt.Lhs[0].End(), stmt.End(), op))
}
