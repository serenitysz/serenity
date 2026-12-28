package errs

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoRedundantIfReturn returns the check for an if that returns the error of a call when there is one, before
// a return of nil: the call alone gives both. With wraps, the errors that no-unwrapped-errors asks to wrap
// are left to it.
//
// The last of several steps stays, since it looks like the ones before it on purpose. So does an if with a
// comment, and one that gives the error to a variable that is there already: a deferred function may look
// at it.
func NoRedundantIfReturn(wraps bool) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if !runner.CurrentFunc.ReturnsOnlyError {
			return
		}

		stmt := node.(*ast.IfStmt)

		assign := step(stmt)
		if assign == nil || len(assign.Lhs) > 1 {
			return
		}

		list := flow.List(runner.Parent)

		i := slices.Index(list, ast.Stmt(stmt))
		if i < 0 || i+1 == len(list) || !returnsNil(list[i+1]) || i > 0 && step(list[i-1]) != nil {
			return
		}

		end := list[i+1].End()
		code := runner.Text(stmt.Pos(), end+token.Pos(len(runner.RestOfLine(end))))

		if rules.HasComment(rules.WithoutSuppressions(code)) {
			return
		}

		value, types := assign.Rhs[0], scope.Types{Runner: runner}
		result := types.Of(runner.Stack, value)

		if result != nil && !isIdent(result, "error") || wraps && returnsForeign(runner, stmt, assign) {
			return
		}

		issue := rules.Issue{}
		if call, ok := value.(*ast.CallExpr); ok {
			issue.ArgStr1 = rules.ExprName(call.Fun)
		}

		fix := runner.Replace(stmt.Pos(), end, "return "+runner.Code(value))

		if result != nil {
			runner.ReportFixable(stmt.Pos(), issue, fix)
		} else {
			runner.ReportUnsafeFixable(stmt.Pos(), issue, fix)
		}
	}
}

// step returns the assignment of a statement that returns the last value of a call when it is an error:
//
//	if err := f(); err != nil {
//		return err
//	}
//
// It is nil for any other statement.
func step(stmt ast.Stmt) *ast.AssignStmt {
	s, ok := stmt.(*ast.IfStmt)
	if !ok || s.Else != nil || len(s.Body.List) != 1 {
		return nil
	}

	assign, ok := s.Init.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || len(assign.Rhs) != 1 {
		return nil
	}

	name := rules.ExprName(assign.Lhs[len(assign.Lhs)-1])

	ret, ok := s.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 || !isIdent(ret.Results[0], name) || !isNotNilCheck(s.Cond, name) {
		return nil
	}

	return assign
}

// returnsForeign reports whether no-unwrapped-errors has something to say of the error that an if, the node
// being visited, returns.
func returnsForeign(runner *rules.Runner, stmt *ast.IfStmt, assign *ast.AssignStmt) bool {
	stack := append(slices.Clip(runner.Stack), stmt.Body, stmt.Body.List[0])
	return returnsForeignError(stack, rules.ExprName(assign.Lhs[0]))
}

func returnsNil(stmt ast.Stmt) bool {
	ret, ok := stmt.(*ast.ReturnStmt)
	return ok && len(ret.Results) == 1 && isIdent(ret.Results[0], "nil")
}
