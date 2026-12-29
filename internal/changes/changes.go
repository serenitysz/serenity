// Package changes finds how the Go files of a repository differ from those of a commit. It asks git,
// which knows about worktrees, sparse checkouts and ignored files.
package changes

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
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
	// Staged is set when it is about what git has staged, and not about what the disk has.
	Staged bool
	// Merged compares with the other branch of a merge that is not committed yet. Only what differs
	// from both has changed.
	Merged *Set

	dir    string // where git runs
	reader *reader
	before blobs           // the old texts of the files that differ
	above  map[string]bool // the folders of those files, and all that have one of them inside

	// What Before returned last, and for which folder. Files that are checked one by one share theirs.
	last  string
	texts map[string][]byte

	// For what is staged: the texts that the disk has another version of, by path, and what the folders
	// of above have.
	staged  map[string][]byte
	entries map[string][]os.DirEntry
}

// blobs has, by folder and path, the id that git knows the text of a file by, "" when there is none.
type blobs map[string]map[string]string

// add keeps the first blob of a path: one that only left the index is gone and then new.
func (b blobs) add(path, blob string) {
	dir := filepath.Dir(path)
	if b[dir] == nil {
		b[dir] = map[string]string{}
	}

	if _, ok := b[dir][path]; !ok {
		b[dir][path] = blob
	}
}

func newSet(dir, since string) *Set {
	return &Set{Since: since, dir: dir, reader: &reader{dir: dir}, before: blobs{}, above: map[string]bool{}}
}

// Find compares the targets, which are absolute paths, with ref. An empty one is the default branch
// of origin.
func Find(targets []string, ref string) (*Set, error) {
	dir, patterns, err := locate(targets)
	if err != nil {
		return nil, err
	}

	s := newSet(dir, ref)

	var (
		out     []string
		outErr  error
		listing sync.WaitGroup
	)

	// On a large repository each command takes some milliseconds.
	defer listing.Wait()
	listing.Go(func() {
		untracked := []string{"ls-files", "-z", "--others", "--exclude-standard", "--"}
		out, outErr = s.all(showHeads, append(untracked, patterns...))
	})

	if err := s.resolve(); err != nil {
		return nil, err
	}

	changed, err := s.git(append(rawDiff, s.Commit, "--", goFiles)...)

	listing.Wait()

	if err = cmp.Or(err, outErr); err == nil {
		_, err = s.compare(out[0], string(changed), out[1])
	}

	if err != nil {
		return nil, exception.CommandError("could not list what changed: %w", err)
	}

	return s, nil
}

// FindStaged compares what git has staged for the targets, which the next commit has, with HEAD.
func FindStaged(targets []string) (*Set, error) {
	const (
		heads = iota
		changed
		unstaged
		files
	)

	dir, _, err := locate(targets)
	if err != nil {
		return nil, err
	}

	s := newSet(dir, "HEAD")
	s.Staged, s.entries = true, map[string][]os.DirEntry{}

	out, err := s.all(
		showHeads,
		append(rawDiff, "--cached", "--", goFiles),
		append(rawDiff, "--no-renames", "--", goFiles),
		[]string{"ls-files", "-z", "-t", "-s", "--", "*.go", "*.s"},
	)

	var prefix string

	if err == nil {
		prefix, err = s.compare(out[heads], out[changed], "", "--cached")
	}

	if err != nil {
		return nil, failure("could not list what is staged", err, "")
	}

	differ, wanted := blobs{}, map[string]string{}
	s.read(prefix, out[unstaged], differ)

	for dir := range s.before {
		maps.Copy(wanted, differ[dir])
	}

	s.list(out[files], differ)
	s.staged, err = s.reader.load(wanted)

	return s, err
}

// Close ends the git that Before asks.
func (s *Set) Close() {
	if s != nil {
		s.reader.close()
	}
}

// compare fills s with what rawDiff printed and with the untracked files, and Merged when there is
// another branch among the heads. args are those of rawDiff for that.
func (s *Set) compare(heads, changed, untracked string, args ...string) (prefix string, err error) {
	prefix, commits, _ := strings.Cut(heads, "\n")
	head, merged, _ := strings.Cut(strings.TrimSpace(commits), "\n")
	s.Commit = cmp.Or(s.Commit, head)
	s.fill(prefix, changed, untracked)

	if merged != "" {
		changed, err := s.git(append(append(rawDiff, args...), merged, "--", goFiles)...)
		if err != nil {
			return "", err
		}

		s.Merged = newSet(s.dir, merged)
		s.Merged.reader = s.reader
		s.Merged.fill(prefix, string(changed), untracked)
	}

	if len(s.before) > 0 {
		go s.reader.start() // it takes a while, and the first package needs it only later
	}

	return prefix, nil
}

