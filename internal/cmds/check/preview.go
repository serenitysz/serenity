package check

import (
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// appendPreview shows edits of the same line together. An edit elsewhere in the file,
// such as a new import, gets its own pair of lines.
func (r *issueRenderer) appendPreview(buf []byte, edits []*rules.Edit, needsUnsafe bool) []byte {
	if needsUnsafe {
		buf = r.paint(buf, "Requires --unsafe or setting this rule's fix to \"safe\".", render.Yellow)
		buf = append(buf, '\n')
	}

	s := r.sources
	for len(edits) > 0 {
		line, column := s.position(edits[0].Start)
		first := s.starts[line-1]
		at, end := first, len(s.text)
		r.preview = r.preview[:0]
		for len(edits) > 0 {
			e := edits[0]
			edits = edits[1:]
			r.preview = append(r.preview, s.text[at:e.Start]...)
			r.preview = append(r.preview, e.Text...)
			at = int(e.End)
			line, _ = s.position(e.End)
			if line == len(s.starts) {
				end = len(s.text)
			} else {
				end = s.starts[line]
				if len(edits) > 0 && int(edits[0].Start) >= end {
					break
				}
			}
		}
		r.preview = append(r.preview, s.text[at:end]...)
		before := s.text[first:end]
		changed := unsafe.String(unsafe.SliceData(r.preview), len(r.preview))

		// Removing a statement often leaves the next line unchanged.
		last := s.text[s.starts[line-1]:end]
		if head, ok := strings.CutSuffix(changed, last); ok && (head == "" || strings.HasSuffix(head, "\n")) {
			before, changed = strings.TrimSuffix(before, last), head
		}
		// An import can be inserted just before the newline after the package name.
		if n := strings.IndexByte(before, '\n') + 1; n > 0 && strings.HasPrefix(changed, before[:n]) {
			before, changed, column = before[n:], changed[n:], 1
		}

		buf = r.previewLines(buf, before, column, '-')
		buf = r.previewLines(buf, changed, column, '+')
	}

	return append(buf, '\n')
}

func (r *issueRenderer) previewLines(buf []byte, text string, column int, mark byte) []byte {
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
		piece := rawCut(line, column).apply(line)
		window := cropWindow(piece, displayColumn(piece.text, column-piece.offset), 1)
		buf = r.open(buf, color)
		buf = append(buf, mark, ' ')
		buf = appendCroppedLine(buf, piece, window)
		buf = r.close(buf, color)
		buf = append(buf, '\n')
		text, column = rest, 1
	}

	return buf
}
