package changes

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/gittest"
)

// before returns the old text of every file that differs, by the path from dir. A new one has "new".
func before(t *testing.T, s *Set, dir string) map[string]string {
	t.Helper()

	all := map[string]string{}

	for folder := range s.blobs {
		texts, err := s.Before(folder)
		if err != nil {
			t.Fatal(err)
		}

		for path, text := range texts {
			if !s.Has(path) || !s.In(folder) || !s.Below(folder) || !s.Below(dir) {
				t.Errorf("%s is among the changes, but not for all of them", path)
			}

			rel, _ := filepath.Rel(dir, path)
			if all[filepath.ToSlash(rel)] = string(text); text == nil {
				all[filepath.ToSlash(rel)] = "new"
			}
		}
	}

	return all
}

func find(t *testing.T, ref string, targets ...string) *Set {
	t.Helper()

	s, err := Find(targets, ref)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// long is a text that git can tell a renamed file by.
func long(name string) string { return strings.Repeat("// line of "+name+"\n", 20) }

func TestFind(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{
		".gitignore": "ignored.go\n", "same.go": "same", "edited.go": "edited", "staged.go": "staged", "committed.go": "committed",
		"gone.go": "gone", "undone.go": "undone", "unlisted.go": "unlisted", "empty.go": "", "notes.txt": "notes",
		"moved/far.go": "far", "old.go": long("old"), "a/one.go": long("one"), "a/two.go": long("two"), "deep/er/x.go": "x", "main.go": "main",
		"with space/ação '1'.go": "quotes",
	})
	started := r.Git("rev-parse", "HEAD")

	r.Git("switch", "-q", "-c", "work")
	r.Commit(map[string]string{"committed.go": "2", "undone.go": "2", "added.go": "added", "empty.go": "2", "with space/ação '1'.go": "2"})
	r.Git("mv", "old.go", "renamed.go")
	r.Git("mv", "a", "b")
	r.Git("rm", "-q", "gone.go")
	r.Commit(map[string]string{"renamed.go": long("old") + "// more\n", "undone.go": "undone"})

	r.Git("switch", "-q", "main")
	r.Commit(map[string]string{"main.go": "2", "of-main.go": "it is not in the branch"})
	r.Git("switch", "-q", "work")

	r.Write(map[string]string{"staged.go": "2"})
	r.Git("add", "staged.go")
	r.Git("rm", "-q", "--cached", "unlisted.go")

	if err := os.Rename(filepath.Join(r.Dir, "moved"), filepath.Join(r.Dir, "away")); err != nil {
		t.Fatal(err)
	}

	r.Write(map[string]string{
		"edited.go": "2", "untracked.go": "untracked", "ignored.go": "ignored", "notes.txt": "2", "deep/er/x.go": "2",
		"same.go": "same", // written again, with another time
	})

	s := find(t, "main", r.Dir)
	if s.Since != "main" || s.Commit != started {
		t.Errorf("compared with %s, at %s; want main, at %s", s.Since, s.Commit, started)
	}

	want := map[string]string{
		"edited.go": "edited", "staged.go": "staged", "committed.go": "committed", "gone.go": "gone", "unlisted.go": "unlisted",
		"empty.go": "", "added.go": "new", "untracked.go": "new", "renamed.go": long("old"), "b/one.go": long("one"),
		"b/two.go": long("two"), "moved/far.go": "far", "away/far.go": "far", "deep/er/x.go": "x", "with space/ação '1'.go": "quotes",
	}
	if got := before(t, s, r.Dir); !maps.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	if !s.Below(filepath.Join(r.Dir, "deep")) || s.In(filepath.Join(r.Dir, "deep")) || s.Below(filepath.Join(r.Dir, "a")) {
		t.Error("only a folder with a change inside it is above one")
	}

	// The settings of the user change neither what git says nor how.
	for _, setting := range []string{"diff.renames", "diff.noprefix", "diff.relative", "core.quotePath", "color.ui"} {
		r.Git("config", setting, map[bool]string{true: "always", false: "false"}[setting == "color.ui"])
	}

	if got := before(t, find(t, "main", r.Dir), r.Dir); !maps.Equal(got, want) {
		t.Errorf("with settings: got %q", got)
	}
}

