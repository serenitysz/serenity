package naming

import (
	"bytes"
	"go/ast"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
)

// UsePackageNameFormat returns the check for packages whose name does not match a pattern.
func UsePackageNameFormat(pattern string) rules.Check {
	re := compilePattern(pattern)

	custom := uint32(0)
	if rule, _ := rules.GetMetadata(rules.UsePackageNameFormatID); pattern != rule.Defaults.Pattern {
		custom = 1
	}

	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		name := strings.TrimSuffix(file.Name.Name, "_test")
		if re.match(name) || name == "main" || !isFirstOfPackage(runner, file) {
			return
		}

		better := strings.ToLower((&Initialisms{}).goName(name))
		if !re.match(better) {
			better = ""
		}

		runner.Report(file.Name.Pos(), rules.Issue{ArgStr1: rules.PackContext2(file.Name.Name, better), ArgInt1: custom})
	}
}

// vaguePackages are names that say nothing of what a package is for.
var vaguePackages = []string{
	"api", "common", "helpers", "interfaces", "misc", "miscellaneous", "models", "pkg", "shared", "types", "util",
	"utilities", "utils",
}

// NoVaguePackageNames returns the check for packages with a name such as util, or one of words, but for those of
// allow.
func NoVaguePackageNames(words, allow []string) rules.Check {
	vague := slices.Concat(vaguePackages, words)

	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)
		isName := func(name string) bool { return strings.EqualFold(name, file.Name.Name) }

		if !slices.ContainsFunc(vague, isName) || slices.ContainsFunc(allow, isName) {
			return
		}

		// Many projects have a folder pkg with the packages for others.
		if (file.Name.Name != "pkg" || folderOf(runner) != "pkg") && isFirstOfPackage(runner, file) {
			runner.Report(file.Name.Pos(), rules.Issue{ArgStr1: file.Name.Name})
		}
	}
}

// commonPackages are the names of those of the standard library that a program often uses.
var commonPackages = []string{
	"bufio", "bytes", "context", "errors", "filepath", "flag", "fmt", "http", "io", "ioutil", "json", "log", "math",
	"net", "os", "reflect", "regexp", "runtime", "sort", "strconv", "strings", "sync", "time", "url",
}

// NoStdPackageNames returns the check for packages with the name of one of the standard library, but for those
// of allow. kinds says which of these count.
func NoStdPackageNames(kinds, allow []string) rules.Check {
	paths := map[string]string{}

	for path := range imports.StdPackages() {
		name, _ := rules.LastName(path)

		kind := "other"
		if slices.Contains(commonPackages, name) {
			kind = "common"
		}

		if !slices.Contains(kinds, kind) || slices.Contains(allow, name) {
			continue
		}

		// There are two with the name rand, and the message is always about the same one.
		if other, ok := paths[name]; !ok || path < other {
			paths[name] = path
		}
	}

	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		if path, ok := paths[file.Name.Name]; ok && isFirstOfPackage(runner, file) {
			runner.Report(file.Name.Pos(), rules.Issue{ArgStr1: rules.PackContext2(file.Name.Name, path)})
		}
	}
}

// isFirstOfPackage reports whether a file is the one of its package that has the issues about its name, which
// all of them have. Nobody imports a package that only has tests, nor a file that go build ignores.
func isFirstOfPackage(runner *rules.Runner, file *ast.File) bool {
	// The tree has no comments when no rule needs them, but the headers do.
	above := runner.Src[:runner.Offset(file.Package)]
	if runner.IsTest() || bytes.Contains(above, []byte(ignoreTag)) {
		return false
	}

	if runner.Headers == nil {
		return true
	}

	for other := range runner.Headers {
		if other.Checked && other.Name.Name == file.Name.Name && !strings.HasSuffix(other.Path, "_test.go") &&
			!isIgnored(other.File) {
			return other.Path == runner.TokenFile().Name()
		}
	}

	return true
}

// ignoreTag is in the line above the package clause of a file that go build ignores.
const ignoreTag = "build ignore"

// isIgnored reports whether one of the comments of a file is such a line.
func isIgnored(file *ast.File) bool {
	hasTag := func(comment *ast.Comment) bool { return strings.Contains(comment.Text, ignoreTag) }

	return slices.ContainsFunc(file.Comments, func(group *ast.CommentGroup) bool {
		return slices.ContainsFunc(group.List, hasTag)
	})
}

// folderOf returns the name of the folder that has the file.
func folderOf(runner *rules.Runner) string {
	return filepath.Base(filepath.Dir(runner.TokenFile().Name()))
}
