package correctness

import (
	"go/ast"
	"go/token"
	"strconv"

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
	if _, isLiteral := boolLiteralValue(expr.X); isLiteral {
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

	safe, canFix := boolLiteralFix(runner, expr)

	if canFix && rules.ReplaceNode(runner.Parent, expr, simplifyBoolLiteral(runner, expr)) {
		runner.Modified = true

		if safe {
			runner.ReportFixed(expr.Pos(), issue)
		} else {
			runner.ReportFixedUnsafe(expr.Pos(), issue)
		}

		return
	}

	if safe {
		runner.ReportFixable(expr.Pos(), issue)
	} else {
		runner.ReportUnsafeFixable(expr.Pos(), issue)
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

// boolLiteralFix reports whether the fix of expr is safe, and whether this run applies it.
//
// Without type information only some operands are known to be bool. x == false on an
// interface value compiles, but !x does not, so those rewrites need --unsafe.
func boolLiteralFix(runner *rules.Runner, expr *ast.BinaryExpr) (safe, canFix bool) {
	operand := expr.X
	if _, isLiteral := boolLiteralValue(expr.X); isLiteral {
		operand = expr.Y
	}

	if isBool(runner.Stack, operand) {
		return true, runner.CanFix(rules.BoolLiteralExpressionsID, expr.Pos())
	}

	return false, runner.CanFixUnsafe(rules.BoolLiteralExpressionsID, expr.Pos())
}

// simplifyBoolLiteral returns what replaces expr, a comparison with a literal.
//
// In a chain such as ok == true == true the operand is itself one. It is simplified here too:
// the walk still visits it, and reports it, but under expr, which is no longer in the file.
func simplifyBoolLiteral(runner *rules.Runner, expr *ast.BinaryExpr) ast.Expr {
	operand := expr.X

	literal, ok := boolLiteralValue(expr.Y)
	if !ok {
		operand = expr.Y
		literal, _ = boolLiteralValue(expr.X)
	}

	if inner, ok := operand.(*ast.BinaryExpr); ok && comparesBoolLiteral(inner) {
		if _, canFix := boolLiteralFix(runner, inner); canFix {
			operand = simplifyBoolLiteral(runner, inner)
		}
	}

	keep := literal == (expr.Op == token.EQL)

	if value, ok := boolLiteralValue(operand); ok {
		return &ast.Ident{NamePos: expr.Pos(), Name: strconv.FormatBool(value == keep)}
	}

	if keep {
		return operand
	}

	if not, ok := operand.(*ast.UnaryExpr); ok && not.Op == token.NOT {
		return not.X
	}

	return &ast.UnaryExpr{OpPos: operand.Pos(), Op: token.NOT, X: operand}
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
