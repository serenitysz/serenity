// Package gittest makes git repositories for tests.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Repository is a git repository in a folder of its own, away from the settings of who runs the test.
type Repository struct {
	*testing.T
	Dir string
}

// New returns an empty repository, whose folder is the working directory until the test ends.
func New(t *testing.T) Repository {
	t.Helper()

	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a@example.com",
		"GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a@example.com",
		// Or else a commit goes on in the background, in a folder that is about to go.
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false",
	} {
		t.Setenv(key, value)
	}

	r := Repository{t, t.TempDir()}
	r.Git("init", "-q", "-b", "main")
	t.Chdir(r.Dir)

	return r
}

// Git runs a git command in the repository and returns what it prints.
func (r Repository) Git(args ...string) string {
	r.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = r.Dir

	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}

	return strings.TrimSpace(string(out))
}

// Write writes files, by their path in the repository.
func (r Repository) Write(files map[string]string) {
	r.Helper()

	for name, text := range files {
		path := filepath.Join(r.Dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			r.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			r.Fatal(err)
		}
	}
}

// Commit writes files and commits everything there is. It returns the commit.
func (r Repository) Commit(files map[string]string) string {
	r.Helper()
	r.Write(files)
	r.Git("add", "-A")
	r.Git("commit", "-q", "--allow-empty", "-m", "a commit")

	return r.Git("rev-parse", "HEAD")
}
