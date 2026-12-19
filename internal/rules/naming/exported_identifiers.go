package naming

import (
	"go/ast"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type ExportedIdentifiersRule struct {
	Severity rules.Severity
	Re       *regexp.Regexp
}

// NewExportedIdentifiersRule returns nil when cfg has no valid pattern: the rule checks names
// against the pattern, so without one it has nothing to check. Config loading rejects a
// pattern that does not compile.
func NewExportedIdentifiersRule(cfg *rules.AnyPatternBasedRule) *ExportedIdentifiersRule {
	if cfg == nil || cfg.Pattern == nil {
		return nil
	}

	re, err := regexp.Compile(*cfg.Pattern)
	if err != nil {
		return nil
	}

	return &ExportedIdentifiersRule{Severity: rules.ParseSeverity(cfg.Severity), Re: re}
}

func (r *ExportedIdentifiersRule) Name() string {
	return "exported-identifiers"
}

func (r *ExportedIdentifiersRule) Targets() []ast.Node {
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
func (r *ExportedIdentifiersRule) Run(runner *rules.Runner, node ast.Node) {
	if r.Re == nil {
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
			kind = strings.ToLower(decl.Tok.String())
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

func (r *ExportedIdentifiersRule) check(runner *rules.Runner, kind string, id *ast.Ident) {
	if id == nil || !ast.IsExported(id.Name) || r.Re.MatchString(id.Name) {
		return
	}

	if runner.Stopped() {
		return
	}

	runner.Report(id.NamePos, rules.Issue{
		ArgStr1:  rules.PackContext2(kind, id.Name),
		ID:       rules.ExportedIdentifiersID,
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

		file := runner.Fset.File(runner.File.Pos())

		return file != nil && strings.HasSuffix(file.Name(), "_test.go")
	}

	return false
}
