package style

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoSingleCaseSwitch reports a switch with only one case, of one value or type.
func NoSingleCaseSwitch(runner *rules.Runner, node ast.Node) {
	if clause := onlyCase(runner, node); clause != nil {
		runner.ReportFixable(node.Pos(), rules.Issue{}, asIf(runner, node, clause))
	}
}

// onlyCase returns the case of the switch being visited that an if can stand for, or nil. A break in it
// would then end something else.
func onlyCase(runner *rules.Runner, node ast.Node) *ast.CaseClause {
	list := switchBody(node).List
	if len(list) != 1 {
		return nil
	}

	clause := list[0].(*ast.CaseClause)
	if len(clause.List) != 1 || len(clause.Body) == 0 || flow.Breaks(clause, labelOf(runner)) {
		return nil
	}

	return clause
}

// switchBody returns the body of a switch, with or without types.
func switchBody(node ast.Node) *ast.BlockStmt {
	if s, ok := node.(*ast.SwitchStmt); ok {
		return s.Body
	}

	return node.(*ast.TypeSwitchStmt).Body
}

// labelOf returns the label of the statement being visited, or "".
func labelOf(runner *rules.Runner) string {
	if labeled, ok := runner.Parent.(*ast.LabeledStmt); ok {
		return labeled.Label.Name
	}

	return ""
}

// asIf returns the edit that makes an if of a switch with one case, or nil when another header is not enough
// for that.
func asIf(runner *rules.Runner, node ast.Node, clause *ast.CaseClause) *rules.Edit {
	var cond string

	switch s := node.(type) {
	case *ast.SwitchStmt:
		cond = valueCond(runner, s, clause.List[0])
	case *ast.TypeSwitchStmt:
		cond = typeCond(runner, s, clause)
	}

	if cond == "" {
		return nil
	}

	return runner.Replace(node.Pos(), clause.Colon+1, "if "+cond+" {")
}

// valueCond returns the header of an if for the only value of a switch, or "" for one whose brace would open
// the block of the if.
func valueCond(runner *rules.Runner, stmt *ast.SwitchStmt, value ast.Expr) (cond string) {
	if has[*ast.CompositeLit](value, nil) {
		return ""
	}

	if cond = runner.Code(value); stmt.Tag != nil {
		cond = operand(runner, stmt.Tag) + " == " + operand(runner, value)
	}

	if stmt.Init != nil {
		cond = runner.Code(stmt.Init) + "; " + cond
	}

	return cond
}

// typeCond is valueCond for the only type of a switch. An if has room for one statement before its
// condition, which needs a name for whether the type is the right one.
func typeCond(runner *rules.Runner, stmt *ast.TypeSwitchStmt, clause *ast.CaseClause) string {
	isOk := func(id *ast.Ident) bool { return id.Name == "ok" }
	if stmt.Init != nil || scope.IsNamed(clause.List[0], "nil") || has(clause, isOk) {
		return ""
	}

	name, value := "_", stmt.Assign
	if assign, ok := value.(*ast.AssignStmt); ok {
		name, value = runner.Code(assign.Lhs[0]), &ast.ExprStmt{X: assign.Rhs[0]}
	}

	x := value.(*ast.ExprStmt).X.(*ast.TypeAssertExpr).X

	return name + ", ok := " + runner.Code(x) + ".(" + runner.Code(clause.List[0]) + "); ok"
}

// operand returns the code of an expression as a comparison needs it.
func operand(runner *rules.Runner, expr ast.Expr) string {
	binary, ok := expr.(*ast.BinaryExpr)
	if ok && binary.Op.Precedence() <= token.EQL.Precedence() {
		return "(" + runner.Code(expr) + ")"
	}

	return runner.Code(expr)
}

// has reports whether a node has one of a type inside, of those that is reports, or any without it.
func has[N ast.Node](node ast.Node, is func(N) bool) (found bool) {
	ast.Inspect(node, func(n ast.Node) bool {
		match, ok := n.(N)
		found = found || ok && (is == nil || is(match))

		return !found
	})

	return found
}
