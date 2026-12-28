package naming

import (
	"go/ast"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// What a predeclared name is, in the order of the options in the message.
const (
	predeclaredFunction = iota
	predeclaredType
	predeclaredConstant
	notPredeclared
)

// lastBuiltins is the minor version of Go that added clear, max and min.
const lastBuiltins = 21

// NoBuiltinShadowing reports a declaration that takes a name of the language, such as len, from the code
// that can see it.
func NoBuiltinShadowing(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		name := node.(*ast.Ident).Name

		kind := predeclared(name)
		if kind == notPredeclared || isMember(runner) || slices.Contains(allow, name) {
			return
		}

		if (name == "clear" || name == "max" || name == "min") && !runner.HasGo(lastBuiltins) {
			return
		}

		runner.Report(node.Pos(), rules.Issue{ArgStr1: name, ArgInt1: uint32(kind)})
	}
}

// isMember reports whether the name being visited is a field or a method, which only shows after a dot.
func isMember(runner *rules.Runner) bool {
	switch decl := runner.Parent.(type) {
	case *ast.FuncDecl:
		return decl.Recv != nil
	case *ast.Field:
		switch runner.Ancestor(fieldOwner).(type) {
		case *ast.StructType, *ast.InterfaceType:
			return true
		}
	}

	return false
}

func predeclared(name string) int {
	switch name {
	case "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new",
		"panic", "print", "println", "real", "recover":
		return predeclaredFunction
	case "any", "comparable", "error":
		return predeclaredType
	case "false", "iota", "nil", "true":
		return predeclaredConstant
	}

	if rules.IsBasicType(name) {
		return predeclaredType
	}

	return notPredeclared
}
