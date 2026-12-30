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
// its type but for capital letters. One that is deprecated does not count: it is there for the code that uses it.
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
				if twin := twinField(runner, n.Fields, id); twin != "" && !isOldField(runner, field) {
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
func twinField(runner *rules.Runner, fields *ast.FieldList, id *ast.Ident) string {
	for _, field := range fields.List {
		for _, other := range field.Names {
			if other == id {
				return ""
			}

			if areTwins(other.Name, id.Name) && !isOldField(runner, field) {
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
// is the first of them by name: one issue is enough. A test has the name of what it tests.
func twinOf(runner *rules.Runner, fn *ast.FuncDecl) string {
	name := fn.Name.Name
	if runner.Twins == nil || isTestEntryPoint(runner, name) {
		return ""
	}

	for _, twin := range runner.Twins() {
		if twin < name && areTwins(twin, name) && !isOld(runner, fn) && hasFunc(runner, twin, rules.ReceiverType(fn)) {
			return twin
		}
	}

	return ""
}

// isOld reports whether the comment above a declaration says that it is deprecated. The tree has no comments when
// no rule needs them.
func isOld(runner *rules.Runner, decl ast.Node) bool {
	above := runner.Src[:runner.Offset(decl.Pos())]

	return isDeprecated(above[:max(bytes.LastIndexByte(above, '\n'), 0)])
}

// isOldField is isOld for a field, whose comment can also be at the end of its line.
func isOldField(runner *rules.Runner, field *ast.Field) bool {
	after, _, _ := bytes.Cut(runner.Src[runner.Offset(field.End()):], []byte("\n"))

	return hasDeprecated(after) || isOld(runner, field)
}

// hasDeprecated reports whether a line has the word in any case: "Deprecated: use b" or "a is deprecated".
func hasDeprecated(line []byte) bool {
	return bytes.Contains(bytes.ToLower(line), []byte("deprecated"))
}

// isDeprecated reports whether the comment in the last lines of a text has the word.
func isDeprecated(text []byte) bool {
	for {
		start := bytes.LastIndexByte(text, '\n') + 1

		switch line := bytes.TrimSpace(text[start:]); {
		case !bytes.HasPrefix(line, []byte("//")):
			return false
		case hasDeprecated(line):
			return true
		}

		text = text[:max(start-1, 0)]
	}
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

// Twins returns the names of functions and methods that the files of a package have in more than one way, but for what
// is deprecated. It gets the texts of the files, and shorter ones that still have the line where each function starts.
// It does not know if such a line is in a string.
func Twins(files, short iter.Seq[[]byte]) []string {
	twins := findTwins(short, func([]byte) bool { return false })
	if len(twins) > 0 { // few packages have any, and only these need a look at the comments
		twins = findTwins(files, isDeprecated)
	}

	return twins
}

// findTwins is Twins without the functions that skip reports, which gets the text before each one.
func findTwins(files iter.Seq[[]byte], skip func(above []byte) bool) (twins []string) {
	first := map[string]string{} // by the name in lower case but for its first letter

	var key []byte

	for src := range files {
		for name, above := range funcNames(src) {
			if skip(above) {
				continue
			}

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

// funcNames yields the names after each func at the start of a line of src, and the text between it and the one
// before.
func funcNames(src []byte) iter.Seq2[[]byte, []byte] {
	return func(yield func(name, above []byte) bool) {
		for {
			above, rest, ok := bytes.Cut(src, []byte("\nfunc "))
			if !ok {
				return
			}

			src = rest

			if bytes.HasPrefix(rest, []byte("(")) { // a receiver
				_, rest, _ = bytes.Cut(rest, []byte(") "))
			}

			end := 0
			for end < len(rest) && rest[end] != '(' && rest[end] != '[' {
				end++
			}

			if 0 < end && end < len(rest) && !yield(rest[:end], above) {
				return
			}
		}
	}
}
