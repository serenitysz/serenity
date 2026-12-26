package linter

import "go/ast"

// maxTypeHops is how many declarations isInterfaceType follows: type A B, type B any. It also
// ends the walk of a cycle, which does not compile but parses.
const maxTypeHops = 8

// isInterfaceType reports whether typ is an interface: any, interface{}, or a type of the
// package declared as one. A type of another package counts as one that is not, since such a
// type rarely is an interface that can hold a literal.
func isInterfaceType(files []*ast.File, typ ast.Expr) bool {
	for range maxTypeHops {
		switch t := ast.Unparen(typ).(type) {
		case *ast.InterfaceType:
			return true
		case *ast.Ident:
			if isBasicType(t.Name) {
				return false
			}

			decl := findType(files, t.Name)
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

// isBasicType names the usual types of a literal, which need no search of the package.
func isBasicType(name string) bool {
	switch name {
	case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32",
		"uint64", "uintptr", "byte", "rune", "float32", "float64", "complex64", "complex128":
		return true
	}

	return false
}

func findType(files []*ast.File, name string) *ast.TypeSpec {
	for _, file := range files {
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
