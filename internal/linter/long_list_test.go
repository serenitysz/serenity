package linter

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

const issuesAfterList = 1 + 8

// longList writes a package with a table between two small files, and returns its path and how many
// issues the folder has: one for each line of the table, and one for each other file. Files as long as
// the table come after it, which take any memory that is given back too soon.
func longList(t *testing.T) (table string, issues int) {
	t.Helper()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const lines = 2*issuesPerPart + issuesPerChunk/2

	dir := t.TempDir()
	write := func(name, src string) string {
		path := writeTree(t, dir, name)[0]
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		return path
	}

	list := strings.Repeat("\t41,\n", lines)
	table = write("table.go", "package p\n\nvar T = []int{\n"+list+"}\n")

	writeTree(t, dir, "a.go", "z.go")

	for i := range issuesAfterList - 1 {
		write(fmt.Sprintf("zz%d/a.go", i), "package p\n\nvar A = 41\n\n//"+strings.Repeat("-", len(list))+"\n")
	}

	return table, 1 + lines + issuesAfterList
}

// The writer renders a long list a part at a time, so its output never waits in memory as a whole. It
// has the same issues in the same order, whatever the limit, and with the text of the file at hand.
func TestRun_LongLists(t *testing.T) {
	table, all := longList(t)
	dir := filepath.Dir(table)

	src, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}

	for _, threads := range []int{1, runtime.GOMAXPROCS(0)} { // with one, memory that is free is taken at once
		t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

		for _, run := range []struct {
			name    string
			caching bool
			linted  bool // the run has the texts of the files
			limit   int
		}{
			{name: "no cache", linted: true},
			{name: "empty cache", caching: true, linted: true},
			{name: "full cache", caching: true},
			{name: "a limit in the first part", linted: true, limit: issuesPerChunk + 10},
			{name: "one part", linted: true, limit: issuesPerPart},
			{name: "one more than a part", linted: true, limit: issuesPerPart + 1},
			{name: "full cache with a limit", caching: true, limit: 2*issuesPerPart + 1},
			{name: "the last issue of the table", linted: true, limit: all - issuesAfterList},
			{name: "a limit over all", linted: true, limit: all + 1},
		} {
			t.Run(fmt.Sprintf("%s, %d threads", run.name, threads), func(t *testing.T) {
				defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(threads))

				var waiting, most atomic.Int64
				var got []rules.Issue

				err := New(magicNumbersConfig(run.caching), Options{MaxIssues: run.limit}).Run([]string{dir}, func() Renderer {
					return func(issues []rules.Issue, sources Sources) func() error {
						if len(issues) == 0 {
							t.Error("rendered nothing")
							return func() error { return nil }
						}

						if _, err := readfile.File(filepath.Join(dir, "zz0", "a.go")); err != nil {
							t.Error(err)
						}

						if issues[0].Path == table && run.linted {
							if s := sources.Find(table); s == nil || string(s.Data) != string(src) {
								t.Error("the text of the file is not there any more")
							}
						}

						kept := append([]rules.Issue(nil), issues...)
						if n := waiting.Add(int64(len(kept))); n > most.Load() {
							most.Store(n)
						}

						return func() error {
							waiting.Add(-int64(len(kept)))

							got = append(got, kept...)

							return nil
						}
					}
				})
				if err != nil {
					t.Fatal(err)
				}

				want := all
				if run.limit > 0 {
					want = min(all, run.limit)
				}

				if len(got) != want {
					t.Fatalf("got %d issues, want %d", len(got), want)
				}

				for i := 1; i < len(got); i++ {
					if got[i].Path < got[i-1].Path || got[i].Path == got[i-1].Path && got[i].Line <= got[i-1].Line {
						t.Fatalf("issue %d is out of order: %s:%d after line %d", i, got[i].Path, got[i].Line, got[i-1].Line)
					}
				}

				if n := most.Load(); n > issuesPerPart+issuesPerChunk {
					t.Errorf("%d issues waited to be written", n)
				}
			})
		}
	}
}

func TestRun_StopsInALongList(t *testing.T) {
	table, _ := longList(t)
	broken := errors.New("broken pipe")
	writes := 0

	err := New(magicNumbersConfig(false), Options{}).Run([]string{filepath.Dir(table)}, func() Renderer {
		return func([]rules.Issue, Sources) func() error {
			return func() error {
				if writes++; writes == issuesPerPart/issuesPerChunk+3 { // in the second part
					return broken
				}

				return nil
			}
		}
	})

	if want := issuesPerPart/issuesPerChunk + 3; !errors.Is(err, broken) || writes != want {
		t.Fatalf("got %v after %d writes, want the error of number %d", err, writes, want)
	}
}
