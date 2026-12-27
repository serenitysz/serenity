package errs

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// importFmt returns src with the import of fmt that the fix of an error adds.
func importFmt(t *testing.T, src string) string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	ref := referTo(&rules.Runner{File: file, Fset: fset, Src: []byte(src)}, "fmt", "fmt")
	if !ref.ok || ref.name != "fmt" {
		t.Fatalf("got %+v", ref)
	}

	var edits []*rules.Edit
	for e := ref.edit; e != nil; e = e.Next {
		edits = append(edits, e)
	}

	out := string(rules.ApplyEdits([]byte(src), edits))

	parsed, err := parser.ParseFile(token.NewFileSet(), "x.go", out, 0)
	if err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}

	if got := len(parsed.Imports) - len(file.Imports); strings.Count(out, `"fmt"`) != 1 || got > 1 {
		t.Fatalf("expected one more import, of fmt:\n%s", out)
	}

	return out
}

func TestImportEdit(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"no imports":            {"package x\n\nfunc F() {}\n", "package x\n\nimport \"fmt\"\n\nfunc F() {}\n"},
		"a comment after":       {"package x // c\n\nfunc F() {}\n", "package x // c\n\nimport \"fmt\"\n\nfunc F() {}\n"},
		"only a package clause": {"package x", "package x\n\nimport \"fmt\""},
		"one, after it":         {"package x\n\nimport \"errors\"\n", "package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n)\n"},
		"one, before it":        {"package x\n\nimport \"os\" // o\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\" // o\n)\n"},
		"one with an alias":     {"package x\n\nimport e \"errors\"\n", "package x\n\nimport (\n\te \"errors\"\n\t\"fmt\"\n)\n"},
		"first of a group":      {"package x\n\nimport (\n\t\"os\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n"},
		"middle of a group": {
			"package x\n\nimport (\n\t\"errors\" // e\n\t\"os\"\n\n\t\"a.b/c\"\n)\n",
			"package x\n\nimport (\n\t\"errors\" // e\n\t\"fmt\"\n\t\"os\"\n\n\t\"a.b/c\"\n)\n",
		},
		"end of the first group": {
			"package x\n\nimport (\n\t\"errors\"\n\n\t\"a.b/c\"\n)\n",
			"package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n\n\t\"a.b/c\"\n)\n",
		},
		"the standard library comes last": {
			"package x\n\nimport (\n\t\"a.b/c\"\n\n\t\"errors\"\n)\n",
			"package x\n\nimport (\n\t\"a.b/c\"\n\n\t\"errors\"\n\t\"fmt\"\n)\n",
		},
		"a comment about the first": {
			"package x\n\nimport (\n\t// about os\n\t\"os\"\n)\n",
			"package x\n\nimport (\n\t// about os\n\t\"os\"\n\t\"fmt\"\n)\n",
		},
		"cgo": {
			"package x\n\n// #include <stdio.h>\nimport \"C\"\n\nfunc F() {}\n",
			"package x\n\n// #include <stdio.h>\nimport \"C\"\nimport \"fmt\"\n\nfunc F() {}\n",
		},
		"cgo and others": {
			"package x\n\nimport \"C\"\nimport \"os\"\n",
			"package x\n\nimport \"C\"\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n",
		},
		"blank":                  {"package x\n\nimport _ \"fmt\"\n", "package x\n\nimport \"fmt\"\n"},
		"Windows line breaks":    {"package x\r\n\r\nimport \"os\" // o\r\n", "package x\r\n\r\nimport (\r\n\t\"fmt\"\r\n\t\"os\" // o\r\n)\r\n"},
		"a group in a line":      {`package x; import ("errors"; "os"); var y int`, `package x; import ("errors"; "fmt"; "os"); var y int`},
		"the last in its line":   {`package x; import ("errors"); var y int`, `package x; import ("errors"; "fmt"); var y int`},
		"code after one":         {`package x; import "errors"; var y int`, "package x; import (\n\t\"errors\"; \"fmt\"); var y int"},
		"code after the package": {`package x; var y int`, `package x; import "fmt"; var y int`},
		"a comment of two lines": {"package x\n\nimport (\n\t\"errors\" /* a\n\tb */\n)\n", "package x\n\nimport (\n\t\"errors\"; \"fmt\" /* a\n\tb */\n)\n"},
	} {
		if got := importFmt(t, tt.src); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

func TestReferToHandlesExistingImports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		imports  string
		wantName string
		wantOK   bool
	}{
		{"plain", `"fmt"`, "fmt", true},
		{"alias", `f "fmt"`, "f", true},
		{"dot", `. "fmt"`, "", true},
		{"blank", `_ "fmt"`, "fmt", true},
		{"blank with a comment", `_ /* why */ "fmt"`, "", false},
		{"other package named fmt", `fmt "example.com/fmt"`, "", false},
		{"other package ending in fmt", `"example.com/x/fmt"`, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			src := "package x\n\nimport " + tc.imports + "\n"
			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, "x.go", src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			ref := referTo(&rules.Runner{File: file, Fset: fset, Src: []byte(src)}, "fmt", "fmt")
			if ref.name != tc.wantName || ref.ok != tc.wantOK {
				t.Fatalf("got %+v; want %q, %v", ref, tc.wantName, tc.wantOK)
			}
		})
	}
}
