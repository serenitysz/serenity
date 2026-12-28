package imports

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func runnerOf(t *testing.T, src string) *rules.Runner {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}

	return &rules.Runner{File: file, Fset: fset, Src: []byte(src), Stack: []ast.Node{file}}
}

// apply returns what a fix makes of a source, which must be valid.
func apply(t *testing.T, src string, fix *rules.Edit) string {
	t.Helper()

	var edits []*rules.Edit
	for e := fix; e != nil; e = e.Next {
		edits = append(edits, e)
	}

	slices.SortStableFunc(edits, func(a, b *rules.Edit) int { return int(a.Start) - int(b.Start) })

	out := string(rules.ApplyEdits([]byte(src), edits))
	runnerOf(t, out)

	return out
}

func TestImport(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		src, want string
		paths     []string // fmt when it is empty
	}{
		"no imports":            {"package x\n\nfunc F() {}\n", "package x\n\nimport \"fmt\"\n\nfunc F() {}\n", nil},
		"a comment after":       {"package x // c\n\nfunc F() {}\n", "package x // c\n\nimport \"fmt\"\n\nfunc F() {}\n", nil},
		"only a package clause": {"package x", "package x\n\nimport \"fmt\"", nil},
		"one, after it":         {"package x\n\nimport \"errors\"\n", "package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n)\n", nil},
		"one, before it":        {"package x\n\nimport \"os\" // o\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\" // o\n)\n", nil},
		"one with an alias":     {"package x\n\nimport e \"errors\"\n", "package x\n\nimport (\n\te \"errors\"\n\t\"fmt\"\n)\n", nil},
		"first of a group":      {"package x\n\nimport (\n\t\"os\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", nil},
		"middle of a group": {
			"package x\n\nimport (\n\t\"errors\" // e\n\t\"os\"\n\n\t\"a.b/c\"\n)\n",
			"package x\n\nimport (\n\t\"errors\" // e\n\t\"fmt\"\n\t\"os\"\n\n\t\"a.b/c\"\n)\n", nil,
		},
		"end of the first group": {
			"package x\n\nimport (\n\t\"errors\"\n\n\t\"a.b/c\"\n)\n",
			"package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n\n\t\"a.b/c\"\n)\n", nil,
		},
		"the standard library comes last": {
			"package x\n\nimport (\n\t\"a.b/c\"\n\n\t\"errors\"\n)\n",
			"package x\n\nimport (\n\t\"a.b/c\"\n\n\t\"errors\"\n\t\"fmt\"\n)\n", nil,
		},
		"a comment about the first": {
			"package x\n\nimport (\n\t// about os\n\t\"os\"\n)\n",
			"package x\n\nimport (\n\t// about os\n\t\"os\"\n\t\"fmt\"\n)\n", nil,
		},
		"cgo": {
			"package x\n\n// #include <stdio.h>\nimport \"C\"\n\nfunc F() {}\n",
			"package x\n\n// #include <stdio.h>\nimport \"C\"\nimport \"fmt\"\n\nfunc F() {}\n", nil,
		},
		"cgo and others": {
			"package x\n\nimport \"C\"\nimport \"os\"\n",
			"package x\n\nimport \"C\"\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", nil,
		},
		"blank":                  {"package x\n\nimport _ \"fmt\"\n", "package x\n\nimport \"fmt\"\n", nil},
		"Windows line breaks":    {"package x\r\n\r\nimport \"os\" // o\r\n", "package x\r\n\r\nimport (\r\n\t\"fmt\"\r\n\t\"os\" // o\r\n)\r\n", nil},
		"a group in a line":      {`package x; import ("errors"; "os"); var y int`, `package x; import ("errors"; "fmt"; "os"); var y int`, nil},
		"the last in its line":   {`package x; import ("errors"); var y int`, `package x; import ("errors"; "fmt"); var y int`, nil},
		"code after one":         {`package x; import "errors"; var y int`, "package x; import (\n\t\"errors\"; \"fmt\"); var y int", nil},
		"code after the package": {`package x; var y int`, `package x; import "fmt"; var y int`, nil},
		"a block comment after one": {
			"package x\n\nimport \"errors\" /* e */ // f\n",
			"package x\n\nimport (\n\t\"errors\" /* e */ // f\n\t\"fmt\"\n)\n", nil,
		},
		"a block comment after the parenthesis": {
			"package x\n\nimport ( /* a */\n\t\"os\"\n)\n",
			"package x\n\nimport ( /* a */\n\t\"fmt\"\n\t\"os\"\n)\n", nil,
		},
		"one of two lines after the parenthesis": {
			"package x\n\nimport ( /* a\n\tb */ \"os\"\n)\n",
			"package x\n\nimport ( /* a\n\tb */ \"os\"\n\t\"fmt\"\n)\n", nil,
		},
		"a comment of two lines": {"package x\n\nimport (\n\t\"errors\" /* a\n\tb */\n)\n", "package x\n\nimport (\n\t\"errors\"; \"fmt\" /* a\n\tb */\n)\n", nil},

		"two, no imports":              {"package x\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two, code after the package":  {`package x; var y int`, `package x; import ("fmt"; "os"); var y int`, []string{"fmt", "os"}},
		"two after one":                {"package x\n\nimport \"errors\"\n", "package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two around one":               {"package x\n\nimport \"io\" // i\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"io\" // i\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two before one":               {"package x\n\nimport \"sync\"\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"sync\"\n)\n", []string{"fmt", "os"}},
		"two at a place":               {"package x\n\nimport (\n\t\"errors\"\n)\n", "package x\n\nimport (\n\t\"errors\"\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two at the start":             {"package x\n\nimport (\n\t\"sync\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"sync\"\n)\n", []string{"fmt", "os"}},
		"two apart":                    {"package x\n\nimport (\n\t\"io\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"io\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two, the file has the first":  {"package x\n\nimport \"fmt\"\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two, the file has the second": {"package x\n\nimport \"os\"\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two, one is blank":            {"package x\n\nimport (\n\t_ \"fmt\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two, both are blank":          {"package x\n\nimport (\n\t_ \"fmt\"\n\t_ \"os\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
		"two that the file has":        {"package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", "package x\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n", []string{"fmt", "os"}},
	} {
		paths := tt.paths
		if paths == nil {
			paths = []string{"fmt"}
		}

		packages := accessTo(runnerOf(t, tt.src), paths)
		if !packages.ok || !slices.Equal(packages.names, paths) {
			t.Fatalf("%s: got %+v", name, packages)
		}

		if got := apply(t, tt.src, packages.edit); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tt.want)
		}
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{ // want is what it makes of X, or "" without a fix
		"the usual name":              {"import \"fmt\"\nvar _ = X", "fmt.F(1)"},
		"an alias":                    {"import f \"fmt\"\nvar _ = X", "f.F(1)"},
		"a dot import":                {"import . \"fmt\"\nvar _ = X", "F(1)"},
		"a dot import, hidden":        {"import . \"fmt\"\nfunc g(F int) { _ = X }", ""},
		"a blank import":              {"import _ \"fmt\"\nvar _ = X", "fmt.F(1)"},
		"no import":                   {"var _ = X", "fmt.F(1)"},
		"a comment in the way":        {"import _ /* why */ \"fmt\"\nvar _ = X", ""},
		"another package named fmt":   {"import fmt \"a.b/c\"\nvar _ = X", ""},
		"another package that ends":   {"import \"a.b/fmt\"\nvar _ = X", ""},
		"another path than its name":  {"import \"a.b/go-fmt\"\nvar _ = fmt.Y + X", ""},
		"a declaration":               {"var fmt = 1\nvar _ = X", ""},
		"a function":                  {"func fmt() {}\nvar _ = X", ""},
		"a method is no declaration":  {"type t int\nfunc (t) fmt() {}\nvar _ = X", "fmt.F(1)"},
		"a parameter":                 {"import \"fmt\"\nfunc f(fmt int) { _ = X }", ""},
		"a variable around it":        {"func f() { fmt := 1; { _ = X }; _ = fmt }", ""},
		"a variable after it":         {"func f() { _ = X; fmt := 1; _ = fmt }", "fmt.F(1)"},
		"a variable that it is of":    {"func f() { fmt := X; _ = fmt }", "fmt.F(1)"},
		"a variable of another scope": {"func f() { { fmt := 1; _ = fmt }; _ = X }", "fmt.F(1)"},
		"a variable with the alias":   {"import f \"fmt\"\nfunc g(f int) { _ = X }", ""},
	} {
		src := "package x\n" + tt.src + "\n"
		runner := runnerOf(t, src)

		ast.PreorderStack(runner.File, nil, func(n ast.Node, stack []ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "X" {
				runner.Stack = append(slices.Clone(stack), n)
			}

			return true
		})

		at := runner.Stack[len(runner.Stack)-1]
		fix := Add(runner, runner.Replace(at.Pos(), at.End(), "fmt.F(1)"), "fmt")

		if tt.want == "" {
			if fix != nil {
				t.Errorf("%s: got\n%s", name, apply(t, src, fix))
			}

			continue
		}

		if fix == nil {
			t.Errorf("%s: no fix", name)
			continue
		}

		got := apply(t, src, fix)
		if !strings.Contains(got, strings.ReplaceAll(tt.src[strings.LastIndexByte(tt.src, '\n')+1:], "X", tt.want)) {
			t.Errorf("%s: got\n%s", name, got)
		}

		if got := len(runnerOf(t, got).File.Imports); got != 1 {
			t.Errorf("%s: got %d imports", name, got)
		}
	}
}

// Every fix of a file adds the same edits, so that an import goes in once.
func TestAdd_SharesTheImport(t *testing.T) {
	t.Parallel()

	runner := runnerOf(t, "package x\n\nvar a, b = X, Y\n")
	first := Add(runner, &rules.Edit{Text: "fmt.F(os.A)"}, "fmt", "os")
	second := Add(runner, &rules.Edit{Text: "fmt.G(os.B)"}, "fmt", "os")

	if first.Next == nil || first.Next != second.Next {
		t.Errorf("got %+v and %+v", first.Next, second.Next)
	}
}

func TestUnused(t *testing.T) {
	t.Parallel()

	const rest = "\nvar y int\n"

	for name, tt := range map[string]struct{ src, want string }{ // want is "" when the import stays
		"alone":                       {"import \"fmt\"\n" + rest, "\nvar y int\n"},
		"alone, at the end":           {"import _ \"io\"\nimport \"fmt\"", "import _ \"io\"\n"},
		"alone in a list":             {"import (\n\t\"fmt\"\n)\n" + rest, "\nvar y int\n"},
		"the first of three":          {"import (\n\t\"fmt\"\n\t_ \"io\"\n\t_ \"os\"\n)\n" + rest, "import (\n\t_ \"io\"\n\t_ \"os\"\n)\n" + rest},
		"the last of three":           {"import (\n\t_ \"io\"\n\t_ \"os\"\n\t\"sort\"\n)\n" + rest, "import (\n\t_ \"io\"\n\t_ \"os\"\n)\n" + rest},
		"the first of two":            {"import (\n\t\"fmt\"\n\t_ \"os\"\n)\n" + rest, "import _ \"os\"\n" + rest},
		"the last of two":             {"import (\n\t_ \"errors\"\n\n\t\"fmt\"\n)\n" + rest, "import _ \"errors\"\n" + rest},
		"two in a line":               {"import (\"fmt\"; _ \"os\"); var y int\n", "import _ \"os\"; var y int\n"},
		"two and a comment":           {"import (\n\t\"fmt\"\n\t_ \"os\" // why\n)\n" + rest, "import (\n\t_ \"os\" // why\n)\n" + rest},
		"an alias":                    {"import f \"fmt\"\n" + rest, rest},
		"a version in the path":       {"import \"math/rand/v2\"\n" + rest, rest},
		"used":                        {"import \"fmt\"\nvar _ = fmt.Sprint()\n", ""},
		"a variable with the name":    {"import \"fmt\"\nfunc g(fmt struct{ x int }) int { return fmt.x }\n", "func g(fmt struct{ x int }) int { return fmt.x }\n"},
		"one use after another scope": {"import \"fmt\"\nfunc g() { { fmt := t{}; fmt.x() }; fmt.Print() }\n", ""},
		"a comment above":             {"import (\n\t// why\n\t\"fmt\"\n)\n" + rest, ""},
		"a comment that ends above":   {"import (\n\t/* why\n\tnot */\n\t\"fmt\"\n)\n" + rest, ""},
		"a comment after":             {"import \"fmt\" // why\n" + rest, ""},
		"a comment inside":            {"import f /* why */ \"fmt\"\n" + rest, ""},
		"others in its line":          {"import \"fmt\"; var y int\n", ""},
		"blank":                       {"import _ \"fmt\"\n" + rest, ""},
		"a dot":                       {"import . \"fmt\"\n" + rest, ""},
		"another name than its path":  {"import \"a.b/fmt\"\n" + rest, ""},
		"cgo":                         {"import \"C\"\n" + rest, ""},
	} {
		for _, end := range []string{"\n", "\r\n"} {
			src := strings.ReplaceAll("package x\n\n"+tt.src, "\n", end)
			got := ""

			if fix := Unused(runnerOf(t, src), func(string) bool { return true }); fix != nil {
				got = strings.TrimPrefix(strings.ReplaceAll(apply(t, src, fix), end, "\n"), "package x\n\n")
			}

			if got != tt.want {
				t.Errorf("%s: got %q, want %q", name, got, tt.want)
			}
		}
	}

	if fix := Unused(runnerOf(t, "package x\n\nimport \"fmt\"\n"+rest), func(name string) bool { return name != "fmt" }); fix != nil {
		t.Errorf("the fix did not touch the name, but the import goes: %+v", fix)
	}
}

func TestCanDrop(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		"import \"fmt\"\nvar _ = fmt.Sprint()":        true,
		"import f \"fmt\"\nvar _ = f.Sprint()":        true,
		"import \"fmt\" // why\nvar _ = fmt.Sprint()": false,
		"var x int": false,
	} {
		if got := CanDrop(runnerOf(t, "package x\n\n"+src+"\n"), "fmt"); got != want {
			t.Errorf("%s: got %v", src, got)
		}
	}
}
