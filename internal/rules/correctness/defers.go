package correctness

import (
	"bytes"
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoReturnInDefer reports a deferred function literal that returns a value, which nothing gets.
func NoReturnInDefer(runner *rules.Runner, node ast.Node) {
	lit, ok := node.(*ast.DeferStmt).Call.Fun.(*ast.FuncLit)
	if !ok || lit.Type.Results == nil {
		return
	}

	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if ret, ok := n.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
			runner.Report(ret.Pos(), rules.Issue{})
		}

		_, isLit := n.(*ast.FuncLit)

		return !isLit
	})
}

// NoExitAfterDefer reports a call that ends the program, such as os.Exit, when the function has deferred
// something before it: that never runs.
func NoExitAfterDefer(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if !flow.EndsProgram(runner, call) {
		return
	}

	for i := len(runner.Stack) - 1; i > 0; i-- {
		switch runner.Stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return
		}

		if deferred := lastDefer(runner, flow.List(runner.Stack[i]), call); deferred != nil {
			runner.Report(call.Pos(), rules.Issue{ArgStr1: rules.ExprName(call.Fun), ArgInt1: runner.Line(deferred.Pos())})
			return
		}
	}
}

// lastDefer returns the last defer of the statements of a list that end before an exit, or nil. One in a
// block that always ends, such as that of an early return, does not count, nor one of a call that is also made
// by hand before the exit.
func lastDefer(runner *rules.Runner, list []ast.Stmt, exit *ast.CallExpr) (last *ast.DeferStmt) {
	isMade := func(n *ast.DeferStmt) bool {
		return bytes.Contains(runner.Text(n.End(), exit.Pos()), runner.Text(n.Call.Pos(), n.Call.End()))
	}

	for _, stmt := range list {
		if stmt.End() > exit.Pos() {
			break
		}

		ast.Inspect(stmt, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.DeferStmt:
				if mattersAtExit(n.Call) && !isMade(n) {
					last = n
				}
			case *ast.BlockStmt:
				return ast.Stmt(n) == stmt || flow.OfList(runner, n.List) == flow.None
			}

			return true
		})
	}

	return last
}

// mattersAtExit reports whether a deferred call can do something that outlives the program. One that lets others
// go on, as Unlock does, cannot.
func mattersAtExit(call *ast.CallExpr) bool {
	name := rules.ExprName(call.Fun)

	switch name[strings.LastIndexByte(name, '.')+1:] {
	case "cancel", "close", "Done", "RUnlock", "Unlock":
		return false
	}

	return true
}

// The messages of NoRecoverOutsideDefer.
const (
	recoversTooEarly = iota
	recoversInCall
	recoversInFunction
)

// NoRecoverOutsideDefer reports a recover that stops no panic. It does so only when a deferred function calls
// it itself: not a function that this one calls, nor the defer statement.
func NoRecoverOutsideDefer(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if !scope.IsNamed(call.Fun, "recover") {
		return
	}

	if hidden, _ := scope.Find(runner.Stack, call.Fun.(*ast.Ident)); hidden != nil {
		return
	}

	kind, name := recoversTooEarly, ""

	for i, deferring := 1, false; ; i++ {
		switch n := runner.Ancestor(i).(type) {
		case *ast.DeferStmt:
			deferring = true // recover itself, or what is given to the function
			continue
		case *ast.FuncLit:
			call, ok := runner.Ancestor(i + 1).(*ast.CallExpr)
			if !ok || call.Fun != ast.Expr(n) {
				return // something else may defer it
			}

			if _, ok := runner.Ancestor(i + rules.Grandparent).(*ast.DeferStmt); ok {
				return
			}

			if !deferring {
				kind = recoversInCall
			}
		case *ast.FuncDecl:
			if !deferring {
				if isDeferred(runner, n.Name) {
					return
				}

				kind, name = recoversInFunction, n.Name.Name
			}
		case nil:
		default:
			continue
		}

		break
	}

	runner.Report(call.Pos(), rules.Issue{ArgInt1: uint32(kind), ArgStr1: name})
}

// isDeferred reports whether something may defer a function that the package declares.
func isDeferred(runner *rules.Runner, name *ast.Ident) bool {
	return name.IsExported() && runner.Importable() || runner.Defers == nil || runner.Defers(name.Name)
}
