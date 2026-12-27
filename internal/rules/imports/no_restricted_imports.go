package imports

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type NoRestrictedImportsRule struct {
	Severity rules.Severity
	Packages map[string]struct{}
}

func NewNoRestrictedImportsRule(cfg *rules.DisallowedPackagesRule) *NoRestrictedImportsRule {
	rule := &NoRestrictedImportsRule{
		Packages: make(map[string]struct{}),
	}

	if cfg != nil {
		rule.Severity = rules.ParseSeverity(cfg.Severity)

		for _, pkg := range cfg.Packages {
			rule.Packages[pkg] = struct{}{}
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

	if _, blocked := r.Packages[path]; blocked {
		runner.Report(spec.Path.ValuePos, rules.Issue{
			ArgStr1:  path,
			ID:       rules.NoRestrictedImportsID,
			Severity: r.Severity,
		})
	}
}
