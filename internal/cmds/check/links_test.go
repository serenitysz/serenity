package check

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

func env(pairs ...string) func(string) string {
	return func(key string) string {
		for i := 0; i < len(pairs); i += 2 {
			if pairs[i] == key {
				return pairs[i+1]
			}
		}

		return ""
	}
}

func TestPathLinks(t *testing.T) {
	t.Parallel()

	const host = "box"

	cases := []struct {
		name, path, want string
		env              []string
	}{
		{"file", "/p/a.go", "file://box/p/a.go", nil},
		{"relative", "a.go", "file://box/base/a.go", nil},
		{"escaped", "/p/a b/ç#?%&+;\x1b:1.go", "file://box/p/a%20b/%C3%A7%23%3F%25%26%2B%3B%1B%3A1.go", nil},
		{"Windows drive", `C:/p/a.go`, "file://box/C:/p/a.go", nil},
		{"Windows share", `//srv/share/a.go`, "file://srv/share/a.go", nil},

		{"Zed terminal", "/p/a.go", "file://box/p/a.go:4:9", []string{"TERM_PROGRAM", "zed"}},
		{"Orca terminal", "/p/a.go", "file://box/p/a.go:4:9", []string{"TERM_PROGRAM", "Orca"}},
		{"VS Code terminal", "/p/a.go", "file:///p/a.go#4:9", []string{"TERM_PROGRAM", "vscode"}},

		{"vscode", "/p/a b.go", "vscode://file/p/a%20b.go:4:9", []string{"SERENITY_EDITOR", "vscode"}},
		{"cursor", "/p/a.go", "cursor://file/p/a.go:4:9", []string{"SERENITY_EDITOR", " Cursor "}},
		{"zed", "/p/a.go", "zed://file/p/a.go:4:9", []string{"SERENITY_EDITOR", "zed", "TERM_PROGRAM", "vscode"}},
		{"idea", "/p/a&b.go", "idea://open?file=/p/a%26b.go&line=4&column=9", []string{"SERENITY_EDITOR", "idea"}},
		{"vscode on Windows", "C:/p/a.go", "vscode://file/C:/p/a.go:4:9", []string{"SERENITY_EDITOR", "vscode"}},
		{"idea on Windows", "C:/p/a.go", "idea://open?file=C:/p/a.go&line=4&column=9", []string{"SERENITY_EDITOR", "idea"}},
	}

	for _, c := range cases {
		style, err := resolveLinkStyle(env(c.env...))
		if err != nil {
			t.Fatal(err)
		}

		if style.hostname {
			style.prefix += host
		}

		l := links{style: style, base: "/base"}
		want := "\x1b]8;;" + c.want + "\x1b\\"

		// The second one comes from the memory of the first.
		for range 2 {
			if got := string(l.openPath(nil, c.path, 4, 9)); got != want {
				t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
			}
		}
	}
}

func TestLinkVariablesWithUnknownValues(t *testing.T) {
	for _, c := range []struct{ key, value, hint string }{
		{editorEnv, "vim", "vscode, cursor, zed, idea"},
		{render.HyperlinksEnv, "yes", "0 or 1"},
	} {
		t.Run(c.key, func(t *testing.T) {
			t.Setenv(c.key, c.value)

			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "a.go"), magicSource)

			stdout, _, err := runCheck(t, dir, &CheckOptions{Formats: []string{"json"}}, ".")
			if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(exception.Hint(err), c.hint) {
				t.Fatalf("got %v, hint %q", err, exception.Hint(err))
			}

			if !strings.Contains(stdout, c.key) {
				t.Fatalf("the JSON document does not say why: %s", stdout)
			}
		})
	}
}

var linkCodes = regexp.MustCompile("\x1b\\]8;;[^\x1b]*\x1b\\\\")

// Links only wrap the text: without them, the output is the same.
func TestLinksInOutput(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	t.Setenv(editorEnv, "vscode")
	t.Setenv("CI", "true")

	dir := t.TempDir()
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(dir, "sub", "a.go"), magicSource)

	run := func(hyperlinks string, formats ...string) string {
		t.Helper()
		t.Setenv(render.HyperlinksEnv, hyperlinks)

		stdout, stderr, err := runCheck(t, dir, &CheckOptions{Formats: formats}, ".")
		if exception.ExitCode(err) != exception.ExitIssues {
			t.Fatal(err)
		}

		return stdout + stderr
	}

	for _, format := range []string{"pretty", "concise"} {
		plain := run("", format)
		if strings.Contains(plain, "\x1b]8") || run("0", format) != plain {
			t.Fatalf("%s: links in a pipe:\n%q", format, plain)
		}

		linked := run("1", format)
		if got := linkCodes.ReplaceAllString(linked, ""); got != plain {
			t.Errorf("%s: links change the text:\n got %q\nwant %q", format, got, plain)
		}

		path := filepath.ToSlash(filepath.Join(dir, "sub", "a.go"))
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}

		for _, want := range []string{
			"\x1b]8;;vscode://file" + path + ":4:9\x1b\\sub/a.go:4:9\x1b]8;;\x1b\\",
			"\x1b]8;;" + ruleOut(rules.NoMagicNumbersID).docs + "\x1b\\no-magic-numbers\x1b]8;;\x1b\\",
		} {
			if !strings.Contains(linked, want) {
				t.Errorf("%s: no %q in\n%q", format, want, linked)
			}
		}
	}

	for _, format := range []string{"json", "sarif", "github"} {
		if got := run("1", format); strings.Contains(got, "\x1b]8") {
			t.Errorf("%s has links: %q", format, got)
		}
	}

	run("1", "pretty=pretty.txt", "concise=concise.txt", "json=out.json")

	for _, name := range []string{"pretty.txt", "concise.txt"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(data) == 0 || strings.Contains(string(data), "\x1b") {
			t.Errorf("%s: %q, %v", name, data, err)
		}
	}
}

// A run writes many issues of the same few files: links must not cost memory for each.
func TestLinksDoNotAllocate(t *testing.T) {
	style, err := resolveLinkStyle(env(editorEnv, "zed"))
	if err != nil {
		t.Fatal(err)
	}

	l := links{style: style}
	buf := slices.Grow([]byte(nil), 1024)
	l.openPath(buf, "/p/a.go", 1, 1)

	if n := testing.AllocsPerRun(100, func() {
		b := l.openPath(buf[:0], "/p/a.go", 4, 9)
		b = l.openRule(b, ruleOut(rules.NoMagicNumbersID))
		_ = l.close(b)
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
