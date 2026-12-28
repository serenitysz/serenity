package bestpractices

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The messages of NoUncheckedTypeAssertions.
const (
	panicsOnMismatch = iota
	ignoresMismatch
)

// NoUncheckedTypeAssertions returns the check for a type assertion that nothing asks whether it holds: x.(T)
// panics when it does not. With allowBlank, v, _ := x.(T) is a way to say that a zero value will do.
func NoUncheckedTypeAssertions(allowBlank bool) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		n := node.(*ast.TypeAssertExpr)
		if n.Type == nil {
			return // x.(type)
		}

		kind := uint32(panicsOnMismatch)

		parent := 1
		for isParen(runner.Ancestor(parent)) {
			parent++
		}

		if ok := second(runner.Ancestor(parent)); ok != nil {
			if allowBlank || !scope.IsNamed(ok, "_") || isAskedForNil(runner, parent) {
				return
			}

			kind = ignoresMismatch
		} else if isKnownToHold(runner, n) {
			return
		}

		// Not the start of the expression, which all the assertions of a chain have in common.
		runner.Report(n.Lparen, rules.Issue{ArgInt1: kind, ArgStr1: string(runner.Text(n.Type.Pos(), n.Type.End()))})
	}
}

func isParen(n ast.Node) bool {
	_, ok := n.(*ast.ParenExpr)
	return ok
}

// second returns the second name of a statement that gets two values from one expression, or nil.
func second(stmt ast.Node) ast.Expr {
	const pair = 2

	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if len(s.Lhs) == pair && len(s.Rhs) == 1 {
			return s.Lhs[1]
		}
	case *ast.ValueSpec:
		if len(s.Names) == pair && len(s.Values) == 1 {
			return s.Names[1]
		}
	}

	return nil
}

// isAskedForNil reports whether the assertion is as in if v, _ := x.(*T); v != nil. assign is the depth of the
// statement that has it.
func isAskedForNil(runner *rules.Runner, assign int) bool {
	stmt, ok := runner.Ancestor(assign + 1).(*ast.IfStmt)
	if !ok || stmt.Init != runner.Ancestor(assign) {
		return false
	}

	cond, ok := ast.Unparen(stmt.Cond).(*ast.BinaryExpr)
	for ok && cond.Op == token.LAND {
		cond, ok = ast.Unparen(cond.X).(*ast.BinaryExpr)
	}

	return ok && cond.Op == token.NEQ && scope.IsNamed(cond.Y, "nil")
}

// isKnownToHold reports whether an assertion is under a type switch or an if that asked the same, or after one that
// left when it did not hold.
func isKnownToHold(runner *rules.Runner, n *ast.TypeAssertExpr) bool {
	const toClause = 2 // the body of the switch is between them

	for i, node := range runner.Stack {
		switch s := node.(type) {
		case *ast.TypeSwitchStmt:
			clause, ok := runner.Stack[min(i+toClause, len(runner.Stack)-1)].(*ast.CaseClause)
			if !ok {
				continue
			}

			isType := func(typ ast.Expr) bool { return runner.IsSameCode(typ, n.Type) }

			if x := switched(s); x != nil && runner.IsSameCode(x, n.X) && slices.ContainsFunc(clause.List, isType) {
				return true
			}
		case *ast.IfStmt:
			if ok, asked := answer(runner, s.Init, n); asked && !isWhereNot(s, ok, runner.Stack[i+1]) {
				return true
			}
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			if isAskedAbove(runner, flow.List(s), n) {
				return true
			}
		}
	}

	return false
}

// answer reports whether a statement asks for the same as an assertion, and returns the variable that says whether it
// holds, or nil when the statement panics too.
func answer(runner *rules.Runner, stmt ast.Stmt, n *ast.TypeAssertExpr) (ok ast.Expr, asked bool) {
	assign, isAssign := stmt.(*ast.AssignStmt)
	if !isAssign || len(assign.Rhs) != 1 {
		return nil, false
	}

	if x := ast.Unparen(assign.Rhs[0]); x == ast.Expr(n) || !runner.IsSameCode(x, n) {
		return nil, false
	}

	return second(assign), true
}

// isWhereNot reports whether a branch of an if only runs when a variable is false.
func isWhereNot(s *ast.IfStmt, variable ast.Expr, branch ast.Node) bool {
	if branch == ast.Node(s.Body) {
		return isNot(s.Cond, variable)
	}

	name, ok := variable.(*ast.Ident)

	return ok && branch == ast.Node(s.Else) && scope.IsNamed(s.Cond, name.Name)
}

// isNot reports whether a condition is the opposite of a variable.
func isNot(cond, variable ast.Expr) bool {
	not, isUnary := cond.(*ast.UnaryExpr)
	name, isName := variable.(*ast.Ident)

	return isUnary && isName && scope.IsNamed(not.X, name.Name)
}

// isAskedAbove reports whether one of the statements before an assertion asks the same, in an if or right above it,
// and the if leaves when it does not hold.
func isAskedAbove(runner *rules.Runner, list []ast.Stmt, n *ast.TypeAssertExpr) bool {
	for i, stmt := range list {
		question := stmt

		s, isIf := stmt.(*ast.IfStmt)
		if isIf {
			question = s.Init
		} else if i+1 < len(list) {
			s, isIf = list[i+1].(*ast.IfStmt)
		}

		if !isIf || s.End() > n.Pos() {
			continue
		}

		if ok, asked := answer(runner, question, n); asked && isNot(s.Cond, ok) &&
			flow.OfList(runner, s.Body.List) != flow.None {
			return true
		}
	}

	return false
}

// switched returns the x of switch x.(type), or nil.
func switched(s *ast.TypeSwitchStmt) ast.Expr {
	var x ast.Expr

	switch a := s.Assign.(type) {
	case *ast.ExprStmt:
		x = a.X
	case *ast.AssignStmt:
		x = a.Rhs[0]
	}

	if assertion, ok := x.(*ast.TypeAssertExpr); ok {
		return assertion.X
	}

	return nil
}
