package bestpractices

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseContextFirst returns the check for each context.Context that comes after other parameters. Those of a
// type in allow, as the code writes it, and those of testing, such as *testing.T, can come before it.
func UseContextFirst(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		fn := node.(*ast.FuncDecl)
		params := fn.Type.Params.List

		first := 0 // the first one that no context can come after
		for first < len(params) && (isContextType(params[first].Type) || canComeFirst(runner, params[first].Type, allow)) {
			first++
		}

		for i := first + 1; i < len(params); i++ {
			if isContextType(params[i].Type) {
				reportContexts(runner, fn, first)
				return
			}
		}
	}
}

func canComeFirst(runner *rules.Runner, typ ast.Expr, allow []string) bool {
	return scope.IsTestType(typ) || slices.ContainsFunc(allow, func(name string) bool {
		return string(runner.Text(typ.Pos(), typ.End())) == name
	})
}

// reportContexts reports every context after the parameter that none can come after. The issues do not pass
// through a slice: most functions have none.
func reportContexts(runner *rules.Runner, fn *ast.FuncDecl, first int) {
	params := fn.Type.Params.List

	var fix *rules.Edit

	// Nothing tells which parameter a comment is about, so the fix could not move it along. It
	// reorders the whole list, so one suppressed offender keeps it as is.
	if !rules.HasComment(runner.Text(fn.Type.Params.Opening, fn.Type.Params.Closing)) &&
		!anySuppressed(runner, params[first:]) {
		fix = reorderContextParams(runner, params, first)
	}

	for i := first; i < len(params); i++ {
		p := params[i]
		if !isContextType(p.Type) {
			continue
		}

		// One without a name goes by its place.
		issue := rules.Issue{ArgStr1: rules.PackContext2("", fn.Name.Name), ArgInt1: uint32(i + 1)}
		if len(p.Names) > 0 {
			issue = rules.Issue{ArgStr1: rules.PackContext2(p.Names[0].Name, fn.Name.Name)}
		}

		// All of them have the same fix, which is applied once.
		runner.ReportUnsafeFixable(p.Pos(), issue, fix)
	}
}

// reorderContextParams returns the edit that moves the contexts to where the first other parameter is. What
// is between two parameters stays in its place, so a list with one per line stays that way.
func reorderContextParams(runner *rules.Runner, params []*ast.Field, first int) *rules.Edit {
	reordered := slices.Clone(params[:first])

	for _, contexts := range []bool{true, false} {
		for _, param := range params[first:] {
			if isContextType(param.Type) == contexts {
				reordered = append(reordered, param)
			}
		}
	}

	start, end := params[0].Pos(), params[len(params)-1].End()
	text := make([]byte, 0, end-start)

	for i, param := range reordered {
		text = append(text, runner.Text(param.Pos(), param.End())...)

		if i+1 < len(params) {
			text = append(text, runner.Text(params[i].End(), params[i+1].Pos())...)
		}
	}

	return runner.Replace(start, end, string(text))
}

func isContextType(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		x, ok := t.X.(*ast.Ident)

		return ok && x.Name == "context" && t.Sel.Name == "Context"
	case *ast.StarExpr:
		if sel, ok := t.X.(*ast.SelectorExpr); ok {
			x, ok := sel.X.(*ast.Ident)

			return ok && x.Name == "context" && sel.Sel.Name == "Context"
		}
	}

	return false
}

// anySuppressed reports whether a suppression covers one of the context parameters in params.
func anySuppressed(runner *rules.Runner, params []*ast.Field) bool {
	for _, p := range params {
		if isContextType(p.Type) && runner.Suppressed(p.Pos()) {
			return true
		}
	}

	return false
}
