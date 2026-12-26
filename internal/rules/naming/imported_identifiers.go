package naming

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type ImportedIdentifiersRule struct {
	Severity rules.Severity
	Pattern  *namePattern
}

func NewImportedIdentifiersRule(cfg *rules.AnyPatternBasedRule) *ImportedIdentifiersRule {
	rule := &ImportedIdentifiersRule{}

	if cfg != nil {
		rule.Severity = rules.ParseSeverity(cfg.Severity)
	}

	if cfg != nil && cfg.Pattern != nil {
		if pattern, err := compilePattern(*cfg.Pattern); err == nil {
			rule.Pattern = pattern
		}
	}

	return rule
}

func (r *ImportedIdentifiersRule) Name() string {
	return "imported-identifiers"
}

func (r *ImportedIdentifiersRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ImportSpec)(nil)}
}

func (r *ImportedIdentifiersRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	spec := node.(*ast.ImportSpec)
	name := spec.Name

	// _ and . are not names: they import a package for its effects or into the file's scope.
	if name == nil || name.Name == "_" || name.Name == "." {
		return
	}

	if r.Pattern == nil || !r.Pattern.match(name.Name) {
		runner.Report(spec.Pos(), rules.Issue{
			ArgStr1:  rules.PackContext2(name.Name, rules.ImportPath(spec)),
			ID:       rules.ImportedIdentifiersID,
			Severity: r.Severity,
		})
	}
}
