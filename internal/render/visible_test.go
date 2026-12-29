package render

import (
	"strings"
	"testing"
	"unicode"
)

func TestVisible(t *testing.T) {
	for text, want := range map[string]string{
		"":                          "",
		"a/b.go":                    "a/b.go",
		"café 日本 😀\tx":              "café 日本 😀\tx",
		"\x1b[31mred\x1b[0m":        "␛[31mred␛[0m",
		"a\x7fb":                    "a␡b",
		"\x00\x07\b\n\r\x1f\x7f ~":  "␀␇␈\n␍␟␡ ~",
		"\u009b2J\u0085":            "\uFFFD2J\uFFFD",
		"\u202eabc\u202c\u2066\xff": "\uFFFDabc\uFFFD\uFFFD\uFFFD",
	} {
		if got := Visible(text); got != want {
			t.Errorf("Visible(%q) = %q, want %q", text, got, want)
		}
	}

	if n := testing.AllocsPerRun(10, func() { _ = Visible("internal/render/visible_test.go") }); n != 0 {
		t.Errorf("%v allocations for a plain text, want none", n)
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()

	for width, characters := range []string{
		"\u0301\u0489\u200d\ufe0f\u3099\u302a\U000e0100",
		"a~é…─я→①✓❤ｱ\u303f\u00a0\x1b\x7f\u009b\u202e\uFFFD\U0001f1e7",
		"日本語、。「」ーかカ한ａ￥✅❌⚡⭐🚀😀🤝🧪𠀀\U0003fffd",
	} {
		for _, r := range characters {
			if got := Width(r); got != width {
				t.Errorf("%q (%U) takes %d columns, want %d", r, r, got, width)
			}
		}
	}

	if got := Columns("a日\u0301\x1b"); got != 4 {
		t.Errorf("got %d columns, want 4", got)
	}
}

// The ranges are in order, and agree with what the tables of Go say of the same characters.
func TestWide(t *testing.T) {
	t.Parallel()

	last := uint32(0)
	next := func(low, high uint32) {
		if low <= last+1 || high < low {
			t.Errorf("%x-%x does not come after %x", low, high, last)
		}

		last = high
	}

	for _, part := range wide.R16 {
		next(uint32(part.Lo), uint32(part.Hi))
	}

	for _, part := range wide.R32 {
		next(part.Lo, part.Hi)
	}

	for r := range unicode.MaxRune + 1 {
		mark := unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf)

		switch {
		case unicode.Is(wide, r):
			if mark || unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Arabic) && r < 0xff00 {
				t.Errorf("%U is wide", r)
			}
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Yi, unicode.Tangut) && !mark:
			t.Errorf("%U is not wide", r)
		case unicode.Is(unicode.Hangul, r) && r >= 0xac00 && r <= 0xd7a3:
			t.Errorf("%U is not wide", r)
		}
	}
}

func TestTableAlignsWideText(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	ScreenOn(&b, &b).Table([][]Cell{{{Text: "日本"}, {Text: "a"}}, {{Text: "\x1b[2J"}, {Text: "b\x07"}}})

	if want := "  日本  a\n  ␛[2J  b␇\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
