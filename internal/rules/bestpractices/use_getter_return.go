package bestpractices

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseGetterReturn reports a function named Get that gives no value: not in a result besides an error,
// nor through a parameter.
func UseGetterReturn(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)

	if !isGetter(fn.Name.Name) || givesThroughParam(fn.Type.Params) {
		return
	}

	if results := fn.Type.Results; results != nil {
		for _, field := range results.List {
			if !isErrorType(field.Type) || getsError(fn) {
				return
			}
		}
	}

	runner.Report(fn.Name.Pos(), rules.Issue{ArgStr1: fn.Name.Name})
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

func isErrorType(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "error"
}
