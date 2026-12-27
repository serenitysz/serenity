package naming

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type UseImportAliasPatternRule struct {
	Severity rules.Severity
	Pattern  *namePattern
}

func NewUseImportAliasPatternRule(severity rules.Severity, pattern string) *UseImportAliasPatternRule {
	return &UseImportAliasPatternRule{Severity: severity, Pattern: compilePattern(pattern)}
}

func (r *UseImportAliasPatternRule) Name() string {
	return "use-import-alias-pattern"
}

func (r *UseImportAliasPatternRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ImportSpec)(nil)}
}

func (r *UseImportAliasPatternRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	spec := node.(*ast.ImportSpec)
	name := spec.Name

	// _ and . are not names: they import a package for its effects or into the file's scope.
	if name == nil || name.Name == "_" || name.Name == "." {
		return
	}

	if !r.Pattern.match(name.Name) {
		runner.Report(spec.Pos(), rules.Issue{
			ArgStr1:  rules.PackContext2(name.Name, rules.ImportPath(spec)),
			ID:       rules.UseImportAliasPatternID,
			Severity: r.Severity,
		})
	}
}
