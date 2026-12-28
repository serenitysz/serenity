package style

import (
	"bytes"
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// What is wrong with the types of a list, in the order of the options in the messages.
const (
	repeatedType = iota
	sharedType
)

// UseParamTypeStyle returns the check for the parameters whose types are not written in a style: short for
// a, b int, and full for a int, b int.
func UseParamTypeStyle(style string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		useTypeStyle(runner, node.(*ast.FuncType).Params, style)
	}
}

// UseResultTypeStyle is UseParamTypeStyle for results.
func UseResultTypeStyle(style string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		if results := node.(*ast.FuncType).Results; results != nil {
			useTypeStyle(runner, results, style)
		}
	}
}

func useTypeStyle(runner *rules.Runner, fields *ast.FieldList, style string) {
	switch style {
	case "short":
		reportRepeated(runner, fields.List)
	case "full":
		reportShared(runner, fields.List)
	}
}

func reportRepeated(runner *rules.Runner, fields []*ast.Field) {
	for len(fields) > 0 {
		same := 1
		for same < len(fields) && repeatsType(runner, fields[same-1], fields[same]) {
			same++
		}

		if same > 1 {
			names := append(fields[0].Names[:1:1], fields[same-1].Names...)
			runner.ReportFixable(names[0].Pos(), typesOf(names, repeatedType), withoutTypes(runner, fields[:same-1]))
		}

		fields = fields[same:]
	}
}

func reportShared(runner *rules.Runner, fields []*ast.Field) {
	for _, field := range fields {
		if len(field.Names) > 1 {
			runner.ReportFixable(field.Pos(), typesOf(field.Names, sharedType), withTypes(runner, field))
		}
	}
}

// typesOf returns the issue with the types of names.
func typesOf(names []*ast.Ident, wrong uint32) rules.Issue {
	return rules.Issue{ArgStr1: rules.PackContext2(names[0].Name, names[len(names)-1].Name), ArgInt1: wrong}
}

// repeatsType reports whether a field has the type of the one before it, in the same line. In a line of its own, a
// field is easier to read with its type.
func repeatsType(runner *rules.Runner, before, field *ast.Field) bool {
	return len(field.Names) > 0 && runner.IsSameCode(before.Type, field.Type) &&
		runner.Line(before.End()) == runner.Line(field.Pos())
}

// withoutTypes returns the edits that leave only the names of fields.
func withoutTypes(runner *rules.Runner, fields []*ast.Field) *rules.Edit {
	drop := func(field *ast.Field) *rules.Edit {
		return runner.Replace(field.Names[len(field.Names)-1].End(), field.Type.End(), "")
	}

	fix := drop(fields[0])
	for _, field := range fields[1:] {
		fix = fix.Then(drop(field))
	}

	return fix
}

// withTypes returns the edits that write the type of a field after each of its names. It is nil for a type of
// several lines, or with a comment, which are not there to be repeated.
func withTypes(runner *rules.Runner, field *ast.Field) *rules.Edit {
	typ := runner.Text(field.Type.Pos(), field.Type.End())
	if rules.HasComment(typ) || bytes.IndexByte(typ, '\n') >= 0 {
		return nil
	}

	add := func(name *ast.Ident) *rules.Edit { return runner.Replace(name.End(), name.End(), " "+string(typ)) }

	fix := add(field.Names[0])
	for _, name := range field.Names[1 : len(field.Names)-1] {
		fix = fix.Then(add(name))
	}

	return fix
}
