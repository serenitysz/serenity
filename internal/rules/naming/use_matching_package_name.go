package naming

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseMatchingPackageName returns the check for packages with another name than their folder, unless that is one
// of allow or in one of these.
func UseMatchingPackageName(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		name, folder := file.Name.Name, folderOf(runner)
		if name == folder || name == "main" || !namesPackage(folder) || isNamedAfter(name, folder) {
			return
		}

		if isInAny(runner.TokenFile().Name(), allow) || !isFirstOfPackage(runner, file) {
			return
		}

		if runner.InRoot != nil && !runner.InRoot() {
			runner.Report(file.Name.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, folder)})
		}
	}
}

// separators are between the words in the name of a folder.
const separators = "-_."

// isNamedAfter reports whether a package has the name of a folder, or of some of its words: go-yaml, yaml-go
// and yaml.v3 all are for a package yaml.
func isNamedAfter(name, folder string) bool {
	name = strings.ReplaceAll(name, "_", "")
	words := strings.FieldsFunc(folder, func(r rune) bool { return strings.ContainsRune(separators, r) })

	for i := range words {
		joined := ""

		for _, word := range words[i:] {
			joined += word
			if strings.EqualFold(joined, name) || strings.EqualFold(joined, "go"+name) {
				return true
			}
		}
	}

	return false
}

// namesPackage reports whether the name of a folder can be that of a package, and says what is in it: not 2fa,
// type, v2, apiv1 or internal.
func namesPackage(folder string) bool {
	first, _ := utf8.DecodeRuneInString(folder)
	isOther := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(separators, r)
	}

	if !unicode.IsLetter(first) || strings.ContainsFunc(folder, isOther) || token.IsKeyword(folder) {
		return false
	}

	version, isVersion := strings.CutPrefix(strings.TrimPrefix(strings.ToLower(folder), "api"), "v")

	return folder != "internal" && !(isVersion && isDigit(version))
}

// isInAny reports whether a file is in one of the folders, each of them a name or a part of a path.
func isInAny(path string, folders []string) bool {
	path = filepath.ToSlash(path)

	return slices.ContainsFunc(folders, func(folder string) bool {
		return strings.Contains(path, "/"+strings.Trim(folder, "/")+"/")
	})
}
