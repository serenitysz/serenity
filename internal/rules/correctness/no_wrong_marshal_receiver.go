package correctness

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The messages of NoWrongMarshalReceiver.
const (
	onlyForPointers = iota
	readsIntoCopy
)

// NoWrongMarshalReceiver reports a method such as MarshalJSON that is of a pointer, which the encoder does
// not call for a value that has no address, and one such as UnmarshalJSON that decodes into a copy.
func NoWrongMarshalReceiver(runner *rules.Runner, node ast.Node) {
	fn := node.(*ast.FuncDecl)
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return
	}

	name := fn.Name.Name
	format, encodes := strings.CutPrefix(name, "Marshal")

	if !encodes {
		var decodes bool
		if format, decodes = strings.CutPrefix(name, "Unmarshal"); !decodes {
			return
		}
	}

	switch format {
	case "JSON", "Text", "XML", "YAML":
	default:
		return
	}

	_, isPointer := fn.Recv.List[0].Type.(*ast.StarExpr)
	if isPointer != encodes {
		return
	}

	kind := uint32(onlyForPointers)

	if encodes {
		types := scope.Types{Runner: runner}
		if types.LockOf(&ast.Ident{Name: rules.ReceiverType(fn)}) != "" {
			return // a copy of it would be worse
		}
	} else if kind = readsIntoCopy; !fillsReceiver(fn) {
		return
	}

	runner.Report(fn.Recv.List[0].Type.Pos(), rules.Issue{ArgStr1: name, ArgInt1: kind})
}

// fillsReceiver reports whether a method gives its receiver, or a field of it, a new value or its address to
// something that may. One such as a map or a function needs neither.
func fillsReceiver(fn *ast.FuncDecl) (found bool) {
	if len(fn.Recv.List[0].Names) == 0 || fn.Body == nil {
		return false
	}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		list := targets(n)
		if x, ok := n.(*ast.UnaryExpr); ok && x.Op == token.AND {
			list = []ast.Expr{x.X}
		}

		for _, x := range list {
			id, _ := changed(x)
			found = found || id != nil && id.Name == fn.Recv.List[0].Names[0].Name
		}

		return !found
	})

	return found
}
