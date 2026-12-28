package scope

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// IsPure reports whether an expression has the same value when it is evaluated twice in a row, as far as
// its text tells: the functions that it calls are known, or have the name of one that only answers.
func IsPure(runner *rules.Runner, expr ast.Node) bool {
	pure := true

	ast.Inspect(expr, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			pure = false
		case *ast.UnaryExpr:
			pure = pure && n.Op != token.ARROW
		case *ast.CallExpr:
			pure = pure && isPureCall(runner, n.Fun)
		}

		return pure
	})

	return pure
}

// purePackages are those of the standard library whose functions only depend on what they get, with the ones
// that change it or look at files.
var purePackages = map[string][]string{
	"bytes": nil, "cmp": nil, "math": nil, "math/bits": nil, "path": nil, "strconv": nil, "strings": nil, "unicode": nil,
	"unicode/utf16": nil,
	"maps":          {"Copy", "DeleteFunc", "Insert"},
	"path/filepath": {"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"reflect":       {"Copy", "Select"},
	"slices": {
		"Compact", "CompactFunc", "Delete", "DeleteFunc", "Insert", "Replace", "Reverse", "Sort", "SortFunc",
		"SortStableFunc",
	},
	"unicode/utf8": {"EncodeRune"},
}

func isPureCall(runner *rules.Runner, fn ast.Expr) bool {
	switch f := fn.(type) {
	case *ast.ParenExpr:
		return isPureCall(runner, f.X)
	case *ast.ArrayType, *ast.InterfaceType, *ast.MapType, *ast.StarExpr:
		return true // a conversion
	case *ast.Ident:
		switch f.Name {
		case "cap", "complex", "imag", "len", "max", "min", "real":
			return true
		}

		return rules.IsBasicType(f.Name) || onlyAnswers(runner, f.Name)
	case *ast.SelectorExpr:
		for _, spec := range runner.File.Imports {
			impure, known := purePackages[rules.ImportPath(spec)]
			if known && IsNamed(f.X, rules.ImportName(spec)) {
				return !slices.Contains(impure, f.Sel.Name)
			}
		}

		return onlyAnswers(runner, f.Sel.Name)
	}

	return false
}

// onlyAnswers reports whether a function has the name of one that changes nothing, such as IsEmpty. In a
// test, two calls of it may be there to see that they agree.
func onlyAnswers(runner *rules.Runner, name string) bool {
	if runner.IsTest() {
		return false
	}

	switch name {
	case "Error", "ID", "Is", "Kind", "Len", "Name", "Sprint", "Sprintf", "Sprintln", "String", "Type":
		return true
	}

	return slices.ContainsFunc([]string{"Is", "is", "Has", "has", "Get"}, func(start string) bool {
		rest, ok := strings.CutPrefix(name, start)
		return ok && ast.IsExported(rest)
	})
}
