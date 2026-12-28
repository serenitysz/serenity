package comments

import (
	"go/ast"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// The kinds that a config names, besides the plural of what an exported name is.
const (
	kindInterfaceMethods = "interface-methods"
	kindHiddenMethods    = "unexported-type-methods"
)

// UseExportedComments returns the check for exported names of some kinds without a comment.
func UseExportedComments(kinds []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if !runner.Importable() {
			return
		}

		file := node.(*ast.File)

		var reported *ast.GenDecl // a comment on a group is enough, so one of its names is too

		each(file, func(e exported) {
			if e.line != "" || !isWanted(file, kinds, &e) || e.values != nil && e.values == reported {
				return
			}

			reported = e.values
			runner.Report(e.id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(e.kind, e.name())})
		})
	}
}

// UseDocCommentFormat returns the check for comments on exported names of some kinds that do not start
// with the name.
func UseDocCommentFormat(kinds []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if !runner.Importable() {
			return
		}

		file := node.(*ast.File)

		each(file, func(e exported) {
			if e.line == "" || e.anyForm || startsWithName(&e) || !isWanted(file, kinds, &e) {
				return
			}

			runner.Report(e.id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(e.kind, e.name())})
		})
	}
}

// startsWithName reports whether the comment on a name starts with it, or with an article before that of
// a type.
func startsWithName(e *exported) bool {
	if startsWith(e.line, e.id.Name) {
		return true
	}

	article, rest, _ := strings.Cut(e.line, " ")

	return e.kind == typ && slices.Contains([]string{"A", "An", "The", "This"}, article) && startsWith(rest, e.id.Name)
}

// isWanted reports whether a rule about some kinds is about an exported name.
func isWanted(file *ast.File, kinds []string, e *exported) bool {
	switch e.kind {
	case interfaceMethod:
		return slices.Contains(kinds, kindInterfaceMethods)
	case method:
		return slices.Contains(kinds, "methods") && !isKnown(file, e) &&
			(ast.IsExported(e.owner) || slices.Contains(kinds, kindHiddenMethods))
	default:
		return slices.Contains(kinds, e.kind+"s")
	}
}

// isKnown reports whether a method is one that everyone knows, by its name, from the standard library.
func isKnown(file *ast.File, e *exported) bool {
	switch e.id.Name {
	case "Error", "Read", "ServeHTTP", "String", "Unwrap", "Write":
		return true
	case "Len", "Less", "Swap":
		return isSortable(file, e.owner)
	}

	return false
}

// isSortable reports whether a type has the methods of sort.Interface.
func isSortable(file *ast.File, owner string) bool {
	left := []string{"Len", "Less", "Swap"}

	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && rules.ReceiverType(fn) == owner {
			left = slices.DeleteFunc(left, func(name string) bool { return name == fn.Name.Name })
		}
	}

	return len(left) == 0
}
