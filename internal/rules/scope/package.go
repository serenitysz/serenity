package scope

import (
	"go/ast"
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
