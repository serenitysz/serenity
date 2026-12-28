package bestpractices

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseSliceCapacity finds a slice that starts empty and grows by append once per
// iteration of a range loop over something whose length is known before the loop: giving it
// that length as capacity replaces the repeated reallocations with one allocation.
func UseSliceCapacity(runner *rules.Runner, node ast.Node) {
	block := node.(*ast.BlockStmt)

	// Only a statement before a range loop matters, and most blocks have no such loop.
	end := len(block.List) - 1
	for end > 0 && !isRangeLoop(block.List[end]) {
		end--
	}

	for i := 0; i < end; i++ {
		stmt := block.List[i]

		slice, ok := emptySliceDecl(stmt)
		if !ok {
			continue
		}

		rest := block.List[i+1:]

		at := 0
		for !isRangeLoop(rest[at]) {
			at++
		}

		loop := rest[at].(*ast.RangeStmt)

		// The checks that walk the tree come after the ones that look at one node: few empty
		// slices get past those.
		over, ok := loop.X.(*ast.Ident)
		if !ok || over.Name == slice.name || !appendsOncePerIteration(loop.Body, slice.name) ||
			anyMentions(rest[:at], slice.name) || !hasLength(runner, over.Name) {
			continue
		}

		slice.over = over.Name
		reportCapacity(runner, stmt.Pos(), slice)
	}
}

// emptySlice is a statement that creates an empty slice with no capacity.
type emptySlice struct {
	name string
	// make is the make([]T, 0) call to extend; lit is the []T{} to replace. Both nil for
	// var x []T, which starts nil: preallocating makes it non-nil, so that fix is unsafe.
	make *ast.CallExpr
	lit  *ast.CompositeLit
	typ  *ast.ArrayType
	decl *ast.DeclStmt
	// over names what the loop ranges over.
	over string
}

func reportCapacity(runner *rules.Runner, pos token.Pos, slice emptySlice) {
	issue := rules.Issue{ArgStr1: rules.PackContext2(slice.name, rules.CurrentFunctionName(runner))}
	capacity := ", len(" + slice.over + ")"

	switch {
	case !isPredeclared(runner, "len", pos) || !isPredeclared(runner, "make", pos):
		runner.Report(pos, issue)
	case slice.decl != nil:
		runner.ReportUnsafeFixable(pos, issue,
			runner.Replace(pos, slice.typ.Pos(), slice.name+" := make(").
				Then(runner.Replace(slice.typ.End(), slice.decl.End(), ", 0"+capacity+")")))
	case slice.make != nil:
		end := slice.make.Args[1].End()
		runner.ReportFixable(pos, issue, runner.Replace(end, end, capacity))
	default:
		start := slice.lit.Pos()
		runner.ReportFixable(pos, issue,
			runner.Replace(start, start, "make(").
				Then(runner.Replace(slice.typ.End(), slice.lit.End(), ", 0"+capacity+")")))
	}
}

// isPredeclared reports whether a name has its usual meaning at pos: neither the function nor the package
// declares it.
func isPredeclared(runner *rules.Runner, name string, pos token.Pos) bool {
	if hidden, _ := scope.Find(runner.Stack, &ast.Ident{Name: name, NamePos: pos}); hidden != nil {
		return false
	}

	for file := range runner.FilesDeclaring(name) {
		if scope.InFile(file, name) != nil {
			return false
		}
	}

	return true
}

// makeWithLength is how many arguments make([]T, length) takes.
const makeWithLength = 2

// emptySliceDecl recognizes x := make([]T, 0), x := []T{} and var x []T.
func emptySliceDecl(stmt ast.Stmt) (emptySlice, bool) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if s.Tok != token.DEFINE || len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			return emptySlice{}, false
		}

		name, ok := s.Lhs[0].(*ast.Ident)
		if !ok || name.Name == "_" {
			return emptySlice{}, false
		}

		switch rhs := s.Rhs[0].(type) {
		case *ast.CallExpr:
			fn, ok := rhs.Fun.(*ast.Ident)
			if !ok || fn.Name != "make" || len(rhs.Args) != makeWithLength || !isZero(rhs.Args[1]) {
				return emptySlice{}, false
			}

			typ, ok := sliceType(rhs.Args[0])

			return emptySlice{name: name.Name, make: rhs, typ: typ}, ok
		case *ast.CompositeLit:
			typ, ok := sliceType(rhs.Type)
			if !ok || len(rhs.Elts) != 0 {
				return emptySlice{}, false
			}

			return emptySlice{name: name.Name, lit: rhs, typ: typ}, true
		}
	case *ast.DeclStmt:
		gen, ok := s.Decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR || len(gen.Specs) != 1 {
			return emptySlice{}, false
		}

		spec := gen.Specs[0].(*ast.ValueSpec)
		if len(spec.Names) != 1 || len(spec.Values) != 0 || spec.Names[0].Name == "_" {
			return emptySlice{}, false
		}

		typ, ok := sliceType(spec.Type)

		return emptySlice{name: spec.Names[0].Name, typ: typ, decl: s}, ok
	}

	return emptySlice{}, false
}

