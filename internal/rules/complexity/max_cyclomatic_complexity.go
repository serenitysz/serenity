package complexity

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// CountPaths counts what gives a function one more path: a condition, a loop, a case, and an && or an ||, whose
// right side may not run.
func CountPaths(runner *rules.Runner, node ast.Node) {
	switch n := node.(type) {
	case *ast.CaseClause:
		if n.List == nil { // the default is what is left without the others
			return
		}
	case *ast.CommClause:
		if n.Comm == nil {
			return
		}
	case *ast.BinaryExpr:
		if !isLogical(n.Op) {
			return
		}
	}

	runner.Size.Paths++
}

func isLogical(op token.Token) bool { return op == token.LAND || op == token.LOR }

// MaxCyclomaticComplexity returns the check for functions with more than limit independent paths. The number is
// that of gocyclo.
func MaxCyclomaticComplexity(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		report(runner, node.(*ast.FuncDecl), 1+runner.Size.Paths, limit)
	}
}
