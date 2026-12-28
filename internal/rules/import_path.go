package rules

import (
	"cmp"
	"fmt"
	"go/ast"
	slashpath "path"
	"strconv"
	"strings"
)

// ImportPath returns the path an import spec names, or "" when its literal is not valid. It
// is a slice of the literal unless the literal has an escape, which import paths never need.
func ImportPath(spec *ast.ImportSpec) string {
	lit := spec.Path.Value

	// The path sits between two quotes, "path" or `path`.
	last := len(lit) - 1
	if last > 0 && lit[0] == lit[last] && (lit[0] == '"' || lit[0] == '`') &&
		strings.IndexByte(lit, '\\') < 0 {
		return lit[1:last]
	}

	path, err := strconv.Unquote(lit)
	if err != nil {
		return ""
	}

	return path
}

// ImportName returns the name that a file has for what it imports: the one that it says, or the one that a
// package at such a path has. It is yaml for a.b/yaml/v2, a.b/yaml.v3, a.b/go-yaml and a.b/yaml-go.
func ImportName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	name, _ := LastName(ImportPath(spec))
	name, _, _ = strings.Cut(name, ".")

	return strings.TrimSuffix(strings.TrimPrefix(name, "go-"), "-go")
}

// LastName returns the last element of an import path, or the one before it when the last is a major
// version, as in math/rand/v2, and whether it is.
func LastName(path string) (name string, versioned bool) {
	i := strings.LastIndexByte(path, '/')
	if i < 0 || !isMajorVersion(path[i+1:]) {
		return path[i+1:], false
	}

	path = path[:i]

	return path[strings.LastIndexByte(path, '/')+1:], true
}

// isMajorVersion reports whether elem is v2 or above: v0 and v1 are never in a module's path.
func isMajorVersion(elem string) bool {
	digits, ok := strings.CutPrefix(elem, "v")
	if !ok || digits == "" || digits[0] == '0' || digits == "1" {
		return false
	}

	return strings.Trim(digits, "0123456789") == ""
}

// What stands for several packages in a pattern, as go has it.
const (
	AnyImport       = "..."           // any number of elements, or none
	Below           = "/" + AnyImport // log/... has log and log/slog
	StandardImports = "std"
)

// notInImports has the characters that the language lets a compiler refuse in import paths, as gc does.
const notInImports = " !\"#$%&'()*,:;<=>?[\\]^`{|}"

// ValidateImport reports what is wrong with a pattern of import paths.
func ValidateImport(pattern string) error {
	plain := strings.ReplaceAll("/"+pattern+"/", Below+"/", "/")

	if pattern != slashpath.Clean(pattern) || slashpath.IsAbs(pattern) || strings.ContainsAny(pattern, notInImports) ||
		strings.Contains(plain, AnyImport) {
		return fmt.Errorf("%q is not an import path: write log for one package, and log/... for those below it too", pattern)
	}

	return nil
}

// ClosestImport returns the pattern that says the most about the package at path, or "" when none has it: the
// path itself, or else the longest one.
func ClosestImport(patterns []string, path string) (closest string) {
	for _, pattern := range patterns {
		if pattern == path {
			return path
		}

		// A letter comes after a dot, so a name is closer than an element that can be any.
		if order := cmp.Compare(len(pattern), len(closest)); order > 0 || order == 0 && pattern > closest {
			if matchesImport(pattern, path) {
				closest = pattern
			}
		}
	}

	return closest
}

func matchesImport(pattern, path string) bool {
	if pattern == StandardImports {
		domain, _, _ := strings.Cut(path, "/")
		return !strings.Contains(domain, ".")
	}

	return matchesElements(pattern, path)
}

func matchesElements(pattern, path string) bool {
	for pattern != "" {
		element, rest, _ := strings.Cut(pattern, "/")
		first, below, _ := strings.Cut(path, "/")

		if element == AnyImport {
			return matchesElements(rest, path) || path != "" && matchesElements(pattern, below)
		}

		if element != first {
			return false
		}

		pattern, path = rest, below
	}

	return path == ""
}
