package correctness

import (
	"go/ast"
	"go/token"
)

// maxBoolDepth bounds how many declarations isBool follows from one operand. It also stops
// cycles such as var a = !b; var b = !a, which do not compile but still parse.
const maxBoolDepth = 8

// isBool reports whether expr certainly has the predeclared type bool, from syntax alone.
// stack is the path from the file down to the node that contains expr.
//
// A comparison always yields an untyped bool. !x, x && y and x || y take the type of their
// operands, which may be a named type such as type B bool, so they are bool only when their
// operands are. An identifier is bool when the declaration it refers to says so.
// commaOkValues is how many values a comma-ok form gives: the value and the bool.
const commaOkValues = 2

func isBool(stack []ast.Node, expr ast.Expr) bool {
	return isBoolAt(stack, expr, 0)
}

func isBoolAt(stack []ast.Node, expr ast.Expr, depth int) bool {
	if depth > maxBoolDepth {
		return false
	}

	switch e := expr.(type) {
	case *ast.ParenExpr:
		return isBoolAt(stack, e.X, depth)
	case *ast.UnaryExpr:
		return e.Op == token.NOT && isBoolAt(stack, e.X, depth)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return true
		case token.LAND, token.LOR:
			return isBoolAt(stack, e.X, depth) && isBoolAt(stack, e.Y, depth)
		}
	case *ast.Ident:
		if e.Name == "true" || e.Name == "false" {
			return true
		}

		return identIsBool(stack, e, depth+1)
	}

	return false
}

// identIsBool reports whether the declaration ident refers to gives it type bool. It answers
// false when the declaration is not in the file or its type cannot be told without type
// checking.
func identIsBool(stack []ast.Node, ident *ast.Ident, depth int) bool {
	d, at := findDeclaration(stack, ident)

	return d != nil && d.isBool(stack[:at+1], depth)
}

// findDeclaration finds the declaration ident refers to by walking the scopes around it
// outwards, the way Go scoping does, and the index in stack of the node it is in. It returns
// nil when the declaration is not in the file, and an empty one when it says nothing of the
// type.
func findDeclaration(stack []ast.Node, ident *ast.Ident) (*declaration, int) {
	name, use := ident.Name, ident.Pos()

	for i := len(stack) - 1; i >= 0; i-- {
		var d *declaration

		switch n := stack[i].(type) {
		case *ast.BlockStmt:
			d = lastDeclarationIn(n.List, name, use)
		case *ast.CaseClause:
			d = lastDeclarationIn(n.Body, name, use)
		case *ast.CommClause:
			if d = lastDeclarationIn(n.Body, name, use); d == nil {
				d = declarationBefore(n.Comm, name, use)
			}
		case *ast.IfStmt:
			d = declarationBefore(n.Init, name, use)
		case *ast.ForStmt:
			d = declarationBefore(n.Init, name, use)
		case *ast.SwitchStmt:
			d = declarationBefore(n.Init, name, use)
		case *ast.TypeSwitchStmt:
			if d = declarationBefore(n.Init, name, use); d == nil {
				// The symbol of switch v := x.(type) has a different type in each clause.
				if declaresName(n.Assign, name) && n.Assign.End() <= use {
					return &declaration{}, i
				}
			}
		case *ast.RangeStmt:
			// Range variables are in scope only inside the body.
			if n.Tok == token.DEFINE && n.Body != nil && n.Body.Pos() <= use &&
				(isNamed(n.Key, name) || isNamed(n.Value, name)) {
				if isNamed(n.Value, name) {
					return &declaration{element: n.X}, i
				}

				return &declaration{}, i
			}
		case *ast.FuncDecl:
			d = declarationInFields(name, n.Recv, n.Type.TypeParams, n.Type.Params, n.Type.Results)
		case *ast.FuncLit:
			d = declarationInFields(name, n.Type.Params, n.Type.Results)
		case *ast.File:
			d = declarationInFile(n, name)
		}

		if d != nil {
			return d, i
		}
	}

	return nil, 0
}

