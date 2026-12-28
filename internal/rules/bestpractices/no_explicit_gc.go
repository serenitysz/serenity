package bestpractices

import (
	"bytes"
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoExplicitGC reports a call of runtime.GC. A test can need one, to see what is left after it, and so does code
// that then measures the memory.
func NoExplicitGC(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if !scope.Is(runner, call.Fun, "runtime", "GC") || runner.IsTest() {
		return
	}

	after := runner.Text(call.End(), currentFunc(runner).End())

	for _, name := range []string{"WriteHeapProfile(", "pprof.Lookup(", "ReadMemStats("} {
		if bytes.Contains(after, []byte(name)) {
			return
		}
	}

	runner.Report(call.Pos(), rules.Issue{})
}
