package correctness

import (
	"bytes"
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
)

type EmptyBlockRule struct {
	Severity rules.Severity
}

func (r *EmptyBlockRule) Name() string {
	return "empty-block"
}

func (r *EmptyBlockRule) Targets() []ast.Node {
	return []ast.Node{(*ast.BlockStmt)(nil)}
}

func (r *EmptyBlockRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.Stopped() {
		return
	}

	spec := node.(*ast.BlockStmt)

	if len(spec.List) == 0 && !isSelectBody(runner.Parent) && !holdsComment(runner, spec) {
		runner.Report(spec.Pos(), rules.Issue{
			ArgStr1:  rules.CurrentFunctionName(runner),
			ID:       rules.EmptyBlockID,
			Severity: r.Severity,
		})
	}
}

// isSelectBody reports whether the block's parent is a select: select {} blocks forever, and
// there is nothing to write in it.
func isSelectBody(parent ast.Node) bool {
	_, ok := parent.(*ast.SelectStmt)
	return ok
}

// holdsComment reports whether a block without statements has a comment between its braces.
// It looks at the source, since comments are only parsed in files that need them: with no
// statement there, a slash can only start a comment. A block whose braces are not where the
// source has them, such as one a fix built, holds none.
func holdsComment(runner *rules.Runner, block *ast.BlockStmt) bool {
	src := runner.Src
	open := int(block.Lbrace - runner.File.FileStart)
	end := int(block.Rbrace - runner.File.FileStart)

	if open < 0 || end <= open || end >= len(src) || src[open] != '{' || src[end] != '}' {
		return false
	}

	return bytes.IndexByte(src[open+1:end], '/') >= 0
}
