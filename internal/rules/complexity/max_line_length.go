package complexity

import (
	"bytes"
	"go/ast"
	"slices"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// MaxLineLength returns the check for lines with more characters than limit, where a tab counts as tabWidth
// of them. Those that match a pattern of allow can have more.
//
// It compares the offsets of consecutive lines, which the scanner recorded while parsing: a search for
// the line feeds, even eight bytes at a time, takes twice as long. Characters are never more than
// bytes, so only a line with too many bytes has its characters counted.
func MaxLineLength(limit, tabWidth int, allow rules.Patterns) rules.Check {
	lines := lineLimit{limit, tabWidth, allow}
	fits := limit / tabWidth // even when all of them are tabs

	return func(runner *rules.Runner, _ ast.Node) {
		file := runner.TokenFile()

		starts := file.Lines() // the file's own table, not a copy
		start := starts[0]

		for _, next := range starts[1:] {
			if next-start-1 > fits {
				lines.check(runner, start, next)
			}

			start = next
		}

		if end := file.Size(); end-start > fits {
			lines.check(runner, start, end)
		}
	}
}

type lineLimit struct {
	max, tabWidth int
	allow         rules.Patterns
}

// check reports the line at the offsets [start, end) of the source when it has too many characters, not
// counting the ones that end it.
func (l *lineLimit) check(runner *rules.Runner, start, end int) {
	line := bytes.TrimSuffix(runner.Src[start:end], []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))

	tabs := (l.tabWidth - 1) * bytes.Count(line, []byte("\t"))
	if len(line)+tabs <= l.max {
		return
	}

	length := utf8.RuneCount(line) + tabs
	if length <= l.max {
		return
	}

	// Columns are in bytes. The issue covers what is over the limit.
	over := l.max
	if length != len(line) || tabs > 0 {
		over = l.offsetOver(line)
	}

	if l.hasToBeLong(line, length) || endsImportPath(runner, start+over, start+len(line)) ||
		len(l.allow) > 0 && l.allow.Match(string(line)) {
		return
	}

	runner.Report(runner.TokenFile().Pos(start+over), rules.Issue{
		EndColumn: uint32(len(line) + 1), ArgInt1: uint32(l.max), ArgInt2: uint32(length),
	})
}

// hasToBeLong reports whether a line is a comment that no one can break: a directive such as //go:generate, or
// one that is only too long by words that fit in no line, such as a URL.
func (l *lineLimit) hasToBeLong(line []byte, length int) bool {
	text := bytes.TrimLeft(line, " \t\ufeff") // a byte order mark can be before the first comment

	comment, ok := bytes.CutPrefix(text, []byte("//"))
	if !ok {
		return false
	}

	if _, is := ast.ParseDirective(0, string(text)); is {
		return true
	}

	indent := line[:len(line)-len(text)]
	before := len(indent) + (l.tabWidth-1)*bytes.Count(indent, []byte("\t")) + len("// ")

	for word := range bytes.FieldsSeq(comment) {
		if count := utf8.RuneCount(word); before+count > l.max {
			length -= count
		}
	}

	return length <= l.max
}

// endsImportPath reports whether the path of an import, which no one can break, ends after the offset over of the
// source, in the line that ends at end.
func endsImportPath(runner *rules.Runner, over, end int) bool {
	for _, spec := range slices.Backward(runner.File.Imports) {
		if at := int(runner.Offset(spec.Path.End())); at <= end { // in this line or in one above it
			return at > over
		}
	}

	return false
}

// offsetOver returns the offset of the first character of line that is over the limit.
func (l *lineLimit) offsetOver(line []byte) (offset int) {
	for left := l.max; ; {
		char, size := utf8.DecodeRune(line[offset:])

		left--
		if char == '\t' {
			left -= l.tabWidth - 1
		}

		if left < 0 {
			return offset
		}

		offset += size
	}
}
