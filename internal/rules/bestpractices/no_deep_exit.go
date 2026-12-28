package bestpractices

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The messages of NoDeepExit.
const (
	exits = iota
	exitsOnFlags
)

// NoDeepExit returns the check for a call that ends the program outside of the functions that start it. allow
// has patterns for the names of others that can.
func NoDeepExit(allow []string) rules.Check {
	allowed := rules.CompilePatterns(allow)

	return func(runner *rules.Runner, node ast.Node) {
		call := node.(*ast.CallExpr)
		if _, ok := call.Fun.(*ast.SelectorExpr); !ok {
			return
		}

		kind := uint32(exits)

		if !flow.EndsProgram(runner, call) && !flow.Panics(runner, call) {
			if kind = exitsOnFlags; !readsFlags(runner, call) {
				return
			}
		}

		switch top := runner.Stack[1].(type) {
		case *ast.FuncDecl:
			if startsProgram(runner, top) || allowed.Match(top.Name.Name) {
				return
			}
		default:
			if runner.CurrentFunc.Name == "" {
				return // the value of a variable, before main
			}
		}

		runner.Report(call.Pos(), rules.Issue{ArgInt1: kind, ArgStr1: rules.ExprName(call.Fun)})
	}
}

// readsFlags reports whether a call reads the command line, or prepares to, in the way that ends the program
// when a flag is wrong.
func readsFlags(runner *rules.Runner, call *ast.CallExpr) bool {
	switch fn := call.Fun.(*ast.SelectorExpr); fn.Sel.Name {
	case "Parse":
		return scope.Is(runner, fn, "flag", "Parse")
	case "NewFlagSet":
		return len(call.Args) > 1 && scope.Is(runner, fn, "flag", "NewFlagSet") &&
			scope.Is(runner, call.Args[1], "flag", "ExitOnError")
	}

	return false
}

// startsProgram reports whether fn is one that Go calls to start a program: main, init and, in a test, TestMain
// and the examples.
func startsProgram(runner *rules.Runner, fn *ast.FuncDecl) bool {
	if fn.Recv != nil {
		return false
	}

	switch name := fn.Name.Name; name {
	case "init":
		return true
	case "main":
		return runner.File.Name.Name == "main"
	case "TestMain":
		return runner.IsTest()
	default:
		of, ok := strings.CutPrefix(name, "Example")
		first, _ := utf8.DecodeRuneInString(of)

		return ok && !unicode.IsLower(first) && fn.Type.Params.NumFields() == 0 && runner.IsTest()
	}
}
