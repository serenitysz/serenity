package naming

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseExportedNamePattern returns the check for package-level exported names that do not match pattern:
// functions, methods, types, constants, variables, struct fields and interface methods. Declarations
// inside functions, parameters and type parameters are not exported, so they are skipped.
func UseExportedNamePattern(pattern string) rules.Check {
	allowed := compilePattern(pattern)

	return func(runner *rules.Runner, node ast.Node) {
		name := node.(*ast.Ident).Name
		if !ast.IsExported(name) || allowed.match(name) {
			return
		}

		if kind := exportedKind(runner); kind != "" {
			runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.PackContext2(kind, name)})
		}
	}
}

// fieldOwner is the Ancestor depth of the type that has the field whose name is being visited.
const fieldOwner = 3

// exportedKind returns what the exported name being visited is, or "" when no other package uses it.
func exportedKind(runner *rules.Runner) string {
	switch decl := runner.Parent.(type) {
	case *ast.FuncDecl:
		// go test finds tests, benchmarks, fuzz targets and examples by name, and examples
		// need an underscore (ExampleT_Method), so their names are not the author's choice.
		if decl.Recv == nil && isTestEntryPoint(runner, decl.Name.Name) {
			return ""
		}

		return "function"
	case *ast.TypeSpec:
		if runner.CurrentFunc.Name == "" {
			return "type"
		}
	case *ast.ValueSpec:
		switch {
		case runner.CurrentFunc.Name != "":
			return ""
		case runner.ConstDepth > 0:
			return "const"
		default:
			return "var"
		}
	case *ast.Field:
		if runner.CurrentFunc.Name != "" {
			return ""
		}

		switch runner.Ancestor(fieldOwner).(type) {
		case *ast.StructType:
			return "field"
		case *ast.InterfaceType:
			return "method"
		}
	}

	return ""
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

		return runner.IsTest()
	}

	return false
}
