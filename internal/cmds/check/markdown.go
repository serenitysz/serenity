package check

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// maxSummary is the size that the summary of a step can reach. GitHub drops one of more than 1 MiB:
// the difference is for the lines around the table, and for those of other commands.
const maxSummary = 1000 << 10

const markdownTable = "| Severity | Where | Rule | Problem |\n| --- | --- | --- | --- |\n"

// markdownFormat is a heading with the counts and a table with a row for each unfixed issue. The
// heading needs the whole report, so the rows wait for it.
func markdownFormat(r *report, o *output) format {
	var rows []byte

	return format{
		issues: func(*sourceFiles) issueAppender {
			m := markdownRows{paths: relPaths{base: r.base}, blob: r.blob}
			return m.append
		},
		complete: func(c *chunk) { rows, c.buf = append(rows, c.buf...), c.buf[:0] },
		close: func(buf []byte) []byte {
			noun, where := r.about()
			if r.total > 0 {
				buf = fmt.Appendf(buf, "### Serenity found %s%s: %s\n\n", pluralize(r.total, noun), where, r.describe())
			} else {
				buf = fmt.Appendf(buf, "### Serenity found no %ss%s\n\n", noun, where)
			}

			for _, line := range []string{r.fixes(), r.limit()} {
				if line != "" {
					buf = append(buf, line+"\n\n"...)
				}
			}

			buf = appendUnchecked(buf, r.unchecked)

			if len(rows) == 0 {
				return buf
			}

			end := len(rows)
			if room := o.room(); end > room {
				end = bytes.LastIndexByte(rows[:room], '\n') + 1
			}

			buf = append(buf, markdownTable...)
			buf = append(append(buf, rows[:end]...), '\n')

			if left := bytes.Count(rows[end:], []byte{'\n'}); left > 0 {
				buf = fmt.Appendf(buf, "No room for %d more: GitHub takes up to 1 MiB for each step.\n\n", left)
			}

			return buf
		},
	}
}

// appendUnchecked appends which folders were not checked, if any, and a list of the problems in their configs.
func appendUnchecked(buf []byte, err error) []byte {
	if err == nil {
		return buf
	}

	title, problems, _ := strings.Cut(exception.Message(err), "\n")
	buf = append(appendMarkdown(buf, title), "\n\n"...)

	for problem := range strings.SplitSeq(problems, "\n") {
		buf = append(appendMarkdown(append(buf, "- "...), strings.TrimSpace(problem)), '\n')
	}

	return append(buf, '\n')
}

// room returns how many bytes fit in the output. Only the summary of a step has a limit.
func (o *output) room() int {
	if o.file == nil || o.spec.path != os.Getenv(summaryEnv) {
		return math.MaxInt
	}

	info, err := o.file.Stat()
	if err != nil {
		return 0
	}

	return max(0, maxSummary-int(info.Size()))
}

// markdownRows writes the rows of one goroutine.
type markdownRows struct {
	paths relPaths
	blob  string
	text  []byte
}

func (m *markdownRows) append(c *chunk, issue *rules.Issue) {
	if issue.WasFixed() {
		return
	}

	rule, path := ruleOut(issue.ID), m.paths.of(issue.Path)
	linked := m.blob != "" && !filepath.IsAbs(path)

	buf := append(c.buf, "| "...)
	buf = append(buf, issue.Severity.Name()...)
	buf = append(buf, " | "...)

	if linked {
		buf = append(buf, '[')
	}

	buf = appendMarkdown(buf, path)
	buf = append(buf, ':')
	buf = strconv.AppendUint(buf, uint64(issue.Line), 10)

	if linked {
		buf = append(append(buf, "]("...), m.blob...)
		buf = append(appendURIPath(buf, path), "#L"...)
		buf = append(strconv.AppendUint(buf, uint64(issue.Line), 10), ')')
	}

	buf = append(append(buf, " | ["...), rule.name...)
	buf = append(append(buf, "]("...), rule.docs...)
	buf = append(buf, ") | "...)

	m.text = rules.AppendMessage(m.text[:0], issue)
	buf = appendMarkdown(buf, unsafe.String(unsafe.SliceData(m.text), len(m.text)))

	c.buf = append(buf, " |\n"...)
}

// appendMarkdown appends text for the cell of a table, escaping what means something in Markdown.
func appendMarkdown(buf []byte, text string) []byte {
	for i := range len(text) {
		switch c := text[i]; c {
		case '\\', '`', '*', '_', '~', '[', ']', '<', '>', '|', '&':
			buf = append(buf, '\\', c)
		case '\n', '\r':
			buf = append(buf, ' ')
		default:
			buf = append(buf, c)
		}
	}

	return buf
}
