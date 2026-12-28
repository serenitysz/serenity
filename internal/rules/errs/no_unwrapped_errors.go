package errs

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
)

// NoUnwrappedErrors flags `return err` in a function whose only result is error. It needs no type
// information: such a return compiles only when err is assignable to error, so wrapping it in
// fmt.Errorf always type-checks. An error that the function made or already wrapped needs none.
//
// The fix needs --unsafe. Wrapping changes the error's identity, so a caller comparing it
// with == (io.EOF is the classic case) behaves differently. It is offered only where the
// value is known not to be nil, directly inside `if err != nil { ... }`, since
// fmt.Errorf("%w", nil) is not nil.
func NoUnwrappedErrors(runner *rules.Runner, node ast.Node) {
	if !runner.CurrentFunc.ReturnsOnlyError {
		return
	}

	ret := node.(*ast.ReturnStmt)
	if len(ret.Results) != 1 {
		return
	}

	ident, ok := ret.Results[0].(*ast.Ident)
	if !ok || ident.Name == "_" || ident.Name == "nil" || isSentinelName(ident.Name) {
		return
	}

	if !returnsForeignError(runner.Stack, ident.Name) {
		return
	}

	issue := rules.Issue{ArgStr1: rules.PackContext2(ident.Name, rules.CurrentFunctionName(runner))}
	runner.ReportUnsafeFixable(ident.Pos(), issue, wrapError(runner, ret, ident))
}

// wrapError returns the edits that wrap ident, the result of ret, or nil when it may be nil or
// the function cannot call fmt.Errorf.
func wrapError(runner *rules.Runner, ret *ast.ReturnStmt, ident *ast.Ident) *rules.Edit {
	if !nonNilAtReturn(runner, ret, ident.Name) {
		return nil
	}

	return imports.Add(runner, runner.Replace(ident.Pos(), ident.End(), `fmt.Errorf("%w", `+ident.Name+`)`), "fmt")
}

// isSentinelName reports whether name follows the Go convention for sentinel errors, ErrFoo
// or errFoo. Callers compare sentinels with == or errors.Is; there is nothing to wrap.
func isSentinelName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Err")
	if !ok {
		rest, ok = strings.CutPrefix(name, "err")
	}

	if !ok || rest == "" {
		return false
	}

	c := rest[0]

	return (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

// nonNilAtReturn reports whether name cannot be nil at ret: ret sits directly in the body of
// `if name != nil` (or `nil != name`), and no statement before it in that body assigns or
// redeclares name, or takes its address.
func nonNilAtReturn(runner *rules.Runner, ret *ast.ReturnStmt, name string) bool {
	body, ok := runner.Ancestor(1).(*ast.BlockStmt)
	if !ok {
		return false
	}

	ifStmt, ok := runner.Ancestor(rules.Grandparent).(*ast.IfStmt)
	if !ok || ifStmt.Body != body || !isNotNilCheck(ifStmt.Cond, name) {
		return false
	}

	for _, stmt := range body.List {
		if stmt == ret {
			return true
		}

		if mayChange(stmt, name) {
			return false
		}
	}

	return false
}

func isNotNilCheck(cond ast.Expr, name string) bool {
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}

	return (isIdent(bin.X, name) && isIdent(bin.Y, "nil")) || (isIdent(bin.X, "nil") && isIdent(bin.Y, name))
}

func isIdent(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

// mayChange reports whether stmt may assign, redeclare or take the address of name, including
// inside closures it defines.
func mayChange(stmt ast.Stmt, name string) bool {
	changed := false

	ast.Inspect(stmt, func(n ast.Node) bool {
		if changed {
			return false
		}

		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if isIdent(lhs, name) {
					changed = true
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				if id.Name == name {
					changed = true
				}
			}
		case *ast.RangeStmt:
			if isIdent(n.Key, name) || isIdent(n.Value, name) {
				changed = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isIdent(n.X, name) {
				changed = true
			}
		}

		return !changed
	})

	return changed
}

func genDeclDeclares(d *ast.GenDecl, name string) bool {
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			for _, id := range s.Names {
				if id.Name == name {
					return true
				}
			}
		case *ast.TypeSpec:
			if s.Name != nil && s.Name.Name == name {
				return true
			}
		}
	}

	return false
}
