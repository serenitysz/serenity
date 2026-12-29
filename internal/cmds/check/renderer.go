package check

import (
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

const issueSeparator = "──────────────────"
const (
	frameContextLines = 1
	frameMaxWidth     = 96
	// frameLeadColumns is how much of a long line the frame shows before the highlight.
	frameLeadColumns  = 18
	tabWidth          = 4
	maxHighlightWidth = 12

	// rawWindowBytes bounds how much of a source line the frame looks at. Lines longer than
	// this (generated tables, minified data) are cut around the issue first, so rendering
	// costs the same for a 100-byte line and a 500 KB one.
	rawWindowBytes = 512
	rawLeadBytes   = 192
)

const ellipsis = "…"

// issueRenderer writes the pretty format. Every byte is appended into one buffer, so a block
// costs no allocation beyond the buffer's growth.
type issueRenderer struct {
	sources *sourceFiles
	place   place       // of the last issue
	around  linesAround // the lines around it
	paths   relPaths
	links   links
	msg     []byte
	preview []byte
	color   bool
}

func newIssueRenderer(src *sourceFiles, cwd string, noColor bool) issueRenderer {
	return issueRenderer{sources: src, paths: relPaths{base: cwd}, color: !render.NoColor(noColor)}
}

// prettyFormat is the format for people. noColor: the output is a file.
func prettyFormat(r *report, noColor bool, style *linkStyle) format {
	return format{issues: func(src *sourceFiles) issueAppender {
		w := newIssueRenderer(src, r.cwd, noColor)
		w.links = links{style: style, base: r.cwd}

		return func(c *chunk, issue *rules.Issue) {
			w.msg = rules.AppendMessage(w.msg[:0], issue)
			c.buf = w.appendIssue(c.buf, issue, unsafe.String(unsafe.SliceData(w.msg), len(w.msg)))
		}
	}}
}

// paint appends content wrapped in an ANSI color when color is on.
func (r *issueRenderer) paint(buf []byte, content, code string) []byte {
	if !r.color || code == "" {
		return append(buf, content...)
	}

	buf = append(buf, code...)
	buf = append(buf, content...)

	return append(buf, render.Reset...)
}

// open and close bracket bytes appended in between with a color, like paint.
func (r *issueRenderer) open(buf []byte, code string) []byte {
	if r.color && code != "" {
		buf = append(buf, code...)
	}

	return buf
}

func (r *issueRenderer) close(buf []byte, code string) []byte {
	if r.color && code != "" {
		buf = append(buf, render.Reset...)
	}

	return buf
}

func (r *issueRenderer) appendIssue(buf []byte, issue *rules.Issue, msg string) []byte {
	start, _ := issueSpan(issue)
	sevLabel, sevColor := severityPresentation(issue.Severity)

	buf = r.paint(buf, sevLabel, sevColor)
	buf = append(buf, ' ')
	buf = r.paint(buf, "•", render.Gray)
	buf = append(buf, ' ')
	rule := ruleOut(issue.ID)
	buf = r.links.openRule(buf, rule)
	buf = r.paint(buf, rule.name, render.Gray)
	buf = r.links.close(buf)

	buf = r.open(buf, render.Gray)
	buf = append(buf, " ("...)
	buf = strconv.AppendUint(buf, uint64(issue.ID), 10)
	buf = append(buf, ')')
	buf = r.close(buf, render.Gray)

	switch {
	case issue.WasFixed():
		buf = append(buf, ' ')
		buf = r.paint(buf, "[fixed]", render.Green)
	case issue.RequiresUnsafeFix():
		buf = append(buf, ' ')
		buf = r.paint(buf, "[unsafe fix]", render.Yellow)
	case issue.IsFixable():
		buf = append(buf, ' ')
		buf = r.paint(buf, "[fixable]", render.Green)
	}

	buf = append(buf, '\n')
	buf = r.links.openPath(buf, issue.Path, int(issue.Line), start)
	buf = r.paint(buf, r.paths.of(issue.Path), render.Gray)
	buf = append(buf, ':')
	buf = r.open(buf, render.Gray)
	buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
	buf = append(buf, ':')
	buf = strconv.AppendInt(buf, int64(start), 10)
	buf = r.close(buf, render.Gray)
	buf = r.links.close(buf)
	buf = append(buf, '\n', '\n')

	// A fixed issue describes code that is gone; a frame of today's file would mislead.
	if !issue.WasFixed() {
		buf = r.appendFrame(buf, issue, sevColor)
	}

	buf = r.paint(buf, "Hint:", render.Bold+render.Gray)
	buf = append(buf, '\n', ' ', ' ')
	buf = append(buf, msg...)
	buf = append(buf, '\n', '\n')
	if edits := r.sources.fixEdits(issue); len(edits) > 0 {
		buf = r.appendPreview(buf, edits, issue.RequiresUnsafeFix())
	}
	buf = r.paint(buf, issueSeparator, render.Gray)

	return append(buf, '\n')
}

func (r *issueRenderer) appendFrame(buf []byte, issue *rules.Issue, sevColor string) []byte {
	lineNo := int(issue.Line)
	if at := r.sources.place(issue.Path, lineNo); at != r.place {
		r.place, r.around = at, r.sources.linesAround(issue.Path, lineNo)
	}

	around := &r.around
	if lineNo < 1 || lineNo > around.last {
		return buf
	}

	gutterWidth := decimalWidth(around.last)
	targetRaw := strings.TrimRight(around.lines[lineNo-around.first], "\r")
	hlStart, hlEnd := issueSpan(issue)
	if hlEnd <= hlStart {
		hlEnd = hlStart + 1
	}

	cut := rawCut(targetRaw, hlStart)
	target := cut.apply(targetRaw)
	startColumn := displayColumn(target.text, hlStart-target.offset)
	endColumn := displayColumn(target.text, hlEnd-target.offset)
	window := cropWindow(target, startColumn, max(1, endColumn-startColumn))

	for current := around.first; current <= around.last; current++ {
		piece := cut.apply(strings.TrimRight(around.lines[current-around.first], "\r"))

		marker := " "
		markerColor := render.Gray
		if current == lineNo {
			marker = ">"
			markerColor = sevColor
		}

		buf = r.paint(buf, marker, markerColor)
		buf = append(buf, ' ')
		buf = r.open(buf, render.Gray)
		buf = appendSpaces(buf, gutterWidth-decimalWidth(current))
		buf = strconv.AppendInt(buf, int64(current), 10)
		buf = r.close(buf, render.Gray)
		buf = append(buf, ' ')
		buf = r.paint(buf, "│", render.Gray)
		buf = append(buf, ' ')
		buf = appendCroppedLine(buf, piece, window)
		buf = append(buf, '\n')

		if current == lineNo {
			buf = r.appendHighlight(buf, gutterWidth, window, sevColor)
		}
	}

	return append(buf, '\n')
}

// appendHighlight appends the line under the issue's line that marks its span.
func (r *issueRenderer) appendHighlight(buf []byte, gutterWidth int, window frameWindowState, color string) []byte {
	buf = append(buf, ' ', ' ')
	buf = appendSpaces(buf, gutterWidth)
	buf = append(buf, ' ')
	buf = r.paint(buf, "│", render.Gray)
	buf = append(buf, ' ')
	buf = appendSpaces(buf, window.highlightColumn-1)
	buf = r.open(buf, color)
	buf = appendHighlightMarker(buf, max(window.highlightWidth, 1))
	buf = r.close(buf, color)

	return append(buf, '\n')
}

func decimalWidth(n int) int {
	const decimal = 10

	w := 1
	for n >= decimal {
		n /= decimal
		w++
	}

	return w
}

const spaces = "                                                                "

func appendSpaces(buf []byte, n int) []byte {
	for n > 0 {
		k := min(n, len(spaces))
		buf = append(buf, spaces[:k]...)
		n -= k
	}

	return buf
}

const carets = "^^^^^^^^^^^^" // maxHighlightWidth carets

func appendHighlightMarker(buf []byte, width int) []byte {
	if width > maxHighlightWidth {
		buf = append(buf, carets...)
		return append(buf, ellipsis...)
	}

	return append(buf, carets[:max(width, 1)]...)
}

// lineCut is a byte range applied to every line of a frame, so long lines stay aligned.
type lineCut struct {
	start int
	end   int // 0 means no cut
}

type cutPiece struct {
	text   string
	offset int  // byte offset of text in the original line
	left   bool // bytes were dropped before text
	right  bool // bytes were dropped after text
}

// rawCut picks a byte window of rawWindowBytes around a 1-based byte column when the
// target line is longer than the window.
func rawCut(line string, column int) lineCut {
	if len(line) <= rawWindowBytes {
		return lineCut{}
	}

	start := max(0, min(column-1-rawLeadBytes, len(line)-rawWindowBytes))

	return lineCut{start: start, end: start + rawWindowBytes}
}

func (c lineCut) apply(line string) cutPiece {
	if c.end == 0 {
		return cutPiece{text: line}
	}

	start := min(c.start, len(line))
	for start > 0 && start < len(line) && !utf8.RuneStart(line[start]) {
		start--
	}

	end := min(c.end, len(line))
	for end > start && end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}

	return cutPiece{text: line[start:end], offset: start, left: start > 0, right: end < len(line)}
}

