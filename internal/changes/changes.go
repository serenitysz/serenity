// Package changes finds how the Go files on the disk differ from those of a commit. It asks git, which
// knows about worktrees, sparse checkouts and ignored files.
package changes

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/exception"
)

// Set has the Go files that differ: the ones that changed, the new ones, committed or not, and the
// ones that are gone. A nil one stands for a run that compares nothing, where every file counts.
type Set struct {
	// Since is the name of what the files are compared with, such as origin/main, and Commit is the
	// last commit that it shares with HEAD: what the branch started from.
	Since, Commit string

	dir string // where git runs
	// blobs has, by folder and path, the id that git knows the old text of a file by, "" for a new one.
	blobs map[string]map[string]string
	above map[string]bool // the folders of those files, and all that have one of them inside
}

// Find compares the targets, which are absolute paths, with ref. An empty one is the default branch
// of origin.
func Find(targets []string, ref string) (*Set, error) {
	s := &Set{Since: ref, dir: folderOf(targets), blobs: map[string]map[string]string{}, above: map[string]bool{}}

	var (
		added, prefix       []byte
		addedErr, prefixErr error
		others              sync.WaitGroup
	)

	// On a large repository each command takes some milliseconds.
	defer others.Wait()
	others.Go(func() {
		list := []string{"ls-files", "-z", "--others", "--exclude-standard", "--"}
		added, addedErr = s.git(nil, append(list, s.patterns(targets)...)...)
	})
	others.Go(func() { prefix, prefixErr = s.git(nil, "rev-parse", "--show-prefix") })

	if err := s.resolve(); err != nil {
		return nil, err
	}

	// It is about the whole repository, because a file can come from outside the targets.
	changed, err := s.git(nil, "diff", "-z", "--raw", "--no-abbrev", "--find-renames", s.Commit, "--", ":/*.go")

	others.Wait()

	if err = cmp.Or(err, addedErr, prefixErr); err != nil {
		return nil, exception.CommandError("could not list what changed: %w", err)
	}

	s.read(strings.TrimSuffix(string(prefix), "\n"), string(changed), string(added))

	return s, nil
}

// resolve finds the commit to compare with.
func (s *Set) resolve() error {
	if s.Since == "" {
		// The first one that there is: a repository that was not cloned may not know the HEAD of origin.
		branch, err := s.git(nil, "for-each-ref", "--count=1",
			"--format=%(if)%(symref)%(then)%(symref:short)%(else)%(refname:short)%(end)",
			"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master")
		s.Since = string(bytes.TrimSpace(branch))

		if s.Since == "" {
			return failure("could not find the default branch of origin", err,
				"name a branch with --since <ref>, or with git.base in the config")
		}
	}

	commit, err := s.git(nil, "merge-base", "--end-of-options", s.Since, "HEAD")

	switch {
	case err == nil:
		s.Commit = string(bytes.TrimSpace(commit))
		return nil
	case err.Error() == "":
		return failure(s.Since+" and HEAD have no commit in common", nil,
			"a shallow clone may lack it: run git fetch --unshallow, or set fetch-depth: 0 in actions/checkout")
	default:
		return failure("could not compare with "+s.Since, err, "fetch it first, or name another one with --since <ref>")
	}
}

// failure returns the error of a run that git cannot answer, with what git says, unless err is nil.
// hint is what to do when there is a repository with commits.
func failure(what string, err error, hint string) error {
	const every = "leave --changed and --since out to check every file"

	switch {
	case err == nil:
		return exception.WithHint(exception.CommandError("%s", what), hint)
	case errors.Is(err, exec.ErrNotFound):
		hint = "install git, or " + every
	case strings.Contains(err.Error(), "not a git repository"):
		hint = "run it in a git repository, or " + every
	case strings.Contains(err.Error(), "dubious ownership"):
		hint = "the files are of another user: trust them with git config --global --add safe.directory <folder>"
	case strings.HasSuffix(err.Error(), "name HEAD"):
		hint = "there is no commit yet: " + every
	}

	return exception.WithHint(exception.CommandError("%s: %w", what, err), hint)
}

// What git diff --raw says of a file, as in ":100644 100644 <old blob> <new blob> M".
const (
	oldMode = iota
	_
	oldBlob
	_
	status
)

// read fills the set from what git printed, where a NUL ends each field. prefix is what the paths of
// changed have before those of added, which are relative to the folder that git runs in.
func (s *Set) read(prefix, changed, added string) {
	next := func() (field string) {
		field, changed, _ = strings.Cut(changed, "\x00")
		return field
	}

	gone := map[string]string{} // the blobs of the files that are gone, by their name

	for changed != "" {
		info, path := strings.Fields(next()), next()
		blob := info[oldBlob]

		if strings.HasPrefix(info[status], "R") {
			path = next() // the old one comes first
		}

		if !strings.HasPrefix(info[oldMode], ":100") {
			blob = "" // it was no file: nothing, or a link
		}

		if info[status] == "D" {
			gone[filepath.Base(path)] = blob
		}

		if name, ok := strings.CutPrefix(path, prefix); ok {
			s.add(name, blob)
		}
	}

	// git finds where a file went once it knows the new one. Until then, the name tells.
	for path := range strings.SplitSeq(added, "\x00") {
		if path != "" {
			s.add(path, gone[filepath.Base(path)])
		}
	}
}

