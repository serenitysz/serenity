package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type ContextFirstRule struct {
	Severity rules.Severity
}

func (c *ContextFirstRule) Name() string {
	return "context-first-param"
}

func (c *ContextFirstRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (c *ContextFirstRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Type.Params == nil || len(fn.Type.Params.List) <= 1 {
		return
	}

	params := fn.Type.Params.List
	first := 0

	// Only one context can come first: others may follow it, as in (ctx, parent context.Context).
	for first < len(params) && isContextType(params[first].Type) {
		first++
	}

	// A test helper takes its *testing.T first, then the context.
	if first == 0 && isTestType(params[0].Type) {
		first = 1
	}

	for i := first + 1; i < len(params); i++ {
		if isContextType(params[i].Type) {
			c.report(runner, fn, i)
			return
		}
	}
}

// report reports every context parameter from the first misplaced one on. The issues do not
// pass through a slice: most functions have none.
func (c *ContextFirstRule) report(runner *rules.Runner, fn *ast.FuncDecl, first int) {
	params := fn.Type.Params.List

	var fix *rules.Edit

	// Nothing tells which parameter a comment is about, so the fix could not move it along. It
	// reorders the whole list, so one suppressed offender keeps it as is.
	if !rules.HasComment(runner.Text(fn.Type.Params.Opening, fn.Type.Params.Closing)) &&
		!anySuppressed(runner, params[first:]) {
		fix = reorderContextParams(runner, params)
	}

	for i := first; i < len(params); i++ {
		p := params[i]
		if !isContextType(p.Type) {
			continue
		}

		paramName := ""
		if len(p.Names) > 0 {
			paramName = p.Names[0].Name
		}

		// All of them have the same fix, which is applied once.
		runner.ReportUnsafeFixable(p.Pos(), rules.Issue{
			ArgStr1:  rules.PackContext2(paramName, fn.Name.Name),
			ArgInt1:  uint32(i + 1),
			ID:       rules.UseContextInFirstParamID,
			Severity: c.Severity,
		}, fix)
	}
}

// reorderContextParams returns the edit that moves the contexts before the other parameters, but
// after the *testing.T of a test helper. What is between two parameters stays in its place, so a
// list with one per line stays that way.
func reorderContextParams(runner *rules.Runner, params []*ast.Field) *rules.Edit {
	reordered := make([]*ast.Field, 0, len(params))

	rest := params
	if isTestType(params[0].Type) {
		reordered, rest = append(reordered, params[0]), params[1:]
	}

	for _, contexts := range []bool{true, false} {
		for _, param := range rest {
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

// isTestType reports *testing.T and its like, and testing.TB.
func isTestType(expr ast.Expr) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}

	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	pkg, ok := sel.X.(*ast.Ident)

	return ok && pkg.Name == "testing"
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
		if isContextType(p.Type) && runner.Suppressed(rules.UseContextInFirstParamID, p.Pos()) {
			return true
		}
	}

	return false
}