func (s *Set) fill(prefix, changed, untracked string) {
	gone := s.read(prefix, changed, s.before)

	// git finds where a file went once it knows the new one. Until then, the name tells.
	for name := range strings.FieldsFuncSeq(untracked, isEnd) {
		s.before.add(s.path(name), gone[filepath.Base(name)])
	}

	for dir := range s.before {
		for ; !s.above[dir]; dir = filepath.Dir(dir) {
			s.above[dir] = true
		}
	}
}

// list fills the entries with the files that ls-files printed. differ has those that are not the same
// on the disk.
func (s *Set) list(files string, differ blobs) {
	for dir := range s.above {
		if parent := filepath.Dir(dir); parent != dir {
			s.entries[parent] = append(s.entries[parent], entry{name: filepath.Base(dir), kind: os.ModeDir})
		}
	}

	var folder, dir string // the same one in git and on the disk

	for file := range strings.SplitSeq(files, "\x00") {
		about, name, _ := strings.Cut(file, "\t") // as in H 100644 <blob> 0
		i := strings.LastIndexByte(name, '/') + 1

		if dir == "" || name[:i] != folder { // files come by folder
			folder, dir = name[:i], s.path(name[:i])
		}

		// Another tag is for a conflict, or for what a sparse checkout leaves out, and another mode for a submodule.
		isLink := strings.HasPrefix(about, "H 12")
		if !isLink && !strings.HasPrefix(about, "H 10") || !s.above[dir] {
			continue
		}

		// After git add -N, there is no text yet.
		if blob, ok := differ[dir][filepath.Join(dir, name[i:])]; !ok || blob != "" {
			found := entry{name: name[i:]}
			if isLink {
				found.kind = os.ModeSymlink
			}

			s.entries[dir] = append(s.entries[dir], found)
		}
	}
}

// entry is a file or a folder of what is staged. Nobody asks for the rest of what the disk tells.
type entry struct {
	os.DirEntry
	name string
	kind os.FileMode
}

func (e entry) Name() string      { return e.name }
func (e entry) IsDir() bool       { return e.kind == os.ModeDir }
func (e entry) Type() os.FileMode { return e.kind }

// path returns the path of a file from its name in the folder that git runs in.
func (s *Set) path(name string) string { return filepath.Join(s.dir, filepath.FromSlash(name)) }

// Any reports whether something changed.
func (s *Set) Any() bool { return s == nil || len(s.before) > 0 && s.Merged.Any() }

// Below reports whether something changed in a folder or in one inside it.
func (s *Set) Below(dir string) bool { return s == nil || s.above[dir] && s.Merged.Below(dir) }

// In reports whether a file of a folder changed.
func (s *Set) In(dir string) bool { return s == nil || s.before[dir] != nil && s.Merged.In(dir) }

// Has reports whether a file changed.
func (s *Set) Has(path string) bool {
	if s == nil {
		return true
	}

	_, ok := s.before[filepath.Dir(path)][path]

	return ok && s.Merged.Has(path)
}

// ReadDir lists a folder: what the disk has or, when it is about that, what is staged.
func (s *Set) ReadDir(dir string) ([]os.DirEntry, error) {
	if s == nil || !s.Staged {
		return os.ReadDir(dir)
	}

	return s.entries[dir], nil
}

// Text returns the staged text of a file that the disk has another version of, or nil.
func (s *Set) Text(path string) []byte {
	if s == nil {
		return nil
	}

	return s.staged[path]
}

// Before returns the old texts of the files of a folder that differ, by path: nil for a new one.
func (s *Set) Before(dir string) (map[string][]byte, error) {
	s.reader.asking.Lock()
	defer s.reader.asking.Unlock()

	if s.last != dir {
		texts, err := s.reader.load(s.before[dir])
		if err != nil {
			return nil, err
		}

		s.last, s.texts = dir, texts
	}

	return s.texts, nil
}
