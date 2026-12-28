package render

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	// labelWidth is the width of the labels of Screen.Detail.
	labelWidth = 9
	// textWidth is how long the lines of Wrap are, which narrow terminals have too.
	textWidth = 60
)

// Screen is where a command prints for people: with colors and links, if a terminal shows them.
type Screen struct {
	io.Writer
	terminal *os.File // or a file that is none, or nil
}

// ScreenOn returns a screen that prints to w what is meant for to.
func ScreenOn(w, to io.Writer) Screen {
	f, _ := to.(*os.File)
	return Screen{w, f}
}

// Stdout and Stderr are the screens of the standard streams.
var (
	Stdout = ScreenOn(os.Stdout, os.Stdout)
	Stderr = ScreenOn(os.Stderr, os.Stderr)
)

func (s Screen) Paint(text, color string) string {
	return Paint(text, color, !IsTerminal(s.terminal) && os.Getenv("FORCE_COLOR") == "")
}

// Style returns Paint for a color, to use in a Cell.
func (s Screen) Style(color string) func(text string) string {
	return func(text string) string { return s.Paint(text, color) }
}

// Link returns text as a link, or as it is when the terminal shows none.
func (s Screen) Link(text, url string) string {
	if link := Link(s.terminal, text, url); link != url {
		return link
	}

	return text
}

// Title prints what the output is about: this Serenity, and more about it.
func (s Screen) Title(about ...any) {
	fmt.Fprintln(s, append([]any{s.Paint("Serenity", Bold)}, about...)...)
}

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
		text = s.Paint(Link(s.terminal, text, url), Blue)
	}

	fmt.Fprintf(s, "  %s%s%s\n", s.label(label), text, s.Paint(note, Gray))
}

// Text prints a label and a text of any length.
func (s Screen) Text(label, text string) {
	s.Detail(label, Wrap(text, strings.Repeat(" ", labelWidth+len("  "))), "", "")
}

// Command prints a label and a command to run.
func (s Screen) Command(label, command string) { s.Detail(label, s.Paint(command, Bold), "", "") }

func (s Screen) label(text string) string {
	return s.Paint(fmt.Sprintf("%-*s", labelWidth, text), Gray)
}

// Wrap breaks a text into lines, which start with indent but for the first.
func Wrap(text, indent string) string {
	var (
		b    strings.Builder
		line = len(indent)
	)

	for i, word := range strings.Fields(text) {
		switch {
		case i == 0:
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

// Table prints rows of cells in columns. The last cell of a row can be of any width, so a row of one
// is a heading, and an empty one leaves a line.
func (s Screen) Table(rows [][]Cell) {
	var widths []int

	for i, row := range rows {
		for len(row) > 0 && row[len(row)-1].Text == "" {
			row = row[:len(row)-1]
		}

		rows[i] = row

		for i := range len(row) - 1 {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], utf8.RuneCountInString(row[i].Text))
		}
	}

	for _, row := range rows {
		for i, cell := range row {
			text := cell.Text
			if cell.Style != nil {
				text = cell.Style(text)
			}

			gap := 0
			if i+1 < len(row) {
				gap = widths[i] - utf8.RuneCountInString(cell.Text)
			}

			fmt.Fprint(s, "  ", text, strings.Repeat(" ", gap))
		}

		fmt.Fprintln(s)
	}
}
