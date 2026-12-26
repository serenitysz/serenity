package bestpractices

import (
	"bytes"
	"go/ast"
	"go/token"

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
// pass through a slice: most functions have none, and the fix keeps params as it was.
func (c *ContextFirstRule) report(runner *rules.Runner, fn *ast.FuncDecl, first int) {
	params := fn.Type.Params.List
	report := runner.ReportUnsafeFixable

	switch {
	case hasComment(runner, fn.Type.Params):
		// Nothing tells which parameter a comment is about, so the fix could not move it along.
		report = runner.Report
	case runner.ShouldAutofixUnsafe() && !anySuppressed(runner, params[first:]):
		// The fix reorders the whole parameter list, so one suppressed offender keeps it as is.
		fn.Type.Params.List = reorderContextParams(runner, params)
		runner.Modified = true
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

func reorderContextParams(runner *rules.Runner, params []*ast.Field) []*ast.Field {
	reordered := make([]*ast.Field, 0, len(params))

	rest := params
	if isTestType(params[0].Type) {
		reordered, rest = append(reordered, params[0]), params[1:]
	}

	for _, param := range rest {
		if isContextType(param.Type) {
			reordered = append(reordered, param)
		}
	}

	for _, param := range rest {
		if !isContextType(param.Type) {
			reordered = append(reordered, param)
		}
	}

	keepLines(runner.TokenFile(), params, reordered)

	return reordered
}

// keepLines moves each parameter to the line that had one in its place. The printer breaks
// lines where positions do, so a list with one parameter per line stays that way.
func keepLines(file *token.File, before, after []*ast.Field) {
	if file == nil {
		return
	}

	line := func(pos token.Pos) int { return file.PositionFor(pos, false).Line }

	if line(before[0].Pos()) == line(before[len(before)-1].End()) {
		return
	}

	starts := make([]token.Pos, len(before))

	for i, param := range before {
		if line(param.Pos()) != line(param.End()) {
			return
		}

		starts[i] = file.LineStart(line(param.Pos()))
	}

	for i, param := range after {
		rules.MoveTo(param, starts[i])
	}
}

// hasComment reports whether list may hold a comment. It reads the source, since a run that
// only reports parses files without their comments.
func hasComment(runner *rules.Runner, list *ast.FieldList) bool {
	file := runner.TokenFile()
	if file == nil || len(runner.Src) != file.Size() {
		return false
	}

	src := runner.Src[file.Offset(list.Opening):file.Offset(list.Closing)]

	return bytes.Contains(src, []byte("//")) || bytes.Contains(src, []byte("/*"))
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
