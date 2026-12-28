package naming

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoGenericReceiverNames reports a receiver called this or self, or _.
func NoGenericReceiverNames(runner *rules.Runner, node ast.Node) {
	id, typ := receiver(node.(*ast.FuncDecl))

	switch {
	case id == nil:
	case id.Name == "_":
		runner.ReportFixable(id.Pos(), rules.Issue{ArgStr1: id.Name, ArgInt1: 1},
			runner.Replace(id.Pos(), node.(*ast.FuncDecl).Recv.List[0].Type.Pos(), ""))
	case isGeneric(id.Name) && typ != "":
		runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, typ)})
	}
}

func isGeneric(name string) bool { return name == "_" || name == "this" || name == "self" }

// receiverName is the name of the receiver in a method, and that of its type.
type receiverName struct{ typ, name string }

// UseConsistentReceiverNames reports the receivers that do not have the name that most methods of the
// type in the file give theirs.
func UseConsistentReceiverNames(runner *rules.Runner, node ast.Node) {
	file := node.(*ast.File)
	if isConsistent(file) {
		return
	}

	counts, usual := map[receiverName]int{}, map[string]string{} // by type

	for _, decl := range file.Decls {
		if id, typ := namedReceiver(decl); id != nil {
			counts[receiverName{typ, id.Name}]++

			if counts[receiverName{typ, id.Name}] > counts[receiverName{typ, usual[typ]}] {
				usual[typ] = id.Name
			}
		}
	}

	for _, decl := range file.Decls {
		if id, typ := namedReceiver(decl); id != nil && id.Name != usual[typ] {
			runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, usual[typ])})
		}
	}
}

// isConsistent reports whether the receivers of each type have one name, as they do in most files.
func isConsistent(file *ast.File) bool {
	const typesHint = 64 // more than nearly any file has, so that the list stays on the stack

	first := make([]receiverName, 0, typesHint)

	for _, decl := range file.Decls {
		id, typ := namedReceiver(decl)
		if id == nil {
			continue
		}

		// The methods of a type are often together.
		i := len(first) - 1
		for i >= 0 && first[i].typ != typ {
			i--
		}

		if i < 0 {
			first = append(first, receiverName{typ, id.Name})
		} else if first[i].name != id.Name {
			return false
		}
	}

	return true
}

// namedReceiver is receiver for any declaration, and only for a name that says something of the type.
func namedReceiver(decl ast.Decl) (id *ast.Ident, typ string) {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return nil, ""
	}

	if id, typ = receiver(fn); id == nil || isGeneric(id.Name) {
		return nil, ""
	}

	return id, typ
}

// receiver returns the name of the receiver of a method, or nil without one, and that of its type.
func receiver(fn *ast.FuncDecl) (id *ast.Ident, typ string) {
	if fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) != 1 {
		return nil, ""
	}

	return fn.Recv.List[0].Names[0], rules.ReceiverType(fn)
}
