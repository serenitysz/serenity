package scope

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// maxTypeSteps bounds how many declarations Types follows, and stops cycles.
const maxTypeSteps = 8

// Types finds the types that the source spells out.
type Types struct {
	Runner *rules.Runner
	// Quick makes LockOf miss the types of other files whose lock is in one of their parts.
	Quick bool
	// Foreign is set when the type comes from a function or method of another package.
	Foreign bool
	steps   int
}

// Of returns the type of expr as written in some declaration, or nil. stack is the path from the file
// down to the node that contains expr.
func (r *Types) Of(stack []ast.Node, expr ast.Expr) ast.Expr {
	if r.steps++; r.steps > maxTypeSteps {
		return nil
	}

	switch e := expr.(type) {
	case *ast.ParenExpr:
		return r.Of(stack, e.X)
	case *ast.CompositeLit:
		return e.Type
	case *ast.TypeAssertExpr:
		return e.Type
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			if typ := r.Of(stack, e.X); typ != nil {
				return &ast.StarExpr{X: typ}
			}
		}
	case *ast.StarExpr:
		if ptr, ok := r.Underlying(r.Of(stack, e.X)).(*ast.StarExpr); ok {
			return ptr.X
		}
	case *ast.IndexExpr:
		return r.Elem(r.Of(stack, e.X))
	case *ast.SelectorExpr:
		return r.Field(r.Of(stack, e.X), e.Sel.Name)
	case *ast.CallExpr:
		return r.result(stack, e)
	case *ast.Ident:
		d, at := r.find(stack, e)

		switch {
		case d == nil:
			return nil
		case d.Type != nil:
			return d.Type
		case d.Value != nil:
			return r.Of(at, d.Value)
		case d.First != nil:
			return r.Of(at, d.First)
		case d.Element != nil:
			return r.Elem(r.Of(at, d.Element))
		}
	}

	return nil
}

// IsOf reports whether expr, in the node being visited, certainly has a type of the package at path, such as
// WaitGroup of sync, or a pointer to it.
func IsOf(runner *rules.Runner, expr ast.Expr, path, name string) bool {
	types := Types{Runner: runner}

	typ := types.Of(runner.Stack, expr)
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	return typ != nil && Is(runner, typ, path, name)
}

// find is Find for the whole package. It returns the path down to the node that has the declaration.
func (r *Types) find(stack []ast.Node, ident *ast.Ident) (*Declaration, []ast.Node) {
	if d, at := Find(stack, ident); d != nil {
		return d, stack[:at+1]
	}

	for file := range r.Runner.FilesDeclaring(ident.Name) {
		if d := InFile(file, ident.Name); d != nil {
			return d, []ast.Node{file}
		}
	}

	return nil, nil
}

// Basic returns the name of the predeclared type, such as string, that expr certainly has, or "".
func (r *Types) Basic(stack []ast.Node, expr ast.Expr) string {
	if r.steps++; r.steps > maxTypeSteps {
		return ""
	}

	switch e := expr.(type) {
	case *ast.BasicLit:
		return defaultTypes[e.Kind]
	case *ast.ParenExpr:
		return r.Basic(stack, e.X)
	case *ast.BinaryExpr:
		if e.Op.Precedence() == token.EQL.Precedence() {
			return "bool"
		}

		if x := r.Basic(stack, e.X); x == r.Basic(stack, e.Y) {
			return x
		}
	case *ast.CallExpr:
		if id, ok := e.Fun.(*ast.Ident); ok && rules.IsBasicType(id.Name) {
			return id.Name
		}
	case *ast.Ident:
		switch e.Name {
		case "true", "false":
			return "bool"
		case "iota":
			return "int"
		}

		if d, at := r.find(stack, e); d != nil && d.Value != nil {
			return r.Basic(at, d.Value)
		}
	}

	if id, ok := r.Of(stack, expr).(*ast.Ident); ok && rules.IsBasicType(id.Name) {
		return id.Name
	}

	return ""
}

var defaultTypes = map[token.Token]string{
	token.INT: "int", token.FLOAT: "float64", token.IMAG: "complex128", token.CHAR: "rune", token.STRING: "string",
}

// Elem returns the type of the elements of typ, a map, a slice or an array.
func (r *Types) Elem(typ ast.Expr) ast.Expr {
	switch t := r.Underlying(typ).(type) {
	case *ast.MapType:
		return t.Value
	case *ast.ArrayType:
		return t.Elt
	}

	return nil
}

