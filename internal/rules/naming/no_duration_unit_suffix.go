package naming

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoDurationUnitSuffix reports a time.Duration with a name such as timeoutSecs.
func NoDurationUnitSuffix(runner *rules.Runner, node ast.Node) {
	name := node.(*ast.Ident).Name

	unit := unitOf(name)
	if unit == "" || !isDuration(runner, node.(*ast.Ident)) {
		return
	}

	runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, unit)})
}

// unitOf returns the unit of time, plural or not, at the end of a name that has more than that. Min is not
// one of them: it often means the lowest value.
func unitOf(name string) string {
	start := len(name) - 1
	for start > 0 && (name[start] < 'A' || name[start] > 'Z') {
		start--
	}

	if start > 0 && name[start:] == "S" && name[start-1] == 'M' {
		start--
	}

	if start <= 0 {
		return ""
	}

	switch unit := name[start:]; strings.TrimSuffix(unit, "s") {
	case "Hour", "Minute", "Second", "Sec", "Millisecond", "Milli", "Msec", "MS", "Microsecond", "Micro", "Usec",
		"Nanosecond", "Nano", "Nsec":
		return unit
	default:
		if unit == "Mins" || unit == "Ms" {
			return unit
		}
	}

	return ""
}

// isDuration reports whether id, the name being visited, is declared as a time.Duration.
func isDuration(runner *rules.Runner, id *ast.Ident) bool {
	switch decl := runner.Parent.(type) {
	case *ast.Field:
		return isDurationType(runner, decl.Type)
	case *ast.ValueSpec:
		if decl.Type != nil {
			return isDurationType(runner, decl.Type)
		}

		i := slices.Index(decl.Names, id)

		return len(decl.Values) == len(decl.Names) && givesDuration(runner, decl.Values[i])
	case *ast.AssignStmt:
		i := slices.Index(decl.Lhs, ast.Expr(id))

		return len(decl.Rhs) == len(decl.Lhs) && givesDuration(runner, decl.Rhs[i])
	}

	return false
}

func isDurationType(runner *rules.Runner, typ ast.Expr) bool {
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	return scope.Is(runner, typ, "time", "Duration")
}

// givesDuration reports whether the value of expr is a time.Duration, or points to one, as those of
// 5 * time.Second and flag.Duration("timeout", 0, "") do.
func givesDuration(runner *rules.Runner, expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return givesDuration(runner, e.X)
	case *ast.BinaryExpr:
		return e.Op.Precedence() > token.EQL.Precedence() && (givesDuration(runner, e.X) || givesDuration(runner, e.Y))
	case *ast.CallExpr:
		return isAnyOf(runner, e.Fun, "Duration", "Since", "Until") || scope.Is(runner, e.Fun, "flag", "Duration")
	case *ast.SelectorExpr:
		return isAnyOf(runner, e, "Nanosecond", "Microsecond", "Millisecond", "Second", "Minute", "Hour")
	}

	return false
}

func isAnyOf(runner *rules.Runner, expr ast.Expr, names ...string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && slices.Contains(names, sel.Sel.Name) && scope.Is(runner, sel, "time", sel.Sel.Name)
}
