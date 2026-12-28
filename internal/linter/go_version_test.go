package linter

import (
	"os"
	"path/filepath"
	"testing"
)

// The version of Go in the closest go.mod decides what some rules find, and the cache follows it.
func TestGoVersion(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const code = "package p\n\nfunc F(max int) int { return max }\n" // max came with Go 1.21

	dir := writeFiles(t, map[string]string{"go.mod": "module a\n\ngo 1.20\n", "a.go": code, "b/b.go": code, "b/c/c.go": code})
	write := func(name, text string) func() error {
		return func() error { return os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644) }
	}

	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing", func() error { return nil }, 0},
		{"a newer version", write("go.mod", "module a\n\ngo 1.27.4\n"), 3},
		{"no version", write("go.mod", "module a\n"), 0},
		{"no module", func() error { return os.Remove(filepath.Join(dir, "go.mod")) }, 3},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}

		for _, from := range []string{"the files", "the cache"} {
			if got := countIssues(t, newConfig(warn("no-builtin-shadowing"), true), Options{}, dir); got != step.want {
				t.Errorf("after %s, from %s: got %d issues, want %d", step.name, from, got, step.want)
			}
		}
	}

	// The closest go.mod counts.
	for name, mod := range map[string]string{"go.mod": "go 1.27\n", "b/go.mod": "go 1.20\n", "b/c/go.mod": "go 1.21\n"} {
		if err := write(name, mod)(); err != nil {
			t.Fatal(err)
		}
	}

	for folder, want := range map[string]int{".": 1, "b": 0, "b/c": 1} {
		target := filepath.Join(dir, filepath.FromSlash(folder))
		if got := countIssues(t, newConfig(warn("no-builtin-shadowing"), true), Options{}, target); got != want {
			t.Errorf("%s: got %d issues, want %d", folder, got, want)
		}
	}
}

// A file can be for a newer version than its module, with the line that says when to build it.
func TestGoVersion_OfAFile(t *testing.T) {
	t.Parallel()

	const code = "package p\n\nfunc F(max int) int { return max }\n" // max came with Go 1.21

	for line, want := range map[string]int{
		"//go:build go1.21":               1,
		"//go:build linux && go1.24":      1,
		"//go:build go1.20":               0,
		"//go:build !go1.21":              0,
		"//go:build linux || go1.21":      0,
		"//go:build linux":                0,
		"// go:build go1.21":              0,
		"// Built with //go:build go1.21": 0,
	} {
		dir := writeFiles(t, map[string]string{"go.mod": "module a\n\ngo 1.20\n", "a.go": line + "\n\n" + code})
		if got := countIssues(t, newConfig(warn("no-builtin-shadowing"), false), Options{}, dir); got != want {
			t.Errorf("%s: got %d issues, want %d", line, got, want)
		}
	}
}

func TestGoMinor(t *testing.T) {
	t.Parallel()

	for mod, want := range map[string]int{
		"module a\n\ngo 1.26.0\n":                    26,
		"module a\r\n\r\ngo 1.9\r\n":                 9,
		"go 1.21rc1\ntoolchain go1.27.4\n":           21,
		"// go 1.5\nmodule a // go 1.6\n\ngo 1.22\n": 22,
		"module a\n": oldestGo,
		"":           oldestGo,
	} {
		if got := goMinor(mod); got != want {
			t.Errorf("%q: got %d, want %d", mod, got, want)
		}
	}
}

// A file that the run leaves out can have the comment of the package, and the cache knows about it.
func TestUsePackageComments_InAnotherFile(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{"a.go": "package p\n", "doc.go": "// Package p does it.\npackage p\n"})
	doc := filepath.Join(dir, "doc.go")

	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing", func() error { return nil }, 0},
		{"another comment", func() error { return os.WriteFile(doc, []byte("// Does it.\npackage p\n"), 0o644) }, 0},
		{"no comment", func() error { return os.WriteFile(doc, []byte("package p\n"), 0o644) }, 1},
		{"one file", func() error { return os.Remove(doc) }, 1},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}

		for _, from := range []string{"the files", "the cache"} {
			got := countIssues(t, newConfig(warn("use-package-comments"), true), Options{}, filepath.Join(dir, "a.go"))
			if got != step.want {
				t.Errorf("after %s, from %s: got %d issues, want %d", step.name, from, got, step.want)
			}
		}
	}
}
