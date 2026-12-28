package concurrency

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseWaitgroupGo reports a wg.Add for goroutines that call wg.Done when they end, which wg.Go does by itself. It
// says nothing of a function with arguments: go reads them right away, and the function would read them later.
func UseWaitgroupGo(runner *rules.Runner, node ast.Node) {
	add := node.(*ast.CallExpr)

	sel, ok := add.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Add" || len(add.Args) != 1 {
		return
	}

	stmt, ok := runner.Parent.(*ast.ExprStmt)
	if !ok {
		return
	}

	list := flow.List(runner.Ancestor(rules.Grandparent))

	next := slices.Index(list, ast.Stmt(stmt)) + 1
	if next >= len(list) {
		return
	}

	goroutines := counted(runner, add.Args[0], list[next:])
	if goroutines == nil {
		return
	}

	fix := runner.Remove(stmt, list[next].Pos())

	for _, stmt := range goroutines {
		edit, ok := toGo(runner, stmt, sel.X)
		if !ok {
			return
		}

		fix = fix.Then(edit)
	}

	if runner.HasGo(goMinor) && isWaitGroup(runner, sel.X) {
		runner.ReportFixable(add.Pos(), rules.Issue{ArgStr1: string(runner.Text(sel.X.Pos(), sel.X.End()))}, fix)
	}
}

// counted returns the statements that wg.Add(count) is for: the only one in a loop that runs so often, or as many as
// a number says.
func counted(runner *rules.Runner, count ast.Expr, after []ast.Stmt) []ast.Stmt {
	number, _ := count.(*ast.BasicLit)

	switch loop := after[0].(type) {
	case *ast.RangeStmt:
		if len(loop.Body.List) == 1 && (runner.IsSameCode(count, loop.X) || isLengthOf(runner, count, loop.X)) {
			return loop.Body.List
		}
	case *ast.ForStmt:
		if len(loop.Body.List) == 1 && runsFor(runner, loop, count) {
			return loop.Body.List
		}
	default:
		if number == nil {
			break
		}

		if n, _ := strconv.Atoi(number.Value); n > 0 && n <= len(after) {
			return after[:n]
		}
	}

	return nil
}

// isLengthOf reports whether an expression is len(list).
func isLengthOf(runner *rules.Runner, expr, list ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	return ok && len(call.Args) == 1 && scope.IsNamed(call.Fun, "len") && runner.IsSameCode(call.Args[0], list)
}

// runsFor reports whether a loop has the form for i := 0; i < count; i++.
func runsFor(runner *rules.Runner, loop *ast.ForStmt, count ast.Expr) bool {
	start, ok := loop.Init.(*ast.AssignStmt)
	if !ok || len(start.Rhs) != 1 {
		return false
	}

	zero, isNumber := start.Rhs[0].(*ast.BasicLit)
	cond, isCompared := loop.Cond.(*ast.BinaryExpr)
	post, isStep := loop.Post.(*ast.IncDecStmt)

	return isNumber && zero.Value == "0" && isCompared && cond.Op == token.LSS && runner.IsSameCode(cond.Y, count) &&
		isStep && post.Tok == token.INC
}

// toGo returns the edits that make a go statement a call of x.Go. It is false when the statement does not start a
// function without arguments and results that calls x.Done once, when it ends.
func toGo(runner *rules.Runner, stmt ast.Stmt, x ast.Expr) (*rules.Edit, bool) {
	start, ok := stmt.(*ast.GoStmt)
	if !ok || len(start.Call.Args) > 0 {
		return nil, false
	}

	lit, ok := start.Call.Fun.(*ast.FuncLit)
	if !ok || lit.Type.Results.NumFields() > 0 || len(lit.Body.List) <= 1 {
		return nil, false
	}

	var (
		body        = lit.Body.List
		beforeLast  = body[:len(body)-1]
		first, _    = body[0].(*ast.DeferStmt)
		last, _     = body[len(beforeLast)].(*ast.ExprStmt)
		isDeferred  = first != nil && isMethodOf(runner, first.Call, x, "Done")
		calls       = 0
		isDifferent = false
	)

	if !isDeferred && (last == nil || !isMethodOf(runner, last.X, x, "Done")) {
		return nil, false
	}

	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt, *ast.DeferStmt:
			// The last statement does not run after a return, and runs before a deferred function.
			isDifferent = isDifferent || !isDeferred
		case *ast.CallExpr:
			isDifferent = isDifferent || flow.Panics(runner, n) // which a function given to x.Go must not do

			if isMethodOf(runner, n, x, "Done") {
				calls++
			}
		}

		return true
	})

	if isDifferent || calls != 1 {
		return nil, false
	}

	call := runner.Replace(start.Pos(), lit.Pos(), string(runner.Text(x.Pos(), x.End()))+".Go(")

	done := runner.Replace(beforeLast[len(beforeLast)-1].End(), body[len(beforeLast)].End(), "")
	if isDeferred {
		done = runner.Remove(first, body[1].Pos())
	}

	return call.Then(done).Then(runner.Replace(lit.End(), start.End(), ")")), true
}
