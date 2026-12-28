package imports

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoRestrictedImportsRule struct {
	Severity rules.Severity
	// packages has the messages of those that are blocked, and trees those of the ones blocked with
	// all that is below them.
	packages, trees map[string]string
}

func NewNoRestrictedImportsRule(severity rules.Severity, blocked rules.Imports) *NoRestrictedImportsRule {
	rule := &NoRestrictedImportsRule{Severity: severity, packages: map[string]string{}, trees: map[string]string{}}

	for path, message := range blocked {
		message = strings.Join(strings.Fields(message), " ") // an issue has one line

		if tree, ok := strings.CutSuffix(path, rules.Below); ok {
			rule.trees[tree] = message
		} else {
			rule.packages[path] = message
		}
	}

	return rule
}

func (r *NoRestrictedImportsRule) Name() string {
	return "no-restricted-imports"
}

func (r *NoRestrictedImportsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ImportSpec)(nil)}
}

func (r *NoRestrictedImportsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	spec := node.(*ast.ImportSpec)
	path := rules.ImportPath(spec)

	message, blocked := r.packages[path]

	for end := len(path); !blocked && end > 0; end = strings.LastIndexByte(path[:end], '/') {
		message, blocked = r.trees[path[:end]]
	}

	if blocked {
		runner.Report(spec.Path.ValuePos, rules.Issue{
			ArgStr1:  rules.PackContext2(path, message),
			ID:       rules.NoRestrictedImportsID,
			Severity: r.Severity,
		})
	}
}
