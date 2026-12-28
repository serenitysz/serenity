package complexity

import (
	"bytes"
	"go/token"
	"slices"
	"strings"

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

// linesWithout returns how many lines there are between two positions but for the kinds in skip.
func linesWithout(skip []string, runner *rules.Runner, from, to token.Pos) int {
	lines := countLines(runner, from, to)

	count := lines.code
	if !slices.Contains(skip, Comments) {
		count += lines.comments
	}

	if !slices.Contains(skip, BlankLines) {
		count += lines.blank
	}

	return count
}

// lines has how many lines have code, how many of these also have a comment, how many only have comments, and how
// many are blank, also those in a string. The blank ones in a comment are none of these.
type lines struct{ code, both, comments, blank int }

// countLines counts the lines between two positions. Without the comments of the syntax tree, they are code.
func countLines(runner *rules.Runner, from, to token.Pos) (count lines) {
	var hasCode, hasComment bool

	read := func(text []byte, has *bool) {
		for {
			line, rest, ended := bytes.Cut(text, []byte("\n"))
			*has = *has || len(bytes.TrimSpace(line)) > 0

			if !ended {
				return
			}

			switch {
			case hasCode && hasComment:
				count.code++
				count.both++
			case hasCode:
				count.code++
			case hasComment:
				count.comments++
			case has == &hasCode:
				count.blank++
			}

			hasCode, hasComment, text = false, false, rest
		}
	}

	src, at := runner.Src[:runner.Offset(to)], int(runner.Offset(from))
	at = len(src) - len(bytes.TrimPrefix(src[at:], []byte("\ufeff"))) // a byte order mark is not code

	for _, group := range runner.File.Comments {
		if group.Pos() < from || group.Pos() >= to {
			continue
		}

		for _, comment := range group.List {
			start := int(runner.Offset(comment.Pos()))
			end := start + commentLength(src[start:])

			read(src[at:start], &hasCode)
			read(src[start:end], &hasComment)

			at = end
		}
	}

	read(src[at:], &hasCode)

	if !bytes.HasSuffix(src, []byte("\n")) {
		read([]byte("\n"), &hasCode) // it ends the last line
	}

	return count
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
