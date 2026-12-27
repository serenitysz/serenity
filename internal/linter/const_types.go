package linter

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// maxTypeHops is how many declarations isInterfaceType follows: type A B, type B any. It also
// ends the walk of a cycle, which does not compile but parses.
const maxTypeHops = 8

// isInterfaceType reports whether typ is an interface: any, interface{}, or a type of the
// package declared as one. A type of another package counts as one that is not, since such a
// type rarely is an interface that can hold a literal.
func isInterfaceType(runner *rules.Runner, typ ast.Expr) bool {
	for range maxTypeHops {
		switch t := ast.Unparen(typ).(type) {
		case *ast.InterfaceType:
			return true
		case *ast.Ident:
			if rules.IsBasicType(t.Name) {
				return false
			}

			decl := findType(runner, t.Name)
			if decl == nil {
				return t.Name == "any"
			}

			typ = decl.Type
		default:
			return false
		}
	}

	return false
}

func findType(runner *rules.Runner, name string) *ast.TypeSpec {
	for file := range runner.FilesDeclaring(name) {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}

			for _, spec := range gen.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == name {
					return ts
				}
			}
		}
	}

	return nil
}
