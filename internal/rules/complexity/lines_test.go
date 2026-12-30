package complexity

import (
	"go/parser"
	"go/token"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode"

	"github.com/serenitysz/serenity/internal/rules"
)

// The count is the one of looking at each character of each line, whatever is in them.
func TestCountLines(t *testing.T) {
	t.Parallel()

	const (
		code    = 'a'
		comment = 'c'
	)

	parts := []struct {
		text string
		kind byte
	}{
		{"var _ = 1;", code}, {"var _ = `\n\n\tx\r\n// no comment\n`;", code}, {"func f() {}\n", code},
		{" ", code}, {"\t", code}, {"\n", code}, {"\n\n", code}, {"\r\n", code}, {"\n\t\n", code},
		{"/* c */", comment}, {"/**/", comment}, {"/*\n\n c\n\t\n*/", comment}, {"/*\r\n\u00a0\r\n\u2003\n*/", comment},
		{"// c", comment}, {"//", comment}, {"// \u00e9", comment},
	}

	rng := rand.New(rand.NewPCG(1, 2))

	for range 20_000 {
		src, kinds := "", ""
		add := func(text string, kind byte) {
			src += text
			kinds += strings.Repeat(string(kind), len(text))
		}

		if rng.IntN(8) == 0 {
			add("\ufeff", ' ')
		}

		add("package a;", code)

		for range rng.IntN(12) {
			part := parts[rng.IntN(len(parts))]
			add(part.text, part.kind)

			if strings.HasPrefix(part.text, "//") && rng.IntN(20) > 0 {
				add("\n", code)
			} else if strings.HasPrefix(part.text, "//") {
				break // it ends the file
			}
		}

		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("%v in %q", err, src)
		}

		want := rules.LineCount{}

		for at := 0; at < len(src); {
			end := len(src)
			if i := strings.IndexByte(src[at:], '\n'); i >= 0 {
				end = at + i + 1
			}

			hasCode, hasComment := false, false

			for i, r := range src[at:end] {
				hasCode = hasCode || kinds[at+i] == code && !unicode.IsSpace(r)
				hasComment = hasComment || kinds[at+i] == comment && !unicode.IsSpace(r)
			}

			switch {
			case hasCode:
				want.Code++

				if hasComment {
					want.Both++
				}
			case hasComment:
				want.Comments++
			case kinds[end-1] != comment:
				want.Blank++
			}

			at = end
		}

		runner := &rules.Runner{File: file, Src: []byte(src), Fset: fset}
		if got := linesOfFile(runner); got != want {
			t.Fatalf("got %+v, want %+v for %q", got, want, src)
		}
	}
}
