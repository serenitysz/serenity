package correctness

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// withValueParams is how many parameters context.WithValue has: the parent, the key and the value.
const withValueParams = 3

// NoBasicContextKeys reports a call of context.WithValue whose key has a type such as string.
func NoBasicContextKeys(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if len(call.Args) != withValueParams || !scope.Is(runner, call.Fun, "context", "WithValue") {
		return
	}

	key, types := call.Args[1], scope.Types{Runner: runner}

	if typ := types.Basic(runner.Stack, key); typ != "" {
		runner.Report(key.Pos(), rules.Issue{ArgStr1: typ})
	}
}
