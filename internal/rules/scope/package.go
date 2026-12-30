package scope

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// Is reports whether expr, in the node being visited, is a name of the package at path, as fmt.Errorf
// is Errorf of fmt.
func Is(runner *rules.Runner, expr ast.Expr, path, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}

	pkg, ok := sel.X.(*ast.Ident)
	if !ok || !imports(runner.File, path, pkg.Name) {
		return false
	}

	hidden, _ := Find(runner.Stack, pkg)

	return hidden == nil
}

// imports reports whether the file knows the package at path, one of the standard library, by name.
func imports(file *ast.File, path, name string) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		return rules.ImportPath(spec) == path && rules.ImportName(spec) == name
	})
}

// UsesPackage reports whether a file uses a package called name: it has a name.X, and nothing in it declares the name.
func UsesPackage(runner *rules.Runner, name string) (found bool) {
	for _, decl := range runner.File.Decls {
		// The text says of most declarations that they do not, and that is faster than a walk.
		if found || !bytes.Contains(runner.Text(decl.Pos(), decl.End()), []byte(name)) {
			continue
		}

		ast.PreorderStack(decl, []ast.Node{runner.File}, func(node ast.Node, stack []ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok && !found && IsNamed(sel.X, name) {
				declared, _ := Find(stack, sel.X.(*ast.Ident))
				found = declared == nil
			}

			return !found
		})
	}

	return found
}

// IsPredeclared reports whether a name of the language, such as any, has its usual meaning in the node being
// visited: nothing around it, nor in the package, declares it, and the file does not import something as it.
func IsPredeclared(runner *rules.Runner, name string) bool {
	return IsPredeclaredAt(runner, name, runner.Stack[len(runner.Stack)-1].Pos())
}

// IsPredeclaredAt is IsPredeclared for a position in the node being visited.
func IsPredeclaredAt(runner *rules.Runner, name string, pos token.Pos) bool {
	if hidden, _ := Find(runner.Stack, &ast.Ident{Name: name, NamePos: pos}); hidden != nil {
		return false
	}

	return rules.Remember(&runner.Memo, name, func() bool {
		if runner.Imported(name) != nil {
			return false
		}

		for file := range runner.FilesDeclaring(name) {
			if InFile(file, name) != nil {
				return false
			}
		}

		return true
	})
}

// IsTesting reports whether expr, in the node being visited, is a variable with a type such as
// *testing.T.
func IsTesting(runner *rules.Runner, expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}

	d, _ := Find(runner.Stack, id)

	return d != nil && IsTestType(d.Type)
}

// IsTestType reports whether a type is *testing.T or its like, or testing.TB.
func IsTestType(expr ast.Expr) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}

	sel, ok := expr.(*ast.SelectorExpr)

	return ok && IsNamed(sel.X, "testing")
}
