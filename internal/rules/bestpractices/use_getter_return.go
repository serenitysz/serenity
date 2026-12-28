package bestpractices

import (
	"go/ast"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseGetterReturn reports a function named Get or get that gives no value: not in a result besides an
// error, nor through a parameter.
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

// isGetter reports whether name starts with the word Get or get: Get, getName and Get2, not Getaway.
func isGetter(name string) bool {
	rest, ok := strings.CutPrefix(name, "Get")
	if !ok {
		rest, ok = strings.CutPrefix(name, "get")
	}

	if !ok {
		return false
	}

	next, _ := utf8.DecodeRuneInString(rest)

	return !unicode.IsLower(next)
}

// getsError reports whether an error is what fn gets: its name says so, as in GetError and Error.Get, or it
// takes one, as in getCause(err error) error.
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

	return strings.HasSuffix(name, "Error") || strings.HasSuffix(name, "Err") ||
		slices.ContainsFunc(fn.Type.Params.List, func(param *ast.Field) bool { return isErrorType(param.Type) })
}

// givesThroughParam reports whether a function may hand its value over through a parameter, as in
// Get(key string, value any) error, or is about the HTTP method GET, as in Get(path string, h http.Handler).
// Values, and the context.Context of a call, only go in.
func givesThroughParam(params *ast.FieldList) bool {
	for _, param := range params.List {
		if slices.ContainsFunc(param.Names, isDestination) {
			return true
		}

		typ := param.Type
		if rest, ok := typ.(*ast.Ellipsis); ok {
			typ = rest.Elt
		}

		if isContextType(typ) {
			continue
		}

		if sel, ok := typ.(*ast.SelectorExpr); ok {
			typ = sel.Sel
		}

		switch t := typ.(type) {
		case *ast.StarExpr, *ast.InterfaceType, *ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.ChanType:
			return true
		case *ast.Ident:
			// The Context of a web framework carries the response.
			if t.Name == "any" || t.Name == "Context" || strings.HasSuffix(t.Name, "Writer") ||
				strings.HasSuffix(t.Name, "Handler") || strings.HasSuffix(t.Name, "HandlerFunc") {
				return true
			}
		}
	}

	return false
}

func isDestination(name *ast.Ident) bool {
	return name.Name == "dst" || name.Name == "dest" || name.Name == "out"
}

func isErrorType(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "error"
}
