package errs

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseErrorsNew reports a fmt.Errorf that gets only a message, one that is written out and has no % in it.
// Without that, what the function makes of the text matters.
func UseErrorsNew(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if len(call.Args) != 1 || !scope.Is(runner, call.Fun, "fmt", "Errorf") {
		return
	}

	if text, ok := rules.StringValue(call.Args[0]); !ok || strings.Contains(text, "%") {
		return
	}

	var fix *rules.Edit
	if imports.CanDrop(runner, "fmt") {
		fix = imports.Add(runner, runner.Replace(call.Fun.Pos(), call.Fun.End(), "errors.New"), "errors")
	}

	runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: rules.ExprName(call.Fun)}, fix)
}
