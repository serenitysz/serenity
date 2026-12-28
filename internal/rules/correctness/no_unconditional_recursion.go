package correctness

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoUnconditionalRecursion reports a function that always gets to a call of itself.
func NoUnconditionalRecursion(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)
	if fn.Body == nil || !bytes.Contains(runner.Text(fn.Body.Pos(), fn.Body.End()), []byte(fn.Name.Name)) {
		return
	}

	search := recursion{runner: runner, fn: fn, stack: append(runner.Stack[:len(runner.Stack):len(runner.Stack)], fn.Body)}
	search.list(fn.Body.List)

	if search.call != nil {
		runner.Report(search.call.Pos(), rules.Issue{ArgStr1: fn.Name.Name})
	}
}

// recursion looks for a call of fn among what runs each time that fn does.
type recursion struct {
	runner *rules.Runner
	fn     *ast.FuncDecl
	stack  []ast.Node // down to the block of the statements that it looks at
	call   *ast.CallExpr
}

// list looks at statements up to one that may leave fn, or a call of it.
func (r *recursion) list(list []ast.Stmt) {
	for _, stmt := range list {
		switch s := stmt.(type) {
		case *ast.BlockStmt:
			r.block(s)
		case *ast.ForStmt:
			if r.node(s); s.Cond == nil && r.call == nil {
				r.block(s.Body)
			}
		default:
			r.node(s)
		}

		if r.call != nil || r.leaves(stmt) {
			return
		}
	}
}

func (r *recursion) block(block *ast.BlockStmt) {
	r.stack = append(r.stack, block)
	r.list(block.List)
	r.stack = r.stack[:len(r.stack)-1]
}

// nodes looks at what always runs of some statements and expressions, which can be nil.
func (r *recursion) nodes(list ...ast.Node) {
	for _, node := range list {
		if node != nil {
			r.node(node)
		}
	}
}

func (r *recursion) node(node ast.Node) {
	ast.Inspect(node, func(n ast.Node) bool {
		if r.call != nil {
			return false
		}

		switch n := n.(type) {
		case *ast.BlockStmt, *ast.FuncLit:
			return false
		case *ast.IfStmt:
			r.nodes(n.Init, n.Cond)
			return false
		case *ast.ForStmt:
			r.nodes(n.Init, n.Cond)
			return false
		case *ast.GoStmt: // it runs in a stack of its own
			for _, arg := range n.Call.Args {
				r.node(arg)
			}

			return false
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				r.node(n.X)
				return false
			}
		case *ast.CallExpr:
			if lit, ok := n.Fun.(*ast.FuncLit); ok {
				r.block(lit.Body)
			} else if r.isOf(n) {
				r.call = n
			}
		}

		return r.call == nil
	})
}

// isOf reports whether a call is one of fn itself: of its name or, for a method, that of its receiver.
func (r *recursion) isOf(call *ast.CallExpr) bool {
	fn := call.Fun

	switch f := fn.(type) {
	case *ast.IndexExpr:
		fn = f.X
	case *ast.IndexListExpr:
		fn = f.X
	}

	const file, function = 0, 1 // the places of both in the stack

	if r.fn.Recv == nil {
		id, ok := fn.(*ast.Ident)
		if !ok || id.Name != r.fn.Name.Name {
			return false
		}

		d, at := scope.Find(r.stack, id)

		return d != nil && at == file
	}

	sel, ok := fn.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != r.fn.Name.Name || len(r.fn.Recv.List[0].Names) == 0 {
		return false
	}

	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != r.fn.Recv.List[0].Names[0].Name {
		return false
	}

	_, at := scope.Find(r.stack, id)

	return at == function
}

// leaves reports whether a statement may end fn, or a loop around it.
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
