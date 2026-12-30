package linter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/naming"
)

// declaresIn reports whether the file declares name at package level or as a method.
func declaresIn(file *ast.File, name string) bool {
	return slices.ContainsFunc(file.Decls, func(decl ast.Decl) bool {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			return fn.Name.Name == name
		}

		return slices.ContainsFunc(decl.(*ast.GenDecl).Specs, func(spec ast.Spec) bool {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				return s.Name.Name == name
			case *ast.ValueSpec:
				return slices.ContainsFunc(s.Names, func(id *ast.Ident) bool { return id.Name == name })
			}

			return false
		})
	})
}

func TestDeclaringFindsADeclarationHoweverItIsWritten(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		"func Name() {}":                                true,
		"func  Name [T any] ( ) {}":                     true,
		"func (r T) Name() {}":                          true,
		"func (r *T[K])Name() {}":                       true,
		"func (r T) Name/* a */() {}":                   true,
		"func /* a */ Name() {}":                        true,
		"func (\n\tr T,\n)\tName() {}":                  true,
		"var a /* c */, Name int":                       true,
		"type Name struct{}":                            true,
		"type Name = int":                               true,
		"type (\n\tA int\n\tName int\n)":                true,
		"type (Name int)":                               true,
		"type (A int; Name int)":                        true,
		"var Name = 1":                                  true,
		"var a, Name int":                               true,
		"var a , b,\n\tName int":                        true,
		"var (\n\t// a\n\tName = 1\n)":                  true,
		"var (\n\ta, Name = 1, 2\n)":                    true,
		"const (\n\ta = iota\n\tName\n)":                true,
		"const (\n\ta = iota\n\tb, Name\n)":             true,
		"const (\n\ta, b = iota, iota\n\tc, Name\n)":    true,
		"func f() { Name() }":                           false,
		"func f() Name { return 0 }":                    false,
		"func f() (Name, error) { return 0, nil }":      false,
		"func f() {\n\tvar Name int\n\t_ = Name\n}":     false,
		"func f() {\nvar Name int\n_ = Name\n}":         false,
		"func f() {\n\ttype Name int\n}":                false,
		"func f(a, Name int) {}":                        false,
		"func f() {\n\tg(\n\t\tName,\n\t)\n}":           false,
		"func f() {\n\tName:\n\tfor {\n\t}\n}":          false,
		"func f() {\n\tx := func(Name int) {}\n}":       false,
		"// Name is a word.\nvar a int":                 false,
		"/*\nName\n*/\nvar a int":                       false,
		"var a = `\nfunc Name() {}\n`":                  false,
		"var a = \"func Name()\"":                       false,
		"func MyName() {}":                              false,
		"func Names() {}":                               false,
		"func (Name) f() {}":                            false,
		"func f() {}\nfunc (r T) g() {}\nvar Name = 1":  true,
		"func Name() { if a { b() } }\nfunc other() {}": true,
	} {
		src = "package p\n\n" + src + "\n"
		l := New(magicNumbersConfig(false), Options{})
		p := packageOf(l, []string{"a.go", "b.go"}, [][]byte{[]byte("package p\n"), []byte(src)})
		got := false

		for file := range l.declaring(p, 0, &ast.File{})("Name") {
			got = got || declaresIn(file, "Name")
		}

		if got != want {
			t.Errorf("got %v for\n%s", got, src)
		}
	}
}

// Looking a name up in the text finds the declarations that parsing the whole package does.
func TestDeclaringAgreesWithTheParser(t *testing.T) {
	t.Parallel()

	word := regexp.MustCompile(`[\pL_][\pL\pN_]*`)

	for _, dir := range []string{"bufio", "errors", "go/ast", "net/url", "os/exec", "sort", "strconv", "text/template"} {
		paths, srcs := standardLibrary(t, dir)
		l := New(magicNumbersConfig(false), Options{})
		p := packageOf(l, paths, srcs)
		words := map[string]bool{}

		var trees []*ast.File

		for i, src := range srcs {
			tree, err := parser.ParseFile(token.NewFileSet(), paths[i], src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}

			trees = append(trees, tree)
			for _, found := range word.FindAll(src, -1) {
				words[string(found)] = true
			}
		}

		own := len(paths) - 1

		for name := range words {
			want := slices.ContainsFunc(trees, func(tree *ast.File) bool { return declaresIn(tree, name) })
			got := false

			for tree := range l.declaring(p, own, trees[own])(name) {
				got = got || declaresIn(tree, name)
			}

			if got != want {
				t.Errorf("%s: got %v for %s", dir, got, name)
			}
		}
	}
}

