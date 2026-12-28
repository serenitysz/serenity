package style

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoNestedStructs reports a field of a declared type whose own type is a struct without a name. A group of
// fields with a lock does not count, since it shows what the lock is for.
func NoNestedStructs(runner *rules.Runner, node ast.Node) {
	if len(node.(*ast.StructType).Fields.List) == 0 {
		return
	}

	var field *ast.Field

	for i := 1; ; i++ {
		switch above := runner.Ancestor(i).(type) {
		case *ast.ArrayType, *ast.ChanType, *ast.FieldList, *ast.MapType, *ast.ParenExpr, *ast.StarExpr, *ast.StructType:
			continue
		case *ast.Field:
			if _, ok := runner.Ancestor(i + rules.Grandparent).(*ast.StructType); !ok {
				return // a parameter
			}

			if field == nil {
				field = above
			}

			continue
		case *ast.TypeSpec:
			types := scope.Types{Runner: runner}

			if field != nil && field.Names[0].Name != "_" && types.LockOf(node.(*ast.StructType)) == "" {
				runner.Report(field.Pos(), rules.Issue{ArgStr1: field.Names[0].Name})
			}
		}

		return
	}
}
