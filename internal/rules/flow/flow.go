// Package flow tells which statements never let the ones after them run.
package flow

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// End is how a statement keeps the ones after it from running.
type End uint32

const (
	None End = iota // it does not
	Return
	Break
	Continue
	Goto
	// Panic is a call of panic, and Exit one of another function that never returns, such as os.Exit. The
	// compiler does not know that it does not.
	Panic
	Exit
	// All is a statement, such as an if with an else, whose every way ends. With AllExit, one of them
	// ends as Exit does.
	All
	AllExit
)

// Known reports whether the compiler sees the end too. It asks for a return after the others.
func (e End) Known() bool { return e != Exit && e != AllExit }

// Of returns how stmt, which is in the node being visited, ends.
func Of(runner *rules.Runner, stmt ast.Stmt) End { return of(runner, stmt, "") }

// OfList returns how a list of statements ends.
func OfList(runner *rules.Runner, list []ast.Stmt) End { return of(runner, last(list), "") }

// last returns the last statement of a list, or nil. The empty one after a semicolon too many is not it.
func last(list []ast.Stmt) ast.Stmt {
	for i := len(list) - 1; i >= 0; i-- {
		if _, isEmpty := list[i].(*ast.EmptyStmt); !isEmpty {
			return list[i]
		}
	}

	return nil
}

// List returns the statements of a block or of a clause, and nil for another node.
func List(node ast.Node) []ast.Stmt {
	switch n := node.(type) {
	case *ast.BlockStmt:
		return n.List
	case *ast.CaseClause:
		return n.Body
	case *ast.CommClause:
		return n.Body
	}

	return nil
}

func of(runner *rules.Runner, stmt ast.Stmt, label string) End {
	switch s := stmt.(type) {
	case *ast.ReturnStmt:
		return Return
	case *ast.BranchStmt:
		return branches[s.Tok]
	case *ast.ExprStmt:
		return ofCall(runner, s.X)
	case *ast.BlockStmt:
		return OfList(runner, s.List)
	case *ast.LabeledStmt:
		return of(runner, s.Stmt, s.Label.Name)
	case *ast.IfStmt:
		if s.Else != nil {
			return both(OfList(runner, s.Body.List), of(runner, s.Else, ""))
		}
	case *ast.ForStmt:
		if s.Cond == nil && !breaks(s.Body, label, true) {
			return All
		}
	case *ast.SwitchStmt:
		return ofClauses(runner, s.Body, label, false)
	case *ast.TypeSwitchStmt:
		return ofClauses(runner, s.Body, label, false)
	case *ast.SelectStmt:
		return ofClauses(runner, s.Body, label, true)
	}

	return None
}

var branches = map[token.Token]End{token.BREAK: Break, token.CONTINUE: Continue, token.GOTO: Goto}

func ofCall(runner *rules.Runner, expr ast.Expr) End {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return None
	}

	if isPanic(runner, call.Fun) {
		return Panic
	}

	if Panics(runner, call) || EndsProgram(runner, call) || endsGoroutine(runner, call.Fun) {
		return Exit
	}

	return None
}

// isPanic reports whether fn is the panic of Go, and not one that the file declares.
func isPanic(runner *rules.Runner, fn ast.Expr) bool {
	id, ok := ast.Unparen(fn).(*ast.Ident)
	if !ok || id.Name != "panic" {
		return false
	}

	hidden, _ := scope.Find(runner.Stack, id)

	return hidden == nil
}

// Panics reports whether a call is one of panic, or of a function of log that does.
func Panics(runner *rules.Runner, call *ast.CallExpr) bool {
	if fn, ok := call.Fun.(*ast.SelectorExpr); ok {
		switch name := fn.Sel.Name; name {
		case "Panic", "Panicf", "Panicln":
			return scope.Is(runner, fn, "log", name)
		}
	}

	return isPanic(runner, call.Fun)
}