// The text tells which types may have a lock in them. It can name too many, and the parser says no then.
func TestLockTypes(t *testing.T) {
	t.Parallel()

	const src = `package p

import "sync"

type plain struct {
	name string
	mu   sync.Mutex
}

type without struct {
	name string
}

type oneLine struct{ sync.Mutex }

type generic[K comparable, V any] struct {
	hits atomic.Int64
}

type (
	inGroup struct {
		once *sync.Once
	}
	next struct{} // up to the next line with only a brace, it seems to have what comes after it
)

type Größe struct {
	wg sync.WaitGroup
}

func f() struct{ n int } { return struct{ n int }{} }
`

	if got, want := lockTypes([]byte(src)), []string{"plain", "oneLine", "generic", "inGroup", "next", "Größe"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	for _, src := range []string{"", " struct", "] struct sync.", "type[ struct atomic.\n}"} {
		if got := lockTypes([]byte(src)); len(got) > 1 {
			t.Errorf("%q: got %q", src, got)
		}
	}
}

// Every type of the standard library with something of sync in it is one that its text tells, but those that
// only have it in one of their parts.
func TestLockTypesAgreesWithTheParser(t *testing.T) {
	t.Parallel()

	for _, dir := range []string{"net/http", "sync", "go/types", "internal/poll", "testing", "text/template"} {
		paths, srcs := standardLibrary(t, dir)

		for i, src := range srcs {
			tree, err := parser.ParseFile(token.NewFileSet(), paths[i], src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}

			told := lockTypes(src)

			for _, decl := range tree.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}

				for _, spec := range gen.Specs {
					typ := spec.(*ast.TypeSpec)
					if fields, ok := typ.Type.(*ast.StructType); ok && hasLock(fields) && !slices.Contains(told, typ.Name.Name) {
						t.Errorf("%s: %s is not among %q", paths[i], typ.Name.Name, told)
					}
				}
			}
		}
	}
}

// lockTypes looks for a struct from each mention of a lock back, and has to find what looking for a lock in each
// struct does.
func TestLockTypesAgreesWithEachStruct(t *testing.T) {
	t.Parallel()

	eachStruct := func(src string) (names []string) {
		for {
			before, after, found := strings.Cut(src, " struct")
			if !found {
				return names
			}

			src = after

			if body, _, _ := strings.Cut(after, "\n}"); strings.Contains(body, "sync.") || strings.Contains(body, "atomic.") {
				name, _, _ := strings.Cut(before[strings.LastIndexByte(before, '\n')+1:], "[")
				names = append(names, name[strings.LastIndexAny(name, " \t")+1:])
			}
		}
	}

	parts := []string{
		"\ntype A struct {", "\n\tB struct{ n int }", "\ntype C[K any, V int] struct {", "\ntype Dé struct{}", "\n}", "}", "\n\t}",
		"\n\tmu sync.Mutex", " atomic.Int64 }", "\n\tn int // sync", "\n\tasync.Group", "\n\t// atomic.", "\n\ta []struct{ sync.Once }",
		"\nfunc f() {", "\n\tfmt.Println(1.5)", "\n",
	}
	rng := rand.New(rand.NewPCG(1, 2))

	for range 20000 {
		var src strings.Builder
		for range rng.IntN(12) {
			src.WriteString(parts[rng.IntN(len(parts))])
		}

		if got, want := lockTypes([]byte(src.String())), eachStruct(src.String()); !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q in:\n%s", got, want, src.String())
		}
	}
}

// The outlines have the names of all the functions, so those that differ only in capital letters are there too.
func TestTwinsInOutlines(t *testing.T) {
	t.Parallel()

	found := 0

	for _, dir := range []string{"bufio", "bytes", "crypto/tls", "go/types", "math/big", "net/http", "reflect", "strconv", "syscall"} {
		_, srcs := standardLibrary(t, dir)

		short := make([][]byte, len(srcs))
		for i, src := range srcs {
			short[i] = outline(src)
		}

		got, want := naming.Twins(slices.Values(srcs), slices.Values(short)), naming.Twins(slices.Values(srcs), slices.Values(srcs))
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", dir, got, want)
		}

		found += len(want)
	}

	if found == 0 {
		t.Error("no package has any")
	}
}

