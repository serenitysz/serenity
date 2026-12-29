package linter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
	"github.com/serenitysz/serenity/internal/typetest"
)

// The rules ask scope what a name means and what type a value has, and it answers from the syntax alone. When it
// answers, the type checker must say the same.
func TestScopeAgreesWithTheTypeChecker(t *testing.T) {
	t.Parallel()

	library, o := goldenLibrary(t), &oracle{t: t, answers: map[string]int{}}

	o.checkPackage(library, "names", readSources(t, "testdata/scope"))

	for _, f := range sampled(fixtures(t)) {
		o.checkPackage(library, "golden/"+f.name, f.src)
	}

	for seed, src := range typedMixes(t) {
		o.checkPackage(library, fmt.Sprintf("random/%d", seed), map[string]string{"a.go": src})
	}

	for _, name := range sampled(packagesOfRealCode(library)) {
		o.checkPackage(library, name, library.Sources(t, name))
	}

	for _, question := range []string{"Find", "Is", "Uses", "Of", "Underlying", "Basic", "LockOf"} {
		if o.answers[question] < 50 && !raceDetector {
			t.Errorf("%s was right only %d times", question, o.answers[question])
		}
	}
}

// oracle asks scope about everything in a package.
type oracle struct {
	t       *testing.T
	fset    *token.FileSet
	info    *types.Info
	own     []*types.Package // those of the files, and not one that they import
	runner  *rules.Runner
	stack   []ast.Node
	where   string
	answers map[string]int // how many it got, by function
}

func (o *oracle) checkPackage(library *typetest.Library, name string, src map[string]string) {
	o.t.Helper()

	o.fset = token.NewFileSet()
	o.info = &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
	}

	names := slices.Sorted(maps.Keys(src))
	files := make([]*ast.File, len(names))

	for i, name := range names {
		var err error
		if files[i], err = parser.ParseFile(o.fset, name, src[name], parser.SkipObjectResolution); err != nil {
			return
		}
	}

	// What is wrong has no type, and no answer is wrong.
	o.own = library.Check(o.fset, files, o.info, func(types.Error) {})

	l := New(&rules.Config{}, Options{})
	p := inMemory(l, src)

	for i := range p.files {
		p.files[i].parsing.Do(func() { p.files[i].tree = files[i] })
	}

	for i, file := range files {
		o.where = path.Join(name, names[i])
		o.runner = &rules.Runner{
			File: file, Src: []byte(src[names[i]]), Fset: o.fset, Declaring: l.declaring(p, i, file), Locks: l.locks(p, i),
		}

		o.checkFile(file)
	}
}

func (o *oracle) errorf(n ast.Node, format string, args ...any) {
	o.t.Helper()

	at := o.fset.PositionFor(n.Pos(), false)
	o.t.Errorf("%s:%d:%d: %s", o.where, at.Line, at.Column, fmt.Sprintf(format, args...))
}

func (o *oracle) checkFile(file *ast.File) {
	o.stack = o.stack[:0]

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			o.stack = o.stack[:len(o.stack)-1]
			return true
		}

		o.runner.Stack = o.stack

		switch n := n.(type) {
		case *ast.Ident:
			o.checkName(n)
		case *ast.SelectorExpr:
			o.checkSelector(n)
		case *ast.FuncDecl:
			o.checkUses(n)
		}

		if expr, ok := n.(ast.Expr); ok {
			switch tv := o.info.Types[expr]; {
			case tv.Type == nil || tv.Type == types.Typ[types.Invalid]:
			case tv.IsValue():
				o.checkValue(expr, &tv)
			case tv.IsType():
				o.checkType(expr, tv.Type)
			}
		}

		o.stack = append(o.stack, n)

		return true
	})
}

// checkName asks what declares a name that is not of a field, a method, a package, a label, or in another package.
func (o *oracle) checkName(id *ast.Ident) {
	object := o.info.Uses[id]
	if sel, ok := o.stack[len(o.stack)-1].(*ast.SelectorExpr); ok && sel.Sel == id || object == nil || id.Name == "_" {
		return
	}

	v, isVar := object.(*types.Var)
	if fn, ok := object.(*types.Func); ok && fn.Signature().Recv() != nil || isVar && v.IsField() {
		return
	}

	switch object.(type) {
	case *types.PkgName, *types.Label:
		return
	}

	d, at := scope.Find(o.stack, id)

	file := o.runner.File
	if inFile := slices.Contains(o.own, object.Pkg()) && file.FileStart <= object.Pos() && object.Pos() <= file.FileEnd; inFile != (d != nil) {
		o.errorf(id, "Find(%s) = %v, and it is %v at %v", id.Name, d, object, o.fset.Position(object.Pos()))
		return
	}

	if d == nil {
		return
	}

	o.answers["Find"]++

	if n := o.stack[at]; object.Pos() < n.Pos() || object.Pos() > n.End() {
		o.errorf(id, "Find(%s) is in a %T, and it is %v at %v", id.Name, n, object, o.fset.Position(object.Pos()))
	}

	if isVar && d.Type != nil {
		o.compare(id, "Find("+id.Name+").Type", d.Type, object.Type())
	}
}

