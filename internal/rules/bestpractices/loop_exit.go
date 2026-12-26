package bestpractices

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// leavesLoops reports whether the last node of runner's stack, a statement in a loop, runs at
// most once: what follows it always ends the function or its only loop. A nested branch
// statement after it may do anything, so it makes the answer false.
func leavesLoops(runner *rules.Runner) bool {
	stack := runner.Stack

	for i := len(stack) - 1; i > 0; i-- {
		var list []ast.Stmt

		switch n := stack[i-1].(type) {
		case *ast.BlockStmt:
			list = n.List
		case *ast.CaseClause:
			list = n.Body
		case *ast.CommClause:
			list = n.Body
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncDecl, *ast.FuncLit:
			return false
		default:
			continue
		}

		at := 0
		for ast.Node(list[at]) != stack[i] {
			at++
		}

		for _, stmt := range list[at+1:] {
			if endsFunction(stmt) {
				return true
			}

			if branch, ok := stmt.(*ast.BranchStmt); ok && branch.Tok == token.BREAK && branch.Label == nil {
				return runner.LoopDepth == 1 && breaksLoop(stack[:i])
			}

			if branches(stmt) {
				return false
			}
		}
	}

	return false
}

// endsFunction reports a return, or a call of panic.
func endsFunction(stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			fn, ok := call.Fun.(*ast.Ident)
			return ok && fn.Name == "panic"
		}
	}

	return false
}

// breaksLoop reports whether a break in the last node of stack ends a loop, not a switch or a
// select.
func breaksLoop(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return true
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			return false
		}
	}

	return false
}

func branches(stmt ast.Stmt) bool {
	found := false

	ast.Inspect(stmt, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			found = true
		}

		return !found
	})

	return found
}