// The headers of a package come one at a time, in the order that sorting all of them gives: doc.go, the file with the
// name of the package, and the others as they are in the folder.
func TestHeadersFor(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(1, 2))
	names := []string{"a.go", "b.go", "doc.go", "doc_test.go", "p.go", "p_test.go", "q.go", "z.go"}
	texts := []string{
		"package p\n", "// Package p has a comment.\npackage p\n", "package q\n", "package doc\n", "package p_test\n",
		"func\n", "// Code generated by a; DO NOT EDIT.\n\npackage p\n",
	}

	for range 2000 {
		var (
			paths []string
			srcs  [][]byte
		)

		for _, name := range names {
			if rng.IntN(2) == 0 {
				paths = append(paths, "./"+name)
				srcs = append(srcs, []byte(texts[rng.IntN(len(texts))]))
			}
		}

		if len(paths) == 0 {
			continue
		}

		l := New(&rules.Config{}, Options{})
		p := packageOf(l, paths, srcs)

		for own, src := range srcs {
			tree := parseHeader(src)
			if tree == nil {
				continue
			}

			var got []string

			for header := range l.headersFor(p, own, tree) {
				if header.Name.Name == tree.Name.Name {
					got = append(got, filepath.Base(header.Path))
				}
			}

			if want := sortedHeaders(paths, srcs, tree.Name.Name); !slices.Equal(got, want) {
				t.Fatalf("file %s of %v: got %v, want %v\n%q", paths[own], paths, got, want, srcs)
			}
		}
	}
}

// sortedHeaders returns the names of the files of a package in a folder, in the order of headersFor.
func sortedHeaders(paths []string, srcs [][]byte, name string) (names []string) {
	for i, src := range srcs {
		if file := parseHeader(src); file != nil && file.Name.Name == name {
			names = append(names, filepath.Base(paths[i]))
		}
	}

	place := func(file string) int { return slices.Index([]string{name + ".go", "doc.go"}, file) }
	slices.SortStableFunc(names, func(a, b string) int { return place(b) - place(a) })

	return names
}

// hasLock reports whether a field of a struct is of a type of sync or sync/atomic.
func hasLock(s *ast.StructType) bool {
	return slices.ContainsFunc(s.Fields.List, func(field *ast.Field) bool {
		sel, ok := field.Type.(*ast.SelectorExpr)
		if !ok {
			return false
		}

		pkg, ok := sel.X.(*ast.Ident)

		return ok && (pkg.Name == "sync" || pkg.Name == "atomic")
	})
}

func standardLibrary(t *testing.T, dir string) (paths []string, srcs [][]byte) {
	t.Helper()

	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skipf("no go command: %v", err)
	}

	paths, err = filepath.Glob(filepath.Join(strings.TrimSpace(string(goroot)), "src", dir, "*.go"))
	if err != nil || len(paths) == 0 {
		t.Skipf("no source of %s: %v", dir, err)
	}

	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		srcs = append(srcs, src)
	}

	return paths, srcs
}

// What a file says about a variable, type or function of another one counts, wherever it is.
func TestTheRestOfThePackageDecides(t *testing.T) {
	t.Parallel()

	const declares = "package p\n\nvar level = 3\n\nfunc get() int { return level }\n"

	for name, tt := range map[string]struct {
		files map[string]string
		want  int // issues in a.go
	}{
		"nothing else":                  {map[string]string{"a.go": declares}, 1},
		"another use":                   {map[string]string{"a.go": declares, "b.go": "package p\n\nfunc f() int { return level }\n"}, 1},
		"a change":                      {map[string]string{"a.go": declares, "b.go": "package p\n\nfunc f() { level = 4 }\n"}, 0},
		"a change before it":            {map[string]string{"0.go": "package p\n\nfunc f() { level = 4 }\n", "a.go": declares}, 0},
		"its address in a variable":     {map[string]string{"a.go": declares, "b.go": "package p\n\nvar (\n\tother = 1\n\tat    = &level\n)\n\nfunc f() { other++; *at = other }\n"}, 0},
		"a change of a local one":       {map[string]string{"a.go": declares, "b.go": "package p\n\nfunc f() int {\n\tlevel := 1\n\tlevel++\n\n\treturn level\n}\n"}, 1},
		"a change in a closure":         {map[string]string{"a.go": declares, "b.go": "package p\n\nvar f = func() { level++ }\n"}, 0},
		"a word in a comment":           {map[string]string{"a.go": declares, "b.go": "package p\n\n// level = 4\nvar text = f(\"level = 4\")\n\nfunc f(s string) string { return s }\n"}, 1},
		"a longer name":                 {map[string]string{"a.go": declares, "b.go": "package p\n\nvar levels []int\n\nfunc f() { levels = nil }\n"}, 1},
		"a division by it":              {map[string]string{"a.go": strings.Replace(declares, "3", "0", 1), "b.go": "package p\n\nfunc f(n int) int { return n / level }\n"}, 0},
		"the same name on another OS":   {map[string]string{"a.go": declares, "a_windows.go": "package p\n\nvar level = 4\n\nfunc f() { level++ }\n"}, 1},
		"a file that does not parse":    {map[string]string{"a.go": declares, "b.go": "package p\n\nfunc f() { level = 4\n"}, 1},
		"a generated file":              {map[string]string{"a.go": declares, "b.go": "// Code generated by x. DO NOT EDIT.\n\npackage p\n\nfunc f() { level = 4 }\n"}, 0},
		"an interface of another file":  {map[string]string{"a.go": "package p\n\nvar level box = 3\n\nfunc get() box { return level }\n", "b.go": "package p\n\ntype box any\n"}, 0},
		"a type of another file":        {map[string]string{"a.go": "package p\n\nvar level box = 3\n\nfunc get() box { return level }\n", "b.go": "package p\n\ntype box int\n"}, 1},
		"a local one of an interface":   {map[string]string{"a.go": "package p\n\nfunc get() box {\n\tvar level box = 3\n\n\treturn level\n}\n", "b.go": "package p\n\ntype box interface{ any }\n"}, 0},
		"a suppression":                 {map[string]string{"a.go": strings.Replace(declares, "var", "// @serenity-ignore use-const: why\nvar", 1), "b.go": "package p\n"}, 0},
		"a suppression that is not one": {map[string]string{"a.go": strings.Replace(declares, "var", "// @serenity-ignore use-const: why\nvar", 1), "b.go": "package p\n\nfunc f() { level = 4 }\n"}, 1},
	} {
		dir := t.TempDir()

		for file, src := range tt.files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		cfg := newConfig(warn("use-const"), false)

		for _, workers := range []int{1, 4} {
			l := New(cfg, Options{})
			l.Workers = workers

			issues, err := l.ProcessPath(dir)
			if err != nil {
				t.Fatal(err)
			}

			got := 0
			for _, issue := range issues {
				if filepath.Base(issue.Path) == "a.go" {
					got++
				}
			}

			if got != tt.want {
				t.Errorf("%s, %d workers: got %d issues, want %d", name, workers, got, tt.want)
			}
		}
	}
}

