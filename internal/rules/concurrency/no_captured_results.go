package concurrency

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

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
		if typ == nil || typ.Results == nil || !slices.ContainsFunc(typ.Results.List, isNamed) || waits(runner, i, n.End()) {
			continue
		}

		index := 0

		for _, field := range typ.Results.List {
			for _, name := range field.Names {
				stack := append(slices.Clip(runner.Stack), n.Call, lit)

				for id := range scope.Uses(stack, lit.Body, name.Name, i) {
					if isInGoroutine(lit.Body, id) {
						continue // that one has the issue
					}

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

// isInGoroutine reports whether a name is in a goroutine that body starts.
func isInGoroutine(body *ast.BlockStmt, id *ast.Ident) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		if start, ok := n.(*ast.GoStmt); ok {
			lit, isLit := start.Call.Fun.(*ast.FuncLit)
			found = found || isLit && lit.Body.Pos() < id.Pos() && id.Pos() < lit.Body.End()
		}

		return !found
	})

	return found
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

// waits reports whether the function at a place in the stack waits for something after a position. A select with
// more than one case can go on without the goroutine.
func waits(runner *rules.Runner, at int, after token.Pos) (found bool) {
	_, body := function(runner.Stack[at])
	stack := append(slices.Clip(runner.Stack[:at+1]), body)

	inspect := func(n ast.Node) bool {
		found = found || isWait(runner, stack, n, after)
		return !found
	}

	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectStmt:
			if len(n.Body.List) <= 1 {
				break
			}

			for _, clause := range n.Body.List {
				for _, stmt := range clause.(*ast.CommClause).Body {
					ast.Inspect(stmt, inspect)
				}
			}

			return false
		}

		return inspect(n)
	})

	return found
}

// isWait reports whether a node waits for a goroutine that starts before a position: it receives from a channel,
// goes over all that one gives, calls a function that says that it waits, or never ends.
func isWait(runner *rules.Runner, stack []ast.Node, node ast.Node, after token.Pos) bool {
	switch n := node.(type) {
	case *ast.DeferStmt:
		return isWait(runner, stack, n.Call, token.NoPos)
	case *ast.UnaryExpr:
		return n.Op == token.ARROW && n.Pos() > after
	case *ast.RangeStmt:
		return n.Value == nil && n.Pos() > after && mayBeChannel(runner, stack, n.X)
	case *ast.SelectStmt:
		return len(n.Body.List) == 0 && n.Pos() > after
	case *ast.CallExpr:
		name := rules.ExprName(n.Fun)
		return n.Pos() > after && strings.Contains(strings.ToLower(name[strings.LastIndexByte(name, '.')+1:]), "wait")
	}

	return false
}

// mayBeChannel reports whether an expression can be a channel, as far as the package tells.
func mayBeChannel(runner *rules.Runner, stack []ast.Node, x ast.Expr) bool {
	types := scope.Types{Runner: runner}
	if types.Basic(stack, x) != "" {
		return false
	}

	types = scope.Types{Runner: runner}

	switch types.Underlying(types.Of(stack, x)).(type) {
	case *ast.ArrayType, *ast.FuncType, *ast.MapType:
		return false
	}

	return true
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
