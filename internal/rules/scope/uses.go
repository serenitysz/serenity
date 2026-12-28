package scope

import (
	"go/ast"
	"go/token"
	"iter"
	"slices"
)

// Uses returns the identifiers in a node that mean the name which stack[at] declares. stack is the path from
// the file down to the parent of the node. A key of a composite literal is not one: it may be a field.
func Uses(stack []ast.Node, node ast.Node, name string, at int) iter.Seq[*ast.Ident] {
	return func(yield func(*ast.Ident) bool) {
		stack, more := slices.Clip(stack), true

		ast.Inspect(node, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}

			if id, ok := n.(*ast.Ident); ok && more && id.Name == name && isUse(stack[len(stack)-1], id) {
				if d, where := Find(stack, id); d != nil && where == at {
					more = yield(id)
				}
			}

			if more {
				stack = append(stack, n)
			}

			return more
		})
	}
}

// isUse reports whether an identifier stands for a variable that is there already, and not for a field or for a
// name that its parent declares.
func isUse(parent ast.Node, id *ast.Ident) bool {
	switch p := parent.(type) {
	case *ast.SelectorExpr:
		return p.Sel != id
	case *ast.KeyValueExpr:
		return p.Key != ast.Expr(id)
	case *ast.AssignStmt:
		return p.Tok != token.DEFINE || !slices.Contains(p.Lhs, ast.Expr(id))
	case *ast.RangeStmt:
		return p.Tok != token.DEFINE || p.X == ast.Expr(id)
	case *ast.ValueSpec:
		return !slices.Contains(p.Names, id)
	case *ast.Field, *ast.LabeledStmt, *ast.BranchStmt:
		return false
	}

	return true
}
