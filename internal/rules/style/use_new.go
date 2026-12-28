package style

import (
	"go/ast"
	"go/token"
	"go/version"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// newMinor is the version of Go in which new takes a value.
const newMinor = 26

// The options in the message of UseNew.
const (
	insteadOfVariable = iota
	insteadOfFunc
)

// UseNew reports a variable that is only there for the address of its value. One whose address is an argument
// of a function stays: the function may write to it, and its name says what the argument is.
func UseNew(runner *rules.Runner, node ast.Node) {
	addr := node.(*ast.UnaryExpr)

	id, ok := addr.X.(*ast.Ident)
	if !ok || addr.Op != token.AND || !keeps(runner.Parent) {
		return
	}

	list, at := statementAround(runner.Stack)

	for i := at - 1; i >= 0; i-- {
		name, typ, value := declares(list[i])
		if name == nil {
			return
		}

		if name.Name == id.Name {
			if fitsNew(typ, value) && !scope.IsNamed(value, id.Name) && runner.Lines(value) == 1 && hasNew(runner) {
				insteadOf(runner, addr, list[i:], at-i)
			}

			return
		}
	}
}

// insteadOf reports the variable that the first of the statements declares, unless another place uses it. Its
// address is in list[at], and the statements between the two declare other variables.
func insteadOf(runner *rules.Runner, addr ast.Expr, list []ast.Stmt, at int) {
	name, typ, value := declares(list[0])
	if !isUsedOnce(runner, list[1:], name.Name) {
		return
	}

	value = ast.Unparen(value)
	_, isLiteral := value.(*ast.BasicLit)
	pure := scope.IsPure(runner, value)

	for _, stmt := range list[1:at] {
		if other, _, _ := declares(stmt); mentions(runner, value, other.Name) > 0 {
			return // it means another variable there
		}

		pure = pure && scope.IsPure(runner, stmt)
	}

	ast.Inspect(list[at], func(n ast.Node) bool {
		if n == nil || slices.Contains(runner.Stack, n) {
			return n != nil // what is around the address runs after it
		}

		pure = pure && scope.IsPure(runner, n)

		return false
	})

	text := string(runner.Text(value.Pos(), value.End()))

	if types := (scope.Types{Runner: runner}); typ != nil && !scope.IsNamed(typ, types.Basic(runner.Stack, value)) {
		text = rules.ExprName(typ) + "(" + text + ")"
	}

	issue := rules.Issue{ArgStr1: rules.PackContext2(text, name.Name), ArgInt1: insteadOfVariable}
	fix := runner.Remove(list[0], list[1].Pos()).Then(runner.Replace(addr.Pos(), addr.End(), "new("+text+")"))

	if isLiteral || pure {
		runner.ReportFixable(addr.Pos(), issue, fix)
	} else {
		runner.ReportUnsafeFixable(addr.Pos(), issue, fix)
	}
}

// keeps reports whether a node puts the value of an expression in it somewhere.
func keeps(parent ast.Node) bool {
	switch p := parent.(type) {
	case *ast.AssignStmt, *ast.CompositeLit, *ast.KeyValueExpr, *ast.ReturnStmt, *ast.SendStmt, *ast.ValueSpec:
		return true
	case *ast.CallExpr:
		return scope.IsNamed(p.Fun, "append")
	}

	return false
}

// statementAround returns the list with the statement that the node being visited is in, and its place there: -1
// for one that may run later than the statement before it, or more than once.
func statementAround(stack []ast.Node) ([]ast.Stmt, int) {
	for i, node := range slices.Backward(stack) {
		switch node.(type) {
		case *ast.FuncLit:
			return nil, -1
		case *ast.AssignStmt, *ast.DeclStmt, *ast.DeferStmt, *ast.ExprStmt, *ast.GoStmt, *ast.ReturnStmt, *ast.SendStmt:
			list := flow.List(stack[i-1])
			return list, slices.Index(list, node.(ast.Stmt))
		}
	}

	return nil, -1
}

// declares returns the only variable that a statement declares, with the type and the value that it writes, each of
// which may be nil. The variable is nil for another statement.
func declares(stmt ast.Stmt) (name *ast.Ident, typ, value ast.Expr) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
			name, _ = s.Lhs[0].(*ast.Ident)
			value = s.Rhs[0]
		}
	case *ast.DeclStmt:
		gen := s.Decl.(*ast.GenDecl)
		if gen.Tok != token.VAR || len(gen.Specs) != 1 {
			break
		}

		spec := gen.Specs[0].(*ast.ValueSpec)
		if len(spec.Names) != 1 {
			break
		}

		if len(spec.Values) == 1 {
			value = spec.Values[0]
		}

		return spec.Names[0], spec.Type, value
	}

	return name, nil, value
}

