package bestpractices

import (
	"cmp"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseCheapOperandFirst reports an operand of && or || that only looks at variables, after one with a call
// that goes through a text or a list. It speaks only when their order cannot matter: the first one cannot
// panic, and there is nothing but calls that only answer in the others that it would go before.
func UseCheapOperandFirst(runner *rules.Runner, node ast.Node) {
	expr := node.(*ast.BinaryExpr)
	if expr.Op != token.LAND && expr.Op != token.LOR {
		return
	}

	parent := 1
	for isParen(runner.Ancestor(parent)) {
		parent++
	}

	if above, ok := runner.Ancestor(parent).(*ast.BinaryExpr); ok && above.Op == expr.Op {
		return // a part of a longer one
	}

	var (
		cheap, found ast.Expr
		call         string
	)

	// From the last operand to the first one: a && b && c is (a && b) && c.
	for rest := ast.Expr(expr); rest != nil; {
		operand := rest
		if e, ok := ast.Unparen(rest).(*ast.BinaryExpr); ok && e.Op == expr.Op {
			operand, rest = e.Y, e.X
		} else {
			rest = nil
		}

		if isCheap(operand) {
			cheap = operand
		} else if cheap != nil {
			if name := slowCall(runner, operand); name != "" && scope.IsPure(runner, operand) {
				found, call = cheap, name
			} else {
				cheap = nil
			}
		}
	}

	if found != nil {
		runner.Report(found.Pos(), rules.Issue{ArgStr1: rules.PackContext2(runner.Code(found), call)})
	}
}

// isCheap reports whether an operand is made of names, literals and what the processor does at once, and
// cannot panic. A look for the empty text saves nothing: a call that goes through one ends at once.
func isCheap(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return true
	case *ast.BasicLit:
		return e.Value != `""`
	case *ast.ParenExpr:
		return isCheap(e.X)
	case *ast.UnaryExpr:
		return (e.Op == token.NOT || e.Op == token.SUB) && isCheap(e.X)
	case *ast.CallExpr:
		return len(e.Args) == 1 && (scope.IsNamed(e.Fun, "len") || scope.IsNamed(e.Fun, "cap")) && isCheap(e.Args[0])
	case *ast.BinaryExpr:
		switch e.Op {
		case token.QUO, token.REM, token.SHL, token.SHR:
			return false // by zero, or by less
		case token.EQL, token.NEQ:
			if !isConstant(e.X) && !isConstant(e.Y) {
				return false // two interfaces with a slice inside cannot be compared
			}
		}

		return isCheap(e.X) && isCheap(e.Y)
	}

	return false
}

func isConstant(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.BasicLit:
		return true
	case *ast.UnaryExpr:
		return isConstant(e.X)
	case *ast.Ident:
		return e.Name == "nil" || e.Name == "true" || e.Name == "false"
	}

	return false
}

// slowCall returns the name of a function that an operand calls, and that takes longer than one that
// isCheap, or "".
func slowCall(runner *rules.Runner, operand ast.Expr) string {
	switch e := operand.(type) {
	case *ast.ParenExpr:
		return slowCall(runner, e.X)
	case *ast.UnaryExpr:
		return slowCall(runner, e.X)
	case *ast.BinaryExpr:
		return cmp.Or(slowCall(runner, e.X), slowCall(runner, e.Y))
	case *ast.CallExpr:
		if isSlow(runner, e.Fun) {
			return rules.ExprName(e.Fun)
		}

		for _, arg := range e.Args {
			if name := slowCall(runner, arg); name != "" {
				return name
			}
		}
	}

	return ""
}

// isSlow reports whether fn is a function of the standard library that goes through a text or a list, and
// does nothing but answer.
func isSlow(runner *rules.Runner, fn ast.Expr) bool {
	sel, ok := fn.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	switch sel.Sel.Name {
	case "Compare", "Contains", "ContainsAny", "ContainsRune", "Count", "DeepEqual", "Equal", "EqualFold", "Fields",
		"Index", "IndexAny", "IndexByte", "IndexRune", "IsSorted", "Join", "LastIndex", "LastIndexAny", "LastIndexByte",
		"Max", "Min", "Split", "ToLower", "ToUpper", "Trim", "TrimLeft", "TrimRight", "TrimSpace":
	default:
		return false
	}

	for _, path := range [...]string{"bytes", "maps", "reflect", "slices", "strings"} {
		if scope.Is(runner, fn, path, sel.Sel.Name) {
			return true
		}
	}

	return false
}