func severityPresentation(severity rules.Severity) (label, color string) {
	switch severity {
	case rules.SeverityError:
		return "Error", render.Red
	case rules.SeverityInfo:
		return "Info", render.Blue
	case rules.SeverityWarn:
		return "Warn", render.Yellow
	default:
		return "Issue", render.Gray
	}
}

type frameWindowState struct {
	startColumn     int
	endColumn       int
	highlightColumn int
	highlightWidth  int
}

// cropWindow picks the display columns to show of the target line once tabs are expanded.
// When the raw line was already cut on a side, the window must show an ellipsis there.
func cropWindow(target cutPiece, startColumn, highlightWidth int) frameWindowState {
	lineWidth, cutLeft, cutRight := expandedWidth(target.text), target.left, target.right
	if lineWidth == 0 {
		return frameWindowState{
			startColumn:     1,
			endColumn:       0,
			highlightColumn: 1,
			highlightWidth:  highlightWidth,
		}
	}

	if startColumn < 1 {
		startColumn = 1
	}
	if highlightWidth < 1 {
		highlightWidth = 1
	}

	endHighlight := min(startColumn+highlightWidth-1, lineWidth)

	if lineWidth <= frameMaxWidth && !cutLeft && !cutRight {
		// Context lines may be longer than the target line; give them the full frame width.
		return frameWindowState{
			startColumn:     1,
			endColumn:       frameMaxWidth,
			highlightColumn: startColumn,
			highlightWidth:  max(1, endHighlight-startColumn+1),
		}
	}

	windowStart := max(1, startColumn-frameLeadColumns)
	windowEnd := windowStart + frameMaxWidth - 1 // the marks, which are few, fit

	if windowEnd > lineWidth {
		windowEnd = lineWidth
		windowStart = max(1, windowEnd-frameMaxWidth+1)
	}

	highlightColumn := startColumn - windowStart + 1
	if windowStart > 1 || cutLeft {
		highlightColumn++
	}

	return frameWindowState{
		startColumn:     windowStart,
		endColumn:       windowEnd,
		highlightColumn: highlightColumn,
		highlightWidth:  max(1, endHighlight-startColumn+1),
	}
}

