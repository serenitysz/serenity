package correctness

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoEmptyBlocks reports a block without statements or comments that seems to miss something.
func NoEmptyBlocks(runner *rules.Runner, node ast.Node) {
	block := node.(*ast.BlockStmt)

	if len(block.List) == 0 && !isMeantEmpty(runner) && !holdsComment(runner, block) {
		runner.Report(block.Pos(), rules.Issue{ArgStr1: rules.CurrentFunctionName(runner)})
	}
}

// isMeantEmpty reports whether nothing is missing from the block being visited when it is
// empty. select {} blocks forever. A function may have nothing to do: an interface asks for it,
// or a caller wants one. A loop may do its work in its header, as in for next() {}, or drain a
// channel; only one over elements that are known to do nothing is worth a report.
func isMeantEmpty(runner *rules.Runner) bool {
	switch parent := runner.Parent.(type) {
	case *ast.SelectStmt, *ast.FuncDecl, *ast.FuncLit:
		return true
	case *ast.ForStmt:
		return parent.Init != nil || parent.Cond != nil || parent.Post != nil
	case *ast.RangeStmt:
		types := scope.Types{Runner: runner}

		return parent.Tok == token.ASSIGN || types.Elem(types.Of(runner.Stack, parent.X)) == nil
	}

	return false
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

	return bytes.IndexByte(rules.WithoutSuppressions(src[open+1:end]), '/') >= 0
}
