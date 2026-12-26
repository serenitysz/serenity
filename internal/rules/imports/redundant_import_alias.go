package imports

import (
	"go/ast"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

//go:generate go run gen_std.go

type RedundantImportAliasRule struct {
	Severity rules.Severity
}

func (r *RedundantImportAliasRule) Name() string {
	return "redundant-import-alias"
}

func (r *RedundantImportAliasRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ImportSpec)(nil)}
}

func (r *RedundantImportAliasRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	spec := node.(*ast.ImportSpec)

	if spec.Name == nil {
		return
	}

	path := rules.ImportPath(spec)

	_, std := stdPackages[path]

	defaultName, versioned := defaultImportName(path)
	if versioned && !std {
		// The package of example.com/yaml/v2 may be yaml, at major version 2 of its module,
		// or v2, as in k8s.io/api/autoscaling/v2: the path does not tell.
		return
	}

	if spec.Name.Name == defaultName {
		pos := spec.Name.Pos()
		issue := rules.Issue{
			ArgStr1:  rules.PackContext2(spec.Name.Name, path),
			ID:       rules.RedundantImportAliasID,
			Severity: r.Severity,
		}

		// The alias repeats the path, but a package may declare another name: removing
		// `foo1 ".../foo1"` from a package named foo breaks every foo1.X. Only the standard
		// library packages listed in stdPackages are known to be named after their path.
		if std {
			if runner.CanFix(rules.RedundantImportAliasID, pos) {
				spec.Name = nil
				runner.Modified = true
				runner.ReportFixed(pos, issue)
				return
			}

			runner.ReportFixable(pos, issue)
			return
		}

		if runner.CanFixUnsafe(rules.RedundantImportAliasID, pos) {
			spec.Name = nil
			runner.Modified = true
			runner.ReportFixedUnsafe(pos, issue)
			return
		}

		runner.ReportUnsafeFixable(pos, issue)
	}
}

// defaultImportName returns the last element of path, or the one before it when the last is a
// major version, as in math/rand/v2, and whether it is.
func defaultImportName(path string) (name string, versioned bool) {
	i := strings.LastIndexByte(path, '/')
	if i < 0 {
		return path, false
	}

	if !isMajorVersion(path[i+1:]) {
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
