package scope

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// maxLockDepth is how many types, one in the other, LockOf looks into.
const maxLockDepth = 3

// LockOf returns the type that a copy of a value breaks, such as sync.Mutex, when that is the type of the
// value or of a part of it, or "". It is one of the packages sync and sync/atomic.
func (r *Types) LockOf(typ ast.Expr) string { return r.lockOf(typ, r.Runner.File, nil, maxLockDepth) }

// lockOf is LockOf for a type in file, in the declaration of one with the type parameters params.
func (r *Types) lockOf(typ ast.Expr, file *ast.File, params *ast.FieldList, depth int) string {
	switch t := typ.(type) {
	case *ast.ParenExpr:
		return r.lockOf(t.X, file, params, depth)
	case *ast.IndexExpr:
		return r.lockOf(t.X, file, params, depth) // atomic.Pointer[T]
	case *ast.IndexListExpr:
		return r.lockOf(t.X, file, params, depth)
	case *ast.ArrayType:
		if t.Len != nil {
			return r.lockOf(t.Elt, file, params, depth)
		}
	case *ast.SelectorExpr:
		return lockNamed(file, t)
	case *ast.StructType:
		for _, field := range t.Fields.List {
			if lock := r.lockOf(field.Type, file, params, depth); lock != "" {
				return lock
			}
		}
	case *ast.Ident:
		if depth == 0 || rules.IsBasicType(t.Name) || inFields(t.Name, params) != nil {
			return ""
		}

		spec, file := specIn(r.Runner.File, t.Name), r.Runner.File
		if spec == nil && (!r.Quick || r.Runner.Locks != nil && r.Runner.Locks(t.Name)) {
			spec, file = r.spec(t.Name)
		}

		if spec == nil {
			return ""
		}

		lock := r.lockOf(spec.Type, file, spec.TypeParams, depth-1)
		if _, at := Find(r.Runner.Stack, t); lock != "" && depth == maxLockDepth && at > 0 {
			return "" // a type parameter, or a type of the function
		}

		return lock
	}

	return ""
}

func lockNamed(file *ast.File, typ *ast.SelectorExpr) string {
	pkg, ok := typ.X.(*ast.Ident)
	if !ok {
		return ""
	}

	path := ""

	switch typ.Sel.Name {
	case "Cond", "Map", "Mutex", "Once", "Pool", "RWMutex", "WaitGroup":
		path = "sync"
	case "Bool", "Int32", "Int64", "Pointer", "Uint32", "Uint64", "Uintptr", "Value":
		path = "sync/atomic"
	}

	if path == "" || !imports(file, path, pkg.Name) {
		return ""
	}

	return pkg.Name + "." + typ.Sel.Name
}
