package style

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The options in the message of NoRedundantFormat.
const (
	useFunction = iota
	useText
)

// NoRedundantFormat reports a call of a function that formats, such as fmt.Printf, which gets a text that is
// written out and has no % in it, and nothing else. The one of fmt.Errorf is of use-errors-new.
func NoRedundantFormat(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 || !strings.HasSuffix(fn.Sel.Name, "f") && fn.Sel.Name != "Sprint" {
		return
	}

	last := call.Args[len(call.Args)-1]

	text, ok := rules.StringValue(last)
	if !ok || strings.Contains(text, "%") && fn.Sel.Name != "Sprint" || !formats(runner, fn, len(call.Args)) {
		return
	}

	name := rules.ExprName(fn)

	if strings.HasPrefix(fn.Sel.Name, "Sprint") {
		runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: name, ArgInt1: useText}, useOnly(runner, call, last))
		return
	}

	// A test drops one line break at the end of a text that it formats, and none of another.
	var fix *rules.Edit
	if !strings.HasSuffix(text, "\n") || !scope.IsTesting(runner, fn.X) {
		fix = runner.Replace(fn.End()-1, fn.End(), "")
	}

	runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, strings.TrimSuffix(name, "f"))}, fix)
}

// formats reports whether fn is a function that formats, or fmt.Sprint, and the last of so many arguments is the
// text that it gets.
func formats(runner *rules.Runner, fn *ast.SelectorExpr, args int) bool {
	switch name := fn.Sel.Name; name {
	case "Sprint", "Sprintf":
		return args == 1 && scope.Is(runner, fn, "fmt", name)
	case "Appendf", "Fprintf":
		return args == 2 && scope.Is(runner, fn, "fmt", name)
	case "Printf":
		return args == 1 && (scope.Is(runner, fn, "fmt", name) || logs(runner, fn))
	case "Panicf":
		return args == 1 && logs(runner, fn)
	case "Fatalf":
		return args == 1 && (scope.IsTesting(runner, fn.X) || logs(runner, fn))
	case "Errorf", "Skipf":
		return args == 1 && scope.IsTesting(runner, fn.X)
	case "Logf":
		return args == 1 && scope.IsTesting(runner, fn.X) || args == 3 && scope.Is(runner, fn, "runtime/trace", name)
	}

	return false
}

// logs reports whether fn is a function of log, or a method of a *log.Logger.
func logs(runner *rules.Runner, fn *ast.SelectorExpr) bool {
	return scope.Is(runner, fn, "log", fn.Sel.Name) || scope.IsOf(runner, fn.X, "log", "Logger")
}

// useOnly returns the edits that leave only an argument of a call, or nil where a text cannot be in its place.
func useOnly(runner *rules.Runner, call *ast.CallExpr, arg ast.Expr) *rules.Edit {
	switch parent := runner.Parent.(type) {
	case *ast.ExprStmt, *ast.ParenExpr, *ast.GoStmt, *ast.DeferStmt:
		return nil // a statement is a call
	case *ast.CaseClause:
		return nil // two texts can be the same, which only values may
	case *ast.KeyValueExpr:
		if parent.Key == ast.Expr(call) {
			return nil
		}
	case *ast.IndexExpr, *ast.SliceExpr:
		if _, ok := arg.(*ast.BinaryExpr); ok {
			return nil // "a" + "b"[0]
		}
	}

	if !imports.CanDrop(runner, "fmt") {
		return nil
	}

	return runner.Replace(call.Pos(), arg.Pos(), "").Then(runner.Replace(arg.End(), call.End(), ""))
}
