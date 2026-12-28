package bestpractices

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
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

		if ok := second(runner.Parent); ok != nil {
			if allowBlank || !scope.IsNamed(ok, "_") || isAskedForNil(runner) {
				return
			}

			kind = ignoresMismatch
		} else if isKnownToHold(runner, n) {
			return
		}

		runner.Report(n.Pos(), rules.Issue{ArgInt1: kind, ArgStr1: string(runner.Text(n.Type.Pos(), n.Type.End()))})
	}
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

// isAskedForNil reports whether the assertion is as in if v, _ := x.(*T); v != nil.
func isAskedForNil(runner *rules.Runner) bool {
	stmt, ok := runner.Ancestor(rules.Grandparent).(*ast.IfStmt)
	if !ok || stmt.Init != runner.Parent {
		return false
	}

	cond, ok := stmt.Cond.(*ast.BinaryExpr)
	for ok && cond.Op == token.LAND {
		cond, ok = cond.X.(*ast.BinaryExpr)
	}

	return ok && cond.Op == token.NEQ && scope.IsNamed(cond.Y, "nil")
}

// isKnownToHold reports whether an assertion is under a type switch or an if that asked the same.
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
			init, ok := s.Init.(*ast.AssignStmt)
			if ok && len(init.Rhs) == 1 && init.Rhs[0] != ast.Expr(n) && runner.IsSameCode(init.Rhs[0], n) {
				return true
			}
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
