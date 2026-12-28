package style

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// slicesMinor is the version of Go that brought the package slices.
const slicesMinor = 21

// UseSlicesSort reports a call of sort that one of slices replaces. Of the types that sort themselves, it only
// looks at the slices that the package keeps for itself: others may do more than swap two elements.
func UseSlicesSort(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 {
		return
	}

	// The functions for the natural order of the elements, and for another one.
	var natural, other string

	switch fn.Sel.Name {
	case "Float64s", "Ints", "Strings":
		natural = "slices.Sort"
	case "Float64sAreSorted", "IntsAreSorted", "StringsAreSorted":
		natural = "slices.IsSorted"
	case "Slice", "Sort":
		natural, other = "slices.Sort", "slices.SortFunc"
	case "SliceStable", "Stable":
		natural, other = "slices.Sort", "slices.SortStableFunc"
	case "SliceIsSorted", "IsSorted":
		natural, other = "slices.IsSorted", "slices.IsSortedFunc"
	default:
		return
	}

	if !scope.Is(runner, fn, "sort", fn.Sel.Name) || !runner.HasGo(slicesMinor) {
		return
	}

	list := call.Args[0]
	if other != "" {
		list = inNaturalOrder(runner, call)
	}

	if list == nil {
		if comparesElements(runner, call) || isSorter(runner, call.Args[0]) {
			runner.Report(call.Pos(), rules.Issue{ArgStr1: rules.PackContext2(rules.ExprName(fn), other)})
		}

		return
	}

	fix := runner.Replace(list.End(), call.Rparen, "").
		Then(imports.Add(runner, runner.Replace(fn.Pos(), list.Pos(), natural+"("), "slices"))

	if !imports.CanDrop(runner, "sort") {
		fix = nil
	}

	runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: rules.PackContext2(rules.ExprName(fn), natural)}, fix)
}

// inNaturalOrder returns the list in a call such as sort.Sort(sort.StringSlice(list)), or sort.Slice(list, less) where
// less only asks which element is smaller. It is nil for another call.
func inNaturalOrder(runner *rules.Runner, call *ast.CallExpr) ast.Expr {
	if conv, ok := call.Args[0].(*ast.CallExpr); ok && len(conv.Args) == 1 {
		// Float64Slice, IntSlice and StringSlice are the types of sort with such a name.
		typ, ok := conv.Fun.(*ast.SelectorExpr)
		if ok && strings.HasSuffix(typ.Sel.Name, "Slice") && scope.Is(runner, typ, "sort", typ.Sel.Name) {
			return conv.Args[0]
		}
	}

	less, i, j := lessOf(runner, call)
	if less == nil || len(less.Body.List) != 1 {
		return nil
	}

	ret, ok := less.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}

	list := call.Args[0]
	if smaller, ok := ast.Unparen(ret.Results[0]).(*ast.BinaryExpr); ok && smaller.Op == token.LSS &&
		isElement(runner, smaller.X, list, i) && isElement(runner, smaller.Y, list, j) {
		return list
	}

	return nil
}

// isElement reports whether an expression is the element of a list at the place with a name.
func isElement(runner *rules.Runner, expr, list ast.Expr, place string) bool {
	index, ok := expr.(*ast.IndexExpr)
	return ok && scope.IsNamed(index.Index, place) && runner.IsSameCode(index.X, list)
}

// lessOf returns the function in a call such as sort.Slice(list, less), and the names of its two parameters. It is
// nil when the function is not in the call or does not name them, or when the list may be another one each time.
func lessOf(runner *rules.Runner, call *ast.CallExpr) (less *ast.FuncLit, i, j string) {
	less, ok := call.Args[len(call.Args)-1].(*ast.FuncLit)
	if !ok || !scope.IsPure(runner, call.Args[0]) {
		return nil, "", ""
	}

	const places = 2

	var names []*ast.Ident
	for _, field := range less.Type.Params.List {
		names = append(names, field.Names...)
	}

	if len(names) != places {
		return nil, "", ""
	}

	return less, names[0].Name, names[1].Name
}

// comparesElements reports whether the function in a call such as sort.Slice(list, less) uses the places that it
// gets for nothing but the elements there.
func comparesElements(runner *rules.Runner, call *ast.CallExpr) bool {
	less, i, j := lessOf(runner, call)
	if less == nil {
		return false
	}

	list := call.Args[0]
	places, elements := 0, 0

	ast.Inspect(less.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Name == i || n.Name == j {
				places++
			}
		case *ast.IndexExpr:
			if isElement(runner, n, list, i) || isElement(runner, n, list, j) {
				elements++
			}
		}

		return true
	})

	return elements > 0 && elements == places
}

// isSorter reports whether an expression makes a list one of a type of the package that is only there to sort it.
func isSorter(runner *rules.Runner, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}

	name, ok := call.Fun.(*ast.Ident)
	if !ok || name.IsExported() {
		return false
	}

	types := scope.Types{Runner: runner}
	spec := types.Spec(name.Name)

	if spec == nil {
		return false
	}

	_, isSlice := spec.Type.(*ast.ArrayType)

	return isSlice
}
