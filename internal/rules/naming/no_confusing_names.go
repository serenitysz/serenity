package naming

import (
	"bytes"
	"go/ast"
	"iter"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoConfusingNames reports a function, a method or a field that has the name of another one of its package or
// its type but for capital letters.
func NoConfusingNames(runner *rules.Runner, node ast.Node) {
	switch n := node.(type) {
	case *ast.FuncDecl:
		if twin := twinOf(runner, n); twin != "" {
			reportTwin(runner, n.Name, twin)
		}
	case *ast.StructType:
		if runner.IsTest() {
			return // a test of how names are found has such fields on purpose
		}

		for _, field := range n.Fields.List {
			for _, id := range field.Names {
				if twin := twinField(n.Fields, id); twin != "" {
					reportTwin(runner, id, twin)
				}
			}
		}
	}
}

func reportTwin(runner *rules.Runner, id *ast.Ident, twin string) {
	runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, twin)})
}

// twinField returns the name of the first field before id that is a twin of it, or "".
func twinField(fields *ast.FieldList, id *ast.Ident) string {
	for _, field := range fields.List {
		for _, other := range field.Names {
			if other == id {
				return ""
			}

			if areTwins(other.Name, id.Name) {
				return other.Name
			}
		}
	}

	return ""
}

// areTwins reports whether two names are the same but for capital letters after the first one: Close and close
// are the same thing for others and for the package. A file has both a Readdir, for net/http, and a ReadDir,
// for io/fs.
func areTwins(a, b string) bool {
	return a != b && a[0] == b[0] && strings.EqualFold(a, b) &&
		strings.ReplaceAll(a, "Readdir", "ReadDir") != strings.ReplaceAll(b, "Readdir", "ReadDir")
}

// twinOf returns the name of another function or method of the same type that is a twin of fn, or "" when fn
// is the first of them by name: one issue is enough. A test has the name of what it tests, and a function that
// is deprecated keeps the one that others use.
func twinOf(runner *rules.Runner, fn *ast.FuncDecl) string {
	name := fn.Name.Name
	if runner.Twins == nil || isTestEntryPoint(runner, name) {
		return ""
	}

	for _, twin := range runner.Twins() {
		if twin < name && areTwins(twin, name) && !isDeprecated(runner, fn) && hasFunc(runner, twin, rules.ReceiverType(fn)) {
			return twin
		}
	}

	return ""
}

// isDeprecated reports whether the comment above a function says that it is there only for old code. The tree has
// no comments when no rule needs them.
func isDeprecated(runner *rules.Runner, fn *ast.FuncDecl) bool {
	above := runner.Src[:runner.Offset(fn.Pos())]

	return bytes.Contains(above[bytes.LastIndex(above, []byte("\n\n"))+1:], []byte("Deprecated:"))
}

// hasFunc reports whether the package has a function, or a method of a type.
func hasFunc(runner *rules.Runner, name, receiver string) bool {
	isIt := func(decl ast.Decl) bool {
		fn, ok := decl.(*ast.FuncDecl)
		return ok && fn.Name.Name == name && rules.ReceiverType(fn) == receiver
	}

	for file := range runner.FilesDeclaring(name) {
		if file.Name.Name == runner.File.Name.Name && slices.ContainsFunc(file.Decls, isIt) {
			return true
		}
	}

	return false
}

// Twins returns the names of functions and methods that the files of a package, whose texts it gets, have in
// more than one way. It does not know if a line that starts with func is in a string.
func Twins(files iter.Seq[[]byte]) (twins []string) {
	first := map[string]string{} // by the name in lower case but for its first letter

	var key []byte

	for src := range files {
		for name := range funcNames(src) {
			key = append(key[:0], name[0])
			for _, c := range name[1:] {
				key = append(key, lower(c))
			}

			other, ok := first[string(key)]

			switch {
			case !ok:
				first[string(key)] = string(name)
			case other != string(name) && areTwins(other, string(name)):
				twins = append(twins, other, string(name))
			}
		}
	}

	slices.Sort(twins)

	return slices.Compact(twins)
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		c += 'a' - 'A'
	}

	return c
}

// funcNames yields the names after each func at the start of a line of src.
func funcNames(src []byte) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		for {
			_, rest, ok := bytes.Cut(src, []byte("\nfunc "))
			if !ok {
				return
			}

			src = rest

			if bytes.HasPrefix(rest, []byte("(")) { // a receiver
				_, rest, _ = bytes.Cut(rest, []byte(") "))
			}

			if end := bytes.IndexAny(rest, "(["); end > 0 && !yield(rest[:end]) {
				return
			}
		}
	}
}
