package bestpractices

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type MaxParamsRule struct {
	Limit    int
	Severity rules.Severity
}

func (r *MaxParamsRule) Name() string {
	return "max-params"
}

func (r *MaxParamsRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (r *MaxParamsRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Type.Params == nil {
		return
	}

	count := 0

	for _, field := range fn.Type.Params.List {
		if len(field.Names) == 0 {
			count++

			continue
		}

		count += len(field.Names)
	}

	if count <= r.Limit {
		return
	}

	runner.Report(fn.Pos(), rules.Issue{
		ArgStr1:  fn.Name.Name,
		ArgInt1:  uint32(r.Limit),
		ArgInt2:  uint32(count),
		ID:       rules.MaxParamsID,
		Severity: r.Severity,
	})
}
