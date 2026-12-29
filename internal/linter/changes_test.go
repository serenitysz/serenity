package linter

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/gittest"
	"github.com/serenitysz/serenity/internal/rules"
)

// staged asks newIssues for what is staged.
var staged = new(changes.Set)

// newIssues returns what a run finds in the work that is not committed, as "a.go:3 rule".
func newIssues(r gittest.Repository, workers int, opts Options, targets ...string) []string {
	r.Helper()

	if len(targets) == 0 {
		targets = []string{r.Dir}
	}

	find := func(targets []string) (*changes.Set, error) { return changes.Find(targets, "HEAD") }
	if opts.Changes != nil { // staged asks for the other kind
		find = changes.FindStaged
	}

	set, err := find(targets)
	if err != nil {
		r.Fatal(err)
	}

	defer set.Close()

	cfg := config.Default()
	cfg.Root = r.Dir
	cfg.Linter.Rules = config.PresetRules(rules.All).With(rules.RuleSet{
		"max-func-lines": {Max: new(uint16(8))}, "use-exported-comments": {Off: true}, "use-package-comments": {Off: true},
	})
	opts.Changes = set

	l := New(cfg, opts)
	l.Workers = workers

	issues, err := l.collect(targets...)
	if err != nil {
		r.Fatal(err)
	}

	found := make([]string, len(issues))
	for i, issue := range issues {
		rel, _ := filepath.Rel(r.Dir, issue.Path)
		found[i] = fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), issue.Line, rules.GetRuleName(issue.ID))
	}

	return found
}

