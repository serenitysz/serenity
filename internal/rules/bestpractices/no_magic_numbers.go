package bestpractices

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoMagicNumbers returns the check for numbers without a name. Those in allow need none, and neither
// do 0 and 1, nor the arguments of the functions in allowIn.
func NoMagicNumbers(allow []any, allowIn rules.Patterns) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		lit := node.(*ast.BasicLit)

		// A constant declaration is where a number gets its name.
		if lit.Kind != token.INT && lit.Kind != token.FLOAT || runner.ConstDepth > 0 || isZeroOrOne(lit) {
			return
		}

		if call, ok := runner.Parent.(*ast.CallExpr); ok && isConventionalArgument(call) {
			return
		}

		if len(allow) > 0 {
			if value, ok := rules.NumberValue(lit); ok && slices.Contains(allow, any(value)) {
				return
			}
		}

		if len(allowIn) > 0 && isArgumentOf(runner, allowIn) {
			return
		}

		runner.Report(lit.Pos(), rules.Issue{ArgStr1: rules.PackContext2(lit.Value, rules.CurrentFunctionName(runner))})
	}
}

// isArgumentOf reports whether the closest call around the node being visited is of one of the functions.
// The code of a function literal is not an argument, even when the literal is.
func isArgumentOf(runner *rules.Runner, functions rules.Patterns) bool {
	for i := 1; ; i++ {
		switch parent := runner.Ancestor(i).(type) {
		case *ast.CallExpr:
			return functions.Match(rules.CalleeName(parent.Fun))
		case *ast.FuncLit, ast.Stmt, ast.Decl, nil:
			return false
		}
	}
}

// isZeroOrOne reports whether lit is 0 or 1 in any spelling, such as 1.0 or 0x00.
func isZeroOrOne(lit *ast.BasicLit) bool {
	if len(lit.Value) == 1 {
		return lit.Value == "0" || lit.Value == "1"
	}

	// Most numbers are decimal integers, which have one spelling.
	if lit.Kind == token.INT && lit.Value[0] != '0' {
		return false
	}

	value, ok := rules.NumberValue(lit)

	return ok && (value == 0 || value == 1)
}

// isConventionalArgument reports a call whose numeric arguments name themselves: the base and
// bit size given to strconv, the permission bits given to os file functions or FileMode, and the parts
// of a date. Naming them, as in strconv.AppendInt(buf, n, decimal), would not say more.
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
	case "time":
		return sel.Sel.Name == "Date"
	}

	return false
}
