package cache

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

// lintProject lints a project with two packages, which leaves them in a new cache, and returns
// its directory.
func lintProject(t *testing.T) string {
	t.Helper()
	t.Setenv("SERENITY_CACHE_DIR", filepath.Join(t.TempDir(), "cache"))

	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(root, name, "x.go"), []byte("package "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &rules.Config{}

	nothing := func() linter.Renderer {
		return func([]rules.Issue, linter.Sources) func() error { return func() error { return nil } }
	}

	if err := linter.New(cfg, linter.Options{}).Run([]string{root}, nothing); err != nil {
		t.Fatal(err)
	}

	return root
}

func clean(t *testing.T, opts CleanOptions, paths ...string) string {
	t.Helper()

	var out bytes.Buffer
	if err := Clean(&out, paths, opts); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

func info(t *testing.T) infoDocument {
	t.Helper()

	var out bytes.Buffer
	if err := Info(&out, document.JSON); err != nil {
		t.Fatal(err)
	}

	var doc infoDocument
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("%v in %s", err, out.String())
	}

	return doc
}

func TestPathAndProjectCleanTheSame(t *testing.T) {
	for name, run := range map[string]func(t *testing.T, dir string) string{
		"path": func(t *testing.T, dir string) string { return clean(t, CleanOptions{Format: document.Pretty}, dir) },
		"pattern": func(t *testing.T, dir string) string {
			return clean(t, CleanOptions{Format: document.Pretty}, dir+"/...")
		},
		"project": func(t *testing.T, dir string) string {
			return clean(t, CleanOptions{Format: document.Pretty, Projects: []string{dir}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(lintProject(t), "a")

			if got := run(t, dir); !strings.HasPrefix(got, "done  removed 1 package (") {
				t.Fatalf("got %q", got)
			}

			if got := info(t); got.Packages != 1 {
				t.Fatalf("got %+v", got)
			}

			if got, want := run(t, dir), "info  nothing cached for "+dir+"\n\n  folder   "; !strings.HasPrefix(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestCleanReportsInJSON(t *testing.T) {
	root := lintProject(t)
	missing := filepath.Join(root, "missing")

	for _, dryRun := range []bool{true, false} {
		out := clean(t, CleanOptions{Format: document.JSON, DryRun: dryRun}, filepath.Join(root, "a"), missing)

		var doc cleanDocument
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}

		if doc.DryRun != dryRun || doc.Packages != 1 || doc.Bytes <= 0 || len(doc.NotCached) != 1 || doc.NotCached[0] != missing {
			t.Fatalf("got %s", out)
		}
	}

	if out := clean(t, CleanOptions{Format: document.JSON}); !strings.Contains(out, `"notCached":[]`) {
		t.Fatalf("got %s", out)
	}
}

func TestInfoDescribesTheCache(t *testing.T) {
	lintProject(t)

	doc := info(t)
	if doc.Indexes != 1 || doc.Packages != 2 || doc.Bytes <= 0 || doc.Oldest == nil || !doc.Oldest.Equal(*doc.Newest) {
		t.Fatalf("got %+v", doc)
	}

	if err := os.WriteFile(filepath.Join(doc.Dir, strings.Repeat("0", 64)+".idx"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := Info(&out, document.Pretty); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"\n  folder   " + doc.Dir + "\n", " • 2 packages in 1 index file\n", "\n  unused   3 B • 1 file of other versions\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("no %q in:\n%s", want, out.String())
		}
	}

	all := CleanOptions{Format: document.Pretty, DryRun: true, Again: "serenity cache clean --dry-run"}
	if got := clean(t, all); !strings.HasPrefix(got, "info  would remove 2 packages (") || !strings.HasSuffix(got, "\n  clean    serenity cache clean\n") {
		t.Fatalf("got %q", got)
	}

	all.DryRun = false
	clean(t, all)

	if got := info(t); got.Bytes != 0 || got.Oldest != nil || got.Newest != nil {
		t.Fatalf("got %+v", got)
	}

	if got, want := clean(t, all), "info  the cache is empty\n\n  folder   "+doc.Dir+"\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	out.Reset()

	if err := Info(&out, document.Pretty); err != nil || !strings.HasSuffix(out.String(), "\n  size     empty\n") {
		t.Fatalf("got %v and %q", err, out.String())
	}
}

func TestUsageErrors(t *testing.T) {
	root := lintProject(t)

	for name, run := range map[string]func(out *bytes.Buffer) error{
		"format": func(out *bytes.Buffer) error { return Info(out, "xml") },
		"empty path": func(out *bytes.Buffer) error {
			return Clean(out, []string{""}, CleanOptions{Format: document.Pretty})
		},
		"file": func(out *bytes.Buffer) error {
			return Clean(out, []string{filepath.Join(root, "a", "x.go")}, CleanOptions{Format: document.Pretty})
		},
	} {
		var out bytes.Buffer
		if err := run(&out); exception.ExitCode(err) != exception.ExitUsage || exception.Hint(err) == "" || out.Len() > 0 {
			t.Errorf("%s: got %v and %q", name, err, out.String())
		}
	}

	if got := clean(t, CleanOptions{Format: document.Pretty}, root+"x", root+"x/..."); strings.Count(got, "nothing cached for "+root+"x\n") != 1 {
		t.Errorf("got %q for the same path twice", got)
	}

	var out bytes.Buffer
	if err := Clean(&out, []string{""}, CleanOptions{Format: document.JSON}); err == nil || !strings.Contains(out.String(), `"kind":"usage"`) {
		t.Errorf("got %v and %q", err, out.String())
	}

	if got := info(t); got.Packages != 2 {
		t.Errorf("an error removed packages: %+v", got)
	}
}

func TestCacheDirThatIsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SERENITY_CACHE_DIR", path)

	var out bytes.Buffer
	for _, err := range []error{Info(&out, document.Pretty), Clean(&out, nil, CleanOptions{Format: document.Pretty})} {
		if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(exception.Hint(err), "SERENITY_CACHE_DIR") {
			t.Errorf("got %v, hint %q", err, exception.Hint(err))
		}
	}

	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}

func TestFormatSize(t *testing.T) {
	for bytes, want := range map[int64]string{
		0: "0 B", 999: "999 B", 1000: "1.0 kB", 999_949: "999.9 kB", 999_951: "1.0 MB", 35_799_816: "35.8 MB", 2_000_000_000: "2.0 GB",
	} {
		if got := formatSize(bytes); got != want {
			t.Errorf("%d: got %q, want %q", bytes, got, want)
		}
	}
}
