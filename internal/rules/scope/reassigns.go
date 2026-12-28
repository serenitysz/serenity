package scope

import "go/ast"

// switchOfCase is how far above a case its switch is: between both is the block with the cases.
const switchOfCase = 2

// Reassigns reports whether the :=, which is the last node of stack, only gives another value to the variable
// with the name of id: a := does not declare the names that its block has already.
func Reassigns(stack []ast.Node, id *ast.Ident) bool {
	at := len(stack) - 1
	if _, ok := stack[at].(*ast.AssignStmt); !ok {
		return false // the names of a range are in a block of their own
	}

	// A label is not a block.
	for at--; isLabel(stack[at]); at-- {
	}

	name, use := id.Name, id.Pos()

	switch block := stack[at].(type) {
	case *ast.BlockStmt:
		return firstIn(block.List, name, use) != nil || isParam(stack[at-1], name)
	case *ast.CommClause:
		return firstIn(block.Body, name, use) != nil || before(block.Comm, name, use) != nil
	case *ast.CaseClause:
		// Each case of switch v := x.(type) has a v of its own.
		types, ok := stack[at-switchOfCase].(*ast.TypeSwitchStmt)
		return firstIn(block.Body, name, use) != nil || ok && isSymbol(types, name)
	}

	return false // what an if, a for or a switch starts with is in a block of its own
}

func isLabel(node ast.Node) bool {
	_, ok := node.(*ast.LabeledStmt)
	return ok
}

// isParam reports whether a function has a parameter, a result or a receiver with a name. They are in the block
// of its body.
func isParam(fn ast.Node, name string) bool {
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		return inFields(name, fn.Recv, fn.Type.Params, fn.Type.Results) != nil
	case *ast.FuncLit:
		return inFields(name, fn.Type.Params, fn.Type.Results) != nil
	}

	return false
}
