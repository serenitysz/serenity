package scope

import "go/ast"

// IsRecursive reports whether a call in a function declaration is one of this function itself: of its name or, for a
// method, that of its receiver. stack goes from the file down to a node that has the call.
func IsRecursive(stack []ast.Node, call *ast.CallExpr) bool {
	const file, function = 0, 1 // the places of both in the stack

	fn, callee := stack[function].(*ast.FuncDecl), call.Fun

	switch f := callee.(type) {
	case *ast.IndexExpr:
		callee = f.X
	case *ast.IndexListExpr:
		callee = f.X
	}

	if fn.Recv == nil {
		id, ok := callee.(*ast.Ident)
		if !ok || id.Name != fn.Name.Name {
			return false
		}

		d, at := Find(stack, id)

		return d != nil && at == file
	}

	sel, ok := callee.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn.Name.Name || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return false
	}

	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != fn.Recv.List[0].Names[0].Name {
		return false
	}

	_, at := Find(stack, id)

	return at == function
}
