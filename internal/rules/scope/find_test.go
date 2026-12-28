package scope_test

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The parser can resolve the names of a file too. Find has to find the same ones, with the types that they
// were declared with.
func TestFindsWhatTheParserResolves(t *testing.T) {
	src := filepath.Join(build.Default.GOROOT, "src")
	found, unknown := 0, 0

	for _, pattern := range []string{
		"go/parser/*.go", "go/parser/testdata/resolution/*", "go/printer/*.go", "go/types/*.go", "net/http/*.go", "os/*.go",
		"reflect/*.go", "slices/*.go",
	} {
		paths, _ := filepath.Glob(filepath.Join(src, filepath.FromSlash(pattern)))

		for _, path := range paths {
			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				continue
			}

			unresolved := map[*ast.Ident]bool{}
			for _, id := range file.Unresolved {
				unresolved[id] = true
			}

			var stack []ast.Node

			ast.Inspect(file, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}

				if id, ok := n.(*ast.Ident); ok && (unresolved[id] || isUse(id)) {
					d, _ := scope.Find(stack, id)

					switch {
					case unresolved[id]:
						unknown++

						if d != nil {
							t.Errorf("%s: found %s, which this file does not declare", fset.Position(id.Pos()), id.Name)
						}
					case d == nil:
						t.Errorf("%s: did not find %s", fset.Position(id.Pos()), id.Name)
					default:
						found++

						if field, ok := id.Obj.Decl.(*ast.Field); ok && d.Type != field.Type && d.Type != nil {
							t.Errorf("%s: %s has another type", fset.Position(id.Pos()), id.Name)
						}
					}
				}

				stack = append(stack, n)

				return true
			})
		}
	}

	if found < 10_000 || unknown < 10_000 {
		t.Skipf("only %d names found and %d of other files", found, unknown)
	}
}

// isUse reports whether id is the use of a variable, a type or a type parameter that its file declares.
func isUse(id *ast.Ident) bool {
	return id.Obj != nil && (id.Obj.Kind == ast.Var || id.Obj.Kind == ast.Typ) && id.Obj.Pos() < id.Pos() && id.Name != "_"
}
