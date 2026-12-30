package style

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// Where a block has empty lines, in the order of the options in the message.
const (
	atStart = iota
	atEnd
)

// NoPaddedBlocks reports empty lines after the brace that opens a block and before the one that closes it.
func NoPaddedBlocks(runner *rules.Runner, node ast.Node) {
	block := node.(*ast.BlockStmt)
	start := block.Lbrace + 1

	inside := runner.Text(start, block.Rbrace)

	blanks := leading(inside)
	if len(blanks) == len(inside) {
		return
	}

	if end := trailing(inside); hasEmptyLine(end) {
		runner.ReportFixable(block.Rbrace, rules.Issue{ArgInt1: atEnd},
			withoutEmptyLines(runner, block.Rbrace-token.Pos(len(end)), end))
	}

	// A comment in the line of the brace is about the whole block.
	if bytes.HasPrefix(inside[len(blanks):], []byte("//")) && !bytes.ContainsAny(blanks, "\r\n") {
		comment := bytes.IndexByte(inside, '\n')
		start, inside = start+token.Pos(comment), inside[comment:]
		blanks = leading(inside)
	}

	if len(blanks) < len(inside) && hasEmptyLine(blanks) && !isIndented(runner, block) {
		runner.ReportFixable(block.Lbrace, rules.Issue{ArgInt1: atStart}, withoutEmptyLines(runner, start, blanks))
	}
}

// leading returns the white space that a text starts with.
func leading(text []byte) []byte {
	end := 0
	for end < len(text) && isSpace(text[end]) {
		end++
	}

	return text[:end]
}

// trailing returns the white space that a text ends with.
func trailing(text []byte) []byte {
	start := len(text)
	for start > 0 && isSpace(text[start-1]) {
		start--
	}

	return text[start:]
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// hasEmptyLine reports whether blanks have a line of their own.
func hasEmptyLine(blanks []byte) bool {
	return bytes.IndexByte(blanks, '\n') != bytes.LastIndexByte(blanks, '\n')
}

// withoutEmptyLines returns the edit that leaves blanks, which are at pos, with one line break.
func withoutEmptyLines(runner *rules.Runner, pos token.Pos, blanks []byte) *rules.Edit {
	first, last := bytes.IndexByte(blanks, '\n')+1, bytes.LastIndexByte(blanks, '\n')+1
	return runner.Replace(pos+token.Pos(first), pos+token.Pos(last), "")
}

// isIndented reports whether what opens the block takes several lines and ends in one that is as far to the
// right as the code in the block. An empty line then shows where that code starts.
func isIndented(runner *rules.Runner, block *ast.BlockStmt) bool {
	return len(indentation(runner, block.Lbrace)) > len(indentation(runner, block.Rbrace))
}

// indentation returns the blanks that the line of pos starts with.
func indentation(runner *rules.Runner, pos token.Pos) []byte {
	line := runner.Text(runner.File.FileStart, pos)

	return leading(line[bytes.LastIndexByte(line, '\n')+1:])
}
