package changes

import (
	"bufio"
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
	"time"

	"github.com/serenitysz/serenity/internal/exception"
)

var (
	// showHeads prints what the paths of rawDiff have before those of the folder that git runs in, and
	// then HEAD and the other branch of a merge that is not committed yet, as far as there are.
	showHeads = []string{"rev-parse", "--show-prefix", "--revs-only", "HEAD", "MERGE_HEAD"}
	// rawDiff lists files by their path from the top of the repository, whatever the settings say.
	rawDiff = []string{"-c", "diff.relative=false", "diff", "-z", "--raw", "--no-abbrev", "--find-renames"}
)

// goFiles are those of the whole repository: a file can come from outside the targets.
const goFiles = ":/*.go"

// isEnd reports what ends each field that git prints with -z.
func isEnd(r rune) bool { return r == 0 }

// What rawDiff says of a file, as in ":100644 100644 <old blob> <new blob> M".
const (
	oldMode = iota
	_
	oldBlob
	_
	status
)

// read adds the old blobs of what rawDiff printed to b, for the files of the folder that git runs in. It
// returns those of every file that is gone, by its name.
func (s *Set) read(prefix, diff string, b blobs) (gone map[string]string) {
	next := func() (field string) {
		field, diff, _ = strings.Cut(diff, "\x00")
		return field
	}

	add := func(path, blob string) {
		if name, ok := strings.CutPrefix(path, prefix); ok {
			b.add(s.path(name), blob)
		}
	}

	gone = map[string]string{}

	for diff != "" {
		info, path := strings.Fields(next()), next()
		blob := info[oldBlob]

		if !strings.HasPrefix(info[oldMode], ":100") {
			blob = "" // it was no file: nothing, or a link
		}

		switch from := path; info[status][0] {
		case 'D':
			gone[filepath.Base(path)] = blob
		case 'R':
			if path = next(); filepath.Dir(from) != filepath.Dir(path) {
				add(from, blob) // the package that it left is another one now
			}
		}

		add(path, blob)
	}

	return gone
}

