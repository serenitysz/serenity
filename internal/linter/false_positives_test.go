package linter

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func preferConst(caching bool) *rules.Config {
	return newConfig(warn("use-const"), caching)
}

func countIssues(t *testing.T, cfg *rules.Config, opts Options, target string) int {
	t.Helper()

	issues, err := New(cfg, opts).ProcessPath(target)
	if err != nil {
		t.Fatal(err)
	}

	return len(issues)
}

// cacheHit reports whether the cache on disk answers for the file at path, or for a folder with these files.
func cacheHit(t *testing.T, l *Linter, path string, files ...string) bool {
	t.Helper()

	if files == nil {
		files = []string{path}
	}

	inputs, err := probePackageInputs(nil, files)
	if err != nil {
		t.Fatal(err)
	}

	cache := l.main.cache
	_, _, hit := cache.load(path, nil, inputs, nil)
	cache.opening = sync.Once{} // the run reads what is on the disk

	return hit
}

// What changes a package-level variable may be in a file that the run does not lint.
func TestUseConst_ReadsTheFilesTheRunLeavesOut(t *testing.T) {
	const declares = "package p\n\nvar level = 3\n\nfunc get() int { return level }\n"

	for name, files := range map[string]map[string]string{
		"another file":  {"b.go": "package p\n\nfunc bump() { level++ }\n"},
		"a test":        {"a_test.go": "package p\n\nfunc set() { level = 4 }\n"},
		"assembly":      {"a.s": "TEXT ·set(SB), 4, $0\n\tMOVQ $4, ·level(SB)\n\tRET\n"},
		"with linkname": {"a.go": "package p\n\nimport _ \"unsafe\"\n\n//go:linkname level\nvar level = 3\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

			all := map[string]string{"a.go": declares}
			for file, src := range files {
				all[file] = src
			}

			dir := writeFiles(t, all)

			for range 2 {
				if n := countIssues(t, preferConst(true), Options{}, filepath.Join(dir, "a.go")); n != 0 {
					t.Fatalf("%d issues for a variable that is changed elsewhere", n)
				}
			}
		})
	}

	// The file on its own, or with files that do not name the variable, still has the issue.
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{"a.go": declares, "b.go": "package p\n\nvar levels []int\n"})
	target := filepath.Join(dir, "a.go")

	for range 2 {
		if n := countIssues(t, preferConst(true), Options{}, target); n != 1 {
			t.Fatalf("%d issues, want 1", n)
		}
	}

	// The cache answers while the other files stay as they were, and no other appears.
	if !cacheHit(t, New(preferConst(true), Options{}), target) {
		t.Fatal("the package is not cached")
	}

	if err := os.WriteFile(filepath.Join(dir, "c.go"), []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if cacheHit(t, New(preferConst(true), Options{}), target) {
		t.Fatal("the cache answered after another file appeared")
	}

	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package p\n\nfunc bump() { level++ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if n := countIssues(t, preferConst(true), Options{}, target); n != 0 {
		t.Fatalf("%d issues after another file started to change the variable", n)
	}
}

func TestUseConst_ReadsFilesOverTheSizeLimit(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{
		"a.go": "package p\n\nvar level = 3\n",
		"b.go": "package p\n\n// A comment that makes this file too large.\nfunc bump() { level++ }\n",
	})

	if n := countIssues(t, preferConst(false), Options{MaxFileSize: new(int64(40))}, dir); n != 0 {
		t.Fatalf("%d issues for a variable that a skipped file changes", n)
	}
}

// An issue names the file itself, so its line must be the one in it, not what //line says.
func TestLineDirectivesDoNotMoveIssues(t *testing.T) {
	const src = `package sample

func f(n int) int {
//line gram.y:900
	n += 1
	n += 1 // @serenity-ignore use-inc-dec: kept
//line gram.y:2000
	return n
}
`

	report := lintFile(t, src, warn("use-inc-dec", "max-func-lines"), Options{})

	if len(report.issues) != 1 || report.issues[0].Line != 5 {
		t.Fatalf("got %+v, want one issue, on line 5", report.issues)
	}
}
