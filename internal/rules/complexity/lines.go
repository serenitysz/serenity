package complexity

import (
	"bytes"

	"github.com/serenitysz/serenity/internal/rules"
)

// lines has how many lines of a file have code, how many of these also have a comment, how many only have
// comments, and how many blank ones are in a comment. The others are blank too, also when they are in a string.
type lines struct{ code, both, comments, gaps int }

// countLines counts the lines of a file. Without the comments of its syntax tree, all that they have is code.
func countLines(runner *rules.Runner) (count lines) {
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
			case has == &hasComment:
				count.gaps++
			}

			hasCode, hasComment, text = false, false, rest
		}
	}

	src := runner.Src
	at := len(src) - len(bytes.TrimPrefix(src, []byte("\ufeff"))) // a byte order mark is not code

	for _, group := range runner.File.Comments {
		for _, comment := range group.List {
			start := int(runner.Offset(comment.Pos()))
			end := start + commentLength(src[start:])

			read(src[at:start], &hasCode)
			read(src[start:end], &hasComment)

			at = end
		}
	}

	read(src[at:], &hasCode)
	read([]byte("\n"), &hasCode) // it ends the last line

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
