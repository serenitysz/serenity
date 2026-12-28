package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxNesting returns the check for control statements that are deeper than limit. An else if is as deep as its if,
// and a function literal starts again. Those inside one that is too deep have no issue of their own.
func MaxNesting(limit int) rules.Check {
	// What is above the first level: the file, the declaration and the body of the function. A level has at least
	// a statement and its block.
	const above, level = 3, 2

	return func(runner *rules.Runner, node ast.Node) {
		if len(runner.Stack) <= above+level*limit {
			return
		}

		if _, isElse := runner.Parent.(*ast.IfStmt); !isElse && depth(runner.Stack) == limit+1 {
			runner.Report(node.Pos(), rules.Issue{ArgInt1: uint32(limit)})
		}
	}
}

// depth returns how many control statements of a function the last node of a stack is in, itself included.
func depth(stack []ast.Node) (count int) {
	for i := len(stack) - 1; ; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return count
		case *ast.IfStmt:
			if _, isElse := stack[i-1].(*ast.IfStmt); !isElse {
				count++
			}
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			count++
		}
	}
}