// plainEnd returns the index of the first tab or non-ASCII byte of s at or after i, or
// len(s). Those are the only bytes whose display width is not one column; it skips 8 bytes
// per step (SWAR).
func plainEnd(s string, i int) int {
	const tabs = swarLo * '\t'

	for ; i+swarWidth <= len(s); i += swarWidth {
		x := *(*uint64)(unsafe.Pointer(unsafe.StringData(s[i:])))
		t := x ^ tabs

		if (x|((t-swarLo)&^t))&swarHi != 0 {
			break
		}
	}

	for i < len(s) && s[i] != '\t' && s[i] < utf8.RuneSelf {
		i++
	}

	return i
}

// expandedWidth is the number of display columns of raw once tabs are expanded. An invalid
// UTF-8 byte counts as one column, as it prints as U+FFFD.
func expandedWidth(raw string) int {
	width := 0

	for i := 0; i < len(raw); {
		j := plainEnd(raw, i)
		width += j - i
		i = j

		if i >= len(raw) {
			break
		}

		if raw[i] == '\t' {
			width += tabWidth - width%tabWidth
			i++

			continue
		}

		_, size := utf8.DecodeRuneInString(raw[i:])
		width++
		i += size
	}

	return width
}

// appendCroppedLine appends display columns window.startColumn..window.endColumn of raw with
// tabs expanded and an ellipsis where text is left out. Invalid UTF-8 prints as U+FFFD.
func appendCroppedLine(buf []byte, piece cutPiece, window frameWindowState) []byte {
	raw, cutLeft, cutRight := piece.text, piece.left, piece.right
	width := expandedWidth(raw)
	if width == 0 {
		return buf
	}

	if width < window.startColumn {
		if cutLeft {
			return append(buf, ellipsis...)
		}

		window.startColumn, window.endColumn = 1, frameMaxWidth // a shorter line shows its start
	}

	start := clamp(window.startColumn, 1, width+1)
	end := clamp(window.endColumn, 0, width)
	if end < start {
		end = start - 1
	}

	if start > 1 || cutLeft {
		buf = append(buf, ellipsis...)
	}

	if end >= start {
		buf = appendExpanded(buf, raw, start, end)
	}

	if end < width || cutRight {
		buf = append(buf, ellipsis...)
	}

	return buf
}

