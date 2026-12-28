package naming

import (
	"go/ast"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoRepeatedPackageName reports an exported function or type that starts with the name of its package, as
// http.HTTPServer would.
func NoRepeatedPackageName(runner *rules.Runner, node ast.Node) {
	var id *ast.Ident

	switch n := node.(type) {
	case *ast.FuncDecl:
		if n.Recv != nil {
			return // a method is called on a value
		}

		id = n.Name
	case *ast.TypeSpec:
		if runner.CurrentFunc.Name != "" {
			return
		}

		id = n.Name
	}

	pkg, name := runner.File.Name.Name, id.Name
	if len(name) <= len(pkg) || !strings.EqualFold(name[:len(pkg)], pkg) || !id.IsExported() || !runner.Importable() {
		return
	}

	// It must be a word: Iota does not repeat io.
	rest := name[len(pkg):]
	if next, _ := utf8.DecodeRuneInString(rest); next != '_' && !unicode.IsUpper(next) {
		return
	}

	runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(pkg+"."+name, title(strings.TrimLeft(rest, "_")))})
}