func sliceType(expr ast.Expr) (*ast.ArrayType, bool) {
	typ, ok := expr.(*ast.ArrayType)
	return typ, ok && typ.Len == nil
}

func isZero(expr ast.Expr) bool {
	lit, ok := expr.(*ast.BasicLit)
	return ok && lit.Kind == token.INT && lit.Value == "0"
}

func isRangeLoop(stmt ast.Stmt) bool {
	_, ok := stmt.(*ast.RangeStmt)
	return ok
}

func anyMentions(stmts []ast.Stmt, name string) bool {
	for _, stmt := range stmts {
		if mentions(stmt, name) {
			return true
		}
	}

	return false
}

func mentions(node ast.Node, name string) bool {
	found := false

	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}

		return !found
	})

	return found
}

// appendsOncePerIteration reports whether every iteration grows the slice: the loop body
// runs x = append(x, ...) as one of its own statements, not under a condition or in a nested
// loop, and nothing skips or ends iterations early. The final length then follows the number
// of iterations; a filter that appends under an if would be given more room than it needs.
func appendsOncePerIteration(body *ast.BlockStmt, name string) bool {
	unconditional := 0

	for _, stmt := range body.List {
		if assign, ok := stmt.(*ast.AssignStmt); ok && isSelfAppend(assign, name) {
			unconditional++
		}
	}

	if unconditional == 0 {
		return false
	}

	appends, ok := 0, true

	ast.Inspect(body, func(n ast.Node) bool {
		if !ok {
			return false
		}

		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ForStmt, *ast.RangeStmt:
			ok = !mentions(n, name)
			return false
		case *ast.BranchStmt, *ast.ReturnStmt:
			ok = false
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE && declares(n, name) {
				ok = false
			} else if isSelfAppend(n, name) {
				appends++
				// append(x, row...) adds as many elements as row has, which nothing here tells.
				ok = !n.Rhs[0].(*ast.CallExpr).Ellipsis.IsValid()
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				ok = ok && id.Name != name
			}
		}

		return ok
	})

	return ok && appends == unconditional
}

func declares(assign *ast.AssignStmt, name string) bool {
	for _, lhs := range assign.Lhs {
		if id, ok := lhs.(*ast.Ident); ok && id.Name == name {
			return true
		}
	}

	return false
}

// isSelfAppend matches x = append(x, ...).
func isSelfAppend(assign *ast.AssignStmt, name string) bool {
	if assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}

	lhs, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || lhs.Name != name {
		return false
	}

	call, ok := assign.Rhs[0].(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}

	fn, ok := call.Fun.(*ast.Ident)
	first, ok2 := call.Args[0].(*ast.Ident)

	return ok && ok2 && fn.Name == "append" && first.Name == name
}

// hasLength reports whether name is a parameter of the enclosing function whose declared type
// has a length: a slice, an array, a map or a string. Without type information, other
// operands of range, such as channels, integers and iterator functions, cannot be told apart.
// A function body that declares name again may range over that other variable instead, so
// it is skipped.
func hasLength(runner *rules.Runner, name string) bool {
	var (
		params *ast.FieldList
		body   *ast.BlockStmt
	)

	for i := len(runner.Stack) - 1; i >= 0 && params == nil; i-- {
		switch fn := runner.Stack[i].(type) {
		case *ast.FuncDecl:
			params, body = fn.Type.Params, fn.Body
		case *ast.FuncLit:
			params, body = fn.Type.Params, fn.Body
		}
	}

	if params == nil || declaredIn(body, name) {
		return false
	}

	for _, field := range params.List {
		for _, id := range field.Names {
			if id.Name != name {
				continue
			}

			switch t := field.Type.(type) {
			case *ast.ArrayType, *ast.MapType, *ast.Ellipsis:
				return true
			case *ast.Ident:
				return t.Name == "string"
			}

			return false
		}
	}

	return false
}

// declaredIn reports whether anything in body declares name: a short variable declaration, a
// var or const, a range loop or the parameters and results of a function literal.
func declaredIn(body *ast.BlockStmt, name string) bool {
	found := false

	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}

		switch n := n.(type) {
		case *ast.AssignStmt:
			found = n.Tok == token.DEFINE && hasIdent(n.Lhs, name)
		case *ast.RangeStmt:
			found = n.Tok == token.DEFINE && hasIdent([]ast.Expr{n.Key, n.Value}, name)
		case *ast.ValueSpec:
			found = hasName(n.Names, name)
		case *ast.Field:
			found = hasName(n.Names, name)
		}

		return !found
	})

	return found
}

func hasIdent(list []ast.Expr, name string) bool {
	for _, e := range list {
		if id, ok := e.(*ast.Ident); ok && id.Name == name {
			return true
		}
	}

	return false
}

func hasName(names []*ast.Ident, name string) bool {
	for _, id := range names {
		if id.Name == name {
			return true
		}
	}

	return false
}
