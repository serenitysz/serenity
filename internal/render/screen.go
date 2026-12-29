package render

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// labelWidth is the width of the labels of Screen.Detail, but for those that Screen.Fit makes room for.
	labelWidth = 9
	// textWidth is how long the lines of Wrap are, which narrow terminals have too.
	textWidth = 60
	// leastWidth is what the last cell of a row of Table needs to go on below itself.
	leastWidth = 30
)

// Screen is where a command prints for people: with colors and links, if a terminal shows them.
type Screen struct {
	io.Writer
	colors, links bool
	labels        int // their width
}

// ScreenOn returns a screen that prints to w what is meant for to.
func ScreenOn(w, to io.Writer) Screen {
	f, _ := to.(*os.File)
	terminal := IsTerminal(f)

	return Screen{w, terminal || forcesColor(os.Getenv("FORCE_COLOR")), showsLinks(terminal), labelWidth}
}

// Fit returns the screen with room for a label in Detail.
func (s Screen) Fit(label string) Screen {
	s.labels = max(s.labels, len(label)+len("  "))
	return s
}

// Stdout and Stderr are the screens of the standard streams. Lost has the first error of Stdout.
var (
	stdout = &stream{file: os.Stdout}
	Stdout = ScreenOn(stdout, os.Stdout)
	Stderr = ScreenOn(os.Stderr, os.Stderr)
)

// stream goes on after an error, which what prints for people does not look at.
type stream struct {
	file *os.File
	err  error
}

func (s *stream) Write(text []byte) (int, error) {
	if _, err := s.file.Write(text); s.err == nil {
		s.err = err
	}

	return len(text), nil
}

// Lost returns the error that kept something that Stdout printed from getting where it goes, or nil.
func Lost() error { return stdout.err }

// Warnf prints a warning on stderr, which can have a text of a file.
func Warnf(format string, args ...any) {
	ScreenOn(os.Stderr, os.Stderr).Warn("%s", Visible(fmt.Sprintf(format, args...)))
}

func (s Screen) Paint(text, color string) string { return Paint(text, color, !s.colors) }

// Style returns Paint for a color, to use in a Cell.
func (s Screen) Style(color string) func(text string) string {
	return func(text string) string { return s.Paint(text, color) }
}

func (s Screen) ShowsLinks() bool { return s.links }

// Link returns text as a link, or as it is when the terminal shows none.
func (s Screen) Link(text, url string) string {
	if !s.links {
		return text
	}

	return LinkStart + url + LinkEnd + text + LinkClose
}

// Title prints what the output is about: this Serenity, and more about it.
func (s Screen) Title(about ...any) {
	fmt.Fprintln(s, append([]any{s.Paint("Serenity", Bold)}, about...)...)
}

func (s Screen) Fail(format string, args ...any) { s.message("fail", Red, format, args...) }
func (s Screen) Done(format string, args ...any) { s.message("done", Green, format, args...) }
func (s Screen) Warn(format string, args ...any) { s.message("warn", Yellow, format, args...) }
func (s Screen) Info(format string, args ...any) { s.message("info", Blue, format, args...) }

func (s Screen) message(tag, color, format string, args ...any) {
	fmt.Fprintf(s, "%s  %s\n", s.Paint(tag, color), fmt.Sprintf(format, args...))
}

// Detail prints a label and a text with a note. With a URL the text is a link to it, or the URL
// itself when the terminal shows no links.
func (s Screen) Detail(label, text, url, note string) {
	if url != "" {
		if !s.links {
			text = url
		}

		text = s.Paint(s.Link(text, url), Blue)
	}

	fmt.Fprintf(s, "  %s%s%s\n", s.label(label), text, s.Paint(note, Gray))
}

// Text prints a label and a text of any length.
func (s Screen) Text(label, text string) {
	s.Detail(label, Wrap(text, strings.Repeat(" ", len("  ")+s.labels)), "", "")
}

// Command prints a label and a command to run.
func (s Screen) Command(label, command string) { s.Detail(label, s.Paint(command, Bold), "", "") }

func (s Screen) label(text string) string {
	return s.Paint(fmt.Sprintf("%-*s", s.labels, text), Gray)
}

// Wrap breaks a text into lines, which start with indent but for the first.
func Wrap(text, indent string) string {
	var (
		b    strings.Builder
		line = len(indent)
	)

	b.Grow(len(text))

	for word := range strings.FieldsSeq(text) {
		switch {
		case b.Len() == 0:
		case line+1+len(word) > textWidth:
			b.WriteString("\n" + indent)

			line = len(indent)
		default:
			b.WriteByte(' ')

			line++
		}

		b.WriteString(word)
		line += len(word)
	}

	return b.String()
}

// Cell is a part of a row of Table. Text is what it shows, and Style adds the colors and the links,
// which take no room.
type Cell struct {
	Text  string
	Style func(text string) string
}

// Table prints rows of cells in columns. The last cell of a row can be of any length, and goes on below
// itself if there is room. A row of one cell is a heading, and an empty one leaves a line.
func (s Screen) Table(rows [][]Cell) {
	var widths []int

	for i, row := range rows {
		for len(row) > 0 && row[len(row)-1].Text == "" {
			row = row[:len(row)-1]
		}

		rows[i] = row

		for i := range row {
			row[i].Text = Visible(row[i].Text)

			if i+1 == len(row) {
				break
			}

			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], Columns(row[i].Text))
		}
	}

	var line []byte

	for _, row := range rows {
		at := 0
		line = line[:0]

		for i, cell := range row {
			text, gap := cell.Text, 0
			at += len("  ")

			if i+1 < len(row) {
				gap = widths[i] - Columns(text)
				at += widths[i]
			} else if i > 0 && at <= textWidth-leastWidth {
				text = Wrap(text, strings.Repeat(" ", at))
			}

			if cell.Style != nil {
				text = cell.Style(text)
			}

			line = append(append(line, "  "...), text...)
			line = append(line, strings.Repeat(" ", gap)...)
		}

		_, _ = s.Write(append(line, '\n'))
	}
}