// result returns the type of a call: of the first result of a function of the package, or the
// one that make is given.
func (r *Types) result(stack []ast.Node, call *ast.CallExpr) ast.Expr {
	fn, ok := call.Fun.(*ast.Ident)
	if !ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			r.Foreign = r.Foreign || r.isForeign(stack, sel.X)
		}

		return nil
	}

	if fn.Name == "make" && len(call.Args) > 0 {
		return call.Args[0]
	}

	// A local variable may hold another function of the same name.
	if d, at := Find(stack, fn); d != nil && at > 0 {
		return nil
	}

	for file := range r.Runner.FilesDeclaring(fn.Name) {
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Recv != nil || f.Name.Name != fn.Name {
				continue
			}

			if results := f.Type.Results; f.Type.TypeParams == nil && results.NumFields() > 0 {
				return results.List[0].Type
			}

			return nil
		}
	}

	return nil
}

// isForeign reports whether x, in a call x.F(), is another package, or a value with a type of
// another package.
func (r *Types) isForeign(stack []ast.Node, x ast.Expr) bool {
	if id, ok := x.(*ast.Ident); ok {
		if d, _ := Find(stack, id); d == nil && r.packageVar(id.Name) == nil && r.imports(id.Name) {
			return true
		}
	}

	typ := r.Of(stack, x)
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	_, qualified := typ.(*ast.SelectorExpr)

	return qualified
}

// imports reports whether the file imports a package under name, or one whose path ends in it.
func (r *Types) imports(name string) bool {
	return slices.ContainsFunc(r.Runner.File.Imports, func(spec *ast.ImportSpec) bool {
		if spec.Name != nil {
			return spec.Name.Name == name
		}

		return slices.Contains(strings.Split(rules.ImportPath(spec), "/"), name)
	})
}

// Field returns the type of a field that a struct has itself, or nil.
func (r *Types) Field(typ ast.Expr, name string) ast.Expr {
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	st, ok := r.Underlying(typ).(*ast.StructType)
	if !ok {
		return nil
	}

	for _, field := range st.Fields.List {
		for _, id := range field.Names {
			if id.Name == name {
				return field.Type
			}
		}
	}

	return nil
}

func (r *Types) packageVar(name string) ast.Expr {
	for file := range r.Runner.FilesDeclaring(name) {
		if d := InFile(file, name); d != nil {
			return d.Type
		}
	}

	return nil
}

// Underlying follows the names of types declared in the package to what they stand for.
func (r *Types) Underlying(typ ast.Expr) ast.Expr {
	for range maxTypeSteps {
		if paren, ok := typ.(*ast.ParenExpr); ok {
			typ = paren.X
			continue
		}

		id, ok := typ.(*ast.Ident)
		if !ok || rules.IsBasicType(id.Name) {
			return typ
		}

		spec := r.Spec(id.Name)
		if spec == nil {
			if id.Name == "any" || id.Name == "error" {
				return &ast.InterfaceType{}
			}

			return typ
		}

		typ = spec.Type
	}

	return nil
}

// Spec returns the declaration of a type at package level, or nil.
func (r *Types) Spec(name string) *ast.TypeSpec {
	spec, _ := r.spec(name)

	return spec
}

// spec is Spec with the file that has the declaration.
func (r *Types) spec(name string) (*ast.TypeSpec, *ast.File) {
	for file := range r.Runner.FilesDeclaring(name) {
		if spec := specIn(file, name); spec != nil {
			return spec, file
		}
	}

	return nil, nil
}

func specIn(file *ast.File, name string) *ast.TypeSpec {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}

		for _, spec := range gen.Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == name {
				return ts
			}
		}
	}

	return nil
}

// IsSame reports whether two types are written the same, without spelling out what a function, a struct
// or an interface has.
func IsSame(a, b ast.Expr) bool {
	switch a := a.(type) {
	case *ast.Ident:
		return IsNamed(b, a.Name)
	case *ast.SelectorExpr:
		b, ok := b.(*ast.SelectorExpr)
		return ok && a.Sel.Name == b.Sel.Name && IsSame(a.X, b.X)
	case *ast.StarExpr:
		b, ok := b.(*ast.StarExpr)
		return ok && IsSame(a.X, b.X)
	case *ast.IndexExpr:
		b, ok := b.(*ast.IndexExpr)
		return ok && IsSame(a.X, b.X) && IsSame(a.Index, b.Index)
	case *ast.ArrayType:
		b, ok := b.(*ast.ArrayType)
		return ok && a.Len == nil && b.Len == nil && IsSame(a.Elt, b.Elt)
	case *ast.MapType:
		b, ok := b.(*ast.MapType)
		return ok && IsSame(a.Key, b.Key) && IsSame(a.Value, b.Value)
	case *ast.ChanType:
		b, ok := b.(*ast.ChanType)
		return ok && a.Dir == b.Dir && IsSame(a.Value, b.Value)
	}

	return false
}
