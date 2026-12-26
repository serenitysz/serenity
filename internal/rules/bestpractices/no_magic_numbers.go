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
	return "no-magic-numbers"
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

	if value, ok := rules.NumberValue(lit); ok && (value == 0 || value == 1) {
		return
	}

	if call, ok := runner.Parent.(*ast.CallExpr); ok && isConventionalArgument(call) {
		return
	}

	if runner.Stopped() {
		return
	}

	runner.Report(lit.Pos(), rules.Issue{
		ID:       rules.NoMagicNumbersID,
		Severity: n.Severity,
		ArgStr1:  rules.PackContext2(lit.Value, rules.CurrentFunctionName(runner)),
	})
}

// isConventionalArgument reports a call whose numeric arguments name themselves: the base and
// bit size given to strconv, and the permission bits given to os file functions or FileMode.
// Naming them, as in strconv.AppendInt(buf, n, decimal), would not say more.
func isConventionalArgument(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}

	switch pkg.Name {
	case "strconv":
		return true
	case "os":
		switch sel.Sel.Name {
		case "WriteFile", "Mkdir", "MkdirAll", "Chmod", "OpenFile", "FileMode":
			return true
		}
	case "fs":
		return sel.Sel.Name == "FileMode"
	}

	return false
}
