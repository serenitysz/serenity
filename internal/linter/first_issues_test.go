package linter

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// A limited run reports exactly the head of the unlimited report, for any limit, any number
// of workers, and with the cache off, cold and warm. The tree puts files between the
// subdirectories of their own directory.
func TestProcessPath_LimitKeepsTheFirstIssues(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for i, dir := range []string{"", "a/", "a-b/", "a/m/", "a/m/deep/", "a.d/", "z/"} {
		for j, name := range []string{"a", "m", "m-n", "z"} {
			body := fmt.Sprintf("package p\n\nvar V%d%d = 4%d%d\n\n", i, j, i, j)
			for k := range (i + j) % 4 {
				body += fmt.Sprintf("func F%d%d%d() int { return 7%d + 9%d }\n", i, j, k, i, j)
			}

			write(dir+name+".go", body)
		}
	}

	write("a/clean.go", "package p\n")
	write("a/broken.go", "package p\n\nfunc (\n")
	write("a/m/suppressed.go", "package p\n\n//serenity:ignore no-magic-numbers: test\nvar S = 42\n\n"+
		"//serenity:ignore no-magic-numbers: unused\nvar T = S\n\nvar U = 43\n")

	want, err := New(magicNumbersConfig(false), Options{}).ProcessPath(root)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.IsSortedFunc(want, compareIssues) {
		t.Fatal("the output is not in order")
	}

	if len(want) < 50 {
		t.Fatalf("the tree has only %d issues", len(want))
	}

	for limit := range len(want) + 2 { // 0 is no limit
		for _, workers := range []int{1, 4, 16} {
			check := func(mode string, caching bool) {
				l := New(magicNumbersConfig(caching), Options{MaxIssues: limit})
				l.Workers = workers

				got, err := l.ProcessPath(root)
				if err != nil {
					t.Fatal(err)
				}

				first := want
				if limit > 0 {
					first = want[:min(limit, len(want))]
				}

				if !slices.Equal(got, first) {
					t.Fatalf("limit %d, %d workers, %s: got %d issues that are not the first ones:\n%v",
						limit, workers, mode, len(got), got)
				}
			}

			check("no cache", false)
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
			check("cold cache", true)
			check("warm cache", true)
		}
	}
}

// The rules that look at the rest of the package ask the files that the limit leaves out too.
func TestProcessPath_LimitWithEachRule(t *testing.T) {
	t.Parallel()

	for _, f := range sampled(fixtures(t)) {
		// With a file for each declaration, it leaves more of them out.
		src := splitDeclarations(f.src)
		if src == nil {
			src = f.src
		}

		dir := writeSources(t, src)

		all, err := New(f.cfg, Options{}).ProcessPath(dir)
		if err != nil {
			t.Fatal(err)
		}

		for limit := 1; limit < len(all); limit++ {
			l := New(f.cfg, Options{MaxIssues: limit})
			l.Workers = 1 // so that it leaves the same files out each time

			some, err := l.ProcessPath(dir)
			if err != nil {
				t.Fatal(err)
			}

			if got, want := issueLines(some), issueLines(all[:limit]); !slices.Equal(got, want) {
				t.Errorf("%s: the first %d issues are\n%q, want\n%q", f.name, limit, got, want)
				break
			}
		}
	}
}

func TestProcessPath_LimitOnOneFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	body := "package p\n\n//serenity:ignore no-magic-numbers: test\nvar A = 41\n\nvar B = 42\n\nvar C = 43\n\nvar D = 44\n"

	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	// The suppressed issue on line 4 does not use up the limit.
	issues, err := New(magicNumbersConfig(false), Options{MaxIssues: 2}).ProcessPath(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(issues) != 2 || issues[0].Line != 6 || issues[1].Line != 8 {
		t.Fatalf("got %v, want the issues of lines 6 and 8", issues)
	}
}

