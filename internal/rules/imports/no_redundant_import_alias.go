package imports

import (
	"go/ast"
	"iter"
	"maps"

	"github.com/serenitysz/serenity/internal/rules"
)

//go:generate go run gen_std.go

// NoRedundantImportAlias reports an import whose alias is the last name of its path.
func NoRedundantImportAlias(runner *rules.Runner, node ast.Node) {
	spec := node.(*ast.ImportSpec)

	if spec.Name == nil {
		return
	}

	path := rules.ImportPath(spec)

	_, std := stdPackages[path]

	defaultName, versioned := rules.LastName(path)
	if versioned && !std {
		// The package of example.com/yaml/v2 may be yaml, at major version 2 of its module,
		// or v2, as in k8s.io/api/autoscaling/v2: the path does not tell.
		return
	}

	if spec.Name.Name == defaultName {
		pos := spec.Name.Pos()
		issue := rules.Issue{ArgStr1: rules.PackContext2(spec.Name.Name, path)}
		fix := runner.Replace(pos, spec.Path.Pos(), "")

		// The alias repeats the path, but a package may declare another name: removing
		// `foo1 ".../foo1"` from a package named foo breaks every foo1.X. Only the standard
		// library packages listed in stdPackages are known to be named after their path.
		if std {
			runner.ReportFixable(pos, issue, fix)
		} else {
			runner.ReportUnsafeFixable(pos, issue, fix)
		}
	}
}

// StdPackages returns the paths of the packages of the standard library whose name is the end of their path.
func StdPackages() iter.Seq[string] { return maps.Keys(stdPackages) }
