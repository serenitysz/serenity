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
//
// The spec gets the position of the end of the line it follows. The printer places comments
// by position: this keeps the ones on that line before the spec, and the rest after it.
func addImportSpec(runner *rules.Runner, file *ast.File, spec *ast.ImportSpec) {
	after := file.Name.End()

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break
		}

		after = gen.End()

		// import "C" carries the cgo preamble and must stay a declaration of its own.
		if importsCgo(gen) || len(gen.Specs) == 0 {
			continue
		}

		joinImportDecl(runner, gen, spec)

		return
	}

	setImportPos(spec, lineEnd(runner, after))

	newDecl := &ast.GenDecl{
		TokPos: spec.Pos(),
		Tok:    token.IMPORT,
		Specs:  []ast.Spec{spec},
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

// joinImportDecl adds spec to gen, in the group of its first import from the standard library,
// or of its last one. It keeps a sorted group sorted, unless a comment comes before the first
// import: whether it is about the group or that import, spec goes after. Formatting sorts it.
func joinImportDecl(runner *rules.Runner, gen *ast.GenDecl, spec *ast.ImportSpec) {
	path := func(i int) string { return rules.ImportPath(gen.Specs[i].(*ast.ImportSpec)) }
	line := func(pos token.Pos) int { return runner.Fset.PositionFor(pos, false).Line }

	external := func(i int) bool {
		host, _, _ := strings.Cut(path(i), "/")
		return strings.Contains(host, ".")
	}

	at := 0
	for at < len(gen.Specs)-1 && external(at) {
		at++
	}

	grouped := gen.Lparen.IsValid()
	first := gen.Specs[0].Pos()

	switch {
	case at == 0 && path(0) > rules.ImportPath(spec) && !grouped:
		setImportPos(spec, first)
	case at == 0 && path(0) > rules.ImportPath(spec) && line(first) == line(gen.Lparen)+1:
		setImportPos(spec, lineEnd(runner, gen.Lparen))
	default:
		at++
		for at < len(gen.Specs) && path(at) < rules.ImportPath(spec) &&
			line(gen.Specs[at].Pos()) <= line(gen.Specs[at-1].End())+1 {
			at++
		}

		setImportPos(spec, lineEnd(runner, gen.Specs[at-1].End()))
	}

	if !grouped {
		gen.Lparen = first
		gen.Rparen = lineEnd(runner, gen.Specs[0].End())
	}

	gen.Specs = slices.Insert(gen.Specs, at, ast.Spec(spec))
}

func setImportPos(spec *ast.ImportSpec, pos token.Pos) {
	spec.Path.ValuePos = pos
	spec.EndPos = pos
}

// lineEnd returns the position of the end of the line that has pos.
func lineEnd(runner *rules.Runner, pos token.Pos) token.Pos {
	file := runner.TokenFile()
	if file == nil {
		return pos
	}

	line := file.PositionFor(pos, false).Line
	if line >= file.LineCount() {
		return token.Pos(file.Base() + file.Size())
	}

	return file.LineStart(line+1) - 1
}

// lookupImport reports how the file can refer to path without changing anything: the spec
// that already imports it (nil when an import must be added), the name to qualify with ("" for
// a dot import), and false when another import already takes name.
func lookupImport(file *ast.File, path, name string) (*ast.ImportSpec, string, bool) {
	var existing *ast.ImportSpec

	for _, spec := range file.Imports {
		if spec.Path == nil {
			continue
		}

		if rules.ImportPath(spec) == path {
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

	return importDefaultName(rules.ImportPath(spec))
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
