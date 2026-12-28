package bestpractices

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoBareReturnsRule struct {
	Severity rules.Severity
	// Limit is the most lines of a function that can have bare returns, or 0 when none can.
	Limit int
}

func (n *NoBareReturnsRule) Name() string {
	return "no-bare-returns"
}

func (n *NoBareReturnsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ReturnStmt)(nil)}
}

func (n *NoBareReturnsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.CurrentFunc == nil || !runner.CurrentFunc.HasNamedResults || runner.Stopped() {
		return
	}

	ret := node.(*ast.ReturnStmt)
	if len(ret.Results) > 0 || n.Limit > 0 && runner.Lines(currentFunc(runner)) <= n.Limit {
		return
	}

	runner.Report(ret.Pos(), rules.Issue{
		ID:       rules.NoBareReturnsID,
		Severity: n.Severity,
		ArgStr1:  rules.CurrentFunctionName(runner),
	})
}

// currentFunc returns the declaration or the literal of the function that has the node being visited.
func currentFunc(runner *rules.Runner) ast.Node {
	for _, node := range slices.Backward(runner.Stack) {
		switch node.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return node
		}
	}

	return runner.File
}
