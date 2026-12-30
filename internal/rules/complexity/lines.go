package complexity

import (
	"bytes"
	"go/token"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// The kinds of lines that a limit can leave out.
const (
	Comments   = "comments"
	BlankLines = "blank-lines"
)

// namesOf returns the kinds of lines in skip as a message has them.
func namesOf(skip []string) string {
	return strings.ReplaceAll(strings.Join(skip, " and "), "-", " ")
}

// linesWithout returns how many lines there are but for the kinds in skip.
func linesWithout(skip []string, lines rules.LineCount) int {
	count := lines.Code
	if !slices.Contains(skip, Comments) {
		count += lines.Comments
	}

	if !slices.Contains(skip, BlankLines) {
		count += lines.Blank
	}

	return count
}

// linesOfFile returns countLines for all of the file, which several rules ask for.
func linesOfFile(runner *rules.Runner) rules.LineCount {
	if runner.FileLines.Code == 0 { // the one of the package clause is there once they are counted
		runner.FileLines = countLines(runner, runner.File.FileStart, runner.File.FileEnd)
	}

	return runner.FileLines
}

// countLines counts the lines between two positions, the last of which is not at the start of a line. Without the
// comments of the syntax tree, they are code.
func countLines(runner *rules.Runner, from, to token.Pos) rules.LineCount {
	src, at := runner.Src[:runner.Offset(to)], int(runner.Offset(from))
	at = len(src) - len(bytes.TrimPrefix(src[at:], []byte("\ufeff"))) // a byte order mark is not code

	// The scanner knows where the lines are.
	starts := runner.TokenFile().Lines()
	next, _ := slices.BinarySearch(starts, at+1)
	counter := lineCounter{src: src, starts: starts[next:], at: at}

	for _, group := range runner.File.Comments {
		if group.Pos() < from || group.Pos() >= to {
			continue
		}

		for _, comment := range group.List {
			start := int(runner.Offset(comment.Pos()))

			counter.read(start, true)
			counter.read(start+commentLength(src[start:]), false)
		}
	}

	counter.read(len(src), true)
	counter.end(true)

	return counter.LineCount
}

// lineCounter counts the lines of a text that it reads in parts, each of them code or a comment.
type lineCounter struct {
	rules.LineCount
	src    []byte
	starts []int // of the lines after the one that has at
	at     int   // where the next part starts

	hasCode, hasComment bool // in the part of the line before it
}

// read reads the part up to an offset.
func (c *lineCounter) read(to int, isCode bool) {
	has := &c.hasComment
	if isCode {
		has = &c.hasCode
	}

	for len(c.starts) > 0 && c.starts[0] <= to {
		*has = *has || !isBlank(c.src[c.at:c.starts[0]])
		c.end(isCode)
		c.at, c.starts = c.starts[0], c.starts[1:]
	}

	*has = *has || !isBlank(c.src[c.at:to])
	c.at = to
}

// end counts a line, whose end is in code or in a comment.
func (c *lineCounter) end(inCode bool) {
	switch {
	case c.hasCode && c.hasComment:
		c.Code++
		c.Both++
	case c.hasCode:
		c.Code++
	case c.hasComment:
		c.Comments++
	case inCode:
		c.Blank++
	}

	c.hasCode, c.hasComment = false, false
}

// isBlank reports whether a line only has white space.
func isBlank(line []byte) bool {
	for _, c := range line {
		if c > ' ' && c < utf8.RuneSelf {
			return false
		}

		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return len(bytes.TrimSpace(line)) == 0
		}
	}

	return true
}

// commentLength returns the length of the comment that src starts with. The syntax tree has its text without the
// carriage returns, so its end there is not that of the source.
func commentLength(src []byte) int {
	const open, end = "/*", "*/"

	if bytes.HasPrefix(src, []byte(open)) {
		return len(open) + bytes.Index(src[len(open):], []byte(end)) + len(end)
	}

	if i := bytes.IndexByte(src, '\n'); i >= 0 {
		return i
	}

	return len(src)
}