// Packages of many files, and many packages, end once and in order with any number of workers.
func TestRun_FilesOfAPackageOnSeveralWorkers(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	for pkg := range 12 {
		dir := filepath.Join(root, fmt.Sprintf("p%02d", pkg))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}

		for file := range 1 + pkg*5 {
			src := fmt.Sprintf("package p\n\nvar level%d = %d\n\nfunc F%d() int { return level%d + 42 }\n", file, file, file, max(file-1, 0))
			if file%3 == 0 {
				src += fmt.Sprintf("\nfunc g%d() { level%d++ }\n", file, file/2)
			}

			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d.go", file)), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	cfg := newConfig(warn("no-magic-numbers", "use-const"), false)

	var want []rules.Issue

	for _, workers := range []int{1, 2, 3, 8, 32, 8, 3, 2} {
		l := New(cfg, Options{})
		l.Workers = workers

		got, err := l.ProcessPath(root)
		if err != nil {
			t.Fatal(err)
		}

		if want == nil {
			want = got
		}

		if len(got) == 0 || !slices.Equal(got, want) {
			t.Fatalf("%d workers: got %d issues, want %d", workers, len(got), len(want))
		}
	}
}

func TestMayDeclare(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		"func x() {}":                              true,
		"func x[T any]() {}":                       true,
		"func (a A) x() {}":                        true,
		"func (a A) x[T any](t T) {}":              true,
		"func (a A[T]) /* a */ x /* b */ () {}":    true,
		"type x int":                               true,
		"type (\n\ta int\n\tx = a\n)":              true,
		"type A int; type x int":                   true,
		"var x int":                                true,
		"var a, x = 1, 2":                          true,
		"var (\n\ta, x int\n)":                     true,
		"var (x int)":                              true,
		"var ( // a\n\tx = 1\n)":                   true,
		"const x = 1":                              true,
		"const (\n\ta = iota\n\tx\n)":              true,
		"func a() { x() }":                         false,
		"func a() {\n\tx()\n\tx.y()\n\tx++\n}":     false,
		"func a() { b(1, x); b(x, 1); b(c.x) }":    false,
		"func a() (b.x, *x, []x) { return x, 1 }":  false,
		"func xy() {}\n\nvar ax, xé int":           false,
		"func (a x) b() {}\n\nfunc (*x) c() {}":    false,
		"var a = x\n\nvar b x\n\nvar c, d = x, 1":  false,
		"type a struct{ x int }\n\ntype b []x":     false,
		"import \"x\"\n\n// x is here.\nvar a int": false,
	} {
		if got := mayDeclare([]byte("package a\n\n"+src+"\n"), []byte("x")); got != want {
			t.Errorf("%s: got %v", src, got)
		}
	}
}
