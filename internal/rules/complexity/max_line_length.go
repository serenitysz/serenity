package complexity

import (
	"bytes"
	"go/ast"
	"go/token"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type CheckMaxLineLengthRule struct {
	Limit    int
	Severity rules.Severity
}

func (c *CheckMaxLineLengthRule) Name() string {
	return "max-line-length"
}

func (c *CheckMaxLineLengthRule) Targets() []ast.Node {
	return []ast.Node{(*ast.File)(nil)}
}

// Run compares the offsets of consecutive lines, which the scanner recorded while parsing: a
// search for the line feeds, even eight bytes at a time, takes twice as long. Characters are
// never more than bytes, so only a line with too many bytes has its characters counted.
func (c *CheckMaxLineLengthRule) Run(runner *rules.Runner, _ ast.Node) {
	if runner.Stopped() {
		return
	}

	tokFile := runner.TokenFile()
	if tokFile == nil {
		return
	}

	starts := tokFile.Lines() // the file's own table, not a copy
	if len(starts) == 0 {
		return
	}

	start := starts[0]

	for _, next := range starts[1:] {
		if next-start-1 > c.Limit && !c.check(runner, tokFile, start, next) {
			return
		}

		start = next
	}

	if end := tokFile.Size(); end-start > c.Limit {
		c.check(runner, tokFile, start, end)
	}
}

// check reports the line at the offsets [start, end) of the source when it has too many
// characters, not counting the ones that end it. It returns false when the run must stop.
func (c *CheckMaxLineLengthRule) check(runner *rules.Runner, tokFile *token.File, start, end int) bool {
	if end > len(runner.Src) {
		return true
	}

	line := bytes.TrimSuffix(runner.Src[start:end], []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))

	length := utf8.RuneCount(line)
	if length <= c.Limit {
		return true
	}

	// Columns are in bytes. The issue covers what is over the limit.
	over := c.Limit
	if length != len(line) {
		over = runeOffset(line, c.Limit)
	}

	return runner.Report(tokFile.Pos(start+over), rules.Issue{
		EndColumn: uint32(len(line) + 1),
		ID:        rules.MaxLineLengthID,
		Severity:  c.Severity,
		ArgInt1:   uint32(c.Limit),
		ArgInt2:   uint32(length),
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
