package style

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// concatMinor is the version of Go that brought slices.Concat.
const concatMinor = 22

// newSlice is a slice that starts empty and takes in others.
type newSlice struct {
	typ, value ast.Expr // what it starts with; a variable may have only a type
	parts      []ast.Expr
	from, to   token.Pos
	left       string // what comes before the value in the code that replaces it
}

// UseSlicesConcat reports a new slice that takes in others, one append after the other: in one expression, or in the
// statements right after the declaration of a variable.
func UseSlicesConcat(runner *rules.Runner, node ast.Node) {
	base, part := spread(node)
	if part == nil {
		return
	}

	if outer, _ := spread(runner.Parent); outer == node {
		return // the outer call has all of them
	}

	if _, inner := spread(base); inner != nil {
		value, parts := unnest(node.(*ast.CallExpr))
		reportAppends(runner, newSlice{value: value, parts: parts, from: node.Pos(), to: node.End()})

		return
	}

	list, at := statementAround(runner.Stack)
	if at < 1 {
		return
	}

	name, typ, value := declares(list[at-1])
	if name == nil || !scope.IsNamed(base, name.Name) {
		return
	}

	s := newSlice{typ: typ, from: list[at-1].Pos(), left: name.Name + " := "}
	s.value, s.parts = unnest(value)

	rest := list[at:]

	for ; len(rest) > 0; rest = rest[1:] {
		assign, ok := rest[0].(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || !scope.IsNamed(assign.Lhs[0], name.Name) {
			break
		}

		base, part := spread(assign.Rhs[0])
		if part == nil || !scope.IsNamed(base, name.Name) || mentions(runner, part, name.Name) > 0 {
			return // it takes in something else too
		}

		s.parts, s.to = append(s.parts, part), assign.End()
	}

	// The last append can be the only code that uses the variable, and Go needs one.
	isUsed := func(stmt ast.Stmt) bool { return mentions(runner, stmt, name.Name) > 0 }

	if len(s.parts) > 1 && slices.ContainsFunc(rest, isUsed) {
		reportAppends(runner, s)
	}
}

// spread returns the arguments of append(base, part...), or nil for something else.
func spread(node ast.Node) (base, part ast.Expr) {
	call, ok := node.(*ast.CallExpr)
	if !ok || !call.Ellipsis.IsValid() || len(call.Args) <= 1 || !scope.IsNamed(call.Fun, "append") {
		return nil, nil
	}

	return call.Args[0], call.Args[1] // there are no others in a call with ...
}

// unnest returns a, and then b and c, for append(append(a, b...), c...).
func unnest(expr ast.Expr) (base ast.Expr, parts []ast.Expr) {
	for {
		next, part := spread(expr)
		if part == nil {
			slices.Reverse(parts)
			return expr, parts
		}

		expr, parts = next, append(parts, part)
	}
}

func reportAppends(runner *rules.Runner, s newSlice) {
	typ, isNil := s.typ, true
	if s.value != nil {
		typ, isNil = emptySlice(runner, s.value, s.parts)
	}

	// append copies each part before it reads the next one, and slices.Concat reads all of them first.
	isImpure := func(part ast.Expr) bool { return !scope.IsPure(runner, part) }

	slice, ok := typ.(*ast.ArrayType)
	if !ok || slice.Len != nil || slices.ContainsFunc(s.parts[1:], isImpure) ||
		!runner.HasGo(concatMinor) || !scope.IsPredeclared(runner, "append") {
		return
	}

	isOther := func(part ast.Expr) bool { return !scope.IsSame(slice.Elt, elemOf(runner, part)) }

	var fix *rules.Edit

	if !slices.ContainsFunc(s.parts, isOther) {
		var texts []string
		for _, part := range s.parts {
			texts = append(texts, string(runner.Text(part.Pos(), part.End())))
		}

		text := s.left + "slices.Concat(" + strings.Join(texts, ", ") + ")"
		fix = imports.Add(runner, runner.Replace(s.from, s.to, text), "slices")
	} else if scope.IsNamed(slice.Elt, "byte") || scope.IsNamed(slice.Elt, "uint8") {
		return // append also takes a string there
	}

	issue := rules.Issue{ArgInt1: uint32(len(s.parts))}

	if isNil {
		runner.ReportFixable(s.from, issue, fix)
	} else {
		runner.ReportUnsafeFixable(s.from, issue, fix)
	}
}

// emptySlice returns the type of a new slice without elements, and whether it is nil. The type is nil for
// another value, and for a capacity that is not the one of the parts: more may follow.
func emptySlice(runner *rules.Runner, value ast.Expr, parts []ast.Expr) (typ ast.Expr, isNil bool) {
	switch v := value.(type) {
	case *ast.CompositeLit:
		if len(v.Elts) == 0 {
			return v.Type, false
		}
	case *ast.CallExpr:
		if len(v.Args) == 1 && scope.IsNamed(v.Args[0], "nil") {
			return ast.Unparen(v.Fun), true
		}

		if !scope.IsNamed(v.Fun, "make") || len(v.Args) <= 1 {
			break
		}

		sizes := v.Args[1:]

		length, ok := sizes[0].(*ast.BasicLit)
		if ok && length.Value == "0" && (len(sizes) == 1 || isLengthOf(runner, sizes[1], parts)) {
			return v.Args[0], false
		}
	}

	return nil, false
}

// isLengthOf reports whether an expression is len(a) + len(b) for the parts a and b.
func isLengthOf(runner *rules.Runner, expr ast.Expr, parts []ast.Expr) bool {
	last := len(parts) - 1

	switch e := expr.(type) {
	case *ast.BinaryExpr:
		return e.Op == token.ADD && last > 0 && isLengthOf(runner, e.X, parts[:last]) && isLengthOf(runner, e.Y, parts[last:])
	case *ast.CallExpr:
		return last == 0 && scope.IsNamed(e.Fun, "len") && len(e.Args) == 1 && runner.IsSameCode(e.Args[0], parts[0])
	}

	return false
}

// elemOf returns the type of the elements of a part, or nil when the package does not tell, or when the part has a
// type with a name, which slices.Concat would give to the whole.
func elemOf(runner *rules.Runner, part ast.Expr) ast.Expr {
	types := scope.Types{Runner: runner}

	var typ ast.Expr

	switch p := part.(type) {
	case *ast.CallExpr:
		if typ = p.Fun; !isSliceType(typ) {
			typ = types.Of(runner.Stack, p)
		}
	case *ast.SliceExpr:
		typ = types.Of(runner.Stack, p.X)
	default:
		typ = types.Of(runner.Stack, p)
	}

	switch t := typ.(type) {
	case *ast.ArrayType:
		return t.Elt
	case *ast.Ellipsis:
		return t.Elt
	}

	return nil
}

func isSliceType(typ ast.Expr) bool {
	_, ok := typ.(*ast.ArrayType)
	return ok
}
