package imports

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// Replace is Runner.Replace for a text that uses packages of the standard library: paths has them, in order, and
// the text has each one once. The edit has the name that the file gives each package, and imports those
// that the file does not have yet.
//
// It is the last part of a fix, since every fix of the file has the same edits for the imports, which go in
// once. It is nil when the code cannot use a package, because something else has the name.
func Replace(runner *rules.Runner, from, to token.Pos, text string, paths ...string) *rules.Edit {
	packages := rules.Remember(&runner.Memo, "imports "+strings.Join(paths, " "), func() access { return accessTo(runner, paths) })
	if !packages.ok {
		return nil
	}

	for i, name := range packages.names {
		if name == "." {
			text = strings.Replace(text, paths[i]+".", "", 1)
			continue
		}

		if hidden, _ := scope.Find(runner.Stack, &ast.Ident{Name: name, NamePos: from}); hidden != nil {
			return nil
		}

		text = strings.Replace(text, paths[i]+".", name+".", 1)
	}

	edit := runner.Replace(from, to, text)
	if edit != nil {
		edit.Next = packages.edit
	}

	return edit
}

// CanDrop reports whether a fix can take the last use of the package at path away. The run then removes the
// import, unless a comment is about it or it shares its line with something else.
func CanDrop(runner *rules.Runner, path string) bool {
	spec := specOf(runner.File, path)
	return spec != nil && drop(runner, spec) != nil
}

// Unused returns the edit that removes an import which nothing uses, or nil. It only looks at names that a fix
// may have taken away, which lost tells.
func Unused(runner *rules.Runner, lost func(name string) bool) *rules.Edit {
	for _, spec := range runner.File.Imports {
		if name := nameOf(spec); name != "" && lost(name) && !isUsed(runner.File, name) {
			if edit := drop(runner, spec); edit != nil {
				return edit
			}
		}
	}

	return nil
}

// access is how a file can use some packages.
type access struct {
	names []string    // what it calls them, or a dot when it needs no name
	edit  *rules.Edit // it imports those that the file does not have
	ok    bool
}

func accessTo(runner *rules.Runner, paths []string) access {
	var (
		names   = slices.Clone(paths)
		missing []string
		named   *rules.Edit
	)

	for i, path := range paths {
		spec := specOf(runner.File, path)

		switch {
		case spec == nil:
			if isTaken(runner, path) {
				return access{}
			}

			missing = append(missing, path)
		case spec.Name == nil:
		case spec.Name.Name != "_":
			names[i] = spec.Name.Name
		default:
			// A blank import only runs the package's init; naming it keeps that and lets the file
			// refer to it.
			edit := runner.Replace(spec.Name.Pos(), spec.Path.Pos(), "")
			if edit == nil {
				return access{}
			}

			edit.Next = named
			named = edit
		}
	}

	if missing == nil {
		return access{names, named, true}
	}

	edit := addImports(runner, missing)
	if named != nil {
		edit = edit.Then(named)
	}

	return access{names, edit, true}
}

func specOf(file *ast.File, path string) *ast.ImportSpec {
	i := slices.IndexFunc(file.Imports, func(spec *ast.ImportSpec) bool { return rules.ImportPath(spec) == path })
	if i < 0 {
		return nil
	}

	return file.Imports[i]
}

// isTaken reports whether something keeps a file from importing a package as name: an import, whose path
// may tell another name, or a declaration of the package.
func isTaken(runner *rules.Runner, name string) bool {
	isName := func(spec *ast.ImportSpec) bool { return rules.ImportName(spec) == name }

	if slices.ContainsFunc(runner.File.Imports, isName) || isUsed(runner.File, name) {
		return true
	}

	for file := range runner.FilesDeclaring(name) {
		if scope.InFile(file, name) != nil {
			return true
		}
	}

	return false
}

// nameOf returns the name that a file has for a package that it imports, or "" when it has none, or when only
// the package tells it.
func nameOf(spec *ast.ImportSpec) string {
	path := rules.ImportPath(spec)

	if spec.Name != nil {
		if spec.Name.Name == "_" || spec.Name.Name == "." {
			return ""
		}

		return spec.Name.Name
	}

	if _, std := stdPackages[path]; !std {
		return ""
	}

	name, _ := defaultImportName(path)

	return name
}

// isUsed reports whether a file uses a package called name: it has a name.X, and nothing in it declares the name.
func isUsed(file *ast.File, name string) bool {
	var stack []ast.Node

	used := false

	ast.Inspect(file, func(n ast.Node) bool {
		switch {
		case used:
			return false
		case n == nil:
			stack = stack[:len(stack)-1]
			return true
		}

		if sel, ok := n.(*ast.SelectorExpr); ok && scope.IsNamed(sel.X, name) {
			hidden, _ := scope.Find(stack, sel.X.(*ast.Ident))
			used = hidden == nil
		}

		stack = append(stack, n)

		return true
	})

	return used
}

