package style

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// exitMinor is the version of Go whose test program exits with the result of m.Run when TestMain returns.
const exitMinor = 15

// NoRedundantTestMainExit reports a TestMain that ends with os.Exit and the result of m.Run.
func NoRedundantTestMainExit(runner *rules.Runner, node ast.Node) {
	exit := node.(*ast.CallExpr)

	sel, ok := exit.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Exit" || len(exit.Args) != 1 || !runner.IsTest() {
		return
	}

	const above = 3 // the statement, the body and the function

	fn, ok := runner.Ancestor(above).(*ast.FuncDecl)
	if !ok || fn.Name.Name != "TestMain" || fn.Recv != nil || !runner.HasGo(exitMinor) {
		return
	}

	list := fn.Body.List
	if stmt, ok := runner.Parent.(*ast.ExprStmt); !ok || stmt != list[len(list)-1] {
		return
	}

	path := "os"
	if !scope.Is(runner, sel, path, "Exit") {
		if path = "syscall"; !scope.Is(runner, sel, path, "Exit") {
			return
		}
	}

	run, start, end := exitCode(runner, exit, list)
	if !isRun(runner, run) {
		return
	}

	fix := runner.Replace(start, run.Pos(), "").Then(runner.Replace(end, exit.End(), ""))
	if !imports.CanDrop(runner, path) {
		fix = nil
	}

	issue := rules.Issue{ArgStr1: rules.ExprName(sel)}

	if hasDefer(fn.Body) {
		runner.ReportUnsafeFixable(exit.Pos(), issue, fix)
	} else {
		runner.ReportFixable(exit.Pos(), issue, fix)
	}
}

// exitCode returns what the last of some statements gives to os.Exit, which can be the value of a variable that nothing
// else uses. A fix that keeps only that starts at a position before it, and goes on at one after it.
func exitCode(runner *rules.Runner, exit *ast.CallExpr, list []ast.Stmt) (value ast.Expr, start, end token.Pos) {
	value = ast.Unparen(exit.Args[0])

	code, ok := value.(*ast.Ident)
	if !ok {
		return value, exit.Pos(), value.End()
	}

	before := list[:len(list)-1]

	for i, stmt := range before {
		name, _, value := declares(stmt)
		if name != nil && name.Name == code.Name && isUsedOnce(runner, list[i+1:], code.Name) {
			return value, stmt.Pos(), before[len(before)-1].End()
		}
	}

	return nil, token.NoPos, token.NoPos
}

// isRun reports whether an expression calls the method Run of a *testing.M.
func isRun(runner *rules.Runner, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)

	return ok && sel.Sel.Name == "Run" && scope.IsOf(runner, sel.X, "testing", "M")
}

// hasDefer reports whether a function defers a call.
func hasDefer(body *ast.BlockStmt) bool {
	found := false

	ast.Inspect(body, func(n ast.Node) bool {
		_, isOther := n.(*ast.FuncLit)
		_, isDefer := n.(*ast.DeferStmt)
		found = found || isDefer

		return !isOther
	})

	return found
}
