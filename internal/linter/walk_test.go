package linter

import (
	"bytes"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// recordingRules returns rules that record every visit to a node some rule can run on.
func recordingRules() (*visitRecorder, *ActiveRules) {
	recorder, active := &visitRecorder{}, &ActiveRules{}

	slots := reflect.ValueOf(active).Elem()
	for i := range slots.NumField() {
		if slots.Type().Field(i).Type == reflect.TypeFor[[]rules.Rule]() {
			slots.Field(i).Set(reflect.ValueOf([]rules.Rule{recorder}))
		}
	}

	return recorder, active
}

// inspectVisits is what runFile must do, written with ast.Inspect and no shortcut.
func inspectVisits(file *ast.File) []ruleVisit {
	var visits []ruleVisit
	var stack []ast.Node

	slots := reflect.TypeFor[ActiveRules]()

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}

		stack = append(stack, n)

		if _, ok := slots.FieldByName(reflect.TypeOf(n).Elem().Name()); !ok {
			return true
		}

		v := ruleVisit{node: n, stack: slices.Clone(stack)}
		if len(stack) > 1 {
			v.parent = stack[len(stack)-2]
		}

		for _, above := range stack {
			switch a := above.(type) {
			case *ast.FuncDecl:
				v.fn, v.loopDepth = functionContextForDecl(a), 0
			case *ast.FuncLit:
				v.fn, v.loopDepth = functionContextForLit(a), 0
			case *ast.ForStmt, *ast.RangeStmt:
				v.loopDepth++
			case *ast.GenDecl:
				if a.Tok == token.CONST {
					v.constDepth++
				}
			}
		}

		visits = append(visits, v)

		return true
	})

	return visits
}

// TestWalkMatchesInspect compares the walk with ast.Inspect: the nodes, their order, their
// ancestors and the state the rules read. The parser's own tests have the rarest syntax.
func TestWalkMatchesInspect(t *testing.T) {
	src := filepath.Join(build.Default.GOROOT, "src")
	files := 0

	for _, dir := range []string{
		"go/parser", "go/parser/testdata/resolution", "go/printer/testdata", "go/types", "internal/types/testdata/fixedbugs",
		"internal/types/testdata/check", "net/http", "reflect", "runtime", "slices",
	} {
		entries, err := os.ReadDir(filepath.Join(src, filepath.FromSlash(dir)))
		if err != nil {
			t.Logf("skipped: %v", err)
			continue
		}

		for _, entry := range entries {
			path := filepath.Join(src, filepath.FromSlash(dir), entry.Name())
			if entry.IsDir() || !strings.HasSuffix(path, ".go") {
				continue
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				continue // the linter does not walk it either
			}

			recorder, active := recordingRules()
			(&Linter{}).runFile(&rules.Runner{File: file}, file, active)

			want := inspectVisits(file)
			if len(recorder.visits) != len(want) {
				t.Fatalf("%s: %d visits, want %d", path, len(recorder.visits), len(want))
			}

			for i, got := range recorder.visits {
				w := want[i]
				if got.node != w.node || got.parent != w.parent || !slices.Equal(got.stack, w.stack) ||
					got.loopDepth != w.loopDepth || got.constDepth != w.constDepth || !reflect.DeepEqual(got.fn, w.fn) {
					t.Fatalf("%s: visit %d is\n%+v, want\n%+v", path, i, got, w)
				}
			}

			files++
		}
	}

	if files < 100 {
		t.Skipf("only %d files of the standard library found", files)
	}
}

// TestSourcesHaveEveryLine compares the lines handed to the output with those of the file.
func TestSourcesHaveEveryLine(t *testing.T) {
	for name, src := range map[string]string{
		"final newline":    "package a\n\nvar x = 1\n",
		"no final newline": "package a\n\nvar x = 1",
		"blank end":        "package a\n\n\n",
		"windows":          "package a\r\n\r\nvar x = `a\r\nb`\r\n",
		"byte order mark":  "\ufeffpackage a\n// é\n",
		"line directive":   "package a\n//line other.go:90\nvar x = 1\n/*\n\n*/\n",
	} {
		t.Run(name, func(t *testing.T) {
			l := New(magicNumbersConfig(false), Options{})

			pkg, issues := l.parseSources([]string{"a.go"}, [][]byte{[]byte(src)}, nil)
			if len(issues) > 0 {
				t.Fatalf("does not parse: %+v", issues)
			}

			want := []int{0}
			for i := range src {
				if src[i] == '\n' && i+1 < len(src) {
					want = append(want, i+1)
				}
			}

			got := pkg.sources().Find("a.go")
			if got == nil || !slices.Equal(got.Lines, want) || !bytes.Equal(got.Data, []byte(src)) {
				t.Fatalf("got %+v, want lines %v", got, want)
			}

			if pkg.sources().Find("b.go") != nil {
				t.Fatal("found a file that is not there")
			}
		})
	}
}
