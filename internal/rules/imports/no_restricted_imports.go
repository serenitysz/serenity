package imports

import (
	"go/ast"
	"maps"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoRestrictedImports returns the check for the imports that a pattern of blocked has, unless one of allow is
// closer to the path. blocked has a message or "" for each.
func NoRestrictedImports(blocked rules.Imports, allow []string) rules.Check {
	patterns := slices.AppendSeq(slices.Clone(allow), maps.Keys(blocked))

	return func(runner *rules.Runner, node ast.Node) {
		spec := node.(*ast.ImportSpec)
		path := rules.ImportPath(spec)

		message, found := blocked[rules.ClosestImport(patterns, path)]
		if !found {
			return
		}

		message = strings.Join(strings.Fields(message), " ") // an issue has one line

		issue := rules.Issue{ArgStr1: rules.PackContext2(path, message)}
		if message != "" {
			issue.ArgInt1 = 1 // the part of the message of the rule that has it
		}

		runner.Report(spec.Path.ValuePos, issue)
	}
}
