package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// anyMinor is the version of Go that brought any.
const anyMinor = 18

// UseAny reports interface{}, which any is another name for. One with a comment inside stays: that may say
// what the type is for.
func UseAny(runner *rules.Runner, node ast.Node) {
	typ := node.(*ast.InterfaceType)
	if len(typ.Methods.List) > 0 || !runner.HasGo(anyMinor) {
		return
	}

	code := rules.WithoutSuppressions(runner.Text(typ.Pos(), typ.End()))
	if !rules.HasComment(code) && scope.IsPredeclared(runner, "any") {
		runner.ReportFixable(typ.Pos(), rules.Issue{ArgStr1: "interface{}"}, runner.Replace(typ.Pos(), typ.End(), "any"))
	}
}
