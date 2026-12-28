package bestpractices

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoFlagParams reports a bool parameter that chooses between two bodies of a function: all it has is an if on
// the parameter, and each of its ways does more than one thing. Where the ways share code, or one of them is
// only a value, a guard or nothing, the parameter is no more than an option. That of a setter is the value.
func NoFlagParams(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)
	if fn.Body == nil || strings.HasPrefix(fn.Name.Name, "Set") || strings.HasPrefix(fn.Name.Name, "set") {
		return
	}

	list := fn.Body.List
	if len(list) > 0 && isPreparation(list[0]) {
		list = list[1:]
	}

	if len(list) == 0 {
		return
	}

	stmt, ok := list[0].(*ast.IfStmt)
	if !ok || stmt.Init != nil {
		return
	}

	flag := asked(stmt.Cond)
	if flag == nil {
		return
	}

	param := boolParam(fn.Type.Params, flag.Name)
	if param == nil {
		return
	}

	other := list[1:]

	switch {
	case stmt.Else == nil && flow.OfList(runner, stmt.Body.List) == flow.None, stmt.Else != nil && len(other) > 0:
		return // both ways get to the code after the if, or there is only one
	case stmt.Else != nil:
		other = []ast.Stmt{stmt.Else}

		if block, ok := stmt.Else.(*ast.BlockStmt); ok {
			other = block.List
		}
	}

	if isBody(stmt.Body.List) && isBody(other) {
		runner.Report(param.Pos(), rules.Issue{ArgStr1: rules.PackContext2(param.Name, fn.Name.Name)})
	}
}

// isPreparation reports whether a statement is one that two functions can both start with, such as t.Helper().
func isPreparation(stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		return s.Tok == token.DEFINE
	case *ast.DeclStmt, *ast.DeferStmt, *ast.ExprStmt:
		return true
	}

	return false
}

// asked returns the variable of a condition that is only that, or the opposite of it, and nil for another one.
func asked(cond ast.Expr) *ast.Ident {
	for {
		switch x := cond.(type) {
		case *ast.Ident:
			return x
		case *ast.ParenExpr:
			cond = x.X
		case *ast.UnaryExpr:
			cond = x.X // which is a bool, since x is one
		default:
			return nil
		}
	}
}

// boolParam returns the parameter with a name when its type is bool, or nil.
func boolParam(params *ast.FieldList, name string) *ast.Ident {
	for _, field := range params.List {
		for _, id := range field.Names {
			if id.Name == name && scope.IsNamed(field.Type, "bool") {
				return id
			}
		}
	}

	return nil
}

// isBody reports whether statements do more than one thing, besides what they return. A loop and a switch do.
func isBody(list []ast.Stmt) bool {
	const enough = 2

	work := 0

	for _, stmt := range list {
		ast.Inspect(stmt, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt, *ast.RangeStmt, *ast.SelectStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
				work += enough
			case *ast.AssignStmt, *ast.DeclStmt, *ast.DeferStmt, *ast.ExprStmt, *ast.GoStmt, *ast.IncDecStmt, *ast.SendStmt:
				work++
			}

			return true
		})
	}

	return work >= enough
}
