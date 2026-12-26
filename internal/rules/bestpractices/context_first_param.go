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

	for i := 1; i < len(params); i++ {
		if isContextType(params[i].Type) {
			c.report(runner, fn, i)
			return
		}
	}
}

// report reports every context parameter from the first misplaced one on. The issues do not
// pass through a slice: most functions have none, and the fix keeps params as it was.
func (c *ContextFirstRule) report(runner *rules.Runner, fn *ast.FuncDecl, first int) {
	params := fn.Type.Params.List
	report := runner.ReportUnsafeFixable

	// The fix reorders the whole parameter list, so one suppressed offender keeps it as is.
	if runner.ShouldAutofixUnsafe() && !anySuppressed(runner, params[first:]) {
		reordered := reorderContextParams(params)
		if !sameFieldOrder(params, reordered) {
			fn.Type.Params.List = reordered
			runner.Modified = true
		}

		report = runner.ReportFixedUnsafe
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

		report(p.Pos(), rules.Issue{
			ArgStr1:  rules.PackContext2(paramName, fn.Name.Name),
			ArgInt1:  uint32(i + 1),
			ID:       rules.UseContextInFirstParamID,
			Severity: c.Severity,
		})
	}
}

func reorderContextParams(params []*ast.Field) []*ast.Field {
	reordered := make([]*ast.Field, 0, len(params))

	for _, param := range params {
		if isContextType(param.Type) {
			reordered = append(reordered, param)
		}
	}

	for _, param := range params {
		if !isContextType(param.Type) {
			reordered = append(reordered, param)
		}
	}

	return reordered
}

func sameFieldOrder(before, after []*ast.Field) bool {
	if len(before) != len(after) {
		return false
	}

	for i := range before {
		if before[i] != after[i] {
			return false
		}
	}

	return true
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
