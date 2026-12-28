package render

import (
	"os"
	"testing"
)

func TestQuote(t *testing.T) {
	t.Parallel()

	for arg, want := range map[string]string{
		"./...":             "./...",
		"--since=HEAD~2":    "--since=HEAD~2",
		"json=out/a_b.json": "json=out/a_b.json",
		"café.go":           "café.go",
		"":                  `""`,
		"my dir/a.go":       `"my dir/a.go"`,
		"it's.go":           `"it's.go"`,
		"HEAD^":             `"HEAD^"`,
		"a;b&c|d.go":        `"a;b&c|d.go"`,
		"*.go":              `"*.go"`,
		"~":                 `"~"`,
		`say "hi".go`:       `'say "hi".go'`,
		"$HOME/a.go":        "'$HOME/a.go'",
		"it's `$x`.go":      `'it'\''s ` + "`$x`.go'",
	} {
		if got := Quote(arg); got != want {
			t.Errorf("%q: got %s, want %s", arg, got, want)
		}
	}

	path, want := `C:\my dir\a.go`, `'C:\my dir\a.go'`
	if os.PathSeparator == '\\' {
		want = `"C:\my dir\a.go"`
	}

	if got := Quote(path); got != want {
		t.Errorf("%q: got %s, want %s", path, got, want)
	}
}