func TestFind_OnlyTheTargets(t *testing.T) {
	r := gittest.New(t)
	r.Commit(nil)

	names := []string{"a.go", "in/b.go", "in/er/c.go", "in[er]/d.go", "inn/e.go", "x.go/f.go"}
	for _, name := range names {
		r.Write(map[string]string{name: "package p"})
	}

	if err := os.MkdirAll(filepath.Join(r.Dir, "elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, wd := range []string{".", "in", "elsewhere", ".."} {
		t.Chdir(filepath.Join(r.Dir, wd))

		for targets, want := range map[string][]string{
			".":             names,
			"in":            {"in/b.go", "in/er/c.go"},
			"in[er]":        {"in[er]/d.go"},
			"a.go":          {"a.go"},
			"x.go":          {"x.go/f.go"},
			"a.go inn":      {"a.go", "inn/e.go"},
			"in/er in/b.go": {"in/b.go", "in/er/c.go"},
		} {
			var paths []string
			for _, target := range strings.Fields(targets) {
				paths = append(paths, filepath.Join(r.Dir, target))
			}

			got := slices.Sorted(maps.Keys(before(t, find(t, "HEAD", paths...), r.Dir)))
			if !slices.Equal(got, want) {
				t.Errorf("in %s, %s: got %q, want %q", wd, targets, got, want)
			}
		}
	}
}

// A file keeps its old text when it comes from outside the targets, or from outside the folder.
func TestFind_FromOutside(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": long("a"), "out/b.go": long("b"), "out/c.go": "c", "in/d.go": "d"})
	r.Git("mv", "a.go", "in/renamed.go")
	r.Git("mv", "out/b.go", "in/b.go")

	if err := os.Rename(filepath.Join(r.Dir, "out", "c.go"), filepath.Join(r.Dir, "in", "c.go")); err != nil {
		t.Fatal(err)
	}

	for _, wd := range []string{".", "in"} {
		t.Chdir(filepath.Join(r.Dir, wd))

		for target, want := range map[string]map[string]string{
			"in":            {"in/renamed.go": long("a"), "in/b.go": long("b"), "in/c.go": "c"},
			"in/renamed.go": {"in/renamed.go": long("a")},
			"in/c.go":       {"in/c.go": "c"},
		} {
			path := filepath.Join(r.Dir, target)
			s := find(t, "HEAD", path)
			texts, err := s.Before(path)

			if got := len(texts); err != nil || got != len(want) {
				t.Errorf("in %s, %s: got %d files and %v, want %d", wd, target, got, err, len(want))
			}

			for name, text := range want {
				if got := string(texts[filepath.Join(r.Dir, name)]); got != text {
					t.Errorf("in %s, %s: the old text of %s is %q", wd, target, name, got)
				}
			}
		}
	}
}

// git gives a hook paths that are relative to the top of the repository, where it runs, and Emacs has
// git take the paths of every command as they are.
func TestFind_InAHook(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"in/a.go": "1"})
	r.Write(map[string]string{"in/a.go": "2"})

	for _, variable := range []string{"GIT_INDEX_FILE=.git/index", "GIT_DIR=.git", "GIT_LITERAL_PATHSPECS=1"} {
		name, value, _ := strings.Cut(variable, "=")
		t.Setenv(name, value)

		got := before(t, find(t, "HEAD", filepath.Join(r.Dir, "in")), r.Dir)
		if !maps.Equal(got, map[string]string{"in/a.go": "1"}) {
			t.Errorf("with %s: got %q", variable, got)
		}
	}
}

func TestFind_InAWorktree(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "1"})

	tree := gittest.Repository{T: t, Dir: filepath.Join(t.TempDir(), "tree")}
	r.Git("worktree", "add", "-q", "-b", "work", tree.Dir)
	tree.Write(map[string]string{"a.go": "2"})

	if got := before(t, find(t, "main", tree.Dir), tree.Dir); !maps.Equal(got, map[string]string{"a.go": "1"}) {
		t.Errorf("got %q", got)
	}
}