// EndsProgram reports whether a call ends the program at once, without the deferred calls.
func EndsProgram(runner *rules.Runner, call *ast.CallExpr) bool {
	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	switch name := fn.Sel.Name; name {
	case "Exit":
		return scope.Is(runner, fn, "os", name) || scope.Is(runner, fn, "syscall", name)
	case "Fatal", "Fatalf", "Fatalln":
		return scope.Is(runner, fn, "log", name)
	}

	return false
}

// endsGoroutine reports whether fn is the function that ends a goroutine, or a method that ends a test.
func endsGoroutine(runner *rules.Runner, fn ast.Expr) bool {
	sel, ok := fn.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	switch sel.Sel.Name {
	case "Goexit":
		return scope.Is(runner, sel, "runtime", "Goexit")
	case "Fatal", "Fatalf", "FailNow":
		return scope.IsTesting(runner, sel.X)
	}

	return false
}

// Called returns the name of the function that a statement with the end Panic or Exit calls. The call can
// be the last one of a block.
func Called(stmt ast.Stmt) string {
	for {
		switch s := stmt.(type) {
		case *ast.ExprStmt:
			return rules.ExprName(ast.Unparen(ast.Unparen(s.X).(*ast.CallExpr).Fun))
		case *ast.LabeledStmt:
			stmt = s.Stmt
		default:
			stmt = last(List(s))
		}
	}
}

// both returns the end of a statement with two ways.
func both(a, b End) End {
	switch {
	case a == None || b == None:
		return None
	case !a.Known() || !b.Known():
		return AllExit
	}

	return All
}

// ofClauses returns how a switch or a select with a label, or "", ends. It is complete when one of its
// clauses always runs, as in a switch with a default.
func ofClauses(runner *rules.Runner, body *ast.BlockStmt, label string, complete bool) End {
	end := All

	for _, clause := range body.List {
		list := List(clause)

		if c, ok := clause.(*ast.CaseClause); ok && c.List == nil {
			complete = true
		}

		// One that falls through ends as the next one does.
		if FallsThrough(list) && !breaks(clause, label, true) {
			continue
		}

		if end = both(end, OfList(runner, list)); end == None || breaks(clause, label, true) {
			return None
		}
	}

	if !complete {
		return None
	}

	return end
}

// EveryCaseEnds reports whether no case of a switch with a label, or "", gets to the code after it.
func EveryCaseEnds(runner *rules.Runner, body *ast.BlockStmt, label string) bool {
	return ofClauses(runner, body, label, true) != None
}

// FallsThrough reports whether a list of statements ends with a fallthrough.
func FallsThrough(list []ast.Stmt) bool {
	branch, ok := last(list).(*ast.BranchStmt)
	return ok && branch.Tok == token.FALLTHROUGH
}

// Breaks reports whether a clause of a switch with a label, or "", has a break that ends the switch.
func Breaks(clause ast.Stmt, label string) bool { return breaks(clause, label, true) }

// breaks reports whether a break in stmt, a part of a loop, a switch or a select, ends it: one with its label or,
// when direct is set, one without any.
func breaks(stmt ast.Stmt, label string, direct bool) bool {
	switch s := stmt.(type) {
	case *ast.BranchStmt:
		return s.Tok == token.BREAK && (s.Label == nil && direct || s.Label != nil && s.Label.Name == label)
	case *ast.LabeledStmt:
		return breaks(s.Stmt, label, direct)
	case *ast.IfStmt:
		return breaks(s.Body, label, direct) || breaks(s.Else, label, direct)
	case *ast.ForStmt:
		return breaks(s.Body, label, false)
	case *ast.RangeStmt:
		return breaks(s.Body, label, false)
	case *ast.SwitchStmt:
		return breaks(s.Body, label, false)
	case *ast.TypeSwitchStmt:
		return breaks(s.Body, label, false)
	case *ast.SelectStmt:
		return breaks(s.Body, label, false)
	}

	for _, child := range List(stmt) {
		if breaks(child, label, direct) {
			return true
		}
	}

	return false
}
