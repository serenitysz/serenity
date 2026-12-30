package naming

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoImportShadowing reports a name that hides a package which the file imports from the rest of a function.
func NoImportShadowing(runner *rules.Runner, node ast.Node) {
	id := node.(*ast.Ident)
	if runner.CurrentFunc.Name == "" {
		return
	}

	spec := runner.Imported(id.Name)
	if spec == nil || !isInFunction(runner) || isAssertion(runner, id) {
		return
	}

	if spec.Name != nil || usesPackage(runner, id.Name) {
		runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, rules.ImportPath(spec))})
	}
}

// How far above a name in the parameters of a function are the function type and what has it.
const (
	paramType  = fieldOwner
	paramOwner = paramType + 1
)

// isInFunction reports whether the name being visited, which is in a function or its type, means something in
// the body of one: a field, a method, or a parameter of a type or of a function without a body does not.
func isInFunction(runner *rules.Runner) bool {
	switch runner.Parent.(type) {
	case *ast.FuncDecl:
		return false
	case *ast.Field:
		fn := runner.Ancestor(paramType)
		if _, ok := fn.(*ast.FuncType); ok {
			fn = runner.Ancestor(paramOwner)
		}

		switch owner := fn.(type) {
		case *ast.FuncDecl:
			return owner.Body != nil
		case *ast.FuncLit:
			return true
		}

		return false
	}

	return true
}

// isAssertion reports whether the name being visited is of a value that does all that its package does, but
// knows the test: assert := assert.New(t) is how people use some packages.
func isAssertion(runner *rules.Runner, id *ast.Ident) bool {
	assign, ok := runner.Parent.(*ast.AssignStmt)
	if !ok || len(assign.Lhs) != len(assign.Rhs) {
		return false
	}

	call, ok := ast.Unparen(assign.Rhs[slices.Index(assign.Lhs, ast.Expr(id))]).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}

	if arg := ast.Unparen(call.Args[0]); !scope.IsTesting(runner, arg) && !isMethod(arg, "T") {
		return false
	}

	fn, ok := call.Fun.(*ast.SelectorExpr)

	return ok && scope.IsNamed(fn.X, id.Name)
}

// isMethod reports whether expr is a call without arguments of a method, as suite.T() is of T.
func isMethod(expr ast.Expr, name string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}

	fn, ok := call.Fun.(*ast.SelectorExpr)

	return ok && fn.Sel.Name == name
}

// usesPackage reports whether the file uses a package by a name that comes from the end of its path, which
// may not be the one that the package has.
func usesPackage(runner *rules.Runner, name string) bool {
	return rules.Remember(&runner.Memo, "package "+name, func() bool { return scope.UsesPackage(runner, name) })
}
