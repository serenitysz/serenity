package naming

import (
	"go/ast"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type MaxReceiverNameLengthRule struct {
	Severity rules.Severity
	MaxSize  int
}

func (r *MaxReceiverNameLengthRule) Name() string {
	return "max-receiver-name-length"
}

func (r *MaxReceiverNameLengthRule) Targets() []ast.Node {
	return []ast.Node{(*ast.FuncDecl)(nil)}
}

func (r *MaxReceiverNameLengthRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	fn := node.(*ast.FuncDecl)

	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return
	}

	recv := fn.Recv.List[0]

	if len(recv.Names) > 0 && utf8.RuneCountInString(recv.Names[0].Name) > r.MaxSize {
		runner.Report(recv.Pos(), rules.Issue{
			ArgStr1:  rules.PackContext2(recv.Names[0].Name, fn.Name.Name),
			ArgInt1:  uint32(r.MaxSize),
			ID:       rules.MaxReceiverNameLengthID,
			Severity: r.Severity,
		})
	}
}
