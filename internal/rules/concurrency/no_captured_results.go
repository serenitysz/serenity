package concurrency

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoCapturedResults reports a goroutine that shares a named result with the function that starts it, when that
// can return before the goroutine ends. A return writes to the results, and the caller reads them.
func NoCapturedResults(runner *rules.Runner, node ast.Node) {
	n := node.(*ast.GoStmt)

	lit, ok := n.Call.Fun.(*ast.FuncLit)
	if !ok {
		return
	}

	isNamed := func(field *ast.Field) bool { return len(field.Names) > 0 }

	for i, fn := range runner.Stack {
		typ, body := function(fn)
		if typ == nil || typ.Results == nil || !slices.ContainsFunc(typ.Results.List, isNamed) || waits(body, n.End()) {
			continue
		}

		index := 0

		for _, field := range typ.Results.List {
			for _, name := range field.Names {
				stack := append(slices.Clip(runner.Stack), n.Call, lit)

				for id := range scope.Uses(stack, lit.Body, name.Name, i) {
					if writes(lit.Body, name.Name, index, token.NoPos) || writes(body, name.Name, index, n.End()) {
						runner.Report(id.Pos(), rules.Issue{ArgStr1: id.Name})
					}

					break // one is enough
				}

				index++
			}
		}
	}
}

// function returns the type and the body of a function, or nil for another node.
func function(node ast.Node) (*ast.FuncType, *ast.BlockStmt) {
	switch n := node.(type) {
	case *ast.FuncDecl:
		return n.Type, n.Body
	case *ast.FuncLit:
		return n.Type, n.Body
	}

	return nil, nil
}

// waits reports whether a function waits for something after a position: it receives from a channel, or calls
// a method Wait. A select with more than one case can go on without the goroutine.
func waits(body *ast.BlockStmt, after token.Pos) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectStmt:
			if len(n.Body.List) == 1 {
				break
			}

			for _, clause := range n.Body.List {
				for _, stmt := range clause.(*ast.CommClause).Body {
					ast.Inspect(stmt, func(n ast.Node) bool { found = found || isWait(n, after); return !found })
				}
			}

			return false
		}

		found = found || isWait(n, after)

		return !found
	})

	return found
}

// isWait reports whether a node waits for a goroutine that starts before a position.
func isWait(node ast.Node, after token.Pos) bool {
	switch n := node.(type) {
	case *ast.DeferStmt:
		return isWait(n.Call, token.NoPos)
	case *ast.UnaryExpr:
		return n.Op == token.ARROW && n.Pos() > after
	case *ast.CallExpr:
		sel, ok := n.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Wait" && n.Pos() > after
	}

	return false
}

// writes reports whether a node has a statement after a position that gives a result of a function, by its name
// and its place, a new value.
func writes(node ast.Node, name string, index int, after token.Pos) (found bool) {
	isResult := func(x ast.Expr) bool { return scope.IsNamed(x, name) }

	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			found = found || n.Pos() > after && n.Tok != token.DEFINE && slices.ContainsFunc(n.Lhs, isResult)
		case *ast.IncDecStmt:
			found = found || n.Pos() > after && isResult(n.X)
		case *ast.ReturnStmt:
			found = found || after.IsValid() && n.Pos() > after && len(n.Results) > 0 &&
				!isResult(n.Results[min(index, len(n.Results)-1)])
		}

		return !found
	})

	return found
}
