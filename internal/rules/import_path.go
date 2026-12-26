package rules

import (
	"go/ast"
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
