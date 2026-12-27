package naming

import (
	"go/ast"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type UseExportedNamePatternRule struct {
	Severity rules.Severity
	Pattern  *namePattern
}

// NewUseExportedNamePatternRule returns nil when cfg is off or has no valid pattern: the rule checks names
// against the pattern, so without one it has nothing to check. Config loading rejects a
// pattern that does not compile.
func NewUseExportedNamePatternRule(cfg *rules.AnyPatternBasedRule) *UseExportedNamePatternRule {
	if !cfg.On() || cfg.Pattern == nil {
		return nil
	}

	pattern, err := compilePattern(*cfg.Pattern)
	if err != nil {
		return nil
	}

	return &UseExportedNamePatternRule{Severity: rules.ParseSeverity(cfg.Severity), Pattern: pattern}
}

func (r *UseExportedNamePatternRule) Name() string {
	return "use-exported-name-pattern"
}

func (r *UseExportedNamePatternRule) Targets() []ast.Node {
	return []ast.Node{
		(*ast.FuncDecl)(nil),
		(*ast.TypeSpec)(nil),
		(*ast.ValueSpec)(nil),
		(*ast.Field)(nil),
	}
}

// Run checks package-level exported names: functions, methods, types, constants, variables,
// struct fields and interface methods. Declarations inside functions, parameters and type
// parameters are not exported, so they are skipped.
func (r *UseExportedNamePatternRule) Run(runner *rules.Runner, node ast.Node) {
	if r.Pattern == nil {
		return
	}

	switch n := node.(type) {
	case *ast.FuncDecl:
		// go test finds tests, benchmarks, fuzz targets and examples by name, and examples
		// need an underscore (ExampleT_Method), so their names are not the author's choice.
		if n.Recv == nil && isTestEntryPoint(runner, n.Name.Name) {
			return
		}

		r.check(runner, "function", n.Name)

	case *ast.TypeSpec:
		if runner.CurrentFunc == nil {
			r.check(runner, "type", n.Name)
		}

	case *ast.ValueSpec:
		if runner.CurrentFunc != nil {
			return
		}

		kind := "value"
		if decl, ok := runner.Parent.(*ast.GenDecl); ok {
			kind = valueKind(decl.Tok)
		}

		for _, name := range n.Names {
			r.check(runner, kind, name)
		}

	case *ast.Field:
		if runner.CurrentFunc != nil || len(n.Names) == 0 {
			return
		}

		kind := "field"

		switch runner.Ancestor(rules.Grandparent).(type) {
		case *ast.StructType:
		case *ast.InterfaceType:
			kind = "method"
		default:
			return
		}

		for _, name := range n.Names {
			r.check(runner, kind, name)
		}
	}
}

func valueKind(tok token.Token) string {
	if tok == token.CONST {
		return "const"
	}

	return "var"
}

func (r *UseExportedNamePatternRule) check(runner *rules.Runner, kind string, id *ast.Ident) {
	if id == nil || !ast.IsExported(id.Name) || r.Pattern.match(id.Name) {
		return
	}

	if runner.Stopped() {
		return
	}

	runner.Report(id.NamePos, rules.Issue{
		ArgStr1:  rules.PackContext2(kind, id.Name),
		ID:       rules.UseExportedNamePatternID,
		Severity: r.Severity,
	})
}

// isTestEntryPoint reports whether name is one go test runs from a _test.go file, by the
// same test as the go command: a prefix, then nothing or a character that is not lowercase.
func isTestEntryPoint(runner *rules.Runner, name string) bool {
	for _, prefix := range [...]string{"Test", "Benchmark", "Fuzz", "Example"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}

		if r, _ := utf8.DecodeRuneInString(rest); rest != "" && unicode.IsLower(r) {
			return false
		}

		file := runner.TokenFile()

		return file != nil && strings.HasSuffix(file.Name(), "_test.go")
	}

	return false
}
