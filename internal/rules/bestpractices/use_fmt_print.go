package bestpractices

import (
	"go/ast"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseFmtPrint reports a call of print or println.
func UseFmtPrint(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	fn, ok := call.Fun.(*ast.Ident)
	if !ok || fn.Name != "print" && fn.Name != "println" || isBelowFmt(runner) || !scope.IsPredeclared(runner, fn.Name) {
		return
	}

	line := fn.Name == "println"
	instead := "fmt.Fprint" + strings.TrimPrefix(fn.Name, "print")
	issue := rules.Issue{ArgStr1: rules.PackContext2(fn.Name, instead)}

	text, end := instead+"(os.Stderr, ", call.Lparen+1
	if len(call.Args) == 0 {
		text, end = instead+"(os.Stderr)", call.End()
	}

	fix := imports.Add(runner, runner.Replace(call.Pos(), end, text), "fmt", "os")

	switch {
	case isWrongForVet(call.Args, line):
		runner.Report(call.Pos(), issue)
	case printsTheSame(runner, call.Args, line):
		runner.ReportFixable(call.Pos(), issue, fix)
	default:
		runner.ReportUnsafeFixable(call.Pos(), issue, fix)
	}
}

// isBelowFmt reports whether the file may be of a package that fmt needs, which only the standard library has.
func isBelowFmt(runner *rules.Runner) bool {
	return runner.File.Name.Name == "runtime" || slices.ContainsFunc(runner.File.Imports, func(spec *ast.ImportSpec) bool {
		path := rules.ImportPath(spec)
		return path == "unsafe" || strings.HasPrefix(path, "internal/")
	})
}

// isWrongForVet reports whether go vet, which go test runs, may take one of the values for a mistake when fmt
// prints them: a text with a verb, or a line break at the end of a line.
func isWrongForVet(values []ast.Expr, line bool) bool {
	for i, value := range values {
		if text, ok := rules.StringValue(value); ok && (strings.Contains(text, "%") ||
			line && i == len(values)-1 && strings.HasSuffix(text, "\n")) {
			return true
		}
	}

	return false
}

// printsTheSame reports whether fmt certainly prints values as the builtin does. Where print has no spaces, that
// of fmt has one between two values that are not texts.
func printsTheSame(runner *rules.Runner, values []ast.Expr, line bool) bool {
	afterText := true

	for _, value := range values {
		types := scope.Types{Runner: runner}
		typ := types.Basic(runner.Stack, value)

		isText := typ == "string"
		isFloat := strings.HasPrefix(typ, "float") || strings.HasPrefix(typ, "complex")

		if typ == "" || isFloat || !line && !isText && !afterText {
			return false
		}

		afterText = isText
	}

	return true
}
