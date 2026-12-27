package correctness

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// maxTypeSteps bounds how many declarations typeOf and isInterface follow, and stops cycles.
const maxTypeSteps = 8

// mayBeInterface reports whether expr has an interface type, from the declarations of the
// package, or is the result of another package's function, whose type nothing here tells:
// v == true does not simplify to v then, since an interface is not a condition.
func mayBeInterface(runner *rules.Runner, expr ast.Expr) bool {
	r := typeReader{runner: runner}

	switch t := r.underlying(r.typeOf(runner.Stack, expr)).(type) {
	case *ast.InterfaceType:
		return true
	case nil:
		return r.foreign
	default:
		_, qualified := t.(*ast.SelectorExpr)
		return qualified
	}
}

// typeReader finds the types that the source spells out.
type typeReader struct {
	runner *rules.Runner
	steps  int
	// foreign is set when the type comes from a function or method of another package.
	foreign bool
}

// typeOf returns the type of expr as written in some declaration, or nil. stack is the path
// from the file down to the node that contains expr.
func (r *typeReader) typeOf(stack []ast.Node, expr ast.Expr) ast.Expr {
	if r.steps++; r.steps > maxTypeSteps {
		return nil
	}

	switch e := expr.(type) {
	case *ast.ParenExpr:
		return r.typeOf(stack, e.X)
	case *ast.CompositeLit:
		return e.Type
	case *ast.TypeAssertExpr:
		return e.Type
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			if typ := r.typeOf(stack, e.X); typ != nil {
				return &ast.StarExpr{X: typ}
			}
		}
	case *ast.StarExpr:
		if ptr, ok := r.underlying(r.typeOf(stack, e.X)).(*ast.StarExpr); ok {
			return ptr.X
		}
	case *ast.IndexExpr:
		return r.elem(r.typeOf(stack, e.X))
	case *ast.SelectorExpr:
		return r.field(r.typeOf(stack, e.X), e.Sel.Name)
	case *ast.CallExpr:
		return r.result(stack, e)
	case *ast.Ident:
		d, at := findDeclaration(stack, e)

		switch {
		case d == nil:
			return r.packageVar(e.Name)
		case d.typ != nil:
			return d.typ
		case d.value != nil:
			return r.typeOf(stack[:at+1], d.value)
		case d.first != nil:
			return r.typeOf(stack[:at+1], d.first)
		case d.element != nil:
			return r.elem(r.typeOf(stack[:at+1], d.element))
		}
	}

	return nil
}

// elem returns the type of the elements of typ, a map, a slice or an array.
func (r *typeReader) elem(typ ast.Expr) ast.Expr {
	switch t := r.underlying(typ).(type) {
	case *ast.MapType:
		return t.Value
	case *ast.ArrayType:
		return t.Elt
	}

	return nil
}

// result returns the type of a call: of the first result of a function of the package, or the
// one that make is given.
func (r *typeReader) result(stack []ast.Node, call *ast.CallExpr) ast.Expr {
	fn, ok := call.Fun.(*ast.Ident)
	if !ok {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			r.foreign = r.foreign || r.isForeign(stack, sel.X)
		}

		return nil
	}

	if fn.Name == "make" && len(call.Args) > 0 {
		return call.Args[0]
	}

	// A local variable may hold another function of the same name.
	if d, at := findDeclaration(stack, fn); d != nil && at > 0 {
		return nil
	}

	for file := range r.runner.FilesDeclaring(fn.Name) {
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
func (r *typeReader) isForeign(stack []ast.Node, x ast.Expr) bool {
	if id, ok := x.(*ast.Ident); ok {
		if d, _ := findDeclaration(stack, id); d == nil && r.packageVar(id.Name) == nil && r.imports(id.Name) {
			return true
		}
	}

	typ := r.typeOf(stack, x)
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	_, qualified := typ.(*ast.SelectorExpr)

	return qualified
}

// imports reports whether the file imports a package under name, or one whose path ends in it.
func (r *typeReader) imports(name string) bool {
	return slices.ContainsFunc(r.runner.File.Imports, func(spec *ast.ImportSpec) bool {
		if spec.Name != nil {
			return spec.Name.Name == name
		}

		return slices.Contains(strings.Split(rules.ImportPath(spec), "/"), name)
	})
}

func (r *typeReader) field(typ ast.Expr, name string) ast.Expr {
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ptr.X
	}

	st, ok := r.underlying(typ).(*ast.StructType)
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

func (r *typeReader) packageVar(name string) ast.Expr {
	for file := range r.runner.FilesDeclaring(name) {
		if d := declarationInFile(file, name); d != nil {
			return d.typ
		}
	}

	return nil
}

// underlying follows the names of types declared in the package to what they stand for.
func (r *typeReader) underlying(typ ast.Expr) ast.Expr {
	for range maxTypeSteps {
		if paren, ok := typ.(*ast.ParenExpr); ok {
			typ = paren.X
			continue
		}

		id, ok := typ.(*ast.Ident)
		if !ok || rules.IsBasicType(id.Name) {
			return typ
		}

		spec := r.typeSpec(id.Name)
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

func (r *typeReader) typeSpec(name string) *ast.TypeSpec {
	for file := range r.runner.FilesDeclaring(name) {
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
	}

	return nil
}
