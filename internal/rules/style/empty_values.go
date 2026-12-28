package style

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// How an empty map or slice is written, in the order of the options in the messages. No code that makes one
// writes nil: a variable has it from the start.
const (
	withMake = iota
	withLiteral
	withNil
)

// emptyStyles has the values of the setting style for them.
var emptyStyles = [...]string{withMake: "make", withLiteral: "literal", withNil: "nil"}

// UseMapStyle returns the check for the empty maps that are not written in a style: make for make(map[K]V), and
// literal for map[K]V{}. A type with a name does not count, since Labels{} says nothing of a map.
func UseMapStyle(style string) rules.Check {
	return useEmptyStyle(style, ")", func(typ ast.Expr) bool {
		_, ok := typ.(*ast.MapType)
		return ok
	})
}

// UseSliceStyle is UseMapStyle for slices: make for make([]T, 0), literal for []T{}, and nil for neither.
func UseSliceStyle(style string) rules.Check {
	return useEmptyStyle(style, ", 0)", func(typ ast.Expr) bool {
		list, ok := typ.(*ast.ArrayType)
		return ok && list.Len == nil
	})
}

// useEmptyStyle returns the check for the empty values of some types that are not written in a style. rest is
// what comes after the type in a call of make.
func useEmptyStyle(name, rest string, isKind func(ast.Expr) bool) rules.Check {
	style := slices.Index(emptyStyles[:], name) // -1 where the config has none

	return func(runner *rules.Runner, node ast.Node) {
		typ, written := emptyValue(node)
		if style < 0 || written == style || !isKind(typ) || !isReplaceable(runner) {
			return
		}

		var fix *rules.Edit

		switch style {
		case withMake:
			fix = around(runner, typ, "make(", rest)
		case withLiteral:
			fix = around(runner, typ, "", "{}")
		}

		runner.ReportFixable(node.Pos(), rules.Issue{ArgInt1: uint32(style)}, fix)
	}
}

// emptyValue returns the type of the empty map or slice that a node makes, as the code has it, and how that is
// written. The type is nil for another node.
func emptyValue(node ast.Node) (typ ast.Expr, written int) {
	switch n := node.(type) {
	case *ast.CompositeLit:
		if len(n.Elts) == 0 {
			return n.Type, withLiteral
		}
	case *ast.CallExpr:
		if scope.IsNamed(n.Fun, "make") && len(n.Args) > 0 && !slices.ContainsFunc(n.Args[1:], isNotZero) {
			return n.Args[0], withMake
		}
	}

	return nil, 0
}

func isNotZero(size ast.Expr) bool {
	lit, ok := size.(*ast.BasicLit)
	return !ok || lit.Value != "0"
}

// isReplaceable reports whether the value being visited can be written in another way: only a literal has an
// address, only a call can come after defer and go, and the code can have a make of its own.
func isReplaceable(runner *rules.Runner) bool {
	i := 1
	for ; isParen(runner.Ancestor(i)); i++ {
	}

	switch n := runner.Ancestor(i).(type) {
	case *ast.DeferStmt, *ast.GoStmt:
		return false
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			return false
		}
	}

	hidden, _ := scope.Find(runner.Stack, &ast.Ident{Name: "make", NamePos: runner.Ancestor(0).Pos()})

	return hidden == nil
}

func isParen(node ast.Node) bool {
	_, ok := node.(*ast.ParenExpr)
	return ok
}

// around returns the edits that put two texts around a type, in place of the rest of the node being visited.
func around(runner *rules.Runner, typ ast.Expr, before, after string) *rules.Edit {
	node := runner.Ancestor(0)
	return runner.Replace(node.Pos(), typ.Pos(), before).Then(runner.Replace(typ.End(), node.End(), after))
}