// appendExpanded appends display columns from..to (1-based, inclusive) of raw, expanding tabs.
func appendExpanded(buf []byte, raw string, from, to int) []byte {
	col := 0 // display columns before the current byte

	for i := 0; i < len(raw) && col < to; {
		c := raw[i]

		switch {
		case c == '\t':
			n := tabWidth - col%tabWidth
			lo, hi := max(col+1, from), min(col+n, to)
			buf = appendSpaces(buf, hi-lo+1)
			col += n
			i++
		case c < utf8.RuneSelf:
			// Copy the whole run of plain ASCII bytes in the window at once.
			j := plainEnd(raw, i)

			lo := max(i, i+from-1-col)
			hi := min(j, i+to-col)
			if hi > lo {
				buf = append(buf, raw[lo:hi]...)
			}

			col += j - i
			i = j
		default:
			r, size := utf8.DecodeRuneInString(raw[i:])
			col++

			if col >= from {
				if r == utf8.RuneError && size == 1 {
					buf = append(buf, "\uFFFD"...)
				} else {
					buf = append(buf, raw[i:i+size]...)
				}
			}

			i += size
		}
	}

	return buf
}

// displayColumn converts a 1-based byte column to a 1-based display column, expanding tabs.
func displayColumn(rawLine string, rawColumn int) int {
	if rawColumn <= 1 {
		return 1
	}

	display := 1
	offset := 0
	limit := min(len(rawLine), rawColumn-1)

	for offset < limit {
		j := min(plainEnd(rawLine, offset), limit)
		display += j - offset
		offset = j

		if offset >= limit {
			break
		}

		if rawLine[offset] == '\t' {
			display += tabWidth - ((display - 1) % tabWidth)
			offset++

			continue
		}

		_, size := utf8.DecodeRuneInString(rawLine[offset:])
		display++
		offset += size
	}

	// Columns past the end of the line keep their distance from it.
	if rest := rawColumn - 1 - offset; rest > 0 {
		display += rest
	}

	return display
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}

	return value
}
