package rules

import (
	"go/ast"
	"math"
	"strconv"
	"strings"
)

// IsTest reports whether the file is one that only go test builds.
func (r *Runner) IsTest() bool {
	file := r.TokenFile()
	return file != nil && strings.HasSuffix(file.Name(), "_test.go")
}

// Importable reports whether other packages can use what the file declares.
func (r *Runner) Importable() bool { return r.File.Name.Name != "main" && !r.IsTest() }

// NewestGo is the minor version of code without a go.mod, which go builds with all that it has.
const NewestGo = math.MaxInt16

// HasGo reports whether the code is for Go 1.minor or a later version, by the go.mod of its module or by the
// line of the file that says when to build it.
func (r *Runner) HasGo(minor int) bool {
	if r.GoMinor == nil || r.GoMinor() >= minor {
		return true
	}

	own, err := strconv.Atoi(strings.TrimPrefix(r.File.GoVersion, "go1."))

	return err == nil && own >= minor
}

// IsErrorConstructor reports whether call is errors.New or fmt.Errorf, or that of a package that
// replaces errors under its name.
func IsErrorConstructor(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	pkg, ok := sel.X.(*ast.Ident)

	return ok && (pkg.Name == "errors" && sel.Sel.Name == "New" || pkg.Name == "fmt" && sel.Sel.Name == "Errorf")
}
