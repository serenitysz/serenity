package complexity

import (
	"go/ast"
	"go/token"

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

// Run compares the offsets of consecutive lines, in bytes without the line feed. The scanner
// recorded them while parsing, so this never reads the source again: a search for the line
// feeds, even eight bytes at a time, takes twice as long.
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
		if length := next - start - 1; length > c.Limit && !c.report(runner, tokFile.Pos(start), length) {
			return
		}

		start = next
	}

	if length := lastLineLength(tokFile, tokFile.Size()-start); length > c.Limit {
		c.report(runner, tokFile.Pos(start), length)
	}
}

func (c *CheckMaxLineLengthRule) report(runner *rules.Runner, pos token.Pos, length int) bool {
	return runner.Report(pos, rules.Issue{
		ID:       rules.MaxLineLengthID,
		Severity: c.Severity,
		ArgInt1:  uint32(c.Limit),
		ArgInt2:  uint32(length),
	})
}

// lastLineLength measures the file's last line, size bytes with its line feed, from the
// position of its end. That counts the
// line feed that ends the file, unless a //line directive gives the end another line number.
func lastLineLength(tokFile *token.File, size int) int {
	eof := tokFile.Position(tokFile.Pos(tokFile.Size()))
	if eof.Line == tokFile.LineCount() {
		return eof.Column - 1
	}

	return max(size-1, 0)
}
