package changes

import (
	"maps"
	"os"
	"os/exec"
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

	for folder := range s.before {
		texts, err := s.Before(folder)
		if err != nil {
			t.Fatal(err)
		}

		for path, text := range texts {
			if !s.Has(path) || !s.In(folder) || !s.Below(folder) || !s.Below(dir) || !s.Any() {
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

	t.Cleanup(s.Close)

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
		"empty.go": "", "added.go": "new", "untracked.go": "new", "renamed.go": long("old"), "deep/er/x.go": "x",
		"a/one.go": long("one"), "a/two.go": long("two"), "b/one.go": long("one"), "b/two.go": long("two"),
		"moved/far.go": "far", "away/far.go": "far", "with space/ação '1'.go": "quotes",
	}
	if got := before(t, s, r.Dir); !maps.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	if !s.Below(filepath.Join(r.Dir, "deep")) || s.In(filepath.Join(r.Dir, "deep")) || s.Below(filepath.Join(r.Dir, "c")) {
		t.Error("only a folder with a change inside it is above one")
	}

	// The settings of the user change neither what git says nor how.
	for setting, value := range map[string]string{
		"diff.renames": "false", "diff.noprefix": "true", "diff.relative": "true", "core.quotePath": "true", "color.ui": "always",
	} {
		r.Git("config", setting, value)
	}

	if got := before(t, find(t, "main", r.Dir), r.Dir); !maps.Equal(got, want) {
		t.Errorf("with settings: got %q", got)
	}

	deep := filepath.Join(r.Dir, "deep")
	if got := before(t, find(t, "main", deep), deep); !maps.Equal(got, map[string]string{"er/x.go": "x"}) {
		t.Errorf("with settings, in a folder: got %q", got)
	}
}

func TestFind_OnlyTheTargets(t *testing.T) {
	r := gittest.New(t)
	r.Commit(nil)

	names := []string{"a.go", "in/b.go", "in/er/c.go", "in/z.go", "in[er]/d.go", "inn/e.go", "x.go/f.go"}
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
			"in":            {"in/b.go", "in/er/c.go", "in/z.go"},
			"in[er]":        {"in[er]/d.go"},
			"a.go":          {"a.go"},
			"x.go":          {"x.go/f.go"},
			"a.go inn":      {"a.go", "inn/e.go"},
			"in/b.go":       {"in/b.go", "in/z.go"}, // the issues of a file can depend on those next to it
			"in/er in/b.go": {"in/b.go", "in/er/c.go", "in/z.go"},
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

		for _, target := range []string{"in", "in/renamed.go", "in/c.go"} {
			got := before(t, find(t, "HEAD", filepath.Join(r.Dir, target)), r.Dir)
			if want := map[string]string{"in/renamed.go": long("a"), "in/b.go": long("b"), "in/c.go": "c"}; !maps.Equal(got, want) {
				t.Errorf("in %s, %s: got %q, want %q", wd, target, got, want)
			}
		}
	}
}

// git gives a hook paths that are relative to the top of the repository, where it runs, and Emacs has
// git take the paths of every command as they are.
// Files that are checked one by one ask for the same folder, again and again.
func TestSet_Before_ReadsAFolderOnce(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "a", "in/b.go": "b"})
	r.Write(map[string]string{"a.go": "2", "in/b.go": "2"})

	s := find(t, "HEAD", r.Dir)
	if got := before(t, s, r.Dir); !maps.Equal(got, map[string]string{"a.go": "a", "in/b.go": "b"}) {
		t.Errorf("got %q", got)
	}

	if _, err := s.Before(r.Dir); err != nil {
		t.Fatal(err)
	}

	s.Close()

	if texts, err := s.Before(r.Dir); err != nil || string(texts[filepath.Join(r.Dir, "a.go")]) != "a" {
		t.Errorf("the second time: got %q and %v", texts, err)
	}

	if _, err := s.Before(filepath.Join(r.Dir, "in")); err == nil {
		t.Error("another folder has to be read, and git is gone")
	}
}