// resolve finds the commit to compare with.
func (s *Set) resolve() error {
	if s.Since == "" {
		// The first one that there is: a repository that was not cloned may not know the HEAD of origin.
		branch, err := s.git("for-each-ref", "--count=1",
			"--format=%(if)%(symref)%(then)%(symref:short)%(else)%(refname:short)%(end)",
			"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master")
		s.Since = string(bytes.TrimSpace(branch))

		if s.Since == "" {
			return failure("could not find the default branch of origin", err,
				"name a branch with --since <ref>, or with git.base in the config")
		}
	}

	commit, err := s.git("merge-base", "--end-of-options", s.Since, "HEAD")
	s.Commit = string(bytes.TrimSpace(commit))

	switch {
	case err == nil:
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
	const every = "leave --changed, --since or --staged out to check every file"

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

// reader asks for texts to one git that runs until the end: starting it takes longer than an answer.
type reader struct {
	dir     string
	started sync.Once
	cmd     *exec.Cmd
	err     error // it could not start

	asking sync.Mutex // held for each load, once more than one can ask
	in     io.WriteCloser
	pipe   io.ReadCloser
	out    *bufio.Reader // of pipe
	said   bytes.Buffer  // about a failure
}

func (r *reader) start() {
	r.started.Do(func() {
		cmd := command(r.dir, "cat-file", "--batch")

		var inErr, outErr error

		r.in, inErr = cmd.StdinPipe()
		r.pipe, outErr = cmd.StdoutPipe()
		r.out = bufio.NewReader(r.pipe)
		cmd.Stderr, cmd.WaitDelay = &r.said, time.Second // a fetch can leave something that keeps it open

		if r.err = cmp.Or(inErr, outErr); r.err == nil {
			r.err = cmd.Start()
		}

		if r.err == nil {
			r.cmd = cmd
		}
	})
}

// close waits for git, which would keep its folder in use.
func (r *reader) close() {
	r.started.Do(func() {})

	if r.cmd != nil {
		r.in.Close()
		r.pipe.Close()
		_ = r.cmd.Wait()
	}
}

// load returns the texts of blobs, by path: nil for one that has none.
func (r *reader) load(blobs map[string]string) (map[string][]byte, error) {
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

	if r.start(); r.err != nil {
		return nil, exception.InternalError("could not start git: %w", r.err)
	}

	// git answers while it reads, and stops reading when nobody takes the answers.
	go io.WriteString(r.in, ids.String())

	for _, path := range paths {
		var size int

		// "<blob> blob <size>", the text and a line break.
		if _, err := fmt.Fscanf(r.out, blobs[path]+" blob %d\n", &size); err != nil {
			return nil, r.failed(path, err)
		}

		text := make([]byte, size+1)
		if _, err := io.ReadFull(r.out, text); err != nil {
			return nil, r.failed(path, err)
		}

		texts[path] = text[:size:size]
	}

	return texts, nil
}

// failed ends git and returns the error of a text that it did not give: what git says, or else err.
func (r *reader) failed(path string, err error) error {
	r.close()

	if r.said.Len() > 0 {
		err = firstLine(r.said.String())
	}

	return exception.InternalError("could not read %q from git: %w", path, err)
}

// all runs git commands at the same time and returns what each prints.
func (s *Set) all(commands ...[]string) ([]string, error) {
	var running sync.WaitGroup

	out, errs := make([]string, len(commands)), make([]error, len(commands))

	for i, args := range commands {
		running.Go(func() {
			text, err := s.git(args...)
			out[i], errs[i] = string(text), err
		})
	}

	running.Wait()

	return out, cmp.Or(errs...)
}

func command(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// The others change what *.go means. Emacs sets the first of them for a hook.
	cmd.Env = append(os.Environ(),
		"LC_ALL=C", "GIT_LITERAL_PATHSPECS=0", "GIT_GLOB_PATHSPECS=0", "GIT_NOGLOB_PATHSPECS=0")

	return cmd
}

// git runs a git command and returns what it prints. The error is the one that git gives, which can be
// empty.
func (s *Set) git(args ...string) ([]byte, error) {
	out, err := command(s.dir, args...).Output()

	var failed *exec.ExitError
	if errors.As(err, &failed) {
		err = firstLine(string(failed.Stderr))
	}

	return out, err
}

// firstLine returns the error in what git says, which starts with the cause.
func firstLine(said string) error {
	message, _, _ := strings.Cut(said, "\n")

	return errors.New(strings.TrimPrefix(message, "fatal: "))
}

// special are the characters that mean something in the patterns of git.
var special = strings.NewReplacer(`\`, `\\`, `[`, `[[]`, `*`, `[*]`, `?`, `[?]`)

// locate returns the folder to run git in, the closest one that has all the targets, and what git
// matches their Go files with, and those next to them. git has to know every target by the same path
// from there.
func locate(targets []string) (dir string, patterns []string, err error) {
	dir = commonFolder(targets)
	top, _ := filepath.EvalSymlinks(dir)
	last := ""

	for _, target := range targets {
		files := "/**/*.go"
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			target, files = filepath.Dir(target), "/*.go"
		}

		if target == last {
			continue
		}

		last = target
		rel, _ := filepath.Rel(dir, target) // there is one, as dir has it

		if path, err := filepath.EvalSymlinks(target); err == nil && path != filepath.Join(top, rel) {
			return "", nil, exception.WithHint(
				exception.CommandError("git has another path for %q", target), "name "+path+" instead")
		}

		patterns = append(patterns, ":(glob)"+special.Replace(filepath.ToSlash(rel))+files)
	}

	return dir, patterns, nil
}

// commonFolder returns the closest folder that has all the targets. With GIT_DIR, which git may set for
// a hook, it is the working directory: its path can be relative to that.
func commonFolder(targets []string) string {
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