// checkSelector asks whether a selector is a name of each package that the file imports.
func (o *oracle) checkSelector(sel *ast.SelectorExpr) {
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}

	of := ""
	if pkg, ok := o.info.Uses[id].(*types.PkgName); ok {
		of = pkg.Imported().Path()
	}

	for _, spec := range o.runner.File.Imports {
		imported := rules.ImportPath(spec)
		is := scope.Is(o.runner, sel, imported, sel.Sel.Name)

		if is {
			o.answers["Is"]++
		}

		// Nothing in the file says that the name of a package is another one than the end of its path.
		if is && of != imported || !is && of == imported && id.Name == rules.ImportName(spec) {
			o.errorf(sel, "Is(%s, %s) = %v, and it is of %q", types.ExprString(sel), imported, is, of)
		}
	}
}

// checkUses asks where a function uses its parameters and its results.
func (o *oracle) checkUses(fn *ast.FuncDecl) {
	if fn.Body == nil {
		return
	}

	// These are left out on purpose: a key can be the name of a field, and what := has can be a new variable.
	skipped := map[*ast.Ident]bool{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok {
				skipped[key] = true
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && n.Tok == token.DEFINE {
					skipped[id] = true
				}
			}
		}

		return true
	})

	for _, list := range []*ast.FieldList{fn.Recv, fn.Type.Params, fn.Type.Results} {
		if list == nil {
			continue
		}

		for _, field := range list.List {
			for _, name := range field.Names {
				o.checkUsesOf(fn, name, skipped)
			}
		}
	}
}

func (o *oracle) checkUsesOf(fn *ast.FuncDecl, name *ast.Ident, skipped map[*ast.Ident]bool) {
	object := o.info.Defs[name]
	if object == nil || name.Name == "_" {
		return
	}

	found := map[*ast.Ident]bool{}

	for use := range scope.Uses(append(slices.Clone(o.stack), fn), fn.Body, name.Name, len(o.stack)) {
		o.answers["Uses"]++
		found[use] = true

		if o.info.Uses[use] != object {
			o.errorf(use, "Uses(%s) has the name of %v", name.Name, o.info.Uses[use])
		}
	}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if use, ok := n.(*ast.Ident); ok && o.info.Uses[use] == object && !found[use] && !skipped[use] {
			o.errorf(use, "Uses(%s) does not have this one", name.Name)
		}

		return true
	})
}

// checkValue asks what type a value has.
func (o *oracle) checkValue(expr ast.Expr, tv *types.TypeAndValue) {
	want, text := first(tv.Type), types.ExprString(expr)

	of := scope.Types{Runner: o.runner}
	if got := of.Of(o.stack, expr); got != nil {
		o.answers["Of"]++
		o.compare(expr, "Of("+text+")", got, want)

		of = scope.Types{Runner: o.runner}
		o.checkUnderlying(expr, "Underlying(Of("+text+"))", of.Underlying(got), want)
	}

	if _, isLit := expr.(*ast.BasicLit); isLit {
		return // its type is that of the place where it is
	}

	of = scope.Types{Runner: o.runner}

	// So is that of another constant without one, but a number is one there too.
	got := of.Basic(o.stack, expr)
	if got == "" || tv.Value != nil && isNumeric(types.Universe.Lookup(got).Type()) == isNumeric(want) || isShift(expr) {
		return
	}

	o.answers["Basic"]++

	if !types.Identical(types.Universe.Lookup(got).Type(), types.Default(want)) {
		o.errorf(expr, "Basic(%s) = %s, and it is %v", text, got, want)
	}
}

// first returns the type of the first result of a call.
func first(typ types.Type) types.Type {
	if results, ok := typ.(*types.Tuple); ok && results.Len() > 0 {
		return results.At(0).Type()
	}

	return typ
}

func isNumeric(typ types.Type) bool {
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsNumeric != 0
}

// isShift reports whether an expression has a literal that is shifted, whose type is that of its place too.
func isShift(expr ast.Expr) (found bool) {
	ast.Inspect(expr, func(n ast.Node) bool {
		if shift, ok := n.(*ast.BinaryExpr); ok && (shift.Op == token.SHL || shift.Op == token.SHR) {
			_, isLit := shift.X.(*ast.BasicLit)
			found = found || isLit
		}

		return !found
	})

	return found
}

