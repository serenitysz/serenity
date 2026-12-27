package linter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDeclaresWithValue(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		"x := 1":                      false,
		"variable = 1":                false,
		"myvar x = 1":                 false,
		"var x int":                   false,
		"var x int\ny = 1":            false,
		"var x = f(y)":                false,
		"var x int; var y = 1":        true,
		"var x = 1":                   true,
		"var x = 'a'":                 true,
		"var x = `a`":                 true,
		"var x string = \"a\"":        true,
		"var x =\n\t1":                true,
		"var x = /* a */\n\t1":        true,
		"var\n\tx = 1":                true,
		"var x, y = f,\n\t1":          true,
		"var x,\n\ty = 1, 2":          true,
		"var x int /* a\n*/ = 1":      true,
		"var x time.\n\tMonth = 1":    true,
		"var (\n\tx = 1\n)":           true,
		"var x int\nvar y = \"text\"": true,
	} {
		if got := declaresWithValue([]byte(src)); got != want {
			t.Errorf("declaresWithValue(%q) = %v, want %v", src, got, want)
		}
	}
}

// Skipping the functions that cannot matter must find what walking all of them does.
func TestConstCandidatesDoNotDependOnWhatIsSkipped(t *testing.T) {
	t.Parallel()

	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skipf("no go command: %v", err)
	}

	root := filepath.Join(strings.TrimSpace(string(goroot)), "src")
	dirs := []string{"bufio", "bytes", "flag", "fmt", "go/parser", "net/http", "net/url", "os", "reflect", "sort", "time"}

	for _, dir := range dirs {
		paths, err := fs.Glob(os.DirFS(root), dir+"/*.go")
		if err != nil || len(paths) == 0 {
			t.Skipf("no source of %s: %v", dir, err)
		}

		var files []*ast.File

		skipping, walking := constWalker{}, constWalker{}
		srcs := make([][]byte, len(paths))

		for i, path := range paths {
			if srcs[i], err = os.ReadFile(filepath.Join(root, path)); err != nil {
				t.Fatal(err)
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, srcs[i], parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}

			files = append(files, file)
			skipping.collectPackageCandidates(file)
			walking.collectPackageCandidates(file)
		}

		for i, file := range files {
			skipping.walkFile(file, srcs[i])
			// Every declaration matters in a text that has a var with a value everywhere.
			walking.walkFile(file, []byte(strings.Repeat("var x=1\n", len(srcs[i])/len("var x=1\n")+1)))
		}

		same := func(a, b constCand) bool { return a.ident == b.ident && a.uses == b.uses }
		if !slices.EqualFunc(skipping.cands, walking.cands, same) || !maps.Equal(skipping.pkgUses, walking.pkgUses) {
			t.Errorf("%s: %d candidates, want %d, or their uses differ", dir, len(skipping.cands), len(walking.cands))
		}
	}
}
