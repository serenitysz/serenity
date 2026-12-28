package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestNumberValue(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]float64{
		"0": 0, "1": 1, "00": 0, "0x1": 1, "0b1": 1, "0o17": 15, "017": 15, "1_000": 1000, "0x_ff": 255,
		"18446744073709551616": 18446744073709551616,
	} {
		if got, ok := NumberValue(&ast.BasicLit{Kind: token.INT, Value: text}); !ok || got != want {
			t.Errorf("%s: got %v, %v; want %v", text, got, ok, want)
		}
	}

	for text, want := range map[string]float64{"0.0": 0, "1.": 1, ".5": 0.5, "1e0": 1, "0x1p-2": 0.25, "1_0.2_5": 10.25} {
		if got, ok := NumberValue(&ast.BasicLit{Kind: token.FLOAT, Value: text}); !ok || got != want {
			t.Errorf("%s: got %v, %v; want %v", text, got, ok, want)
		}
	}

	if _, ok := NumberValue(&ast.BasicLit{Kind: token.STRING, Value: `"1"`}); ok {
		t.Error("a string has no number value")
	}
}

func TestStringValue(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]string{
		`"a"`: "a", "`a\\n`": `a\n`, `"a\n"`: "a\n", `""`: "", `"a" + ("b" + "c") + "d"`: "abcd", `("%")`: "%",
	} {
		if got, ok := StringValue(parsed(t, code)); !ok || got != want {
			t.Errorf("%s: got %q, %v; want %q", code, got, ok, want)
		}
	}

	for _, code := range []string{`'a'`, `1`, `a`, `"a" + b`, `a + "b"`, `f("a")`, `"a" == "b"`, `string("a")`, `[]byte("a")`} {
		if got, ok := StringValue(parsed(t, code)); ok {
			t.Errorf("%s: got %q", code, got)
		}
	}
}

func parsed(t *testing.T, code string) ast.Expr {
	t.Helper()

	expr, err := parser.ParseExpr(code)
	if err != nil {
		t.Fatal(err)
	}

	return expr
}
