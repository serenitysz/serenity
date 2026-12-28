package linter

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestOutline(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"functions": {
			"package a\n\n// f is one.\nfunc f(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\n\treturn x\n}\n\nfunc (a *A) g() {\n\tf(1)\n}\n",
			"package a\n\nfunc f(x int) int {\n}\n\nfunc (a *A) g() {\n}\n",
		},
		"a signature of several lines": {
			"package a\n\nfunc f(\n\tx int,\n\ty int,\n) (z int) {\n\treturn x\n}\n",
			"package a\n\nfunc f(\n\tx int,\n\ty int,\n) (z int) {\n}\n",
		},
		"a struct in a signature": {
			"package a\n\nfunc f(x struct {\n\ta int\n}) interface {\n\tb()\n} {\n\treturn nil\n}\n",
			"package a\n\nfunc f(x struct {\n\ta int\n}) interface {\n\tb()\n} {\n\treturn nil\n}\n",
		},
		"other declarations": {
			"package a\n\nimport \"fmt\"\n\nvar f = func() {\n\tfmt.Print()\n}\n\ntype (\n\t// A has a comment.\n\tA struct {\n\t\ta int\n\t}\n)\n",
			"package a\n\nimport \"fmt\"\n\nvar f = func() {\n\tfmt.Print()\n}\n\ntype (\n\t// A has a comment.\n\tA struct {\n\t\ta int\n\t}\n)\n",
		},
		"functions of one line": {
			"package a\n\nfunc f() {}\n\nfunc g() int { return 1 }\n\nfunc h(x int)\n\ntype A struct {\n\ta int\n}\n",
			"package a\n\nfunc f() {}\n\nfunc g() int { return 1 }\n\nfunc h(x int)\n\ntype A struct {\n\ta int\n}\n",
		},
		"a label": {
			"package a\n\nfunc f() {\nagain:\n\tgoto again\n}\n\nfunc g() {\n\tf()\n}\n",
			"package a\n\nfunc f() {\nagain:\n\tgoto again\n}\n\nfunc g() {\n}\n",
		},
		"a string with a brace": {
			"package a\n\nfunc f() string {\n\treturn `\n}\n`\n}\n\nvar x int\n",
			"package a\n\nfunc f() string {\n}\n`\n}\n\nvar x int\n",
		},
		"not as gofmt has it": {
			"package a\nfunc f() {\n\tg()\n\t}\ntype A int\nfunc g() {\nif true {\n}\n}\nvar x int",
			"package a\nfunc f() {\n\tg()\n\t}\ntype A int\nfunc g() {\nif true {\n}\n}\nvar x int",
		},
		"Windows": {
			"package a\r\n\r\nfunc f() {\r\n\tf()\r\n}\r\n",
			"package a\r\n\r\nfunc f() {\r\n\tf()\r\n}\r\n",
		},
		"nothing": {"", ""},
	} {
		if got := string(outline([]byte(tt.src))); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

// The outline of each file of Serenity declares what the file does.
func TestOutline_HasTheDeclarations(t *testing.T) {
	t.Parallel()

	files := 0

	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") {
			return err
		}

		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		files++
		checkOutline(t, path, src)

		return nil
	})
	if err != nil || files < 500 {
		t.Fatalf("read %d files: %v", files, err)
	}
}

func FuzzOutline(f *testing.F) {
	f.Add("package a\n\nfunc f() string {\n\treturn `\n}\nfunc g() {\n\t`\n}\n\nvar (\n\tx int\n)\n")
	f.Add("package a\n\nfunc f(x struct {\n\ta int\n}) {\n\tx.a++\n}\n\ntype A[T any] struct{}\n\nfunc (a A[T]) b() {\n}\n")
	f.Add("package a\n\nvar x = `\nfunc f() {\n\t`\n\nvar y, z = 1, func() int {\n\treturn 1\n}()\n")

	f.Fuzz(func(t *testing.T, src string) {
		if formatted, err := format.Source([]byte(src)); err == nil {
			checkOutline(t, "the file", formatted)
		}
	})
}

// checkOutline fails when the outline of a file does not declare what the file does.
func checkOutline(t *testing.T, path string, src []byte) {
	t.Helper()

	if problem := outlineProblem(path, src); problem != "" {
		t.Fatalf("%s: %s", path, problem)
	}
}

// outlineProblem returns what is wrong with the outline of a file: it has to have the names that the file declares
// and, when it parses, to declare them the same. A string or a comment with a } at the start of a line can keep it
// from parsing.
func outlineProblem(path string, src []byte) string {
	parse := func(src []byte) (*ast.File, error) {
		return parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	}

	file, err := parse(src)
	if err != nil {
		return ""
	}

	const most = 100 // files of constants have thousands, and to look for one reads the outline

	short := outline(src)
	names := declaredNames(file)

	for i := 0; i < len(names); i += len(names)/most + 1 {
		if !mayDeclare(short, []byte(names[i])) {
			return fmt.Sprintf("the outline does not declare %s:\n%s", names[i], short)
		}
	}

	if bytes.Contains(src, []byte("`")) || bytes.Contains(src, []byte("/*")) {
		return ""
	}

	outlined, err := parse(short)
	if err != nil {
		return fmt.Sprintf("the outline does not parse: %v\n%s", err, short)
	}

	if got, want := printed(outlined), printed(file); got != want {
		return fmt.Sprintf("the outline has\n%s\nand the file\n%s", got, want)
	}

	return ""
}

// declaredNames returns the names that a file declares at package level, and those of its methods.
func declaredNames(file *ast.File) (names []string) {
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			names = append(names, decl.Name.Name)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, spec.Name.Name)
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						names = append(names, name.Name)
					}
				}
			}
		}
	}

	return names
}

// printed returns the tree of a file without positions, and without what its functions do.
func printed(file *ast.File) string {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			fn.Body = &ast.BlockStmt{}
		}
	}

	var text strings.Builder

	err := ast.Fprint(&text, nil, file.Decls, func(_ string, value reflect.Value) bool {
		return value.Type() != reflect.TypeFor[token.Pos]()
	})
	if err != nil {
		return err.Error()
	}

	return text.String()
}