// A run that compares shows only the issues that the changes bring, wherever these are, and none of
// those that were there: in the lines around, in a file that moved or in code that did.
func TestChanges_OnlyNewIssues(t *testing.T) {
	const (
		magic = "package p\n\nfunc F(n int) bool {\n\treturn n > 42\n}\n"
		other = "\nfunc G(n int) bool {\n\treturn n > 43\n}\n"
		level = "package p\n\nvar level = 3\n\nfunc get() int { return level }\n"
		grown = "package p\n\nfunc F(n int) int {\n\tn++\n%s\treturn n\n}\n"
	)

	// git can tell where this goes, with or without a line more.
	moves := "package p\n" + strings.Repeat("\nfunc f() {}\n", 20)

	for name, c := range map[string]struct {
		before, after map[string]string // "" removes a file
		want          []string
	}{
		"nothing": {map[string]string{"a.go": magic}, nil, nil},
		"a new issue under an old one": {
			map[string]string{"a.go": magic}, map[string]string{"a.go": magic + other}, []string{"a.go:8 no-magic-numbers"},
		},
		"an old issue that moves down": {
			map[string]string{"a.go": magic}, map[string]string{"a.go": strings.Replace(magic, "\n\n", "\n\nfunc g() {}\n\n", 1)}, nil,
		},
		"a function that grows over its limit": {
			map[string]string{"a.go": fmt.Sprintf(grown, "")}, map[string]string{"a.go": fmt.Sprintf(grown, strings.Repeat("\tn++\n", 6))},
			[]string{"a.go:3 max-func-lines"},
		},
		"a function that grows and was over it": {
			map[string]string{"a.go": fmt.Sprintf(grown, strings.Repeat("\tn++\n", 6))},
			map[string]string{"a.go": fmt.Sprintf(grown, strings.Repeat("\tn++\n", 7))}, nil,
		},
		"a function that was over its limit and gets another signature": {
			map[string]string{"a.go": fmt.Sprintf(grown, strings.Repeat("\tn++\n", 6))},
			map[string]string{"a.go": strings.Replace(fmt.Sprintf(grown, strings.Repeat("\tn++\n", 6)), "n int", "n, _ int", 1)}, nil,
		},
		"more on a line with a magic number": {
			map[string]string{"a.go": magic}, map[string]string{"a.go": strings.Replace(magic, "42", "42 || n < 0", 1)}, nil,
		},
		"another magic number in its place": {
			map[string]string{"a.go": magic}, map[string]string{"a.go": strings.Replace(magic, "42", "43", 1)},
			[]string{"a.go:4 no-magic-numbers"},
		},
		"another long line in the place of one": {
			map[string]string{"a.go": magic + "\n// " + strings.Repeat("a ", 60) + "\n"},
			map[string]string{"a.go": magic + "\n// " + strings.Repeat("b ", 60) + "\n"}, []string{"a.go:7 max-line-length"},
		},
		"a line that is indented": {
			map[string]string{"a.go": magic},
			map[string]string{"a.go": "package p\n\nfunc F(n int) bool {\n\tif n < 0 {\n\t\treturn n > 42\n\t}\n\n\treturn false\n}\n"}, nil,
		},
		"a function that moves to another file": {
			map[string]string{"a.go": magic + other},
			map[string]string{"a.go": magic, "b.go": "package p\n" + other}, nil,
		},
		"a file that is gone, with its function in another": {
			map[string]string{"a.go": magic, "b.go": "package p\n" + other},
			map[string]string{"a.go": magic + other, "b.go": ""}, nil,
		},
		"the same line again": {
			map[string]string{"a.go": magic},
			map[string]string{"a.go": "package p\n\nfunc E(n int) bool {\n\treturn n > 42\n}\n" + strings.TrimPrefix(magic, "package p\n")},
			[]string{"a.go:4 no-magic-numbers"},
		},
		"a file that moves": {
			map[string]string{"in/a.go": magic + other}, map[string]string{"in/a.go": "", "on/a.go": magic + other}, nil,
		},
		"a new file": {
			map[string]string{"a.go": magic}, map[string]string{"b.go": "package p\n" + other}, []string{"b.go:4 no-magic-numbers"},
		},
		"the last change of a variable goes, in another file": {
			map[string]string{"a.go": level, "b.go": "package p\n\nfunc set() { level = 4 }\n"},
			map[string]string{"b.go": "package p\n"}, []string{"a.go:3 use-const"},
		},
		"a file that is gone had the last change of a variable": {
			map[string]string{"a.go": level, "b.go": "package p\n\nfunc set() { level = 4 }\n"},
			map[string]string{"b.go": ""}, []string{"a.go:3 use-const"},
		},
		"a file that goes to another package had the last change of a variable": {
			map[string]string{"in/a.go": level, "in/b.go": moves + "\nfunc set() { level = 4 }\n"},
			map[string]string{"in/b.go": "", "on/b.go": moves}, []string{"in/a.go:3 use-const"},
		},
		"a function stays when its file goes to another package": {
			map[string]string{"in/a.go": "package p\n", "in/b.go": moves + other},
			map[string]string{"in/a.go": "package p\n" + other, "in/b.go": "", "on/b.go": moves}, nil,
		},
		"a new file uses a variable that could be a constant before": {
			map[string]string{"a.go": level}, map[string]string{"b.go": "package p\n\nfunc more() int { return level + 1 }\n"}, nil,
		},
		"a file changes what a suppression of another is for": {
			map[string]string{
				"a.go": strings.Replace(level, "var", "// @serenity-ignore use-const: why\nvar", 1), "b.go": "package p\n",
			},
			map[string]string{"b.go": "package p\n\nfunc set() { level = 0 }\n"}, []string{"a.go:3 unused-suppression"},
		},
		"a file changes the type that a comparison in another has": {
			map[string]string{
				"a.go": "package p\n\nfunc F() bool { return value == true }\n", "b.go": "package p\n\nvar value any = one()\n",
			},
			map[string]string{"b.go": "package p\n\nvar value bool = one()\n"}, []string{"a.go:3 no-bool-literal-compare"},
		},
		"a line of a file that did not change, again in one that did": {
			map[string]string{"a.go": magic + "\nvar level = 3\n\nfunc get() int { return level }\n", "b.go": "package p\n"},
			map[string]string{"b.go": "package p\n" + strings.ReplaceAll(other, "43", "42")}, []string{"b.go:4 no-magic-numbers"},
		},
		"a suppression goes": {
			map[string]string{"a.go": strings.Replace(magic, "\treturn", "\t// @serenity-ignore no-magic-numbers: why\n\treturn", 1)},
			map[string]string{"a.go": magic}, []string{"a.go:4 no-magic-numbers"},
		},
		"a suppression that has nothing left to do": {
			map[string]string{"a.go": strings.Replace(magic, "\treturn", "\t// @serenity-ignore no-magic-numbers: why\n\treturn", 1)},
			map[string]string{"a.go": strings.Replace(magic, "\treturn n > 42", "\t// @serenity-ignore no-magic-numbers: why\n\treturn n > 0", 1)},
			[]string{"a.go:4 unused-suppression"},
		},
		"a file that does not parse any more": {
			map[string]string{"a.go": magic}, map[string]string{"a.go": magic + "}\n"}, []string{"a.go:6 parse-error"},
		},
		"a line of a file that go ignores, in one that it does not": {
			map[string]string{"a.go": "package p\n", "_b.go": magic}, map[string]string{"a.go": magic, "_b.go": magic + "\n"},
			[]string{"a.go:4 no-magic-numbers"},
		},
		"a folder that is left out": {
			map[string]string{"vendor/a.go": "package p\n"},
			map[string]string{"vendor/a.go": magic, "testdata/a.go": magic}, nil,
		},
		"another module": {
			map[string]string{"in/go.mod": "module in\n", "in/a.go": "package p\n"}, map[string]string{"in/a.go": magic},
			[]string{"in/a.go:4 no-magic-numbers"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
			r.Commit(c.before)

			for file, text := range c.after {
				if text != "" {
					r.Write(map[string]string{file: text})
				} else if err := os.Remove(filepath.Join(r.Dir, file)); err != nil {
					t.Fatal(err)
				}
			}

			// The second time, the cache has the issues of the packages. One worker takes the files in order.
			for _, workers := range []int{1, 4} {
				if got := newIssues(r, workers, Options{}); !slices.Equal(got, c.want) {
					t.Errorf("%d workers: got %q, want %q", workers, got, c.want)
				}
			}

			r.Git("add", "-A") // it changes nothing

			if got := newIssues(r, 1, Options{MaxIssues: 1}); !slices.Equal(got, c.want) {
				t.Errorf("added, with a limit: got %q, want %q", got, c.want)
			}

			// What the disk has does not count for what is staged.
			for _, text := range []string{"", "package other\n\nfunc H(n int) bool { return n > 99 }\n", "}"} {
				for file := range c.after {
					if text != "" {
						r.Write(map[string]string{file: text})
					}
				}

				if got := newIssues(r, 1, Options{Changes: staged}); !slices.Equal(got, c.want) {
					t.Errorf("staged, with %q on the disk: got %q, want %q", text, got, c.want)
				}
			}
		})
	}
}