// add keeps the first blob of a path: one that only left the index is gone and then new.
func (s *Set) add(name, blob string) {
	path := filepath.Join(s.dir, filepath.FromSlash(name))
	dir := filepath.Dir(path)

	if s.blobs[dir] == nil {
		s.blobs[dir] = map[string]string{}

		for above := dir; !s.above[above]; above = filepath.Dir(above) {
			s.above[above] = true
		}
	}

	if _, ok := s.blobs[dir][path]; !ok {
		s.blobs[dir][path] = blob
	}
}

// Below reports whether something changed in a folder or in one inside it.
func (s *Set) Below(dir string) bool { return s == nil || s.above[dir] }

// In reports whether a file of a folder changed.
func (s *Set) In(dir string) bool { return s == nil || s.blobs[dir] != nil }

// Has reports whether a file changed.
func (s *Set) Has(path string) bool {
	if s == nil {
		return true
	}

	_, ok := s.blobs[filepath.Dir(path)][path]

	return ok
}

// Before returns the old text of the files of a folder that changed, or of one file, by path: nil for a
// new one.
func (s *Set) Before(target string) (map[string][]byte, error) {
	blobs, ok := s.blobs[target]
	if !ok {
		blobs = map[string]string{target: s.blobs[filepath.Dir(target)][target]}
	}

	var (
		paths []string
		ids   strings.Builder
	)

	texts := make(map[string][]byte, len(blobs))

	for path, blob := range blobs {
		texts[path] = nil

		if blob != "" {
			paths = append(paths, path)
			ids.WriteString(blob + "\n")
		}
	}

	if len(paths) == 0 {
		return texts, nil
	}

	out, err := s.git(strings.NewReader(ids.String()), "cat-file", "--batch")
	if err != nil {
		return nil, exception.InternalError("could not read the old version of %q: %w", target, err)
	}

	for _, path := range paths {
		// "<blob> blob <size>", the text and a line break.
		header, rest, _ := bytes.Cut(out, []byte("\n"))

		var size int
		if _, err := fmt.Sscanf(string(header), blobs[path]+" blob %d", &size); err != nil || size >= len(rest) {
			return nil, exception.InternalError("could not read the old version of %q: git has %q", path, header)
		}

		texts[path], out = rest[:size:size], rest[size+1:]
	}

	return texts, nil
}

// git runs a git command and returns what it prints. The error is the one that git gives, which can be
// empty.
func (s *Set) git(stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Stdin = s.dir, stdin
	// Emacs sets the second one for a hook, and *.go would be the name of a file.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_LITERAL_PATHSPECS=0")

	out, err := cmd.Output()

	var failed *exec.ExitError
	if errors.As(err, &failed) {
		message, _, _ := strings.Cut(string(failed.Stderr), "\n")
		err = errors.New(strings.TrimPrefix(message, "fatal: "))
	}

	return out, err
}

// folderOf returns the folder to run git in, the closest one that has all the targets. With GIT_DIR,
// which git may set for a hook, it is the working directory: its path can be relative to that.
func folderOf(targets []string) string {
	outside := func(dir string) bool {
		return slices.ContainsFunc(targets, func(target string) bool {
			rel, err := filepath.Rel(dir, target)
			return err != nil || !filepath.IsLocal(rel)
		})
	}

	if wd, err := os.Getwd(); err == nil && os.Getenv("GIT_DIR") != "" && !outside(wd) {
		return wd
	}

	dir := targets[0]
	if filepath.Ext(dir) == ".go" {
		dir = filepath.Dir(dir)
	}

	for outside(dir) && dir != filepath.Dir(dir) {
		dir = filepath.Dir(dir)
	}

	return dir
}

// special are the characters that mean something in the patterns of git.
var special = strings.NewReplacer(`\`, `\\`, `[`, `[[]`, `*`, `[*]`, `?`, `[?]`)

// patterns returns what git matches the Go files of the targets with.
func (s *Set) patterns(targets []string) []string {
	var all []string

	for _, target := range targets {
		rel, _ := filepath.Rel(s.dir, target) // folderOf made sure that there is one
		pattern := "./" + special.Replace(filepath.ToSlash(rel))

		if filepath.Ext(target) == ".go" {
			all = append(all, pattern)
		}

		all = append(all, pattern+"/*.go")
	}

	return all
}