// addImports returns the edit that adds imports of paths to the first import declaration that can take them,
// or in a declaration of their own after the existing ones.
func addImports(runner *rules.Runner, paths []string) *rules.Edit {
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
			return joinImports(runner, gen, paths)
		}
	}

	if len(paths) == 1 {
		return addLines(runner, after, blank+"import "+strconv.Quote(paths[0]))
	}

	return addLines(runner, after, slices.Concat([]string{blank + "import ("}, specs(paths), []string{")"})...)
}

// specs returns the lines that import paths.
func specs(paths []string) (lines []string) {
	for _, path := range paths {
		lines = append(lines, "\t"+strconv.Quote(path))
	}

	return lines
}

// joinImports adds paths to gen, in the group of its first import from the standard library, or
// of its last one. It keeps a sorted group sorted, unless a comment comes before the first
// import: whether it is about the group or that import, the new ones go after.
func joinImports(runner *rules.Runner, gen *ast.GenDecl, paths []string) *rules.Edit {
	pathOf := func(i int) string { return rules.ImportPath(gen.Specs[i].(*ast.ImportSpec)) }
	line := func(pos token.Pos) int { return runner.TokenFile().PositionFor(pos, false).Line }

	external := func(i int) bool {
		host, _, _ := strings.Cut(pathOf(i), "/")
		return strings.Contains(host, ".")
	}

	first := gen.Specs[0]

	if !gen.Lparen.IsValid() {
		i, _ := slices.BinarySearch(paths, pathOf(0))
		above := append([]string{"("}, specs(paths[:i])...)

		return runner.Replace(first.Pos(), first.Pos(), strings.Join(above, runner.LineBreak())+runner.LineBreak()+"\t").
			Then(addLines(runner, first.End(), append(specs(paths[i:]), ")")...))
	}

	start := 0
	for start < len(gen.Specs)-1 && external(start) {
		start++
	}

	var edit *rules.Edit

	for _, path := range slices.Backward(paths) {
		place := gen.Lparen + 1

		if start > 0 || pathOf(0) < path || line(first.Pos()) != line(gen.Lparen)+1 {
			at := start + 1
			for at < len(gen.Specs) && pathOf(at) < path && line(gen.Specs[at].Pos()) <= line(gen.Specs[at-1].End())+1 {
				at++
			}

			place = gen.Specs[at-1].End()
		}

		added := addLines(runner, place, "\t"+strconv.Quote(path))
		added.Next = edit
		edit = added
	}

	return edit
}

// drop returns the edit that takes an import away, or nil when it shares its line with something else, or a
// comment is about it.
func drop(runner *rules.Runner, spec *ast.ImportSpec) *rules.Edit {
	from, to := spec.Pos(), spec.End()

	for _, decl := range runner.File.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || !slices.Contains(gen.Specs, ast.Spec(spec)) {
			continue
		}

		switch len(gen.Specs) {
		case 1:
			from, to = gen.Pos(), gen.End()
		case 2: // the other one needs no list
			other := gen.Specs[1-slices.Index(gen.Specs, ast.Spec(spec))]
			if edit := runner.Replace(gen.Pos(), gen.End(), "import "+string(runner.Text(other.Pos(), other.End()))); edit != nil {
				return edit
			}
		}
	}

	above := runner.LineAbove(from)
	if above == nil || rules.HasComment(above) || bytes.HasSuffix(above, []byte("*/")) || len(runner.RestOfLine(to)) > 0 {
		return nil
	}

	file := runner.TokenFile()
	start := file.LineStart(file.PositionFor(from, false).Line)
	rest := bytes.IndexByte(runner.Text(to, runner.File.FileEnd), '\n') + 1

	return runner.Replace(start, to+token.Pos(rest), "")
}

// addLines returns the edit that adds lines after the one that pos is in, or right at pos when
// more than a comment follows in that line.
func addLines(runner *rules.Runner, pos token.Pos, lines ...string) *rules.Edit {
	rest := runner.RestOfLine(pos)

	if code := bytes.TrimSpace(rest); len(code) > 0 && !bytes.HasPrefix(code, []byte("//")) {
		text := ""

		for _, line := range lines {
			if line != ")" && !strings.HasSuffix(text, "(") {
				text += "; "
			}

			text += strings.TrimSpace(line)
		}

		return runner.Replace(pos, pos, text)
	}

	end := pos + token.Pos(len(rest))

	return runner.Replace(end, end, runner.LineBreak()+strings.Join(lines, runner.LineBreak()))
}

func importsCgo(gen *ast.GenDecl) bool {
	return slices.ContainsFunc(gen.Specs, func(spec ast.Spec) bool {
		return rules.ImportPath(spec.(*ast.ImportSpec)) == "C"
	})
}