// compare compares a type as scope finds it in the source with the right one.
func (o *oracle) compare(n ast.Node, question string, got ast.Expr, want types.Type) {
	if literal, ok := got.(*ast.ArrayType); ok {
		if _, isCounted := literal.Len.(*ast.Ellipsis); isCounted {
			if array, ok := want.Underlying().(*types.Array); ok {
				got, want = literal.Elt, array.Elem() // the source does not say how many
			}
		}
	}

	// A type of another file, or one that scope makes, can be one that the type checker has no answer for.
	if typ := o.typeOf(got); typ != nil && !types.Identical(typ, want) {
		o.errorf(n, "%s = %s, and it is %v", question, types.ExprString(got), want)
	}
}

// typeOf returns the type that an expression of scope stands for, or nil when that is not known.
func (o *oracle) typeOf(expr ast.Expr) types.Type {
	if tv, ok := o.info.Types[expr]; ok {
		if !tv.IsType() || tv.Type == types.Typ[types.Invalid] {
			return nil
		}

		return tv.Type
	}

	switch e := expr.(type) {
	case *ast.StarExpr:
		if elem := o.typeOf(e.X); elem != nil {
			return types.NewPointer(elem)
		}
	case *ast.Ellipsis:
		if elem := o.typeOf(e.Elt); elem != nil {
			return types.NewSlice(elem)
		}
	}

	return nil
}

// checkUnderlying compares what a type stands for with the right one, but for what it is made of.
func (o *oracle) checkUnderlying(n ast.Node, question string, got ast.Expr, want types.Type) {
	var kind types.Type

	switch g := got.(type) {
	case *ast.ArrayType:
		if kind = (*types.Slice)(nil); g.Len != nil {
			kind = (*types.Array)(nil)
		}
	case *ast.Ellipsis:
		kind = (*types.Slice)(nil)
	case *ast.ChanType:
		kind = (*types.Chan)(nil)
	case *ast.FuncType:
		kind = (*types.Signature)(nil)
	case *ast.InterfaceType:
		kind = (*types.Interface)(nil)
	case *ast.MapType:
		kind = (*types.Map)(nil)
	case *ast.StarExpr:
		kind = (*types.Pointer)(nil)
	case *ast.StructType:
		kind = (*types.Struct)(nil)
	case *ast.Ident:
		if rules.IsBasicType(g.Name) {
			kind = (*types.Basic)(nil)
		}
	}

	if kind == nil {
		return // it does not know, or it is a type of another package, or one with type arguments
	}

	o.answers["Underlying"]++

	is := types.Unalias(want)
	if _, isParam := is.(*types.TypeParam); !isParam {
		is = is.Underlying()
	}

	if fmt.Sprintf("%T", is) != fmt.Sprintf("%T", kind) {
		o.errorf(n, "%s = %s, and it is %v", question, types.ExprString(got), want)
	}
}

// checkType asks what a type stands for, and whether it has a lock.
func (o *oracle) checkType(expr ast.Expr, typ types.Type) {
	if _, isUnion := typ.(*types.Union); isUnion {
		return
	}

	text := types.ExprString(expr)

	of := scope.Types{Runner: o.runner}
	o.checkUnderlying(expr, "Underlying("+text+")", of.Underlying(expr), typ)

	full, quick := scope.Types{Runner: o.runner}, scope.Types{Runner: o.runner, Quick: true}
	lock := full.LockOf(expr)

	if lock != "" {
		o.answers["LockOf"]++

		if !holdsLock(typ, map[types.Type]bool{}) {
			o.errorf(expr, "LockOf(%s) = %s, and it has none", text, lock)
		}
	}

	if got := quick.LockOf(expr); got != "" && got != lock {
		o.errorf(expr, "LockOf(%s) = %q, and %q when it is quick", text, lock, got)
	}
}

func holdsLock(typ types.Type, seen map[types.Type]bool) bool {
	if seen[typ] {
		return false
	}

	seen[typ] = true

	switch t := types.Unalias(typ).(type) {
	case *types.Named:
		name := t.Obj()
		if pkg := name.Pkg(); pkg != nil && (pkg.Path() == "sync" || pkg.Path() == "sync/atomic") && name.Exported() {
			return name.Name() != "Locker"
		}

		return holdsLock(t.Underlying(), seen)
	case *types.Array:
		return holdsLock(t.Elem(), seen)
	case *types.Struct:
		for field := range t.Fields() {
			if holdsLock(field.Type(), seen) {
				return true
			}
		}
	}

	return false
}
