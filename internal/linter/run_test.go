package linter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

// writeTree writes one file with an issue for each name, and returns their absolute paths.
func writeTree(t *testing.T, root string, names ...string) []string {
	t.Helper()

	paths := make([]string, len(names))

	for i, name := range names {
		paths[i] = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(paths[i]), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(paths[i], []byte("package p\n\nvar A = 41\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return paths
}

func issuePaths(t *testing.T, l *Linter, targets ...string) []string {
	t.Helper()

	issues, err := l.collect(targets...)
	if err != nil {
		t.Fatal(err)
	}

	paths := make([]string, len(issues))
	for i := range issues {
		paths[i] = issues[i].Path
	}

	return paths
}

// A run stops at the first write that fails, returns its error and leaves no goroutine blocked.
func TestRun_StopsWhenAWriteFails(t *testing.T) {
	root := t.TempDir()
	for i := range 300 {
		writeTree(t, root, fmt.Sprintf("p%03d/a.go", i), fmt.Sprintf("p%03d/sub/a.go", i))
	}

	broken := errors.New("broken pipe")
	writes := 0

	err := New(magicNumbersConfig(false), Options{}).Run([]string{root}, func() Renderer {
		return func([]rules.Issue, Sources) func() error {
			return func() error {
				writes++
				if writes == 3 {
					return broken
				}

				return nil
			}
		}
	})

	if !errors.Is(err, broken) || writes != 3 {
		t.Fatalf("got %v after %d writes, want the error of the third", err, writes)
	}
}

// Like the go command, a run leaves out what has the name of a Go file and no text.
func TestScan_LeavesOutWhatIsNoFile(t *testing.T) {
	t.Parallel()

	entries, err := fs.ReadDir(fstest.MapFS{
		"a.go": {}, "link.go": {Mode: fs.ModeSymlink}, "pipe.go": {Mode: fs.ModeNamedPipe},
		"socket.go": {Mode: fs.ModeSocket}, "terminal.go": {Mode: fs.ModeDevice | fs.ModeCharDevice},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}

	job, _, _ := scan("dir", entries)
	if want := []string{filepath.Join("dir", "a.go"), filepath.Join("dir", "link.go")}; !slices.Equal(job.files, want) {
		t.Errorf("got %q, want %q", job.files, want)
	}
}

// Fixes are all on disk before the first write, which may end the process.
func TestRun_FixesEverythingBeforeWriting(t *testing.T) {
	root := t.TempDir()
	const packages = 200

	paths := make([]string, packages)
	for i := range paths {
		paths[i] = writeTree(t, root, fmt.Sprintf("p%03d/a.go", i))[0]
		if err := os.WriteFile(paths[i], []byte("package p\n\nfunc F(n int) int {\n\tn += 1\n\treturn n\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := magicNumbersConfig(false)
	cfg.Linter.Rules = warn("use-inc-dec")

	written := false
	err := New(cfg, Options{Write: true}).Run([]string{root}, func() Renderer {
		return func([]rules.Issue, Sources) func() error {
			return func() error {
				if written {
					return nil
				}

				written = true

				for _, path := range paths {
					if src, err := os.ReadFile(path); err != nil || string(src) != "package p\n\nfunc F(n int) int {\n\tn++\n\treturn n\n}\n" {
						return fmt.Errorf("%s is not fixed: %q, %w", path, src, err)
					}
				}

				return nil
			}
		}
	})

	if err != nil || !written {
		t.Fatalf("got %v, written %v", err, written)
	}
}

// The index keeps what a run did not look at, drops what is gone, and belongs to one build.
func TestCache_OneIndexForTheProject(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", cacheDir)

	root := t.TempDir()
	writeTree(t, root, "a/a.go", "b/b.go", "c/c.go")

	keys := func() []string {
		l := New(magicNumbersConfig(true), Options{})
		l.main.cache.open()

		var keys []string
		for _, entry := range l.main.cache.entries {
			keys = append(keys, filepath.Base(entry.key))
		}

		return keys
	}

	run := func(targets ...string) { issuePaths(t, New(magicNumbersConfig(true), Options{}), targets...) }

	run(root)

	if got := fmt.Sprint(keys()); got != "[a b c]" {
		t.Fatalf("after a full run: %v", got)
	}

	if err := os.RemoveAll(filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}

	writeTree(t, root, "d/d.go")
	run(filepath.Join(root, "d"))
	run(filepath.Join(root, "d", "d.go"))

	if got := fmt.Sprint(keys()); got != "[a c d d.go]" {
		t.Fatalf("after a run over d alone: %v", got)
	}

	if files, err := os.ReadDir(cacheDir); err != nil || len(files) != 1 {
		t.Fatalf("got %v, %v, want one file", files, err)
	}

	l := New(magicNumbersConfig(true), Options{})
	l.main.cache.build = "another"

	if l.main.cache.open(); len(l.main.cache.entries) != 0 {
		t.Fatal("took the entries of another build")
	}
}

// Targets keep their order in the output, and the limit counts across them.
func TestRun_LimitAcrossTargets(t *testing.T) {
	root := t.TempDir()
	paths := writeTree(t, root, "a-b/x.go", "a.go", "a/x.go", "z/x.go")
	targets := []string{filepath.Dir(paths[0]), paths[1], filepath.Dir(paths[2]), filepath.Dir(paths[3])}

	for limit := range 6 {
		want := paths
		if limit > 0 {
			want = paths[:min(limit, len(paths))]
		}

		if got := issuePaths(t, New(magicNumbersConfig(false), Options{MaxIssues: limit}), targets...); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("limit %d: got %v, want %v", limit, got, want)
		}
	}
}

// A config that says nothing more than the one that it extends has its results, whatever folder it is in.
func TestCache_OfAConfigThatIsExtended(t *testing.T) {
	t.Parallel()

	root := writeFiles(t, map[string]string{
		"serenity.json":     `{ "linter": { "rules": { "max-params": 3 } }, "files": { "exclude": ["/gen", "mocks"] } }`,
		"api/serenity.json": `{ "$schema": "other", "extends": "../serenity.json", "files": { "exclude": ["old"] }, "issues": { "max": 1 } }`,
		"web/serenity.json": `{ "extends": "../serenity.json", "linter": { "rules": { "max-params": 4 } } }`,
	})

	hash := func(name string) string {
		cfg, err := config.Read(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}

		return cacheConfigHash(cfg)
	}

	if hash("serenity.json") != hash("api/serenity.json") {
		t.Error("the two do not share their results")
	}

	if hash("serenity.json") == hash("web/serenity.json") {
		t.Error("another rule does not make other results")
	}
}
