package errs

import (
	"go/ast"
	"go/token"
	"strings"
)

// errorOrigin tells where the value of the variable name comes from, reading the statements
// before a return from the nearest one back.
type errorOrigin struct {
	name string
	// decided is set by the first statement that always gives the variable its value: the ones
	// before it no longer matter.
	decided bool
	// foreign is set when the value may come from elsewhere: a call, a parameter, a channel.
	foreign bool
	// concrete is set when the variable is declared with a type other than error.
	concrete bool
}

// returnsForeignError reports whether the variable name, returned by the last node of stack,
// may hold an error that the function got from elsewhere and has not wrapped yet. It is false
// for an error the function made or wrapped itself, such as err = fmt.Errorf("...: %w", err),
// for a variable with an error type of its own, and for one declared at package level, which
// is a sentinel whatever its name.
func returnsForeignError(stack []ast.Node, name string) bool {
	o := errorOrigin{name: name}

	for i := len(stack) - 1; i > 0; i-- {
		if o.enclosing(stack, i-1) {
			break
		}
	}

	return o.foreign && !o.concrete
}

// caseDepth is how far below a switch its clauses are in a stack: its body is between them.
const caseDepth = 2

// enclosing reads what stack[i] says about the variable at stack[i+1], and reports whether it
// declares it.
func (o *errorOrigin) enclosing(stack []ast.Node, i int) bool {
	child := stack[i+1]

	switch n := stack[i].(type) {
	case *ast.BlockStmt:
		return o.before(n.List, child)
	case *ast.CaseClause:
		return o.before(n.Body, child)
	case *ast.CommClause:
		return o.before(n.Body, child) || o.stmt(n.Comm)
	case *ast.IfStmt:
		o.concrete = o.concrete || o.isNumber(n.Cond)
		return o.stmt(n.Init)
	case *ast.SwitchStmt:
		return o.stmt(n.Init)
	case *ast.TypeSwitchStmt:
		// The symbol of switch e := err.(type) has the type of the clause.
		clause, ok := stack[i+caseDepth].(*ast.CaseClause)
		if ok && declares(n.Assign, o.name) && len(clause.List) == 1 && !isIdent(clause.List[0], "error") {
			o.concrete = true
			return true
		}

		if declares(n.Assign, o.name) {
			o.decide(true)
			return true
		}

		return o.stmt(n.Init)
	case *ast.ForStmt:
		o.assignedIn(n.Body)
		return o.stmt(n.Init)
	case *ast.RangeStmt:
		if n.Tok == token.DEFINE && (isIdent(n.Key, o.name) || isIdent(n.Value, o.name)) {
			o.decide(true)
			return true
		}

		o.assignedIn(n.Body)
	case *ast.FuncLit:
		if o.fields(n.Type.Params, true) || o.fields(n.Type.Results, false) {
			return true
		}

		// It may run at any time, so an assignment anywhere around it counts.
		for _, outer := range stack[:i] {
			if fn, ok := outer.(*ast.FuncDecl); ok && fn.Body != nil {
				o.assignedIn(fn.Body)
			}
		}
	case *ast.FuncDecl:
		return o.fields(n.Recv, true) || o.fields(n.Type.Params, true) || o.fields(n.Type.Results, false)
	}

	return false
}

func (o *errorOrigin) decide(foreign bool) {
	if !o.decided {
		o.decided, o.foreign = true, o.foreign || foreign
	}
}

// before reads the statements of list that come before child, the last one first.
func (o *errorOrigin) before(list []ast.Stmt, child ast.Node) bool {
	at := len(list) - 1
	for at >= 0 && ast.Node(list[at]) != child {
		at--
	}

	for at--; at >= 0; at-- {
		if o.stmt(list[at]) {
			return true
		}
	}

	return false
}

// stmt reads one statement, and reports whether it declares the variable.
func (o *errorOrigin) stmt(stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case nil:
		return false
	case *ast.LabeledStmt:
		return o.stmt(s.Stmt)
	case *ast.AssignStmt:
		for i, lhs := range s.Lhs {
			if isIdent(lhs, o.name) {
				return o.assigned(s, i)
			}
		}
	case *ast.DeclStmt:
		if gen, ok := s.Decl.(*ast.GenDecl); ok && o.varDecl(gen) {
			return true
		}
	case *ast.IfStmt:
		o.concrete = o.concrete || o.isNumber(s.Cond)

		// After if err != nil { ... } that leaves or wraps err, err is nil or wrapped.
		if s.Else == nil && !declares(s.Init, o.name) && isNotNilCheck(s.Cond, o.name) && o.settles(s.Body.List) {
			o.decide(false)
			return false
		}
	}

	o.assignedIn(stmt)

	return false
}

