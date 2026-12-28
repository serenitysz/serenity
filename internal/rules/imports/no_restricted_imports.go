package imports

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoRestrictedImports returns the check for the imports in blocked, which has a message or "" for each.
func NoRestrictedImports(blocked rules.Imports) rules.Check {
	// trees has the messages of the packages that are blocked with all that is below them.
	packages, trees := map[string]string{}, map[string]string{}

	for path, message := range blocked {
		message = strings.Join(strings.Fields(message), " ") // an issue has one line

		if tree, ok := strings.CutSuffix(path, rules.Below); ok {
			trees[tree] = message
		} else {
			packages[path] = message
		}
	}

	return func(runner *rules.Runner, node ast.Node) {
		spec := node.(*ast.ImportSpec)
		path := rules.ImportPath(spec)

		message, found := packages[path]

		for end := len(path); !found && end > 0; end = strings.LastIndexByte(path[:end], '/') {
			message, found = trees[path[:end]]
		}

		if !found {
			return
		}

		issue := rules.Issue{ArgStr1: rules.PackContext2(path, message)}
		if message != "" {
			issue.ArgInt1 = 1 // the part of the message of the rule that has it
		}

		runner.Report(spec.Path.ValuePos, issue)
	}
}
