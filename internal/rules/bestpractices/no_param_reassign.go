package bestpractices

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// Whether something has read the value of the caller, in the order of the options in the message.
const (
	unreadValue = iota
	readValue
)

// NoParamReassign reports a parameter that loses the value of the caller: before anything reads it, or to one
// that has nothing to do with the function. A default for the parameter does not count, nor does a value that
// may come from it.
func NoParamReassign(runner *rules.Runner, node ast.Node) {
	stmt := node.(*ast.AssignStmt)

	body, ok := runner.Parent.(*ast.BlockStmt)
	if !ok || stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		return
	}

	params := paramsOf(runner.Ancestor(rules.Grandparent))
	if params == nil {
		return
	}

	for i, target := range stmt.Lhs {
		id, ok := target.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}

		typ := typeOfParam(params, id.Name)
		if typ == nil || slices.ContainsFunc(stmt.Rhs, func(x ast.Expr) bool { return reads(x, id.Name) }) {
			continue
		}

		value := stmt.Rhs[0]
		if len(stmt.Rhs) > 1 {
			value = stmt.Rhs[i]
		}

		before := body.List[:slices.Index(body.List, ast.Stmt(stmt))]
		had := uint32(unreadValue)

		if slices.ContainsFunc(before, func(s ast.Stmt) bool { return reads(s, id.Name) }) {
			had = readValue

			// An err is there to have one error after the other.
			if scope.IsNamed(typ, "error") || usesFunction(runner, value) || slices.ContainsFunc(before, settles(id.Name)) {
				continue
			}
		}

		runner.Report(id.Pos(), rules.Issue{ArgStr1: id.Name, ArgInt1: had})
	}
}

// paramsOf returns the parameters of a function, or nil for another node.
func paramsOf(node ast.Node) *ast.FieldList {
	switch fn := node.(type) {
	case *ast.FuncDecl:
		return fn.Type.Params
	case *ast.FuncLit:
		return fn.Type.Params
	}

	return nil
}

// typeOfParam returns the type of the parameter with a name, or nil when there is none.
func typeOfParam(params *ast.FieldList, name string) ast.Expr {
	for _, field := range params.List {
		if slices.ContainsFunc(field.Names, func(id *ast.Ident) bool { return id.Name == name }) {
			return field.Type
		}
	}

	return nil
}

// reads reports whether a node has a variable in it, and not only a field with its name.
func reads(node ast.Node, name string) (found bool) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			found = found || reads(n.X, name)
			return false
		case *ast.Ident:
			found = found || n.Name == name
		}

		return !found
	})

	return found
}

// usesFunction reports whether a value uses something of the function around it: a variable, a parameter or
// the receiver. They may all have to do with each other. It counts nil too, which only lets go of a value.
func usesFunction(runner *rules.Runner, value ast.Expr) (uses bool) {
	if scope.IsNamed(value, "nil") {
		return true
	}

	ast.Inspect(value, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			uses = true
		case *ast.Ident:
			_, at := scope.Find(runner.Stack, n)
			uses = uses || at > 0
		}

		return !uses
	})

	return uses
}

// settles returns what reports whether a statement has a condition with a parameter, after which a new value can
// be a default, or one of the things that leave nothing to protect: another value for it, its address, or a
// function that uses it.
func settles(name string) func(ast.Stmt) bool {
	return func(stmt ast.Stmt) (done bool) {
		ast.Inspect(stmt, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.IfStmt:
				done = done || reads(n.Cond, name)
			case *ast.SwitchStmt:
				done = done || n.Tag != nil && reads(n.Tag, name)
			case *ast.CaseClause:
				done = done || slices.ContainsFunc(n.List, func(x ast.Expr) bool { return reads(x, name) })
			case *ast.AssignStmt:
				done = done || declares(n, name)
			case *ast.IncDecStmt:
				done = done || scope.IsNamed(n.X, name)
			case *ast.RangeStmt:
				done = done || scope.IsNamed(n.Key, name) || scope.IsNamed(n.Value, name)
			case *ast.FuncLit:
				done = done || reads(n, name)
			case *ast.UnaryExpr:
				done = done || n.Op == token.AND && reads(n, name)
			}

			return !done
		})

		return done
	}
}
