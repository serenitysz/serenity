package correctness

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoValueReceiverChanges reports a change to a receiver that is a copy, when nothing reads the copy after it:
// the change is lost.
func NoValueReceiverChanges(runner *rules.Runner, node ast.Node) {
	const function = 1 // its place in the stack

	fn, ok := runner.Stack[function].(*ast.FuncDecl)
	if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return
	}

	if _, isPointer := fn.Recv.List[0].Type.(*ast.StarExpr); isPointer {
		return
	}

	for _, target := range targets(node) {
		id, field := changed(target)
		if id == nil || id.Name != fn.Recv.List[0].Names[0].Name {
			continue
		}

		// A field that another struct brings can be behind a pointer.
		types := scope.Types{Runner: runner}
		if field != "" && types.Field(&ast.Ident{Name: rules.ReceiverType(fn)}, field) == nil {
			continue
		}

		if _, at := scope.Find(runner.Stack, id); at == function && isLost(runner.Stack, fn.Body, node, id.Name) {
			runner.Report(target.Pos(), rules.Issue{ArgStr1: string(runner.Text(target.Pos(), target.End()))})
		}
	}
}

// targets returns what a statement gives a new value, but for the names that it declares.
func targets(stmt ast.Node) []ast.Expr {
	switch n := stmt.(type) {
	case *ast.AssignStmt:
		if n.Tok != token.DEFINE {
			return n.Lhs
		}
	case *ast.IncDecStmt:
		return []ast.Expr{n.X}
	}

	return nil
}

// changed returns the variable that a new value for x changes, and its field for one such as v.n. The variable
// is nil for anything else.
func changed(x ast.Expr) (id *ast.Ident, field string) {
	if sel, ok := x.(*ast.SelectorExpr); ok {
		x, field = sel.X, sel.Sel.Name
	}

	id, _ = x.(*ast.Ident)

	return id, field
}

// isLost reports whether nothing in the body of a function reads a variable after a change to it. What runs
// again in a loop counts, and so do an address or a function that has the variable from before.
func isLost(stack []ast.Node, body *ast.BlockStmt, change ast.Node, name string) bool {
	from := change.End()

	for _, n := range stack {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			from = min(from, n.Pos())
		}
	}

	lost := true

	var written []*ast.Ident

	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			lost = lost && !mentions(n, name)
		case *ast.UnaryExpr:
			lost = lost && (n.Op != token.AND || !mentions(n, name))
		case *ast.AssignStmt, *ast.IncDecStmt:
			for _, target := range targets(n) {
				id, _ := changed(target)
				written = append(written, id)
			}
		case *ast.Ident:
			lost = lost && (n.Name != name || n.Pos() < from || slices.Contains(written, n))
		}

		return lost
	})

	return lost
}

// mentions reports whether a node has a name.
func mentions(node ast.Node, name string) (found bool) {
	ast.Inspect(node, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		found = found || ok && id.Name == name

		return !found
	})

	return found
}
