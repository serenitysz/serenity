// Package scope finds what a name of the source was declared with, and the types that the source spells
// out, without checking the types of the program.
package scope

import (
	"go/ast"
	"go/token"
	"slices"
)

// commaOkValues is how many values a comma-ok form gives: the value and the bool.
const commaOkValues = 2

// Find finds the declaration ident refers to by walking the scopes around it outwards, the way Go
// scoping does, and the index in stack of the node it is in. It returns nil when the declaration is not
// in the file, and an empty one when it says nothing of the type.
func Find(stack []ast.Node, ident *ast.Ident) (*Declaration, int) {
	name, use := ident.Name, ident.Pos()
	if name == "_" {
		return nil, 0 // nothing can refer to it
	}

	for i := len(stack) - 1; i >= 0; i-- {
		var d *Declaration

		switch n := stack[i].(type) {
		case *ast.BlockStmt:
			d = inBlock(stack[:i], n.List, name, use)
		case *ast.CaseClause:
			d = inBlock(stack[:max(i-1, 0)], n.Body, name, use) // the switch has a block around its clauses
		case *ast.CommClause:
			if d = before(n.Comm, name, use); d == nil {
				d = firstIn(n.Body, name, use)
			}
		case *ast.IfStmt:
			d = before(n.Init, name, use)
		case *ast.ForStmt:
			d = before(n.Init, name, use)
		case *ast.SwitchStmt:
			d = before(n.Init, name, use)
		case *ast.TypeSwitchStmt:
			if d = before(n.Init, name, use); d == nil {
				// The symbol of switch v := x.(type) has a different type in each clause.
				if isSymbol(n, name) && n.Assign.End() <= use {
					return &Declaration{}, i
				}
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE && isIn(n.Body, use) && (IsNamed(n.Key, name) || IsNamed(n.Value, name)) {
				if IsNamed(n.Value, name) {
					return &Declaration{Element: n.X}, i
				}

				return &Declaration{}, i
			}
		case *ast.FuncDecl:
			d = inFuncDecl(n, name, use)
		case *ast.FuncLit:
			if isIn(n.Body, use) {
				d = inFields(name, n.Type.Params, n.Type.Results)
			}
		case *ast.TypeSpec:
			d = inFields(name, n.TypeParams)
		case *ast.GenDecl:
			d = inGenDecl(n, name, use)
		case *ast.File:
			d = InFile(n, name)
		}

		if d != nil {
			return d, i
		}
	}

	return nil, 0
}

func inFuncDecl(fn *ast.FuncDecl, name string, use token.Pos) *Declaration {
	if fn.Recv != nil && len(fn.Recv.List) > 0 && IsReceiverTypeParam(fn.Recv.List[0].Type, name) {
		return &Declaration{}
	}

	if d := inFields(name, fn.Type.TypeParams); d != nil || !isIn(fn.Body, use) {
		return d
	}

	return inFields(name, fn.Recv, fn.Type.Params, fn.Type.Results)
}

// IsReceiverTypeParam reports whether recv, a receiver type such as *Set[K, V], names one of
// its type parameters name.
func IsReceiverTypeParam(recv ast.Expr, name string) bool {
	for {
		switch t := recv.(type) {
		case *ast.ParenExpr:
			recv = t.X
		case *ast.StarExpr:
			recv = t.X
		case *ast.IndexExpr:
			return IsNamed(t.Index, name)
		case *ast.IndexListExpr:
			return slices.ContainsFunc(t.Indices, func(e ast.Expr) bool { return IsNamed(e, name) })
		default:
			return false
		}
	}
}

// isIn reports whether use is in the body of a function or a loop, which is where the names before it are
// in scope.
func isIn(body *ast.BlockStmt, use token.Pos) bool { return body != nil && body.Pos() <= use }

// Declaration is what a name was declared with: an explicit type, or the value it was
// initialized from, or neither when that cannot be told (a function, a type, a call that
// returns several values).
type Declaration struct {
	Type    ast.Expr
	Value   ast.Expr
	CommaOk bool
	// First is the right side that gives several values, when the name takes the first one, and
	// Element what a range loop goes over, when the name takes its elements. Neither tells
	// that the type is bool.
	First, Element ast.Expr
}

// firstIn returns the declaration of name among the statements of a block that end before use: a name is in
// scope from the end of the statement that declares it, so in flag := flag == true the right-hand flag is
// the outer one. A second := with the name declares nothing, as in b, err := f() after a, err := f().
func firstIn(list []ast.Stmt, name string, use token.Pos) *Declaration {
	for _, stmt := range list {
		if stmt.End() > use {
			break
		}

		if d := in(stmt, name); d != nil {
			return d
		}
	}

	return nil
}

// inBlock is firstIn for the block of a function or of a clause, which is in the last node of stack. A := at the top
// of it can also give another value to what the node declares: a parameter, or the symbol of a type switch.
func inBlock(stack []ast.Node, list []ast.Stmt, name string, use token.Pos) *Declaration {
	d := firstIn(list, name, use)
	if d == nil || len(stack) == 0 {
		return d
	}

	declared := false

	switch n := stack[len(stack)-1].(type) {
	case *ast.FuncDecl:
		declared = inFields(name, n.Recv, n.Type.Params, n.Type.Results) != nil
	case *ast.FuncLit:
		declared = inFields(name, n.Type.Params, n.Type.Results) != nil
	case *ast.TypeSwitchStmt:
		declared = isSymbol(n, name)
	}

	if declared {
		return nil
	}

	return d
}

// IsReplaced reports whether use, a parameter of fn, has another value than the caller gave it: that of a :=
// at the top of the function, before it.
func IsReplaced(fn ast.Node, use *ast.Ident) bool {
	var body *ast.BlockStmt

	switch f := fn.(type) {
	case *ast.FuncDecl:
		body = f.Body
	case *ast.FuncLit:
		body = f.Body
	}

	return body != nil && firstIn(body.List, use.Name, use.Pos()) != nil
}

func before(stmt ast.Stmt, name string, use token.Pos) *Declaration {
	if stmt == nil || stmt.End() > use {
		return nil
	}

	return in(stmt, name)
}

// in returns the declaration of name that stmt adds to its own scope. Names declared in blocks nested
// inside stmt are not visible after it.
func in(stmt ast.Stmt, name string) *Declaration {
	switch s := stmt.(type) {
	case *ast.DeclStmt:
		if gen, ok := s.Decl.(*ast.GenDecl); ok {
			return inGenDecl(gen, name, gen.End())
		}

	case *ast.AssignStmt:
		if s.Tok != token.DEFINE {
			return nil
		}

		for i, lhs := range s.Lhs {
			if !IsNamed(lhs, name) {
				continue
			}

			if len(s.Lhs) == len(s.Rhs) {
				return &Declaration{Value: s.Rhs[i]}
			}

			// v, ok := m[k], x.(T) or <-ch: the second value is an untyped bool.
			d := &Declaration{CommaOk: i == 1 && len(s.Lhs) == commaOkValues && len(s.Rhs) == 1 && isCommaOk(s.Rhs[0])}
			if i == 0 {
				d.First = s.Rhs[0]
			}

			return d
		}

	case *ast.LabeledStmt:
		return in(s.Stmt, name)
	}

	return nil
}

// inGenDecl returns the declaration of name among those that are in scope in use: a type is so from its
// name on, and the others after their values.
func inGenDecl(gen *ast.GenDecl, name string, use token.Pos) *Declaration {
	var from *ast.ValueSpec // the one with the type and the values: a constant can repeat the one before it

	for _, spec := range gen.Specs {
		if _, ok := spec.(*ast.TypeSpec); spec.Pos() > use || !ok && spec.End() > use {
			break
		}

		switch sp := spec.(type) {
		case *ast.TypeSpec:
			if sp.Name != nil && sp.Name.Name == name {
				return &Declaration{}
			}

		case *ast.ValueSpec:
			if from == nil || sp.Type != nil || len(sp.Values) > 0 {
				from = sp
			}

			for i, id := range sp.Names {
				if id.Name != name {
					continue
				}

				if from.Type != nil {
					return &Declaration{Type: from.Type}
				}

				if len(from.Values) == len(sp.Names) {
					return &Declaration{Value: from.Values[i]}
				}

				return &Declaration{}
			}
		}
	}

	return nil
}

func inFields(name string, lists ...*ast.FieldList) *Declaration {
	for _, list := range lists {
		if list == nil {
			continue
		}

		for _, field := range list.List {
			for _, id := range field.Names {
				if id.Name == name {
					return &Declaration{Type: field.Type}
				}
			}
		}
	}

	return nil
}

// InFile finds a package-level declaration in this file. Package-level names are in scope everywhere in
// the package, whatever their position.
func InFile(file *ast.File, name string) *Declaration {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if found := inGenDecl(d, name, d.End()); found != nil {
				return found
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil && d.Name.Name == name {
				return &Declaration{}
			}
		}
	}

	return nil
}

// isSymbol reports whether name is the one that a type switch declares.
func isSymbol(n *ast.TypeSwitchStmt, name string) bool {
	assign, ok := n.Assign.(*ast.AssignStmt)

	return ok && len(assign.Lhs) > 0 && IsNamed(assign.Lhs[0], name)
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

// IsNamed reports whether expr is the identifier name.
func IsNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}