// assigned reads the assignment of the variable, the i-th one on the left of s, and reports
// whether it declares it.
func (o *errorOrigin) assigned(s *ast.AssignStmt, i int) bool {
	// A copy of another variable: where that one comes from is what matters.
	if other, ok := s.Rhs[0].(*ast.Ident); ok && len(s.Lhs) == 1 && !o.decided && !isMadeError(other) {
		o.name = other.Name
		return false
	}

	// e, ok := err.(*T) gives e the type T, and so does errors.AsType[*T](err).
	if i == 0 && len(s.Rhs) == 1 && givesOwnType(s.Rhs[0]) {
		o.concrete = true
	}

	o.decide(len(s.Lhs) != len(s.Rhs) || !isMadeError(s.Rhs[i]))

	return s.Tok == token.DEFINE
}

func givesOwnType(expr ast.Expr) bool {
	switch e := ast.Unparen(expr).(type) {
	case *ast.TypeAssertExpr:
		return !isIdent(e.Type, "error")
	case *ast.CallExpr:
		if isIdent(e.Fun, "make") {
			return true
		}

		index, ok := e.Fun.(*ast.IndexExpr)
		if !ok {
			return false
		}

		sel, ok := index.X.(*ast.SelectorExpr)

		return ok && isIdent(sel.X, "errors") && sel.Sel.Name == "AsType"
	}

	return false
}

// isNumber reports whether cond compares the variable with a number, as in errno != 0: it is
// not an error interface then.
func (o *errorOrigin) isNumber(cond ast.Expr) bool {
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || !isIdent(bin.X, o.name) {
		return false
	}

	_, ok = bin.Y.(*ast.BasicLit)

	return ok
}

// settles reports whether the body of an if err != nil leaves, or gives err a made value.
func (o *errorOrigin) settles(body []ast.Stmt) bool {
	if len(body) == 0 {
		return false
	}

	switch body[len(body)-1].(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}

	made := false
	inner := errorOrigin{name: o.name}

	for _, stmt := range body {
		inner.assignedIn(stmt)

		made = made || mayChange(stmt, o.name)
	}

	return made && !inner.foreign
}

func (o *errorOrigin) varDecl(gen *ast.GenDecl) bool {
	for _, spec := range gen.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}

		for i, id := range vs.Names {
			if id.Name != o.name {
				continue
			}

			o.concrete = o.concrete || vs.Type != nil && !isIdent(vs.Type, "error")

			if len(vs.Values) > 0 {
				o.decide(len(vs.Values) != len(vs.Names) || !isMadeError(vs.Values[i]))
			}

			return true
		}
	}

	return false
}

// fields reads the parameters, or the results, of a function around the return.
func (o *errorOrigin) fields(list *ast.FieldList, given bool) bool {
	if list == nil {
		return false
	}

	for _, field := range list.List {
		for _, id := range field.Names {
			if id.Name == o.name {
				o.concrete = o.concrete || !isIdent(field.Type, "error")
				o.decide(given)

				return true
			}
		}
	}

	return false
}

// assignedIn looks in node for assignments that may or may not have run. The := ones make
// variables of their own.
func (o *errorOrigin) assignedIn(node ast.Node) {
	if o.decided || o.foreign {
		return
	}

	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				break
			}

			for i, lhs := range n.Lhs {
				if isIdent(lhs, o.name) && (len(n.Lhs) != len(n.Rhs) || !isMadeError(n.Rhs[i])) {
					o.foreign = true
				}
			}
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN && (isIdent(n.Key, o.name) || isIdent(n.Value, o.name)) {
				o.foreign = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isIdent(n.X, o.name) {
				o.foreign = true
			}
		}

		return !o.foreign
	})
}

func declares(stmt ast.Stmt, name string) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE {
		return false
	}

	for _, lhs := range assign.Lhs {
		if isIdent(lhs, name) {
			return true
		}
	}

	return false
}

// isMadeError reports whether expr is an error that needs no wrapping: one made on the spot,
// one that wraps another, a sentinel or nil.
func isMadeError(expr ast.Expr) bool {
	switch e := ast.Unparen(expr).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		return e.Op == token.AND
	case *ast.Ident:
		return e.Name == "nil" || isSentinelName(e.Name)
	case *ast.SelectorExpr:
		// io.EOF and os.ErrNotExist, not the field of a value: resp.Err.
		_, ok := e.X.(*ast.Ident)
		return ok && (e.Sel.Name == "EOF" || isSentinelName(e.Sel.Name))
	case *ast.CallExpr:
		return makesError(e)
	}

	return false
}

// makesError reports whether call is to a function that makes or wraps an error, of the
// standard library or of the packages that follow its names, such as github.com/pkg/errors.
func makesError(call *ast.CallExpr) bool {
	fun, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	name := fun.Sel.Name
	if name == "Errorf" {
		return true
	}

	return isIdent(fun.X, "errors") &&
		(name == "New" || name == "Join" || strings.HasPrefix(name, "Wrap") || strings.HasPrefix(name, "With"))
}
