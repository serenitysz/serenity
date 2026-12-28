package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoBlankRangeValue reports a _ at the end of the variables of a range.
func NoBlankRangeValue(runner *rules.Runner, node ast.Node) {
	loop := node.(*ast.RangeStmt)

	switch keyless := scope.IsNamed(loop.Key, "_"); {
	case keyless && (loop.Value == nil || scope.IsNamed(loop.Value, "_")):
		runner.ReportFixable(loop.Key.Pos(), rules.Issue{}, runner.Replace(loop.Key.Pos(), loop.Range, ""))
	case !keyless && scope.IsNamed(loop.Value, "_"):
		runner.ReportFixable(loop.Value.Pos(), rules.Issue{}, runner.Replace(loop.Key.End(), loop.Value.End(), ""))
	}
}
