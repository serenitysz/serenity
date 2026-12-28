package flow

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// Choice is an if that only chooses between true and false.
type Choice struct {
	// To is the variable that gets the value, or nil when the function returns it.
	To ast.Expr
	// Value is what it gives when the condition is true.
	Value bool
	// End is that of the if, or of the return after it that gives the other value.
	End token.Pos
}

// BoolChoice returns the choice of an if, the node being visited, when nothing else is in it. One with a
// comment says more than its condition, and the opposite of a condition with && or || is harder to read than
// the if. The last of several ifs that return looks like the others on purpose.
func BoolChoice(runner *rules.Runner, stmt *ast.IfStmt) (choice Choice, ok bool) {
	if stmt.Init != nil || len(stmt.Body.List) != 1 {
		return Choice{}, false
	}

	to, value, ok := givenBool(stmt.Body.List[0])
	if !ok || !value && IsLogical(stmt.Cond) {
		return Choice{}, false
	}

	other := otherwise(runner, stmt)

	otherTo, otherValue, ok := givenBool(other)
	if !ok || otherValue == value || (to == nil) != (otherTo == nil) || to != nil && !runner.IsSameCode(to, otherTo) {
		return Choice{}, false
	}

	end := max(stmt.End(), other.End())
	code := runner.Text(stmt.Pos(), end+token.Pos(len(runner.RestOfLine(end))))

	return Choice{to, value, end}, !rules.HasComment(rules.WithoutSuppressions(code))
}

// givenBool returns the literal that a statement returns or assigns, and the variable that gets it.
func givenBool(stmt ast.Stmt) (to ast.Expr, value, ok bool) {
	var given ast.Expr

	switch s := stmt.(type) {
	case *ast.ReturnStmt:
		if len(s.Results) == 1 {
			given = s.Results[0]
		}
	case *ast.AssignStmt:
		if s.Tok == token.ASSIGN && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
			to, given = s.Lhs[0], s.Rhs[0]
		}
	}

	value = scope.IsNamed(given, "true")

	return to, value, value || scope.IsNamed(given, "false")
}

// otherwise returns the only statement that runs when the condition of an if is false: that of its else, or
// the return after it.
func otherwise(runner *rules.Runner, stmt *ast.IfStmt) ast.Stmt {
	list := List(runner.Parent)

	i := slices.Index(list, ast.Stmt(stmt))
	if i < 0 {
		return nil // an else has it
	}

	if other, ok := stmt.Else.(*ast.BlockStmt); ok && len(other.List) == 1 {
		return other.List[0]
	}

	if stmt.Else != nil || i+1 == len(list) || i > 0 && returnsInIf(list[i-1]) {
		return nil
	}

	if next, ok := list[i+1].(*ast.ReturnStmt); ok {
		return next
	}

	return nil
}

// returnsInIf reports whether a statement is an if with a return.
func returnsInIf(stmt ast.Stmt) (returns bool) {
	if _, ok := stmt.(*ast.IfStmt); !ok {
		return false
	}

	ast.Inspect(stmt, func(n ast.Node) bool {
		_, isReturn := n.(*ast.ReturnStmt)
		_, isLit := n.(*ast.FuncLit)
		returns = returns || isReturn

		return !returns && !isLit
	})

	return returns
}
