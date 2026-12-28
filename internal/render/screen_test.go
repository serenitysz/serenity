package render

import (
	"strings"
	"testing"
)

func TestTable(t *testing.T) {
	t.Parallel()

	upper := func(text string) string { return "<" + text + ">" }

	var out strings.Builder

	ScreenOn(&out, nil).Table([][]Cell{
		{{Text: "a heading that is wider than the columns"}},
		{{Text: "é"}, {Text: "two", Style: upper}, {Text: "last"}},
		{},
		{{Text: "long"}, {Text: "2"}, {Text: ""}},
		{{Text: "x"}, {Text: ""}, {Text: "y"}},
		{{Text: "z"}, {Text: ""}},
		{{Text: "w"}, {Text: strings.Repeat("a ", 26) + "b c", Style: upper}},
	})

	want := "  a heading that is wider than the columns\n  é     <two>  last\n\n  long  2\n  x          y\n  z\n" +
		"  w     <" + strings.Repeat("a ", 25) + "a\n        b c>\n"
	if got := out.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()

	word := strings.Repeat("a", 29)

	for text, want := range map[string]string{
		"":                           "",
		"one  two":                   "one two",
		word + " " + word + " b":     word + "\n  " + word + " b",
		word + word + word + " b":    word + word + word + "\n  b",
		word + " " + word[1:] + " b": word + " " + word[1:] + "\n  b",
		word + " " + word[2:] + " b": word + " " + word[2:] + "\n  b",
		word + " " + word[3:] + " b": word + " " + word[3:] + " b",
	} {
		if got := Wrap(text, "  "); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