// The files next to one that is checked alone are those of the next commit too.
func TestChanges_StagedFileAlone(t *testing.T) {
	const (
		declares = "package p\n\nvar level = 1\n\nfunc get() int { return level }\n"
		assigns  = "package p\n\nfunc set(n int) { level = n }\n"
	)

	r := gittest.New(t)
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	r.Commit(map[string]string{"a.go": "package p\n", "b.go": "package p\n"})
	a := filepath.Join(r.Dir, "a.go")

	r.Write(map[string]string{"a.go": declares})
	r.Git("add", "-A")
	r.Write(map[string]string{"b.go": assigns, "untracked.go": assigns, "untracked.s": "level"})

	for _, target := range []string{a, r.Dir} {
		newIssues(r, 1, Options{}, target) // the cache then has what the disk makes of it

		if got, want := newIssues(r, 1, Options{Changes: staged}, target), []string{"a.go:3 use-const"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", target, got, want)
		}
	}

	r.Git("add", "b.go")
	r.Write(map[string]string{"b.go": "package p\n"})

	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}

	if got := newIssues(r, 1, Options{Changes: staged}); len(got) > 0 {
		t.Errorf("b.go sets it: got %q", got)
	}
}

// The commit that ends a merge has the issues of both branches, and only those of neither are new.
func TestChanges_WhileMerging(t *testing.T) {
	const (
		base   = "package p\n\nfunc E(n int) bool {\n\treturn n > 41\n}\n"
		ours   = base + "\nfunc F(n int) bool {\n\treturn n > 42\n}\n"
		theirs = base + "\nfunc F(n int) bool {\n\treturn n > 43\n}\n"
	)

	r := gittest.New(t)
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	r.Commit(map[string]string{"a.go": base})
	r.Git("switch", "-q", "-c", "theirs")
	r.Commit(map[string]string{"a.go": theirs, "b.go": strings.Replace(base, "E", "H", 1)})
	r.Git("switch", "-q", "main")
	r.Commit(map[string]string{"a.go": ours})

	merge := exec.Command("git", "merge", "-q", "theirs")
	merge.Dir = r.Dir

	if err := merge.Run(); err == nil {
		t.Fatal("there is no conflict")
	}

	for _, c := range []struct {
		text string
		want []string
	}{
		{ours, nil},
		{theirs, nil},
		{ours + "\nfunc G(n int) bool {\n\treturn n > 43\n}\n", nil}, // the line of theirs is in another place
		{ours + "\nfunc G(n int) bool {\n\treturn n > 42\n}\n", []string{"a.go:12 no-magic-numbers"}},
		{ours + "\nfunc G(n int) bool {\n\treturn n > 41\n}\n", []string{"a.go:12 no-magic-numbers"}}, // each branch has one
		{strings.Replace(ours, "42", "44", 1), []string{"a.go:8 no-magic-numbers"}},
	} {
		r.Write(map[string]string{"a.go": c.text})
		r.Git("add", "-A")

		for _, opts := range []Options{{}, {Changes: staged}} {
			if got := newIssues(r, 1, opts); !slices.Equal(got, c.want) {
				t.Errorf("staged %v, with\n%s\ngot %q, want %q", opts.Changes != nil, c.text, got, c.want)
			}
		}
	}
}

