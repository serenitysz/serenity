package rules

import (
	"go/ast"
	"strings"
)

const messageContextSeparator = "\x1f"

func CurrentFunctionName(runner *Runner) string {
	if runner == nil {
		return ""
	}

	if name := runner.CurrentFunc.Name; name != "anonymous" {
		return name
	}

	return "anonymous function"
}

func PackContext2(first, second string) string {
	if second == "" {
		return first // SplitContext2 reads it the same, and the text is there already
	}

	return first + messageContextSeparator + second
}

func SplitContext2(value string) (first, second string) {
	idx := strings.IndexByte(value, messageContextSeparator[0])
	if idx < 0 {
		return value, ""
	}

	return value[:idx], value[idx+1:]
}

func ExprName(expr ast.Expr) string {
	switch n := expr.(type) {
	case *ast.Ident:
		return n.Name
	case *ast.SelectorExpr:
		left := ExprName(n.X)
		if left == "" {
			return n.Sel.Name
		}

		return left + "." + n.Sel.Name
	case *ast.StarExpr:
		return ExprName(n.X)
	default:
		return ""
	}
}

// CalleeName returns the name of the function that a call has in Fun, as the code writes it: fmt.Println,
// s.log.Info, or .Info for a method of a value without a name, such as the result of another call. It is
// "" for a function without one.
func CalleeName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return CalleeName(f.X) + "." + f.Sel.Name
	case *ast.ParenExpr:
		return CalleeName(f.X)
	case *ast.IndexExpr: // such as Map[int]
		return CalleeName(f.X)
	case *ast.IndexListExpr:
		return CalleeName(f.X)
	default:
		return ""
	}
}

func AssignmentTargetName(parent ast.Node, value ast.Expr) string {
	switch n := parent.(type) {
	case *ast.AssignStmt:
		for i, rhs := range n.Rhs {
			if rhs != value {
				continue
			}

			if i < len(n.Lhs) {
				return ExprName(n.Lhs[i])
			}

			return ""
		}
	case *ast.ValueSpec:
		for i, rhs := range n.Values {
			if rhs != value {
				continue
			}

			if i < len(n.Names) {
				return n.Names[i].Name
			}

			return ""
		}
	}

	return ""
}

// ReceiverType returns the name of the type that a method is of, or "" for a function.
func ReceiverType(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}

	typ := fn.Recv.List[0].Type

	for {
		switch t := typ.(type) {
		case *ast.Ident:
			return t.Name
		case *ast.StarExpr:
			typ = t.X
		case *ast.ParenExpr:
			typ = t.X
		case *ast.IndexExpr:
			typ = t.X
		case *ast.IndexListExpr:
			typ = t.X
		default:
			return ""
		}
	}
}
