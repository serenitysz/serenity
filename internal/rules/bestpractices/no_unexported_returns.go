package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoUnexportedReturns reports an exported function that returns a type which its callers cannot name.
func NoUnexportedReturns(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)
	if fn.Type.Results == nil || !fn.Name.IsExported() || !runner.Importable() ||
		fn.Recv != nil && !ast.IsExported(rules.ReceiverType(fn)) {
		return
	}

	for _, result := range fn.Type.Results.List {
		if typ := unexported(result.Type); typ != nil && !isTypeParam(fn, typ.Name) && !hasOtherName(runner, typ) {
			runner.Report(result.Type.Pos(), rules.Issue{ArgStr1: rules.PackContext2(fn.Name.Name, typ.Name)})
			return
		}
	}
}

// unexported returns the name of a type that only its package can use, which is what the type is, points
// to or has as elements, or nil.
func unexported(typ ast.Expr) *ast.Ident {
	switch t := typ.(type) {
	case *ast.Ident:
		if !t.IsExported() && !rules.IsBasicType(t.Name) && t.Name != "error" && t.Name != "any" {
			return t
		}
	case *ast.StarExpr:
		return unexported(t.X)
	case *ast.ParenExpr:
		return unexported(t.X)
	case *ast.ArrayType:
		return unexported(t.Elt)
	case *ast.ChanType:
		return unexported(t.Value)
	case *ast.MapType:
		if key := unexported(t.Key); key != nil {
			return key
		}

		return unexported(t.Value)
	case *ast.IndexExpr:
		return unexported(t.X)
	case *ast.IndexListExpr:
		return unexported(t.X)
	}

	return nil
}

// hasOtherName reports whether a type is only another name for one that callers can name.
func hasOtherName(runner *rules.Runner, typ *ast.Ident) bool {
	const enough = 8 // more is a circle, which does not compile

	types := scope.Types{Runner: runner}

	for range enough {
		spec := types.Spec(typ.Name)
		if spec == nil || !spec.Assign.IsValid() {
			return false
		}

		if typ = unexported(spec.Type); typ == nil {
			return true
		}
	}

	return false
}

// isTypeParam reports whether name stands for any type in a function, or in the type that it is a method
// of.
func isTypeParam(fn *ast.FuncDecl, name string) (found bool) {
	is := func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		found = found || ok && id.Name == name

		return !found
	}

	if fn.Recv != nil {
		ast.Inspect(fn.Recv.List[0].Type, is)
	}

	if fn.Type.TypeParams != nil {
		for _, field := range fn.Type.TypeParams.List {
			for _, id := range field.Names {
				is(id)
			}
		}
	}

	return found
}
