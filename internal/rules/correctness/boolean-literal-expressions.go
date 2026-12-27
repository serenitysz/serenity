package correctness

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

type BooleanLiteralExpressionsRule struct {
	Severity rules.Severity
}

func (r *BooleanLiteralExpressionsRule) Name() string {
	return "boolean-literal-expressions"
}

func (r *BooleanLiteralExpressionsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.BinaryExpr)(nil)}
}

func (r *BooleanLiteralExpressionsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	expr := node.(*ast.BinaryExpr)

	if !comparesBoolLiteral(expr) {
		return
	}

	operand := expr.X
	if _, isLiteral := boolLiteralValue(expr.Y); !isLiteral {
		operand = expr.Y
	}

	if mayBeInterface(runner, operand) {
		return
	}

	issue := rules.Issue{
		ArgStr1:  rules.CurrentFunctionName(runner),
		ID:       rules.BoolLiteralExpressionsID,
		Severity: r.Severity,
	}

	// Without type information only some operands are known to be bool. x == false on an
	// interface value compiles, but !x does not, so those rewrites need --unsafe.
	if isBool(runner.Stack, operand) {
		runner.ReportFixable(expr.Pos(), issue, simplifyBoolLiteral(runner, expr, operand))
	} else {
		runner.ReportUnsafeFixable(expr.Pos(), issue, simplifyBoolLiteral(runner, expr, operand))
	}
}

// comparesBoolLiteral reports whether expr is a comparison with true or false.
func comparesBoolLiteral(expr *ast.BinaryExpr) bool {
	if expr.Op != token.EQL && expr.Op != token.NEQ {
		return false
	}

	_, left := boolLiteralValue(expr.X)
	_, right := boolLiteralValue(expr.Y)

	return left || right
}

// simplifyBoolLiteral returns the fix of expr, which compares operand with a literal.
func simplifyBoolLiteral(runner *rules.Runner, expr *ast.BinaryExpr, operand ast.Expr) *rules.Edit {
	literal, _ := boolLiteralValue(expr.X)
	if operand == expr.X {
		literal, _ = boolLiteralValue(expr.Y)
	}

	keep := literal == (expr.Op == token.EQL)

	if value, ok := boolLiteralValue(operand); ok {
		return runner.Replace(expr.Pos(), expr.End(), strconv.FormatBool(value == keep))
	}

	if keep {
		return replaceAround(runner, expr, operand, "")
	}

	switch operand := operand.(type) {
	case *ast.UnaryExpr:
		if operand.Op == token.NOT {
			return replaceAround(runner, expr, operand.X, "")
		}
	case *ast.BinaryExpr:
		fix := replaceAround(runner, expr, operand, "!(")

		// In a chain such as ok == true == false the operand has a fix of its own, after which
		// this one needs no parentheses. In a single edit it touches that one, and waits for it.
		if fix != nil && comparesBoolLiteral(operand) {
			return &rules.Edit{
				Text:  "!(" + string(runner.Text(operand.Pos(), operand.End())) + ")",
				Start: runner.Offset(expr.Pos()), End: runner.Offset(expr.End()),
			}
		}

		return fix
	}

	return replaceAround(runner, expr, operand, "!")
}

// replaceAround returns the fix that leaves of expr only operand, after before, whose parenthesis
// it closes.
func replaceAround(runner *rules.Runner, expr, operand ast.Expr, before string) *rules.Edit {
	after := ""
	if strings.HasSuffix(before, "(") {
		after = ")"
	}

	head := runner.Replace(expr.Pos(), operand.Pos(), before)
	tail := runner.Replace(operand.End(), expr.End(), after)

	switch {
	case operand.Pos() == expr.Pos() && before == "":
		return tail
	case operand.End() == expr.End() && after == "":
		return head
	}

	return head.Then(tail)
}

func boolLiteralValue(expr ast.Expr) (value, ok bool) {
	ident, isIdent := expr.(*ast.Ident)
	if !isIdent {
		return false, false
	}

	switch ident.Name {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}