func TestFind_Links(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege")
	}

	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "1", "in/b.go": "1"})

	link := filepath.Join(r.Dir, "link.go")
	if err := os.Symlink("a.go", link); err != nil {
		t.Fatal(err)
	}

	r.Commit(nil)

	// The old text of a link is where it leads, and not one of a Go file.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}

	r.Write(map[string]string{"link.go": "a file", "in/b.go": "2"})

	if got := before(t, find(t, "HEAD", r.Dir), r.Dir); !maps.Equal(got, map[string]string{"link.go": "new", "in/b.go": "1"}) {
		t.Errorf("got %q", got)
	}

	// Paths stay as the user wrote them.
	other := filepath.Join(t.TempDir(), "other")
	if err := os.Symlink(filepath.Join(r.Dir, "in"), other); err != nil {
		t.Fatal(err)
	}

	t.Chdir(other)

	if got := before(t, find(t, "HEAD", other), other); !maps.Equal(got, map[string]string{"b.go": "1"}) {
		t.Errorf("through a link: got %q", got)
	}
}

func TestFind_DefaultBranch(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "1"})

	clone := gittest.Repository{T: t, Dir: filepath.Join(t.TempDir(), "clone")}
	r.Git("clone", "-q", r.Dir, clone.Dir)
	clone.Git("switch", "-q", "-c", "work")
	clone.Commit(map[string]string{"a.go": "2"})
	t.Chdir(clone.Dir)

	compared := func(name, want string) {
		t.Helper()

		s := find(t, "", clone.Dir)
		if got := before(t, s, clone.Dir); s.Since != want || !maps.Equal(got, map[string]string{"a.go": "1"}) {
			t.Errorf("%s: since %s: got %q, want since %s", name, s.Since, got, want)
		}
	}

	r.Git("branch", "develop")
	clone.Git("fetch", "-q")
	clone.Git("remote", "set-head", "origin", "develop")
	compared("the one of the remote", "origin/develop")

	// git init and actions/checkout leave it out.
	clone.Git("remote", "set-head", "origin", "--delete")
	compared("a remote that does not tell", "origin/main")

	clone.Git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
	compared("a branch that is gone", "origin/main")

	clone.Git("remote", "set-head", "origin", "--delete")
	clone.Git("update-ref", "refs/remotes/origin/master", "refs/remotes/origin/main")
	clone.Git("update-ref", "-d", "refs/remotes/origin/main")
	compared("an old repository", "origin/master")
}

// A run that cannot compare says so. It would be worse to check nothing, or everything, as if it had.
func TestFind_Errors(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "1"})
	r.Git("switch", "-q", "--orphan", "unrelated")
	r.Commit(map[string]string{"b.go": "1"})

	empty := gittest.Repository{T: t, Dir: t.TempDir()}
	empty.Git("init", "-q", "-b", "main")

	outside := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))

	for _, c := range []struct{ dir, ref, message, hint string }{
		{r.Dir, "nope", "could not compare with nope: Not a valid object name nope", "fetch it first"},
		{r.Dir, "--output=x", "could not compare with --output=x: Not a valid object name", "--since"},
		{r.Dir, "main", "main and HEAD have no commit in common", "git fetch --unshallow"},
		{r.Dir, "", "could not find the default branch of origin", "git.base"},
		{empty.Dir, "HEAD", "Not a valid object name HEAD", "there is no commit yet"},
		{outside, "main", "not a git repository", "in a git repository"},
		{outside, "", "not a git repository", "in a git repository"},
	} {
		t.Chdir(c.dir)

		_, err := Find([]string{c.dir}, c.ref)
		if err == nil || !strings.Contains(err.Error(), c.message) || !strings.Contains(exception.Hint(err), c.hint) {
			t.Errorf("%q: got the error %v, with the hint %q", c.ref, err, exception.Hint(err))
		}

		if exception.ExitCode(err) != exception.ExitUsage {
			t.Errorf("%q: exits with %d", c.ref, exception.ExitCode(err))
		}
	}

	// In a container, the files are often those of another user.
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")

	if _, err := Find([]string{r.Dir}, "main"); err == nil || !strings.Contains(exception.Hint(err), "safe.directory") {
		t.Errorf("of another user: got %v, with the hint %q", err, exception.Hint(err))
	}

	t.Setenv("PATH", outside)

	if _, err := Find([]string{r.Dir}, "main"); err == nil || !strings.Contains(exception.Hint(err), "install git") {
		t.Errorf("without git: got %v, with the hint %q", err, exception.Hint(err))
	}
}
