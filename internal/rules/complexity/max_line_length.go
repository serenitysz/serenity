package complexity

import (
	"bytes"
	"go/ast"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxLineLength returns the check for lines with more characters than limit.
//
// It compares the offsets of consecutive lines, which the scanner recorded while parsing: a search for
// the line feeds, even eight bytes at a time, takes twice as long. Characters are never more than
// bytes, so only a line with too many bytes has its characters counted.
func MaxLineLength(limit int) rules.Check {
	return func(runner *rules.Runner, _ ast.Node) {
		file := runner.TokenFile()

		starts := file.Lines() // the file's own table, not a copy
		start := starts[0]

		for _, next := range starts[1:] {
			if next-start-1 > limit {
				checkLine(runner, start, next, limit)
			}

			start = next
		}

		if end := file.Size(); end-start > limit {
			checkLine(runner, start, end, limit)
		}
	}
}

// checkLine reports the line at the offsets [start, end) of the source when it has too many
// characters, not counting the ones that end it.
func checkLine(runner *rules.Runner, start, end, limit int) {
	line := bytes.TrimSuffix(runner.Src[start:end], []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))

	length := utf8.RuneCount(line)
	if length <= limit {
		return
	}

	// Columns are in bytes. The issue covers what is over the limit.
	over := limit
	if length != len(line) {
		over = runeOffset(line, limit)
	}

	runner.Report(runner.TokenFile().Pos(start+over), rules.Issue{
		EndColumn: uint32(len(line) + 1), ArgInt1: uint32(limit), ArgInt2: uint32(length),
	})
}

// runeOffset returns the offset of the character of line at index n.
func runeOffset(line []byte, n int) int {
	offset := 0

	for range n {
		_, size := utf8.DecodeRune(line[offset:])
		offset += size
	}

	return offset
}
