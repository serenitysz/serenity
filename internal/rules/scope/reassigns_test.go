package scope_test

import (
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"github.com/serenitysz/serenity/internal/rules/scope"
)

// blocks has a := in each kind of block, with names that it has already and others that only one around it has.
const blocks = `package p

func (r T) f(a int, b func(int)) (c, d int) {
	a, x := 1, 2
	r, c, y := T{}, 3, 4
	x, z := 5, 6
	{
		a, x, q := 1, 2, 3
		a, w := 1, 2
	}
	if a, i := 1, 2; a > i {
		a, j := 1, 2
		i, j2 := 1, 2
	} else if a, k := 1, 2; k > a {
		k, l := 1, 2
	}
	for i, j := 0, 1; i < j; i++ {
		i, k := 1, 2
		i, l := 1, 2
	}
	for i, v := range []int{1} {
		i, k := 1, 2
		v, l := 1, 2
		k, l2 := 1, 2
	}
	switch a, i := 1, 2; a {
	case i:
		a, k := 1, 2
		a, l := 1, 2
	default:
		a, l := 1, 2
	}
	switch v := any(a).(type) {
	case int:
		v, k := 1, 2
		k, l := 1, 2
	case string, bool:
		{
			v, k := 1, 2
		}
	}
	switch a, i := 1, any(2); a := i.(type) {
	case int:
		a, i, k := 1, 2, 3
	}
	select {
	case v, ok := <-make(chan int):
		v, k := 1, 2
		ok, l := true, 2
		k, l2 := 1, 2
	case a := <-make(chan int):
		a, k := 1, 2
	default:
		a, k := 1, 2
	}
	func(a int) (e int) {
		a, k := 1, 2
		e, l := 1, 2
		c, m := 1, 2
		return
	}(1)
again:
	a, m := 1, 2
more:
	for {
		a, k := 1, 2
	other:
	last:
		a, n := 1, 2
		break again
		break more
		goto other
		goto last
	}
	var o, p = 1, 2
	const u = 1
	o, p, s := 1, 2, 3
	return
}

type T struct{}

var g = func(a int) {
	a, b := 1, 2
	b, c := 1, 2
}
`

// The type checker of Go knows which names a := declares, also in a file with errors. Reassigns has to say the
// same.
func TestReassignsAsGoDoes(t *testing.T) {
	declared, reassigned := compareReassigns(t, "blocks.go", []byte(blocks))
	if declared < 60 || reassigned < 20 {
		t.Errorf("only %d names declared and %d with another value", declared, reassigned)
	}

	src := filepath.Join(build.Default.GOROOT, "src")
	declared, reassigned = 0, 0

	for _, pattern := range []string{
		"cmd/go/internal/*/*.go", "go/parser/testdata/resolution/*", "go/types/*.go", "internal/types/testdata/check/stmt*.go",
		"net/http/*.go", "os/*.go", "reflect/*.go",
	} {
		paths, _ := filepath.Glob(filepath.Join(src, filepath.FromSlash(pattern)))

		for _, path := range paths {
			if text, err := os.ReadFile(path); err == nil {
				d, r := compareReassigns(t, path, text)
				declared += d
				reassigned += r
			}
		}
	}

	if declared < 10_000 || reassigned < 500 {
		t.Skipf("only %d names declared and %d with another value", declared, reassigned)
	}
}

// compareReassigns looks at each name that a := or a range has on its left side, and returns how many of them it
// declares and how many get another value.
func compareReassigns(t *testing.T, path string, text []byte) (declared, reassigned int) {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, text, parser.SkipObjectResolution)
	if err != nil {
		return 0, 0
	}

	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	config := types.Config{Importer: importer(noImport), Error: func(error) {}}
	_, _ = config.Check("p", fset, []*ast.File{file}, info)

	var stack []ast.Node

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}

		stack = append(stack, n)

		for _, id := range named(n) {
			declares := info.Defs[id] != nil
			if !declares && info.Uses[id] == nil {
				continue // the type checker says nothing of it
			}

			if declares {
				declared++
			} else {
				reassigned++
			}

			if got := scope.Reassigns(stack, id); got == declares {
				t.Errorf("%s: %s: got %t, want %t", fset.Position(id.Pos()), id.Name, got, !declares)
			}
		}

		return true
	})

	return declared, reassigned
}

// named returns the names on the left side of a := or of a range.
func named(n ast.Node) (names []*ast.Ident) {
	var list []ast.Expr

	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.DEFINE {
			list = n.Lhs
		}
	case *ast.RangeStmt:
		if n.Tok == token.DEFINE {
			list = []ast.Expr{n.Key, n.Value}
		}
	}

	for _, expr := range list {
		if id, ok := expr.(*ast.Ident); ok && id.Name != "_" {
			names = append(names, id)
		}
	}

	return names
}

type importer func(path string) (*types.Package, error)

func (i importer) Import(path string) (*types.Package, error) { return i(path) }

func noImport(string) (*types.Package, error) { return nil, errors.New("not needed") }
