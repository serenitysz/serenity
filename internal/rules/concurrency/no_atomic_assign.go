// Package concurrency has the rules about goroutines and what they share.
package concurrency

import (
	"bytes"
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoAtomicAssign reports a variable that gets the result of the function of sync/atomic that changes it. That
// function already did, and the assignment is a plain write that can undo what another goroutine does.
func NoAtomicAssign(runner *rules.Runner, node ast.Node) {
	n := node.(*ast.AssignStmt)
	if len(n.Lhs) != len(n.Rhs) || n.Tok != token.ASSIGN && len(n.Lhs) == 1 {
		return
	}

	for i, right := range n.Rhs {
		call, ok := right.(*ast.CallExpr)
		if !ok || !changesAtomically(runner, call) || !isAddressOf(runner, call.Args[0], n.Lhs[i]) {
			continue
		}

		name := call.Fun.(*ast.SelectorExpr).Sel.Name
		issue := rules.Issue{ArgStr1: rules.PackContext2(name, string(runner.Text(n.Lhs[i].Pos(), n.Lhs[i].End())))}

		// The others return what the variable had before.
		if len(n.Rhs) == 1 && strings.HasPrefix(name, "Add") && !bytes.ContainsRune(runner.Text(n.Pos(), n.TokPos), '(') {
			runner.ReportFixable(n.Pos(), issue, runner.Replace(n.Pos(), call.Pos(), ""))
		} else {
			runner.Report(n.Lhs[i].Pos(), issue)
		}
	}
}

// changesAtomically reports whether a call is one of a function of sync/atomic that changes a variable, whose
// address is the first argument, and returns it.
func changesAtomically(runner *rules.Runner, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}

	for _, start := range []string{"Add", "And", "Or", "Swap"} {
		if strings.HasPrefix(sel.Sel.Name, start) {
			return scope.Is(runner, sel, "sync/atomic", sel.Sel.Name)
		}
	}

	return false
}

// isAddressOf reports whether ptr is the address of x: &x, or p for *p.
func isAddressOf(runner *rules.Runner, ptr, x ast.Expr) bool {
	if addr, ok := ptr.(*ast.UnaryExpr); ok && addr.Op == token.AND {
		return runner.IsSameCode(addr.X, x)
	}

	star, ok := x.(*ast.StarExpr)

	return ok && runner.IsSameCode(star.X, ptr)
}
