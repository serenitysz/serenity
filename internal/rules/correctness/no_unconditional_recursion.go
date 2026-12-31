package correctness

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoUnconditionalRecursion reports a function that always gets to a call of itself.
func NoUnconditionalRecursion(runner *rules.Runner, node ast.Node) {
	const inFunction = 2 // how many nodes of the stack the function sees

	// Few functions have such a call, so only these are looked at.
	call := node.(*ast.CallExpr)

	fn, ok := runner.Stack[inFunction-1].(*ast.FuncDecl)
	if !ok || fn.Body == nil || scope.NameOfItself(fn, call) == nil {
		return
	}

	always := rules.Remember(&runner.CurrentFunc.Memo, "recursion", func() *ast.CallExpr {
		stack := runner.Stack
		runner.Stack = stack[:inFunction:inFunction]

		search := recursion{runner: runner}
		search.list(append(runner.Stack, fn.Body), fn.Body.List)

		runner.Stack = stack

		return search.call
	})

	if call == always {
		runner.Report(call.Pos(), rules.Issue{ArgStr1: fn.Name.Name})
	}
}

// recursion looks for a call of a function among what runs each time that it does. A stack goes from the file down to
// what has the nodes that it looks at, since the name of the function can mean something else there.
type recursion struct {
	runner *rules.Runner
	call   *ast.CallExpr
}

// list looks at statements up to one that may leave the function, or a call of it.
func (r *recursion) list(stack []ast.Node, list []ast.Stmt) {
	for _, stmt := range list {
		switch s := stmt.(type) {
		case *ast.BlockStmt:
			r.list(append(stack, s), s.List)
		case *ast.ForStmt:
			if r.nodes(stack, s); s.Cond == nil && r.call == nil {
				r.list(append(stack, s, s.Body), s.Body.List)
			}
		default:
			r.nodes(stack, s)
		}

		if r.call != nil || r.leaves(stmt) {
			return
		}
	}
}

// nodes looks at what always runs of some statements and expressions, which can be nil.
func (r *recursion) nodes(stack []ast.Node, list ...ast.Node) {
	for _, node := range list {
		if node != nil {
			ast.PreorderStack(node, stack, r.node)
		}
	}
}

func (r *recursion) node(node ast.Node, stack []ast.Node) bool {
	if r.call != nil {
		return false
	}

	switch n := node.(type) {
	case *ast.BlockStmt, *ast.FuncLit:
		return false
	case *ast.IfStmt:
		r.nodes(append(stack, n), n.Init, n.Cond)
		return false
	case *ast.ForStmt:
		r.nodes(append(stack, n), n.Init, n.Cond)
		return false
	case *ast.GoStmt: // it runs in a stack of its own
		for _, arg := range n.Call.Args {
			r.nodes(stack, arg)
		}

		return false
	case *ast.BinaryExpr:
		if n.Op == token.LAND || n.Op == token.LOR {
			r.nodes(stack, n.X)
			return false
		}
	case *ast.CallExpr:
		if lit, ok := n.Fun.(*ast.FuncLit); ok {
			r.list(append(stack, lit, lit.Body), lit.Body.List)
		} else if scope.IsRecursive(stack, n) {
			r.call = n
		}
	}

	return r.call == nil
}

// leaves reports whether a statement may end the function, or a loop around it.
func (r *recursion) leaves(stmt ast.Stmt) (found bool) {
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		case *ast.BranchStmt:
			found = found || n.Tok != token.FALLTHROUGH
		case *ast.ExprStmt:
			found = found || flow.Of(r.runner, n) != flow.None
		}

		return !found
	})

	return found
}
