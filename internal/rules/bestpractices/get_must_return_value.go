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

	if fn.Name == nil || !isGetter(fn.Name.Name) || givesThroughParam(fn.Type.Params) {
		return
	}

	results := fn.Type.Results

	if results == nil || len(results.List) == 0 {
		r.report(runner, fn)
		return
	}

	nonErrorReturns := 0

	for _, field := range results.List {
		if isErrorType(field.Type) && !getsError(fn) {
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

// getsError reports whether an error is what fn says it gets, as in GetError and Error.Get.
func getsError(fn *ast.FuncDecl) bool {
	name := fn.Name.Name

	if name == "Get" && fn.Recv != nil && len(fn.Recv.List) > 0 {
		recv := fn.Recv.List[0].Type
		if star, ok := recv.(*ast.StarExpr); ok {
			recv = star.X
		}

		if id, ok := recv.(*ast.Ident); ok {
			name = id.Name
		}
	}

	return strings.HasSuffix(name, "Error") || strings.HasSuffix(name, "Err")
}

// givesThroughParam reports whether a function may hand its value over through a parameter,
// as in Get(key string, value any) error, or handles the HTTP method GET. Values, and the
// context.Context of a call, only go in.
func givesThroughParam(params *ast.FieldList) bool {
	for _, field := range params.List {
		switch t := field.Type.(type) {
		case *ast.StarExpr, *ast.InterfaceType, *ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.ChanType:
			return true
		case *ast.Ident:
			if t.Name == "any" {
				return true
			}
		case *ast.SelectorExpr:
			pkg, ok := t.X.(*ast.Ident)
			if !ok {
				continue
			}

			switch t.Sel.Name {
			case "ResponseWriter", "Writer":
				return true
			case "Context":
				// The Context of a web framework carries the response.
				if pkg.Name != "context" {
					return true
				}
			}
		}
	}

	return false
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
