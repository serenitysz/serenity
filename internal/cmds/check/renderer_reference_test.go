package check

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/render"
)

// The frame code in the simplest way: a list of the columns of a line. The tests below check that the renderer, which
// appends bytes, draws the same.

// refColumn is one column of a terminal: a character, or the first or the second half of one that takes two. A mark
// is in the column before it.
type refColumn struct {
	text string
	half int
}

func refColumns(line string) (columns []refColumn) {
	for _, r := range line {
		text, last := string(render.Picture(r)), len(columns)-1

		switch width := render.Width(r); {
		case r == '\t':
			for blank := true; blank; blank = len(columns)%tabWidth != 0 {
				columns = append(columns, refColumn{" ", 0})
			}
		case width == 1:
			columns = append(columns, refColumn{text, 0})
		case width == 2:
			columns = append(columns, refColumn{text, 1}, refColumn{"", 2})
		case last >= 0:
			columns[last].text += text
		}
	}

	return columns
}

func refCroppedLine(line string, window frameWindowState, cutLeft, cutRight bool) string {
	columns := refColumns(line)
	if len(columns) == 0 {
		return ""
	}

	if len(columns) < window.startColumn {
		if cutLeft {
			return ellipsis
		}

		window.startColumn, window.endColumn = 1, frameMaxWidth
	}

	start := clamp(window.startColumn, 1, len(columns)+1)
	end := max(start-1, clamp(window.endColumn, 0, len(columns)))

	var b strings.Builder

	if start > 1 || cutLeft {
		b.WriteString(ellipsis)
	}

	shown := slices.Clone(columns[start-1 : end])
	if len(shown) > 0 && shown[0].half == 2 {
		shown[0].text = " " + shown[0].text
	}

	if last := len(shown) - 1; last >= 0 && shown[last].half == 1 {
		shown[last].text = " "
	}

	for _, column := range shown {
		b.WriteString(column.text)
	}

	if end < len(columns) || cutRight {
		b.WriteString(ellipsis)
	}

	return b.String()
}

var linePieces = []string{
	"a", "x := 1", "\t", "\t\t", " ", "ç", "😀", "\xff", "\xe2\x82", "界", "//", strings.Repeat("z", 40),
	"\x1b[31m", "\r", "\x7f", "\x00", "\u009b2J", "\u202e", "\u0301", "\u200d", "я", "~!", "日本語",
}

func randomLine(rng *rand.Rand) string {
	var b strings.Builder

	for n := rng.IntN(40); n > 0; n-- {
		b.WriteString(linePieces[rng.IntN(len(linePieces))])
	}

	return b.String()
}

func TestFrameHelpersMatchReference(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(1, 2))

	for range 20000 {
		line := randomLine(rng)
		width := len(refColumns(line))

		if got := expandedWidth(line); got != width {
			t.Fatalf("expandedWidth(%q) = %d, want %d", line, got, width)
		}

		// Columns past the end of the line keep their distance from it.
		column, want := rng.IntN(len(line)+20)-2, 1
		if column > len(line) {
			want = width + column - len(line)
		} else if column > 1 {
			want = 1 + len(refColumns(line[:column-1]))
		}

		if got := displayColumn(line, column); got != want {
			t.Fatalf("displayColumn(%q, %d) = %d, want %d", line, column, got, want)
		}

		window := frameWindowState{startColumn: rng.IntN(120), endColumn: rng.IntN(200)}
		cutLeft, cutRight := rng.IntN(2) == 0, rng.IntN(2) == 0

		got := string(appendCroppedLine(nil, cutPiece{text: line, left: cutLeft, right: cutRight}, window))
		if want := refCroppedLine(line, window, cutLeft, cutRight); got != want {
			t.Fatalf("appendCroppedLine(%q, %+v, %v, %v)\n got  %q\n want %q", line, window, cutLeft, cutRight, got, want)
		}

		if strings.ContainsFunc(got, func(r rune) bool { return r != render.Picture(r) }) {
			t.Fatalf("the frame of %q has a control character: %q", line, got)
		}
	}
}

// Every byte that is not printable ASCII ends a run of plain text, wherever it is in the eight that are read at once.
func TestPlainEnd(t *testing.T) {
	t.Parallel()

	for c := range 256 {
		for at := range 20 {
			line := []byte(strings.Repeat(" ~", 12))
			line[at] = byte(c)

			want := len(line)
			if c < ' ' || c > '~' {
				want = at
			}

			for from := range at + 1 {
				if got := plainEnd(string(line), from); got != want {
					t.Fatalf("plainEnd(%q, %d) = %d, want %d", line, from, got, want)
				}
			}
		}
	}
}
