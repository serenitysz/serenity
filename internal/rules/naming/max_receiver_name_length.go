package naming

import (
	"go/ast"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxReceiverNameLength returns the check for receiver names with more characters than limit.
func MaxReceiverNameLength(limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		fn := node.(*ast.FuncDecl)
		if fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) == 0 {
			return
		}

		if name := fn.Recv.List[0].Names[0]; utf8.RuneCountInString(name.Name) > limit {
			runner.Report(name.Pos(), rules.Issue{
				ArgStr1: rules.PackContext2(name.Name, fn.Name.Name), ArgInt1: uint32(limit),
			})
		}
	}
}
