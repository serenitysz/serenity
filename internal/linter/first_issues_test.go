package linter

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func compareIssues(a, b rules.Issue) int {
	if c := strings.Compare(a.Path, b.Path); c != 0 {
		return c
	}

	return rules.ComparePosition(&a, &b)
}

// A limited run reports exactly the head of the unlimited report, for any limit, any number
// of workers, and with the cache off, cold and warm. The tree puts files between the
// subdirectories of their own directory in path order, which the walk does not follow.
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
	write("a/m/suppressed.go", "package p\n\n// @serenity-ignore no-magic-numbers: test\nvar S = 42\n\n"+
		"// @serenity-ignore no-magic-numbers: unused\nvar T = S\n\nvar U = 43\n")

	want, err := New(magicNumbersConfig(false), Options{}).ProcessPath(root)
	if err != nil {
		t.Fatal(err)
	}

	slices.SortFunc(want, compareIssues)

	if len(want) < 50 {
		t.Fatalf("the tree has only %d issues", len(want))
	}

	for limit := 1; limit <= len(want)+1; limit++ {
		for _, workers := range []int{1, 4, 16} {
			check := func(mode string, caching bool) {
				l := New(magicNumbersConfig(caching), Options{MaxIssues: limit})
				l.Workers = workers

				got, err := l.ProcessPath(root)
				if err != nil {
					t.Fatal(err)
				}

				if !slices.Equal(got, want[:min(limit, len(want))]) {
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

func TestProcessPath_LimitOnOneFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	body := "package p\n\n// @serenity-ignore no-magic-numbers: test\nvar A = 41\n\nvar B = 42\n\nvar C = 43\n\nvar D = 44\n"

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

func TestFirstIssues_AnyArrivalOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	for range 2000 {
		var files []fileIssues
		var all []rules.Issue

		for i := range rng.IntN(30) {
			file := fileIssues{path: fmt.Sprintf("f%02d", i)}
			for line := range rng.IntN(5) {
				file.issues = append(file.issues, rules.Issue{Path: file.path, Line: uint32(line + 1)})
			}

			files = append(files, file)
			all = append(all, file.issues...)
		}

		rng.Shuffle(len(files), func(i, j int) { files[i], files[j] = files[j], files[i] })

		limit := 1 + rng.IntN(40)
		first := newFirstIssues(limit)

		for _, file := range files {
			first.add(file.path, file.issues)
		}

		if got := first.take(); !slices.Equal(got, all[:min(limit, len(all))]) {
			t.Fatalf("limit %d: got %v, want the head of %v", limit, got, all)
		}
	}
}

func TestFirstIssues_ExcludesWhatCannotReachTheOutput(t *testing.T) {
	sep := string(os.PathSeparator)
	first := newFirstIssues(2)
	first.add("m"+sep+"b.go", []rules.Issue{{Line: 1}})

	if first.excludes("z.go") || first.excludesDir("z") {
		t.Fatal("nothing is excluded below the limit")
	}

	first.add("m"+sep+"d.go", []rules.Issue{{Line: 1}, {Line: 2}})

	if first.excludes("m"+sep+"c.go") || first.excludes("m"+sep+"d.go") || first.excludesDir("m") {
		t.Fatal("excluded a path that can still reach the output")
	}

	if !first.excludes("m"+sep+"e.go") || !first.excludesDir("m"+sep+"e") || !first.excludesDir("n") {
		t.Fatal("kept a path past the bound")
	}

	first.add("a.go", []rules.Issue{{Line: 1}})

	if !first.excludes("m" + sep + "d.go") {
		t.Fatal("the bound did not move down")
	}

	var unlimited *firstIssues
	if unlimited.excludes("z") || unlimited.excludesDir("z") {
		t.Fatal("a run without a limit excludes nothing")
	}
}
