package bestpractices

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoMagicNumbersRule struct {
	Severity rules.Severity
}

func (n *NoMagicNumbersRule) Name() string {
	return "no-magic-number"
}

func (n *NoMagicNumbersRule) Targets() []ast.Node {
	return []ast.Node{(*ast.BasicLit)(nil)}
}

func (n *NoMagicNumbersRule) Run(runner *rules.Runner, node ast.Node) {
	lit := node.(*ast.BasicLit)

	if lit == nil || (lit.Kind != token.INT && lit.Kind != token.FLOAT) {
		return
	}

	// A constant declaration is where a number gets its name.
	if runner.ConstDepth > 0 {
		return
	}

	if lit.Value == "0" || lit.Value == "1" {
		return
	}

	if runner.ShouldStop != nil && runner.ShouldStop() {
		return
	}

	if runner.ReachedMax() {
		return
	}

	runner.Report(lit.Pos(), rules.Issue{
		ID:       rules.NoMagicNumbersID,
		Severity: n.Severity,
		ArgStr1:  rules.PackContext2(lit.Value, rules.CurrentFunctionName(runner)),
	})
}