func TestFind_InAHook(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"in/a.go": "1"})
	r.Write(map[string]string{"in/a.go": "2"})

	for _, variable := range []string{
		"GIT_INDEX_FILE=.git/index", "GIT_DIR=.git", "GIT_LITERAL_PATHSPECS=1", "GIT_GLOB_PATHSPECS=1", "GIT_NOGLOB_PATHSPECS=1",
	} {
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

	if s := find(t, "main", r.Dir); s.Any() || s.Below(r.Dir) {
		t.Error("what changed in a worktree changed in the other one too")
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

	// git has no file below a link, and a run that says nothing about them would look fine.
	below := filepath.Join(r.Dir, "below")
	if err := os.Symlink("in", below); err != nil {
		t.Fatal(err)
	}

	resolved, err := filepath.EvalSymlinks(below)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{below, filepath.Join(below, "b.go")} {
		_, err := Find([]string{r.Dir + "/a.go", target}, "HEAD")
		if want := "name " + resolved + " instead"; exception.Hint(err) != want {
			t.Errorf("%s: got %v, with the hint %q; want %q", target, err, exception.Hint(err), want)
		}

		if _, err := FindStaged([]string{r.Dir + "/a.go", target}); err == nil {
			t.Errorf("%s: no error for what is staged", target)
		}
	}

	// A file that is a link itself is one for git too.
	r.Git("checkout", "-q", "link.go")
	find(t, "HEAD", r.Dir+"/a.go", link)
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

// contents returns what a run about what is staged reads: the text of every file that the folders with
// changes have, by its path from dir.
func contents(t *testing.T, s *Set, dir string) map[string]string {
	t.Helper()

	all := map[string]string{}

	var walk func(folder string)

	walk = func(folder string) {
		entries, err := s.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}

		for _, entry := range entries {
			path := filepath.Join(folder, entry.Name())
			if entry.IsDir() {
				walk(path)
				continue
			}

			text := s.Text(path)
			if text == nil {
				if text, err = os.ReadFile(path); err != nil {
					t.Fatal(err)
				}
			}

			rel, _ := filepath.Rel(dir, path)
			all[filepath.ToSlash(rel)] = string(text)
		}
	}

	walk(dir)

	return all
}

func staged(t *testing.T, targets ...string) *Set {
	t.Helper()

	s, err := FindStaged(targets)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(s.Close)

	return s
}

// What counts is what git has staged, whatever the disk has.
func TestFindStaged(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{
		".gitignore": "ignored.go\n", "go.mod": "module m", "same.go": "same", "whole.go": "1", "part.go": "1", "dirty.go": "1",
		"gone.go": "gone", "gone-from-disk.go": long("1"), "old.go": long("old"), "in/x.go": "1", "untouched/y.go": "1", "sub/go.mod": "module s",
		"sub/er/z.go": "1", "in/asm.s": "asm", "in/notes.txt": "notes", "empty.go": "1",
	})
	head := r.Git("rev-parse", "HEAD")

	r.Write(map[string]string{
		"whole.go": "2", "part.go": "2", "added.go": "added", "in/x.go": "2", "sub/er/z.go": "2", "gone-from-disk.go": long("2"),
		"empty.go": "",
	})
	r.Git("rm", "-q", "gone.go")
	r.Git("mv", "old.go", "renamed.go")
	r.Git("add", "-A")
	r.Write(map[string]string{
		"part.go": "3", "dirty.go": "2", "untracked.go": "untracked", "ignored.go": "ignored", "meant.go": long("2"),
		"untouched/y.go": "2",
		"empty.go":       "2",
	})
	r.Git("add", "-N", "meant.go")

	if err := os.Remove(filepath.Join(r.Dir, "gone-from-disk.go")); err != nil {
		t.Fatal(err)
	}

	for _, wd := range []string{".", "in"} {
		t.Chdir(filepath.Join(r.Dir, wd))

		s := staged(t, r.Dir)

		want := map[string]string{
			"whole.go": "1", "part.go": "1", "gone.go": "gone", "gone-from-disk.go": long("1"), "renamed.go": long("old"), "added.go": "new",
			"in/x.go": "1", "sub/er/z.go": "1", "empty.go": "1",
		}
		if got := before(t, s, r.Dir); !s.Staged || s.Since != "HEAD" || s.Commit != head || !maps.Equal(got, want) {
			t.Errorf("in %s, before: got  %q\nwant %q", wd, got, want)
		}

		want = map[string]string{
			"go.mod": "module m", "same.go": "same", "whole.go": "2", "part.go": "2", "dirty.go": "1", "gone-from-disk.go": long("2"),
			"renamed.go": long("old"), "added.go": "added", "in/x.go": "2", "sub/go.mod": "module s", "sub/er/z.go": "2",
			"in/asm.s": "asm", "empty.go": "",
		}
		if got := contents(t, s, r.Dir); !maps.Equal(got, want) {
			t.Errorf("in %s, now: got  %q\nwant %q", wd, got, want)
		}
	}

	// One file, which the disk has another version of.
	path := filepath.Join(r.Dir, "part.go")

	s := staged(t, path)
	if text := string(s.Text(path)); text != "2" || !s.Has(path) {
		t.Errorf("one file: got %q", text)
	}
}