// To render an issue takes longer than to find it, so a limited run renders only those that it writes. It
// does not wait for a package to end before another worker helps with its files, but it starts with few.
func TestRun_LimitWastesNothing(t *testing.T) {
	const files, issuesPerFile, workers = 60, 30, 16

	dir := t.TempDir()

	for i := range files {
		body := "package p\n" + strings.Repeat("\nvar _ = f(42)\n", issuesPerFile)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d.go", i)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	for _, limit := range []int{1, 20, issuesPerFile, 3*issuesPerFile + 1, files * issuesPerFile, files*issuesPerFile + 1} {
		for _, mode := range []string{"no cache", "cold cache", "warm cache"} {
			var renderers, rendered, written atomic.Int64

			l := New(magicNumbersConfig(mode != "no cache"), Options{MaxIssues: limit})
			l.Workers = workers

			err := l.Run([]string{dir}, func() Renderer {
				renderers.Add(1)

				return func(issues []rules.Issue, _ Sources) func() error {
					rendered.Add(int64(len(issues)))

					return func() error {
						written.Add(int64(len(issues)))
						return nil
					}
				}
			})
			if err != nil {
				t.Fatal(err)
			}

			if want := int64(min(limit, files*issuesPerFile)); written.Load() != want || rendered.Load() != want {
				t.Errorf("limit %d, %s: rendered %d issues and wrote %d, want %d", limit, mode, rendered.Load(), written.Load(), want)
			}

			// One is of the goroutine that writes, and one of the first worker.
			most := int64(1 + maxFirstWorkers + files/filesPerWorker)
			if got := renderers.Load(); mode == "no cache" && limit > issuesPerFile && got < 3 || got > most {
				t.Errorf("limit %d, %s: %d renderers, want 3 to %d", limit, mode, got, most)
			}
		}
	}
}

// Whatever the order files arrive in, the bound is the file that holds the last issue within
// the limit.
func TestFirstIssues_AnyArrivalOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	for range 2000 {
		var files []fileCount
		limit := 1 + rng.IntN(40)
		total, bound := 0, ""

		for i := range rng.IntN(30) {
			file := fileCount{path: fmt.Sprintf("f%02d", i), issues: rng.IntN(5)}
			files = append(files, file)

			total += file.issues
			if bound == "" && total >= limit {
				bound = file.path
			}
		}

		rng.Shuffle(len(files), func(i, j int) { files[i], files[j] = files[j], files[i] })

		first := newFirstIssues(limit)
		for _, file := range files {
			first.add(file.path, file.issues)
		}

		if got := first.bound.Load(); (got == nil) != (bound == "") || (got != nil && *got != bound) {
			t.Fatalf("limit %d: got bound %v, want %q", limit, got, bound)
		}
	}
}

func TestFirstIssues_ExcludesWhatCannotReachTheOutput(t *testing.T) {
	sep := string(os.PathSeparator)
	first := newFirstIssues(2)
	first.add("m"+sep+"b.go", 1)

	if first.excludes("z.go") || first.excludesDir("z") {
		t.Fatal("nothing is excluded below the limit")
	}

	first.add("m"+sep+"d.go", 2)

	if first.excludes("m"+sep+"c.go") || first.excludes("m"+sep+"d.go") || first.excludesDir("m") {
		t.Fatal("excluded a path that can still reach the output")
	}

	if !first.excludes("m"+sep+"e.go") || !first.excludesDir("m"+sep+"e") || !first.excludesDir("n") {
		t.Fatal("kept a path past the bound")
	}

	first.add("a.go", 1)

	if !first.excludes("m" + sep + "d.go") {
		t.Fatal("the bound did not move down")
	}

	unlimited := newFirstIssues(0)
	unlimited.add("a.go", 9)

	if unlimited.excludes("z") || unlimited.excludesDir("z") {
		t.Fatal("a run without a limit excludes nothing")
	}

	if unlimited.stop(); !unlimited.excludes("a.go") {
		t.Fatal("a stopped run still takes files")
	}
}

// compareIssues orders issues as the output has them: by path, then by position.
func compareIssues(a, b rules.Issue) int {
	return cmp.Or(strings.Compare(a.Path, b.Path), rules.ComparePosition(&a, &b))
}
