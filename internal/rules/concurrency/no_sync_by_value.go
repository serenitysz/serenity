package concurrency

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoSyncByValue reports a parameter or a receiver that copies a lock, or something else of the packages sync
// and sync/atomic: the function works with another one than its caller.
func NoSyncByValue(runner *rules.Runner, node ast.Node) {
	fn, _ := function(node)
	reportLocks(runner, fn.Params)

	if decl, ok := node.(*ast.FuncDecl); ok {
		reportLocks(runner, decl.Recv)
	}
}

func reportLocks(runner *rules.Runner, list *ast.FieldList) {
	if list == nil {
		return
	}

	for _, field := range list.List {
		types := scope.Types{Runner: runner, Quick: true}

		if lock := types.LockOf(field.Type); lock != "" {
			name := ""
			if len(field.Names) > 0 {
				name = field.Names[0].Name
			}

			runner.Report(field.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, lock)})
		}
	}
}
