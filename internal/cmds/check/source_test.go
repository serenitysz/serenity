package check

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// TestSourceLines asks for the lines of a file in every order, as a linted file and as one to read.
func TestSourceLines(t *testing.T) {
	for name, src := range map[string]string{
		"empty":            "",
		"final newline":    "package a\n\nvar x = 1\n",
		"no final newline": "package a\n\nvar x = 1",
		"blank end":        "package a\n\n\n",
		"windows":          "package a\r\n\r\nvar x = `a\r\nb`\r\n",
		"byte order mark":  "\ufeffpackage a\n// é\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.go")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}

			var want []string // the end of the last line does not start another
			if src != "" {
				want = strings.Split(strings.TrimSuffix(src, "\n"), "\n")
			}

			for _, linted := range []linter.Sources{nil, {{Path: path, Data: []byte(src)}}} {
				var s sourceFiles

				s.use(linted)

				for _, order := range [][]int{{1, 2, 3, 4, 5, 6}, {6, 5, 4, 3, 2, 1}, {3, 3, 1, 9, 2, 4, 0, 1}} {
					for _, n := range order {
						text := s.from(path, n)
						if n < 1 || n > len(want) {
							if text != "" {
								t.Fatalf("line %d: got %q from a file of %d lines", n, text, len(want))
							}

							continue
						}

						if got, _ := cutLine(text); text == "" || got != strings.TrimSuffix(want[n-1], "\r") {
							t.Fatalf("line %d: got %q, want %q", n, got, want[n-1])
						}
					}
				}
			}
		})
	}
}

// A text that sources kept from one use to the next would be that of another file by then: its memory
// is given back.
func TestUTF16ColumnsAfterAnotherUse(t *testing.T) {
	dir := t.TempDir()

	for name, src := range map[string]string{"a.go": "é := 1\n", "b.go": "eeeeeee\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := new(sourceFiles)
	cols := utf16Columns{sources: s}

	for range 3 {
		s.use(nil)

		if got := cols.convert(filepath.Join(dir, "a.go"), 1, 4); got != 3 {
			t.Fatalf("got column %d after é, want 3", got)
		}

		s.use(nil)
		s.from(filepath.Join(dir, "b.go"), 1) // another format reads another file into the same memory
	}
}

// The path and the line are not enough to tell that a text is still there: a file can be opened again
// after another one, when what a format kept of it has gone to a third.
func TestTextsOfAFileOpenedAgain(t *testing.T) {
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }

	for name, src := range map[string]string{
		"a.go": "é := 1\n", "b.go": strings.Repeat("larger\n", 1000), "c.go": "eeeeeee\n",
	} {
		if err := os.WriteFile(path(name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)) // so that c.go takes the memory of a.go

	s := new(sourceFiles)
	cols := utf16Columns{sources: s}
	pretty := newIssueRenderer(s, dir, true)
	issue := rules.Issue{Path: path("a.go"), Line: 1, Column: 4, ID: rules.NoMagicNumbersID}

	want := string(pretty.appendIssue(nil, &issue, ""))

	for range 3 {
		if got := cols.convert(path("a.go"), 1, 4); got != 3 {
			t.Fatalf("got column %d after é, want 3", got)
		}

		if got := string(pretty.appendIssue(nil, &issue, "")); got != want {
			t.Fatalf("got\n%s\nwant\n%s", got, want)
		}

		s.from(path("b.go"), 1)

		if _, err := readfile.File(path("c.go")); err != nil {
			t.Fatal(err)
		}

		s.from(path("a.go"), 1)
	}
}

// Generated tables have lines of megabytes with thousands of issues. Looking for the end of the line
// for each one would take minutes here, and once takes nothing: it is as fast as with a short line.
func TestManyIssuesOnALongLine(t *testing.T) {
	const (
		issues = 20_000
		cells  = 4 << 20
	)

	for _, format := range []outputFormat{formatPretty, formatJSON, formatSARIF} {
		took := func(cells int) time.Duration {
			line := append(bytes.Repeat([]byte("0x7f, "), cells), '\n')
			linted := linter.Sources{{Path: "a.go", Data: slices.Concat([]byte("package a\n"), line, []byte("var x = 1\n"))}}

			found := make([]rules.Issue, issues)
			for i := range found {
				found[i] = rules.Issue{Path: "a.go", Line: 2, Column: uint32(6*(i%cells) + 1), ID: rules.NoMagicNumbersID}
			}

			docs := newDocuments(newReport(rules.DefaultFailOn), []*output{{w: io.Discard, spec: outputSpec{format: format, path: "report"}}})
			start := time.Now()

			if err := docs.newRenderer()(found, linted)(); err != nil {
				t.Fatal(err)
			}

			return time.Since(start)
		}

		if short, long := took(1), took(cells); long > 5*(short+time.Second) {
			t.Errorf("%s: took %s, and %s with a short line", format, long, short)
		} else {
			t.Logf("%s: %s, and %s with a short line", format, long, short)
		}
	}
}
