package correctness

import (
	"go/ast"
	"go/parser"
	"testing"
)

// lastNamesDiffer lets the rule skip a signature, so it may never say so of two types that
// typeKey spells alike.
func TestLastNamesDifferNeverHidesEqualTypes(t *testing.T) {
	t.Parallel()

	sources := []string{
		"int", "(int)", "*int", "[]int", "[4]int", "map[string]int", "chan int", "<-chan int", "chan (<-chan int)",
		"error", "pkg.T", "(pkg.T)", "*pkg.T", "T", "G[int]", "(G[int])", "G[int, T]", "pkg.G[T]", "[]G[int]",
		"func()", "func(int) T", "func(a int) T", "func(int, int)", "func(a, b int)", "struct{}", "interface{}",
	}

	fields := make([]*ast.Field, len(sources))
	keys := make([]string, len(sources))

	for i, src := range sources {
		expr, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}

		key, ok := typeKey(expr)
		if !ok {
			t.Fatalf("%s: no key", src)
		}

		fields[i], keys[i] = &ast.Field{Type: expr}, key
	}

	for i := range fields {
		for j := range i {
			if keys[i] == keys[j] && lastNamesDiffer([]*ast.Field{fields[i], fields[j]}) {
				t.Errorf("%s and %s are the same type", sources[i], sources[j])
			}
		}
	}

	if !lastNamesDiffer([]*ast.Field{fields[2], fields[9]}) {
		t.Error("*int and error must take the short way")
	}
}
