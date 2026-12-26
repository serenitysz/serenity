package bestpractices

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type GetMustReturnValueRule struct {
	Severity rules.Severity
}

func (r *GetMustReturnValueRule) Name() string {
	return "get-must-return-value"
}

func (r *GetMustReturnValueRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (r *GetMustReturnValueRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Name == nil || !isGetter(fn.Name.Name) {
		return
	}

	results := fn.Type.Results

	if results == nil || len(results.List) == 0 {
		r.report(runner, fn)
		return
	}

	nonErrorReturns := 0

	for _, field := range results.List {
		if isErrorType(field.Type) {
			continue
		}

		count := max(1, len(field.Names))

		nonErrorReturns += count

		if nonErrorReturns > 0 {
			return
		}
	}

	r.report(runner, fn)
}

// isGetter reports whether name starts with the word Get: Get, GetName and Get2, not Getaway.
func isGetter(name string) bool {
	rest, ok := strings.CutPrefix(name, "Get")
	if !ok {
		return false
	}

	next, _ := utf8.DecodeRuneInString(rest)

	return !unicode.IsLower(next)
}

func (r *GetMustReturnValueRule) report(runner *rules.Runner, fn *ast.FuncDecl) {
	runner.Report(fn.Name.Pos(), rules.Issue{
		ArgStr1:  fn.Name.Name,
		ID:       rules.GetMustReturnValueID,
		Severity: r.Severity,
	})
}

func isErrorType(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name == "error"
	case *ast.SelectorExpr:
		return false
	}

	return false
}
