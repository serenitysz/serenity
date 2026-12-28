package check

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

// The rune-slice frame code the byte-appending renderer replaced. The tests below check that
// both draw the same frame. The only intended differences: invalid UTF-8 always prints as
// U+FFFD, and a line that ends before the window has the width of the frame at most, where the old
// code passed it through as it was.

func refExpandTabs(rawLine string) string {
	if strings.IndexByte(rawLine, '\t') < 0 {
		return rawLine
	}

	var b strings.Builder
	column := 1

	for len(rawLine) > 0 {
		r, size := utf8.DecodeRuneInString(rawLine)
		rawLine = rawLine[size:]

		if r == '\t' {
			n := tabWidth - ((column - 1) % tabWidth)
			b.WriteString(strings.Repeat(" ", n))
			column += n

			continue
		}

		b.WriteRune(r)
		column++
	}

	return b.String()
}

func refCropExpandedLine(line string, window frameWindowState, cutLeft, cutRight bool) string {
	runes := []rune(line)
	if len(runes) == 0 {
		return ""
	}

	if len(runes) < window.startColumn {
		if cutLeft {
			return ellipsis
		}

		window.startColumn, window.endColumn = 1, frameMaxWidth
	}

	start := clamp(window.startColumn, 1, len(runes)+1)
	end := clamp(window.endColumn, 0, len(runes))
	if end < start {
		end = start - 1
	}

	var b strings.Builder

	if start > 1 || cutLeft {
		b.WriteString(ellipsis)
	}

	if end >= start {
		b.WriteString(string(runes[start-1 : end]))
	}

	if end < len(runes) || cutRight {
		b.WriteString(ellipsis)
	}

	return b.String()
}

func refDisplayColumn(rawLine string, rawColumn int) int {
	if rawColumn <= 1 {
		return 1
	}

	display, offset := 1, 0

	for offset < len(rawLine) && offset < rawColumn-1 {
		r, size := utf8.DecodeRuneInString(rawLine[offset:])
		offset += size

		if r == '\t' {
			display += tabWidth - ((display - 1) % tabWidth)
			continue
		}

		display++
	}

	if rest := rawColumn - 1 - offset; rest > 0 {
		display += rest
	}

	return display
}

var linePieces = []string{"a", "x := 1", "\t", "\t\t", " ", "ç", "😀", "\xff", "\xe2\x82", "界", "//", strings.Repeat("z", 40)}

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
		col := rng.IntN(len(line)+20) - 2

		if got, want := displayColumn(line, col), refDisplayColumn(line, col); got != want {
			t.Fatalf("displayColumn(%q, %d) = %d, want %d", line, col, got, want)
		}

		expanded := refExpandTabs(line)
		if got, want := expandedWidth(line), utf8.RuneCountInString(expanded); got != want {
			t.Fatalf("expandedWidth(%q) = %d, want %d", line, got, want)
		}

		window := frameWindowState{startColumn: rng.IntN(120), endColumn: rng.IntN(200)}
		cutLeft, cutRight := rng.IntN(2) == 0, rng.IntN(2) == 0

		got := string(appendCroppedLine(nil, cutPiece{text: line, left: cutLeft, right: cutRight}, window))
		want := perByteValid(refCropExpandedLine(expanded, window, cutLeft, cutRight))

		if got != want {
			t.Fatalf("appendCroppedLine(%q, %+v, %v, %v)\n got  %q\n want %q", line, window, cutLeft, cutRight, got, want)
		}
	}
}

// perByteValid replaces every invalid UTF-8 byte with U+FFFD, as a []rune conversion does.
func perByteValid(s string) string {
	return string([]rune(s))
}
