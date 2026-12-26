package rules

import (
	"go/ast"
	"testing"
)

func TestImportPath(t *testing.T) {
	t.Parallel()

	for lit, want := range map[string]string{
		`"fmt"`:         "fmt",
		"`fmt`":         "fmt",
		`"a.b/c-d/v2"`:  "a.b/c-d/v2",
		`"f\x6dt"`:      "fmt",
		"`a\\b`":        `a\b`,
		`""`:            "",
		`"`:             "",
		`"unterminated`: "",
		"`mismatched\"": "",
		``:              "",
	} {
		if got := ImportPath(&ast.ImportSpec{Path: &ast.BasicLit{Value: lit}}); got != want {
			t.Errorf("ImportPath(%s) = %q, want %q", lit, got, want)
		}
	}
}
