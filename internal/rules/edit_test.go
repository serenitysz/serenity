package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestRemove(t *testing.T) {
	t.Parallel()

	const start, end = "package p\n\nfunc f() {\n\t", "\n}\n"

	for body, want := range map[string]string{
		"a()\n\tb()":                         "b()",
		"a(); b()":                           "b()",
		"a()\n\n\n\tb()":                     "b()",
		"a()\n\t// About b.\n\tb()":          "// About b.\n\tb()",
		"a()\n\n\t/* About b. */ b()":        "/* About b. */ b()",
		"a()\n\t// About / b.\n\t// B.\nb()": "// About / b.\n\t// B.\nb()",
		"a() // About a.\n\tb()":             "",
		"a() /* About b. */\n\tb()":          "",
		"a(/* About a. */)\n\tb()":           "",
		"a()\r\n\t// About b.\r\n\tb()":      "// About b.\r\n\tb()",
	} {
		src := start + body + end
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}

		runner := &Runner{File: file, Fset: fset, Src: []byte(src)}
		list := file.Decls[0].(*ast.FuncDecl).Body.List

		if want != "" {
			want = start + want + end
		}

		got := ""
		if fix := runner.Remove(list[0], list[1].Pos()); fix != nil {
			got = string(ApplyEdits(runner.Src, []*Edit{fix}))
		}

		if got != want {
			t.Errorf("%q: got %q, want %q", body, got, want)
		}
	}
}
