package complexity

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type MaxFuncLinesRule struct {
	Limit    int
	Severity rules.Severity
}

func (c *MaxFuncLinesRule) Name() string {
	return "max-func-lines"
}

func (c *MaxFuncLinesRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (c *MaxFuncLinesRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Body == nil {
		return
	}

	tokFile := runner.TokenFile()
	if tokFile == nil {
		return
	}

	linesCount := tokFile.PositionFor(fn.End(), false).Line - tokFile.PositionFor(fn.Pos(), false).Line + 1

	if linesCount <= c.Limit {
		return
	}

	runner.Report(fn.Pos(), rules.Issue{
		ArgStr1:  fn.Name.Name,
		ArgInt1:  uint32(c.Limit),
		ArgInt2:  uint32(linesCount),
		ID:       rules.MaxFuncLinesID,
		Severity: c.Severity,
	})
}
