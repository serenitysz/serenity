package complexity

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// CountCognitive counts what breaks the flow of a function, so that a reader has to stop: a control statement,
// and one more for each other one that it is in, an else, a jump to a label, and each change between && and ||. It also
// looks for a call of the function itself, which counts once.
func CountCognitive(runner *rules.Runner, node ast.Node) {
	size := &runner.Size

	switch n := node.(type) {
	case *ast.IfStmt:
		if _, isElse := runner.Parent.(*ast.IfStmt); isElse {
			size.Cognitive++
		} else {
			size.Cognitive += 1 + bodiesAround(runner.Stack)
		}

		if _, ok := n.Else.(*ast.BlockStmt); ok {
			size.Cognitive++
		}
	case *ast.BranchStmt:
		if n.Label != nil {
			size.Cognitive++
		}
	case *ast.CallExpr:
		size.CallsItself = size.CallsItself || scope.IsRecursive(runner.Stack, n)
	case *ast.BinaryExpr:
		if isLogical(n.Op) && !isInLogical(runner.Stack) {
			changes, _ := operatorChanges(n, token.ILLEGAL)
			size.Cognitive += changes
		}
	default:
		size.Cognitive += 1 + bodiesAround(runner.Stack)
	}
}

// bodiesAround returns how many bodies of control statements and of function literals the last node of a stack
// is in.
func bodiesAround(stack []ast.Node) (count int) {
	for i, node := range stack {
		if _, ok := node.(*ast.BlockStmt); !ok {
			continue
		}

		switch stack[i-1].(type) {
		case *ast.FuncDecl, *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
		default:
			count++
		}
	}

	return count
}

// isInLogical reports whether the last node of a stack is a part of a longer condition, which counts it.
func isInLogical(stack []ast.Node) bool {
	for i := len(stack) - rules.Grandparent; ; i-- {
		switch n := stack[i].(type) {
		case *ast.ParenExpr:
		case *ast.BinaryExpr:
			if isLogical(n.Op) {
				return true
			}
		default:
			return false
		}
	}
}

// operatorChanges returns how often a condition goes from && to || and back, the first one included, when last is
// the operator before it. It also returns its last one.
func operatorChanges(expr ast.Expr, last token.Token) (int, token.Token) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return operatorChanges(e.X, last)
	case *ast.BinaryExpr:
		left, last := operatorChanges(e.X, last)
		if isLogical(e.Op) && e.Op != last {
			left++
			last = e.Op
		}

		right, last := operatorChanges(e.Y, last)

		return left + right, last
	}

	return 0, last
}

// MaxCognitiveComplexity returns the check for functions that take more than limit to understand. The number is
// that of gocognit, except where a function calls itself through another one or on another value: that takes the
// types and the other files of the package.
func MaxCognitiveComplexity(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		count := runner.Size.Cognitive
		if runner.Size.CallsItself {
			count++
		}

		report(runner, node.(*ast.FuncDecl), count, limit)
	}
}
