package check

import (
	"strconv"
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// appendPreview shows edits of the same line together. An edit elsewhere in the file,
// such as a new import, gets its own pair of lines.
func (r *issueRenderer) appendPreview(buf []byte, edits []*rules.Edit, needsUnsafe bool) []byte {
	title := "Fix:"
	if needsUnsafe {
		title = "Fix, with --unsafe:"
	}
	buf = r.paint(buf, title, render.Bold+render.Gray)
	buf = append(buf, '\n')

	s := r.sources
	for len(edits) > 0 {
		line, column := s.position(edits[0].Start)
		first := int(edits[0].Start) - column + 1
		at := first
		var end int
		r.preview = r.preview[:0]
		for len(edits) > 0 {
			e := edits[0]
			edits = edits[1:]
			r.preview = append(r.preview, s.text[at:e.Start]...)
			r.preview = append(r.preview, e.Text...)
			at = int(e.End)
			end = len(s.text)
			if n := strings.IndexByte(s.text[at:], '\n'); n >= 0 {
				end = at + n + 1
				if len(edits) > 0 && int(edits[0].Start) >= end {
					break
				}
			}
		}
		r.preview = append(r.preview, s.text[at:end]...)
		before := s.text[first:end]
		changed := unsafe.String(unsafe.SliceData(r.preview), len(r.preview))

		// An insertion at the end of a line can repeat that line. Take it
		// off the front first, so the added lines stay in order.
		if n := strings.IndexByte(before, '\n') + 1; n > 0 && strings.HasPrefix(changed, before[:n]) {
			before, changed, column = before[n:], changed[n:], 1
			line++
		}
		// Removing a statement often leaves the next line unchanged.
		if before != "" {
			last := before[strings.LastIndexByte(before[:len(before)-1], '\n')+1:]
			if head, ok := strings.CutSuffix(changed, last); ok && (head == "" || strings.HasSuffix(head, "\n")) {
				before, changed = strings.TrimSuffix(before, last), head
			}
		}

		start := previewStart{line, column}
		buf = r.previewLines(buf, before, start, '-')
		buf = r.previewLines(buf, changed, start, '+')
	}

	return append(buf, '\n')
}

type previewStart struct{ line, column int }

func (r *issueRenderer) previewLines(buf []byte, text string, start previewStart, mark byte) []byte {
	const maxLines = 5

	color := render.Red
	if mark == '+' {
		color = render.Green
	}

	for n := 0; text != ""; n++ {
		if n == maxLines {
			buf = r.paint(buf, ellipsis, render.Gray)

			return append(buf, '\n')
		}

		line, rest := cutLine(text)
		piece := rawCut(line, start.column).apply(line)
		window := cropWindow(piece, displayColumn(piece.text, start.column-piece.offset), 1)
		buf = r.open(buf, color)
		buf = append(buf, mark, ' ')
		buf = strconv.AppendInt(buf, int64(start.line+n), 10)
		buf = append(buf, " │ "...)
		buf = appendCroppedLine(buf, piece, window)
		buf = r.close(buf, color)
		buf = append(buf, '\n')
		text, start.column = rest, 1
	}

	return buf
}
