package style

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

const space = " \t\r\n"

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
	if len(bytes.Trim(inside, space)) == 0 {
		return
	}

	end := inside[len(bytes.TrimRight(inside, space)):]
	if hasEmptyLine(end) {
		runner.ReportFixable(block.Rbrace, rules.Issue{ArgInt1: atEnd},
			withoutEmptyLines(runner, block.Rbrace-token.Pos(len(end)), end))
	}

	// A comment in the line of the brace is about the whole block.
	if bytes.HasPrefix(bytes.TrimLeft(inside, " \t"), []byte("//")) {
		comment := bytes.IndexByte(inside, '\n')
		start, inside = start+token.Pos(comment), inside[comment:]
	}

	code := bytes.TrimLeft(inside, space)
	if blanks := inside[:len(inside)-len(code)]; len(code) > 0 && hasEmptyLine(blanks) && !isIndented(runner, block) {
		runner.ReportFixable(block.Lbrace, rules.Issue{ArgInt1: atStart}, withoutEmptyLines(runner, start, blanks))
	}
}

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
	line = line[bytes.LastIndexByte(line, '\n')+1:]

	return line[:len(line)-len(bytes.TrimLeft(line, space))]
}
