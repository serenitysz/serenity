package rules

import (
	"go/ast"
	"go/parser"
	"testing"
)

var packed string // so that the compiler cannot leave the text on the stack

func TestPackContext2(t *testing.T) {
	for _, want := range [][2]string{{"42", "Handle"}, {"42", ""}, {"", "Handle"}, {"", ""}} {
		first, second := SplitContext2(PackContext2(want[0], want[1]))
		if got := [2]string{first, second}; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	number := "0x7fffffff"
	if n := testing.AllocsPerRun(10, func() { packed = PackContext2(number, "") }); n != 0 {
		t.Errorf("%v allocations for a number outside of a function", n)
	}
}

func TestCalleeName(t *testing.T) {
	t.Parallel()

	for call, want := range map[string]string{
		"f()":              "f",
		"fmt.Println()":    "fmt.Println",
		"s.log.Info()":     "s.log.Info",
		"(f)()":            "f",
		"(s.log).Info()":   "s.log.Info",
		"f()()":            "",
		"f().Info()":       ".Info",
		"list[0].Info()":   "list.Info",
		"f[int]()":         "f",
		"pkg.F[int, *T]()": "pkg.F",
		"func() {}()":      "",
		"[]byte(text)":     "",
		"(*T)(p)":          "",
		"x.(T).Close()":    ".Close",
	} {
		expr, err := parser.ParseExpr(call)
		if err != nil {
			t.Fatal(err)
		}

		if got := CalleeName(expr.(*ast.CallExpr).Fun); got != want {
			t.Errorf("CalleeName(%s) = %q, want %q", call, got, want)
		}
	}
}
