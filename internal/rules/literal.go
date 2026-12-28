package rules

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// NumberValue returns the value of an integer or floating-point literal: 1 for 1, 0x1 and 1.0.
func NumberValue(lit *ast.BasicLit) (float64, bool) {
	if lit.Kind != token.INT && lit.Kind != token.FLOAT {
		return 0, false
	}

	text := strings.ReplaceAll(lit.Value, "_", "")

	if lit.Kind == token.INT {
		if n, err := strconv.ParseUint(text, 0, 64); err == nil {
			return float64(n), true
		}
	}

	value, err := strconv.ParseFloat(text, 64)

	return value, err == nil
}

// StringValue returns the value of a string that is written out: a literal, or some of them with + between.
func StringValue(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			value, err := strconv.Unquote(e.Value)
			return value, err == nil
		}
	case *ast.ParenExpr:
		return StringValue(e.X)
	case *ast.BinaryExpr:
		x, ok := StringValue(e.X)
		if !ok || e.Op != token.ADD {
			return "", false
		}

		y, ok := StringValue(e.Y)

		return x + y, ok
	}

	return "", false
}
