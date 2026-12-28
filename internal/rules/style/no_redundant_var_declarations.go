package style

import (
	"bytes"
	"go/ast"
	"go/constant"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoRedundantVarDeclarations reports var x int = 0, where the value is the zero one, and var x T = T{},
// where the value gives x its type.
func NoRedundantVarDeclarations(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ValueSpec)

	// var _ I = T{} checks that T has the methods of I.
	if spec.Type == nil || len(spec.Names) != 1 || len(spec.Values) != 1 || runner.ConstDepth > 0 ||
		spec.Names[0].Name == "_" {
		return
	}

	var (
		name, value = spec.Names[0], spec.Values[0]
		part        uint32 // which option of the message says what is redundant, from there to there
		from, to    token.Pos
	)

	switch types := (scope.Types{Runner: runner}); {
	case isZero(&types, spec.Type, value):
		part, from, to = 0, spec.Type.End(), value.End()
	case hasType(&types, value, spec.Type):
		part, from, to = 1, name.End(), spec.Type.End()
	default:
		return
	}

	text := string(bytes.TrimSpace(runner.Text(from, to)))

	fix := runner.Replace(from, to, "")
	if part == 1 && !imports.CanDropIn(runner, spec.Type) {
		fix = nil
	}

	runner.ReportFixable(name.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name.Name, text), ArgInt1: part}, fix)
}

// isZero reports whether value is the zero one of a type. A 0 in an interface is not.
func isZero(types *scope.Types, typ, value ast.Expr) bool {
	switch v := value.(type) {
	case *ast.Ident:
		if v.Name == "nil" {
			return true
		}

		return v.Name == "false" && isBasic(types, typ)
	case *ast.BasicLit:
		return isZeroLiteral(v) && isBasic(types, typ)
	}

	return false
}

func isZeroLiteral(lit *ast.BasicLit) bool {
	switch value := constant.MakeFromLiteral(lit.Value, lit.Kind, 0); value.Kind() {
	case constant.String:
		return constant.StringVal(value) == ""
	case constant.Int, constant.Float, constant.Complex:
		return constant.Sign(value) == 0
	default:
		return false
	}
}

// isBasic reports whether a type is certainly a number, a string or a bool, whatever its name.
func isBasic(types *scope.Types, typ ast.Expr) bool {
	if id, ok := types.Underlying(typ).(*ast.Ident); ok {
		return rules.IsBasicType(id.Name)
	}

	return scope.Is(types.Runner, typ, "time", "Duration")
}

// hasType reports whether value certainly has a type without being given it.
func hasType(types *scope.Types, value, typ ast.Expr) bool {
	if call, ok := value.(*ast.CallExpr); ok && len(call.Args) == 1 && resultIs(call, typ) {
		return true
	}

	stack := types.Runner.Stack

	if id, ok := typ.(*ast.Ident); ok && rules.IsBasicType(id.Name) {
		has := types.Basic(stack, value)
		return has == id.Name || has == "rune" && id.Name == "int32"
	}

	return scope.IsSame(typ, types.Of(stack, value))
}

// resultIs reports whether a call with one argument is a conversion to a type, or one of a function that
// is known to return it.
func resultIs(call *ast.CallExpr, typ ast.Expr) bool {
	if fn, ok := call.Fun.(*ast.Ident); ok {
		switch fn.Name {
		case "new":
			ptr, ok := typ.(*ast.StarExpr)
			return ok && scope.IsSame(ptr.X, call.Args[0])
		case "len", "cap":
			return scope.IsNamed(typ, "int")
		}
	}

	return scope.IsSame(typ, ast.Unparen(call.Fun)) || scope.IsNamed(typ, "error") && rules.IsErrorConstructor(call)
}
