package scope

import "go/ast"

// IsRecursive reports whether a call is one of the function declaration that it is in: of its name or, for a method,
// that of its receiver. stack goes from the file down to a node that has the call.
func IsRecursive(stack []ast.Node, call *ast.CallExpr) bool {
	const file, function = 0, 1 // the places of both in the stack

	fn, ok := stack[function].(*ast.FuncDecl)
	if !ok {
		return false
	}

	id := NameOfItself(fn, call)
	if id == nil {
		return false
	}

	d, at := Find(stack, id)

	return d != nil && (fn.Recv == nil && at == file || fn.Recv != nil && at == function)
}

// NameOfItself returns the name in a call that tells whether it is one of fn itself, or nil when it is not: that of
// fn or, for a method, that of its receiver. It is still not one when the name means something else there.
func NameOfItself(fn *ast.FuncDecl, call *ast.CallExpr) *ast.Ident {
	callee := call.Fun

	switch f := callee.(type) {
	case *ast.IndexExpr:
		callee = f.X
	case *ast.IndexListExpr:
		callee = f.X
	}

	if fn.Recv == nil {
		if id, ok := callee.(*ast.Ident); ok && id.Name == fn.Name.Name {
			return id
		}

		return nil
	}

	sel, ok := callee.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn.Name.Name || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return nil
	}

	if id, ok := sel.X.(*ast.Ident); ok && id.Name == fn.Recv.List[0].Names[0].Name {
		return id
	}

	return nil
}