// A file that a sparse checkout leaves out is not on the disk, and no run checks it.
func TestFindStaged_InASparseCheckout(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"in/a.go": "1", "in/left-out.go": "1"})
	r.Git("sparse-checkout", "set", "--no-cone", "/*", "!left-out.go")
	r.Write(map[string]string{"in/a.go": "2"})
	r.Git("add", "in/a.go")

	if got := contents(t, staged(t, r.Dir), r.Dir); !maps.Equal(got, map[string]string{"in/a.go": "2"}) {
		t.Errorf("got %q", got)
	}
}

// What a merge brings is not new. Until it is committed, only the files that are not the same as in
// either branch count.
func TestFind_WhileMerging(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"both.go": "1", "ours.go": "1", "theirs/x.go": "1"})
	r.Git("switch", "-q", "-c", "theirs")
	r.Commit(map[string]string{"both.go": "theirs", "theirs/x.go": "2", "theirs/new.go": "new"})
	r.Git("switch", "-q", "main")
	r.Commit(map[string]string{"both.go": "ours", "ours.go": "2"})

	merge := exec.Command("git", "merge", "-q", "theirs")
	merge.Dir = r.Dir

	if err := merge.Run(); err == nil {
		t.Fatal("there is no conflict")
	}

	r.Write(map[string]string{"both.go": "both", "mine.go": "mine"})

	texts := func(s *Set) (old []string) {
		for ; s != nil; s = s.Merged {
			all, err := s.Before(r.Dir)
			if err != nil {
				t.Fatal(err)
			}

			old = append(old, string(all[filepath.Join(r.Dir, "both.go")]))
		}

		return old
	}

	check := func(s *Set) {
		t.Helper()

		for name, want := range map[string]bool{"both.go": true, "mine.go": true, "ours.go": false, "theirs/x.go": false, "theirs/new.go": false} {
			if got := s.Has(filepath.Join(r.Dir, filepath.FromSlash(name))); got != want {
				t.Errorf("staged %v: %s changed: got %v, want %v", s.Staged, name, got, want)
			}
		}

		if dir := filepath.Join(r.Dir, "theirs"); s.In(dir) || s.Below(dir) || !s.In(r.Dir) || !s.Below(r.Dir) {
			t.Errorf("staged %v: the folder of the files that they changed counts", s.Staged)
		}

		if got := texts(s); !slices.Equal(got, []string{"ours", "theirs"}) {
			t.Errorf("staged %v: got the old texts %q", s.Staged, got)
		}
	}

	check(find(t, "HEAD", r.Dir))
	r.Git("add", "-A")
	check(staged(t, r.Dir))
}

func TestFindStaged_NoCommitYet(t *testing.T) {
	r := gittest.New(t)
	r.Write(map[string]string{"a.go": "1", "b.go": "1"})
	r.Git("add", "a.go")

	s := staged(t, r.Dir)
	if got := before(t, s, r.Dir); !maps.Equal(got, map[string]string{"a.go": "new"}) {
		t.Errorf("before: got %q", got)
	}

	if got := contents(t, s, r.Dir); !maps.Equal(got, map[string]string{"a.go": "1"}) {
		t.Errorf("now: got %q", got)
	}
}

// A conflict leaves three versions of a file in the index, and none of them can be committed.
func TestFindStaged_InAConflict(t *testing.T) {
	r := gittest.New(t)
	r.Commit(map[string]string{"a.go": "1", "b.go": "1"})
	r.Git("switch", "-q", "-c", "theirs")
	r.Commit(map[string]string{"a.go": "theirs", "b.go": "2"})
	r.Git("switch", "-q", "main")
	r.Commit(map[string]string{"a.go": "ours"})

	merge := exec.Command("git", "merge", "-q", "theirs")
	merge.Dir = r.Dir

	if err := merge.Run(); err == nil {
		t.Fatal("there is no conflict")
	}

	if got := contents(t, staged(t, r.Dir), r.Dir); !maps.Equal(got, map[string]string{"b.go": "2"}) {
		t.Errorf("got %q", got)
	}
}

func TestFindStaged_Errors(t *testing.T) {
	outside := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	t.Chdir(outside)

	_, err := FindStaged([]string{outside})
	if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(exception.Hint(err), "in a git repository") {
		t.Errorf("got %v, with the hint %q", err, exception.Hint(err))
	}
}
