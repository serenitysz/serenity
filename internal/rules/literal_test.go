package rules

import (
	"go/ast"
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
