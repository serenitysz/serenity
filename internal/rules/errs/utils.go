package errs

import (
	"bytes"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// reference is how a file can refer to a package.
type reference struct {
	// name qualifies what the package has, or is "" when a dot import makes that unnecessary.
	name string
	// edit adds the import that this takes, nil when the file has it.
	edit *rules.Edit
	// ok is false when the file cannot refer to it without breaking: another import or a
	// declaration has the name, or a comment is in the way of the edit.
	ok bool
}

// referTo returns how the runner's file can refer to the package at path, called name.
func referTo(runner *rules.Runner, path, name string) reference {
	existing, ref, ok := lookupImport(runner.File, path, name)

	switch {
	case !ok:
		return reference{}
	case existing == nil:
		return reference{name: ref, edit: addImport(runner, path), ok: true}
	case existing.Name != nil && existing.Name.Name == "_":
		// A blank import only runs the package's init; naming it keeps that and lets the file
		// refer to it.
		edit := runner.Replace(existing.Name.Pos(), existing.Path.Pos(), "")
		if edit == nil {
			return reference{}
		}

		return reference{name: ref, edit: edit, ok: true}
	}

	return reference{name: ref, ok: true}
}

// addImport returns the edit that adds an import of path to the first import declaration that
// can take it, or in a declaration of its own after the existing ones.
func addImport(runner *rules.Runner, path string) *rules.Edit {
	after := runner.File.Name.End()
	blank := runner.LineBreak()

	for _, decl := range runner.File.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break
		}

		after, blank = gen.End(), ""

		// import "C" carries the cgo preamble and must stay a declaration of its own.
		if !importsCgo(gen) && len(gen.Specs) > 0 {
			return joinImports(runner, gen, path)
		}
	}

	return addLines(runner, after, blank+"import "+strconv.Quote(path))
}

// joinImports adds path to gen, in the group of its first import from the standard library, or
// of its last one. It keeps a sorted group sorted, unless a comment comes before the first
// import: whether it is about the group or that import, path goes after.
func joinImports(runner *rules.Runner, gen *ast.GenDecl, path string) *rules.Edit {
	pathOf := func(i int) string { return rules.ImportPath(gen.Specs[i].(*ast.ImportSpec)) }
	line := func(pos token.Pos) int { return runner.TokenFile().PositionFor(pos, false).Line }

	external := func(i int) bool {
		host, _, _ := strings.Cut(pathOf(i), "/")
		return strings.Contains(host, ".")
	}

	at := 0
	for at < len(gen.Specs)-1 && external(at) {
		at++
	}

	first, spec := gen.Specs[0], "\t"+strconv.Quote(path)

	if !gen.Lparen.IsValid() {
		if pathOf(0) > path {
			return runner.Replace(first.Pos(), first.Pos(), "("+runner.LineBreak()+spec+runner.LineBreak()+"\t").
				Then(addLines(runner, first.End(), ")"))
		}

		return runner.Replace(first.Pos(), first.Pos(), "("+runner.LineBreak()+"\t").
			Then(addLines(runner, first.End(), spec, ")"))
	}

	if at == 0 && pathOf(0) > path && line(first.Pos()) == line(gen.Lparen)+1 {
		return addLines(runner, gen.Lparen+1, spec)
	}

	at++
	for at < len(gen.Specs) && pathOf(at) < path && line(gen.Specs[at].Pos()) <= line(gen.Specs[at-1].End())+1 {
		at++
	}

	return addLines(runner, gen.Specs[at-1].End(), spec)
}

// removeImport returns the edit that takes the import of path away, or nil when it shares its line with
// something else, or a comment is about it.
func removeImport(runner *rules.Runner, path string) *rules.Edit {
	for _, decl := range runner.File.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break
		}

		for _, spec := range gen.Specs {
			if rules.ImportPath(spec.(*ast.ImportSpec)) != path {
				continue
			}

			from, to := spec.Pos(), spec.End()
			if len(gen.Specs) == 1 {
				from, to = gen.Pos(), gen.End()
			}

			above, rest := runner.LineAbove(from), runner.RestOfLine(to)
			if above == nil || rules.HasComment(above) || bytes.HasSuffix(above, []byte("*/")) || len(rest) > 0 {
				return nil
			}

			return runner.Replace(from, to+token.Pos(len(runner.LineBreak())), "")
		}
	}

	return nil
}

// addLines returns the edit that adds lines after the one that pos is in, or right at pos when
// more than a comment follows in that line.
func addLines(runner *rules.Runner, pos token.Pos, lines ...string) *rules.Edit {
	rest := runner.RestOfLine(pos)

	if code := bytes.TrimSpace(rest); len(code) > 0 && !bytes.HasPrefix(code, []byte("//")) {
		text := ""

		for _, line := range lines {
			if line != ")" {
				text += "; "
			}

			text += strings.TrimSpace(line)
		}

		return runner.Replace(pos, pos, text)
	}

	end := pos + token.Pos(len(rest))

	return runner.Replace(end, end, runner.LineBreak()+strings.Join(lines, runner.LineBreak()))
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