// declaration is what a name was declared with: an explicit type, or the value it was
// initialized from, or neither when that cannot be told (a function, a type, a call that
// returns several values).
type declaration struct {
	typ     ast.Expr
	value   ast.Expr
	commaOk bool
	// first is the right side that gives several values, when the name takes the first one, and
	// element what a range loop goes over, when the name takes its elements. Neither tells
	// that the type is bool.
	first, element ast.Expr
}

func (d *declaration) isBool(stack []ast.Node, depth int) bool {
	switch {
	case d.commaOk:
		return true
	case d.typ != nil:
		return isNamed(d.typ, "bool")
	case d.value != nil:
		return isBoolAt(stack, d.value, depth)
	}

	return false
}

// lastDeclarationIn returns the last declaration of name among the statements of a block
// that end before use: a name is in scope from the end of the statement that declares it, so
// in flag := flag == true the right-hand flag is the outer one.
func lastDeclarationIn(list []ast.Stmt, name string, use token.Pos) *declaration {
	var found *declaration

	for _, stmt := range list {
		if stmt.End() > use {
			break
		}

		if d := declarationIn(stmt, name); d != nil {
			found = d
		}
	}

	return found
}

func declarationBefore(stmt ast.Stmt, name string, use token.Pos) *declaration {
	if stmt == nil || stmt.End() > use {
		return nil
	}

	return declarationIn(stmt, name)
}

// declarationIn returns the declaration of name that stmt adds to its own scope. Names
// declared in blocks nested inside stmt are not visible after it.
func declarationIn(stmt ast.Stmt, name string) *declaration {
	switch s := stmt.(type) {
	case *ast.DeclStmt:
		if gen, ok := s.Decl.(*ast.GenDecl); ok {
			return declarationInGenDecl(gen, name)
		}

	case *ast.AssignStmt:
		if s.Tok != token.DEFINE {
			return nil
		}

		for i, lhs := range s.Lhs {
			if !isNamed(lhs, name) {
				continue
			}

			if len(s.Lhs) == len(s.Rhs) {
				return &declaration{value: s.Rhs[i]}
			}

			// v, ok := m[k], x.(T) or <-ch: the second value is an untyped bool.
			d := &declaration{commaOk: i == 1 && len(s.Lhs) == commaOkValues && len(s.Rhs) == 1 && isCommaOk(s.Rhs[0])}
			if i == 0 {
				d.first = s.Rhs[0]
			}

			return d
		}

	case *ast.LabeledStmt:
		return declarationIn(s.Stmt, name)
	}

	return nil
}

func declarationInGenDecl(gen *ast.GenDecl, name string) *declaration {
	for _, spec := range gen.Specs {
		switch sp := spec.(type) {
		case *ast.TypeSpec:
			if sp.Name != nil && sp.Name.Name == name {
				return &declaration{}
			}

		case *ast.ValueSpec:
			for i, id := range sp.Names {
				if id.Name != name {
					continue
				}

				if sp.Type != nil {
					return &declaration{typ: sp.Type}
				}

				// In a const group, a spec without values repeats the previous one: its type
				// cannot be told from this spec alone.
				if len(sp.Values) == len(sp.Names) {
					return &declaration{value: sp.Values[i]}
				}

				return &declaration{}
			}
		}
	}

	return nil
}

func declarationInFields(name string, lists ...*ast.FieldList) *declaration {
	for _, list := range lists {
		if list == nil {
			continue
		}

		for _, field := range list.List {
			for _, id := range field.Names {
				if id.Name == name {
					return &declaration{typ: field.Type}
				}
			}
		}
	}

	return nil
}

// declarationInFile finds a package-level declaration in this file. Package-level names are
// in scope everywhere in the package, whatever their position.
func declarationInFile(file *ast.File, name string) *declaration {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if found := declarationInGenDecl(d, name); found != nil {
				return found
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil && d.Name.Name == name {
				return &declaration{}
			}
		}
	}

	return nil
}

func declaresName(stmt ast.Stmt, name string) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE {
		return false
	}

	for _, lhs := range assign.Lhs {
		if isNamed(lhs, name) {
			return true
		}
	}

	return false
}

func isCommaOk(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.IndexExpr, *ast.TypeAssertExpr:
		return true
	case *ast.UnaryExpr:
		return e.Op == token.ARROW
	case *ast.ParenExpr:
		return isCommaOk(e.X)
	}

	return false
}

func isNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}
