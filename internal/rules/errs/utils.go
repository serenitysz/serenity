package errs

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

func isErrorConstructor(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := fun.X.(*ast.Ident); ok {
			return (pkg.Name == "errors" && fun.Sel.Name == "New") ||
				(pkg.Name == "fmt" && fun.Sel.Name == "Errorf")
		}
	}

	return false
}

// ensureImport returns the name under which path is referenced in the runner's file, adding
// an import when it is missing; "" means the package is dot-imported and its names are used
// unqualified. It reports false when the package cannot be referenced without breaking the
// file: another import already takes the name.
//
// It never shifts File.Decls during the walk: a new spec joins the first import declaration,
// and a file without one gets its declaration after the walk.
func ensureImport(runner *rules.Runner, path, name string) (string, bool) {
	if runner == nil || runner.File == nil {
		return "", false
	}

	file := runner.File

	existing, ref, ok := lookupImport(file, path, name)
	if !ok {
		return "", false
	}

	if existing != nil {
		// A blank import only runs the package's init; naming it keeps that and lets the
		// file refer to it.
		if existing.Name != nil && existing.Name.Name == "_" {
			existing.Name = nil
		}

		return ref, true
	}

	newSpec := &ast.ImportSpec{
		Path: &ast.BasicLit{
			Kind:  token.STRING,
			Value: strconv.Quote(path),
		},
	}
	file.Imports = append(file.Imports, newSpec)
	addImportSpec(runner, file, newSpec)

	return name, true
}

// addImportSpec adds spec to the first import declaration that can take it, or, after the
// walk, in a declaration of its own after the existing ones.
func addImportSpec(runner *rules.Runner, file *ast.File, spec *ast.ImportSpec) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break
		}

		// import "C" carries the cgo preamble and must stay a declaration of its own.
		if importsCgo(gen) {
			continue
		}

		gen.Specs = append(gen.Specs, spec)

		return
	}

	newDecl := &ast.GenDecl{
		Tok:   token.IMPORT,
		Specs: []ast.Spec{spec},
	}

	runner.AfterWalk(func() {
		insertAt := 0
		for insertAt < len(file.Decls) {
			gen, ok := file.Decls[insertAt].(*ast.GenDecl)
			if !ok || gen.Tok != token.IMPORT {
				break
			}

			insertAt++
		}

		file.Decls = slices.Insert(file.Decls, insertAt, ast.Decl(newDecl))
	})
}

// lookupImport reports how the file can refer to path without changing anything: the spec
// that already imports it (nil when an import must be added), the name to qualify with ("" for
// a dot import), and false when another import already takes name.
func lookupImport(file *ast.File, path, name string) (*ast.ImportSpec, string, bool) {
	quoted := strconv.Quote(path)
	var existing *ast.ImportSpec

	for _, spec := range file.Imports {
		if spec.Path == nil {
			continue
		}

		if spec.Path.Value == quoted {
			existing = spec
			continue
		}

		if importName(spec) == name {
			return nil, "", false
		}
	}

	if existing == nil || existing.Name == nil || existing.Name.Name == "_" {
		return existing, name, true
	}

	if existing.Name.Name == "." {
		return existing, "", true
	}

	return existing, existing.Name.Name, true
}

// importName is the name an import spec binds: its alias, or the last element of its path.
// Blank and dot imports bind no name.
func importName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		if spec.Name.Name == "_" || spec.Name.Name == "." {
			return ""
		}

		return spec.Name.Name
	}

	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return ""
	}

	return importDefaultName(path)
}

func importsCgo(gen *ast.GenDecl) bool {
	for _, spec := range gen.Specs {
		if is, ok := spec.(*ast.ImportSpec); ok && is.Path != nil && is.Path.Value == `"C"` {
			return true
		}
	}

	return false
}

func importDefaultName(path string) string {
	idx := strings.LastIndex(path, "/")
	if idx >= 0 {
		return path[idx+1:]
	}

	return path
}