// --write changes only the lines of new issues, even when an old one has the same text.
func TestChanges_FixesOnlyNewIssues(t *testing.T) {
	const (
		old   = "package p\n\nfunc F(n int) int {\n\tn += 1\n\treturn n\n}\n"
		added = "\nfunc G(n int, ok bool) int {\n\tif ok == true {\n\t\tn += 1\n\t}\n\n\treturn n\n}\n"
		fixed = "\nfunc G(n int, ok bool) int {\n\tif ok {\n\t\tn++\n\t}\n\n\treturn n\n}\n"
	)

	for _, cached := range []bool{false, true} {
		r := gittest.New(t)
		t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
		r.Commit(map[string]string{"a.go": old, "b.go": old})
		r.Write(map[string]string{"a.go": strings.Replace(old, "\nfunc", strings.TrimSuffix(added, "\n")+"\n\nfunc", 1)})

		if cached {
			newIssues(r, 2, Options{})
		}

		got := newIssues(r, 2, Options{Write: true, Unsafe: true})
		if want := []string{"a.go:4 no-bool-literal-compare", "a.go:5 use-inc-dec"}; !slices.Equal(got, want) {
			t.Errorf("cached %v: fixed %q, want %q", cached, got, want)
		}

		want := strings.Replace(old, "\nfunc", strings.TrimSuffix(fixed, "\n")+"\n\nfunc", 1)
		for name, want := range map[string]string{"a.go": want, "b.go": old} {
			if text, err := os.ReadFile(filepath.Join(r.Dir, name)); err != nil || string(text) != want {
				t.Errorf("cached %v: %s is now\n%s\nwant\n%s", cached, name, text, want)
			}
		}

		if got := newIssues(r, 2, Options{Write: true, Unsafe: true}); len(got) > 0 {
			t.Errorf("cached %v: again: %q", cached, got)
		}
	}
}

// Files that the command line names are linted one by one, and an old issue of one of them says nothing
// about the others.
func TestChanges_FilesOneByOne(t *testing.T) {
	const issue = "package p\n\nfunc F(n int) bool {\n\treturn n > 42\n}\n"

	r := gittest.New(t)
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	r.Commit(map[string]string{"a.go": "package p\n", "b.go": issue, "c.go": issue})
	r.Write(map[string]string{"a.go": strings.Replace(issue, "F", "G", 1), "b.go": issue + "\nfunc H() {}\n"})

	var targets []string
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		targets = append(targets, filepath.Join(r.Dir, name))
	}

	for range 2 {
		if got, want := newIssues(r, 2, Options{}, targets...), []string{"a.go:4 no-magic-numbers"}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// The files next to one that is checked alone are the old ones for its old text.
func TestChanges_FileAlone(t *testing.T) {
	const (
		level = "package p\n\nvar level = 1\n\nfunc get() int { return level }\n"
		sets  = "package p\n\nfunc set(n int) { level = n }\n"
	)

	for name, c := range map[string]struct {
		before, after map[string]string
		want          []string
	}{
		"one that no longer changes a variable": {
			map[string]string{"a.go": level, "b.go": sets}, map[string]string{"b.go": "package p\n"}, []string{"a.go:3 use-const"},
		},
		"one that never did":     {map[string]string{"a.go": level, "b.go": "package p\n"}, map[string]string{"b.go": "package p\n\n"}, nil},
		"a new one that uses it": {map[string]string{"a.go": level}, map[string]string{"b.go": "package p\n\nvar _ = level\n"}, nil},
		"one that go ignores": {
			map[string]string{"a.go": level, "_b.go": sets}, map[string]string{"_b.go": "package p\n"}, nil,
		},
	} {
		r := gittest.New(t)
		t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
		r.Commit(c.before)
		r.Write(c.after)

		for _, text := range []string{level, level + "\nfunc more() {}\n"} { // it does not have to change itself
			r.Write(map[string]string{"a.go": text})

			if got := newIssues(r, 1, Options{}, filepath.Join(r.Dir, "a.go")); !slices.Equal(got, c.want) {
				t.Errorf("%s: got %q, want %q, with\n%s", name, got, c.want, text)
			}
		}
	}
}
