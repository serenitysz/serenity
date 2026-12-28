package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxExportedStructs returns the check for files that declare more structs for other packages than limit.
func MaxExportedStructs(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)
		if !runner.Importable() {
			return
		}

		count := 0

		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}

			for _, spec := range gen.Specs {
				if typ, ok := spec.(*ast.TypeSpec); ok && typ.Name.IsExported() && isStruct(typ.Type) {
					count++
				}
			}
		}

		if count > limit {
			runner.Report(file.Package, rules.Issue{ArgInt1: uint32(limit), ArgInt2: uint32(count)})
		}
	}
}

func isStruct(expr ast.Expr) bool {
	_, ok := ast.Unparen(expr).(*ast.StructType)
	return ok
}