// fitsNew reports whether new with a value, of a type that may be nil, is simpler than a variable. For the literal
// of a struct or a slice, & does the same. A long type, or a new of what new or make gives, is hard to read.
func fitsNew(typ, value ast.Expr) bool {
	switch typ.(type) {
	case nil, *ast.Ident, *ast.SelectorExpr:
	default:
		return false
	}

	switch v := ast.Unparen(value).(type) {
	case nil, *ast.CompositeLit:
		return false
	case *ast.UnaryExpr:
		return v.Op != token.AND
	case *ast.CallExpr:
		return !scope.IsNamed(v.Fun, "make") && !scope.IsNamed(v.Fun, "new")
	}

	return true
}

// isUsedOnce reports whether statements have a name that may be the one of a variable only once.
func isUsedOnce(runner *rules.Runner, list []ast.Stmt, name string) bool {
	uses := 0
	for _, stmt := range list {
		uses += mentions(runner, stmt, name)
	}

	return uses == 1
}

// mentions returns how often a node has a name that may be the one of a variable, and not of a field.
func mentions(runner *rules.Runner, node ast.Node, name string) int {
	count := 0

	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Name == name {
				count++
			}
		case *ast.SelectorExpr:
			if n.Sel.Name == name {
				count--
			}
		case *ast.CompositeLit:
			if setsField(runner, n, name) {
				count--
			}
		}

		return true
	})

	return count
}

// setsField reports whether a literal is one of a struct, and has a value for the field with a name.
func setsField(runner *rules.Runner, lit *ast.CompositeLit, name string) bool {
	types := scope.Types{Runner: runner}

	return slices.ContainsFunc(lit.Elts, func(elt ast.Expr) bool {
		pair, ok := elt.(*ast.KeyValueExpr)
		if !ok || !scope.IsNamed(pair.Key, name) {
			return false
		}

		_, isStruct := types.Underlying(lit.Type).(*ast.StructType)

		return isStruct
	})
}

// hasNew reports whether new takes a value in the node being visited. A line such as //go:build go1.21 takes
// away from a file what the language got later.
func hasNew(runner *rules.Runner) bool {
	file := runner.File.GoVersion
	isRecent := file == "" || version.Compare(file, "go1.26") >= 0

	return isRecent && runner.HasGo(newMinor) && scope.IsPredeclared(runner, "new")
}

// UseNewForFunc reports a function that only returns the address of its parameter. One that other modules may
// call stays: they can be for an older version of Go.
func UseNewForFunc(runner *rules.Runner, node ast.Node) {
	var param, name *ast.Ident

	switch fn := node.(type) {
	case *ast.FuncDecl:
		if fn.Recv == nil && !(fn.Name.IsExported() && runner.Importable()) {
			param, name = addressed(fn.Type, fn.Body), fn.Name
		}
	case *ast.FuncLit:
		if stmt, ok := runner.Parent.(*ast.AssignStmt); ok {
			param = addressed(fn.Type, fn.Body)
			name, _, _ = declares(stmt)
		}
	}

	if param != nil && name != nil && hasNew(runner) {
		runner.Report(name.Pos(), rules.Issue{ArgStr1: rules.PackContext2(param.Name, name.Name), ArgInt1: insteadOfFunc})
	}
}

// addressed returns the parameter of a function that does nothing but return its address, or nil.
func addressed(typ *ast.FuncType, body *ast.BlockStmt) *ast.Ident {
	if body == nil || len(body.List) != 1 || typ.Params.NumFields() != 1 || typ.Results.NumFields() != 1 {
		return nil
	}

	param := typ.Params.List[0]
	result, isPointer := typ.Results.List[0].Type.(*ast.StarExpr)
	ret, returns := body.List[0].(*ast.ReturnStmt)

	if !isPointer || !returns || len(ret.Results) != 1 || len(param.Names) != 1 || !scope.IsSame(result.X, param.Type) {
		return nil
	}

	addr, ok := ret.Results[0].(*ast.UnaryExpr)
	if !ok || addr.Op != token.AND || !scope.IsNamed(addr.X, param.Names[0].Name) {
		return nil
	}

	return param.Names[0]
}
