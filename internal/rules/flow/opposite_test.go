package flow_test

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

const oppositeParams = "a, b bool, n, m int, s string, x, y float64, other any, p struct{ ok bool; n uint }, f func(int) bool"

// oppositeOf returns what flow says of a condition in a function with the parameters above.
func oppositeOf(t *testing.T, cond string) (parsed ast.Expr, code string, exact bool) {
	t.Helper()

	src := fmt.Sprintf("package p\n\nfunc g(%s) {\n\tif %s {\n\t}\n}\n", oppositeParams, cond)
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s: %v", cond, err)
	}

	fn := file.Decls[0].(*ast.FuncDecl)
	stmt := fn.Body.List[0].(*ast.IfStmt)
	runner := &rules.Runner{File: file, Src: []byte(src), Fset: fset, Stack: []ast.Node{file, fn, fn.Body, stmt}}
	code, exact = flow.Opposite(runner, stmt.Cond)

	return stmt.Cond, code, exact
}

func TestOpposite(t *testing.T) {
	t.Parallel()

	for cond, want := range map[string]struct {
		code  string
		exact bool
	}{
		"a":                  {"!a", true},
		"!a":                 {"a", true},
		"!!a":                {"!a", true},
		"(a)":                {"!a", true},
		"!(a)":               {"a", true},
		"f(n)":               {"!f(n)", true},
		"!f(n)":              {"f(n)", true},
		"p.ok":               {"!p.ok", true},
		"other.(bool)":       {"!other.(bool)", true},
		"a == b":             {"a != b", true},
		"other != nil":       {"other == nil", true},
		"a == b == a":        {"a == b != a", true},
		"!(n == 2)":          {"n == 2", true},
		"(n == 2)":           {"n != 2", true},
		"n==2":               {"n!=2", true},
		"n < m":              {"n >= m", true},
		"n <= 2":             {"n > 2", true},
		"n > 0":              {"n <= 0", true},
		"2 >= n":             {"2 < n", true},
		"s < \"b\"":          {"s >= \"b\"", true},
		"len(s) > 0":         {"len(s) == 0", true},
		"0 < cap(s)":         {"0 >= cap(s)", true},
		"len(s) > 1":         {"len(s) <= 1", true},
		"len(s) >= m":        {"len(s) < m", true},
		"x < y":              {"x >= y", false},
		"x > 0":              {"x <= 0", false},
		"x == y":             {"x != y", true},
		"p.n < 3":            {"p.n >= 3", true},
		"f(n) && x >= 1":     {"!f(n) || x < 1", false},
		"a && b":             {"!a || !b", true},
		"a || !b || n > 2":   {"!a && b && n <= 2", true},
		"a && (b && n == 1)": {"!a || !b || n != 1", true},
		"!(a && b)":          {"a && b", true},
		"!(a || b && a)":     {"a || b && a", true},
		"a &&\n\t\tb":        {"!a ||\n\t\t!b", true},
		// Those that would need both operators.
		"a && b || n > 1":        {"", false},
		"a && (b || n > 1)":      {"", false},
		"a && !(b || n > 1)":     {"", false},
		"a && !(b && n > 1)":     {"", false},
		"(a && (b || a)) && b":   {"", false},
		"a || (b || (a && b))":   {"", false},
		"n+1 > m || (a && b)":    {"", false},
		"a && (b == (a || b))":   {"!a || b != (a || b)", true},
		"!(a && b) && !(a || b)": {"", false},
	} {
		if _, code, exact := oppositeOf(t, cond); code != want.code || exact != want.exact {
			t.Errorf("%s: got %q, %t, want %q, %t", cond, code, exact, want.code, want.exact)
		}
	}
}

// Whatever the values are, a condition and its opposite must differ.
func TestOpposite_IsFalseWhenTheConditionIsTrue(t *testing.T) {
	t.Parallel()

	const conditions = 3000

	r, turned := rand.New(rand.NewPCG(1, 2)), 0

	for range conditions {
		cond := randomCondition(r, 3)

		parsed, code, exact := oppositeOf(t, cond)
		if code == "" {
			continue
		}

		if turned++; !exact {
			t.Errorf("%s: the opposite is not exact, but no number can be NaN", cond)
		}

		opposite, err := parser.ParseExpr(code)
		if err != nil {
			t.Fatalf("%s: got %q: %v", cond, code, err)
		}

		for bits := range 1 << 5 {
			values := map[string]constant.Value{
				"a": constant.MakeBool(bits&1 > 0), "b": constant.MakeBool(bits&2 > 0),
				"n": constant.MakeInt64(int64(bits >> 2 & 1)), "m": constant.MakeInt64(int64(bits >> 3 & 1)),
				"s": constant.MakeInt64(int64(bits >> 4)),
			}

			if value(parsed, values) == value(opposite, values) {
				t.Fatalf("%s and %s are the same with %v", cond, code, values)
			}
		}
	}

	if turned < conditions/4 {
		t.Errorf("only %d of %d conditions have an opposite", turned, conditions)
	}
}

func randomCondition(r *rand.Rand, depth int) string {
	numbers := []string{"n", "m", "0", "1", "len(s)"}
	simple := []string{"a", "b", "n == m", "a != b"}

	if depth--; depth < 0 || r.IntN(4) == 0 {
		if r.IntN(2) == 0 {
			return simple[r.IntN(len(simple))]
		}

		operators := []string{" < ", " <= ", " > ", " >= ", " == ", " != "}

		return numbers[r.IntN(2)] + operators[r.IntN(len(operators))] + numbers[r.IntN(len(numbers))]
	}

	switch x := randomCondition(r, depth); r.IntN(6) {
	case 0:
		return "!(" + x + ")"
	case 1:
		return "(" + x + ")"
	case 2, 3:
		return x + " && " + randomCondition(r, depth)
	default:
		return x + " || " + randomCondition(r, depth)
	}
}

// value works out an expression. A call is one of len, and the value of a text is its length.
func value(expr ast.Expr, values map[string]constant.Value) bool {
	var of func(ast.Expr) constant.Value

	of = func(expr ast.Expr) constant.Value {
		switch e := expr.(type) {
		case *ast.ParenExpr:
			return of(e.X)
		case *ast.CallExpr:
			return of(e.Args[0])
		case *ast.BasicLit:
			return constant.MakeFromLiteral(e.Value, e.Kind, 0)
		case *ast.UnaryExpr:
			return constant.UnaryOp(e.Op, of(e.X), 0)
		case *ast.BinaryExpr:
			if e.Op == token.LAND || e.Op == token.LOR {
				return constant.BinaryOp(of(e.X), e.Op, of(e.Y))
			}

			return constant.MakeBool(constant.Compare(of(e.X), e.Op, of(e.Y)))
		}

		return values[expr.(*ast.Ident).Name]
	}

	return constant.BoolVal(of(expr))
}
