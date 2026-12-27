package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/gittest"
	"github.com/spf13/cobra"
)

// checkArgs runs the check command with the flags of args, and returns what runCheck does.
func checkArgs(t *testing.T, dir string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	chdir(t, dir)

	opts := &CheckOptions{}
	cmd := &cobra.Command{}
	cmd.Flags().BoolVar(&opts.Changed, "changed", false, "")
	cmd.Flags().StringVar(&opts.Since, "since", "", "")
	cmd.Flags().StringArrayVarP(&opts.Formats, "format", "f", nil, "")
	cmd.Flags().Int("max-issues", 0, "")

	if err := cmd.ParseFlags(args); err != nil {
		t.Fatal(err)
	}

	return runCommand(t, cmd, opts, cmd.Flags().Args()...)
}

// branch returns the clone of a repository, with a branch whose work adds one of its two issues.
func branch(t *testing.T) gittest.Repository {
	t.Helper()

	origin := gittest.New(t)
	origin.Commit(map[string]string{"serenity.json": magicConfig, "a.go": manyIssues(1)})
	origin.Git("switch", "-q", "-c", "develop")
	origin.Commit(map[string]string{"a.go": manyIssues(2)})
	origin.Git("switch", "-q", "main")

	clone := gittest.Repository{T: t, Dir: filepath.Join(t.TempDir(), "clone")}
	origin.Git("clone", "-q", origin.Dir, clone.Dir)
	clone.Git("switch", "-q", "-c", "work", "origin/main")
	clone.Write(map[string]string{"b.go": manyIssues(1)})

	return clone
}

func TestChanged_Output(t *testing.T) {
	r := branch(t)
	commit := r.Git("rev-parse", "origin/main")

	stdout, _, err := checkArgs(t, r.Dir, "--changed", "-f", "pretty", "-f", "json")
	if want := "1 new issue found since origin/main (1 warning)"; exception.ExitCode(err) != exception.ExitIssues || err.Error() != want {
		t.Errorf("got the error %v, want %q", err, want)
	}

	var document struct {
		Diagnostics []struct{ Path string }
		Summary     struct {
			Total      int
			Suppressed *int
			Changes    map[string]any
		}
	}
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatal(err)
	}

	s, c := document.Summary, document.Summary.Changes
	if s.Total != 1 || s.Suppressed != nil || document.Diagnostics[0].Path != "b.go" ||
		c["since"] != "origin/main" || c["commit"] != commit || c["files"] != 1.0 {
		t.Errorf("got %s", stdout)
	}

	page, _, _ := checkArgs(t, r.Dir, "--changed", "-f", "markdown")
	if !strings.HasPrefix(page, "### Serenity found 1 new issue since origin/main: 1 warning\n") {
		t.Errorf("got the page\n%s", page)
	}

	// Without a new issue, the terminal says what it compared.
	r.Commit(nil)

	stdout, stderr, err := checkArgs(t, r.Dir, "--since", "HEAD", "-f", "pretty", "-f", "markdown")
	if err != nil || stderr != "No changed Go files to check since HEAD\n" || stdout != "### Serenity found no new issues since HEAD\n\n" {
		t.Errorf("nothing changed: got %q, %q and %v", stdout, stderr, err)
	}

	r.Write(map[string]string{"a.go": manyIssues(1) + "\nfunc G() {}\n"})

	head := r.Git("rev-parse", "HEAD")
	for _, since := range []string{"HEAD", head, head[:6]} {
		want := "No new issues in 1 changed file since " + since[:min(len(since), 7)] + "\n"
		if _, stderr, err = checkArgs(t, r.Dir, "--since", since); err != nil || stderr != want {
			t.Errorf("since %s: got %q and %v", since, stderr, err)
		}
	}

	// A run that stops at its limit does not know how many files there are.
	r.Write(map[string]string{"b.go": manyIssues(3), "serenity.json": strings.TrimSuffix(magicConfig, "}") + `,"issues":{"max":1}}`})

	stdout, _, _ = checkArgs(t, r.Dir, "--changed", "-f", "json")
	if !strings.Contains(stdout, `"limitReached":true,"changes":{"since":"origin/main","commit":"`+commit+`"}}}`) {
		t.Errorf("with a limit: got %s", stdout)
	}
}

func TestChanged_Base(t *testing.T) {
	r := branch(t)
	r.Git("switch", "-q", "-C", "work", "origin/develop")

	for _, c := range []struct{ git, args, want string }{
		{``, "--changed", "2 new issues found since origin/main"}, // one of develop, one of the work
		{`,"git":{"base":"origin/develop"}`, "--changed", "1 new issue found since origin/develop"},
		{`,"git":{"base":"origin/develop"}`, "--changed --since HEAD~1", "2 new issues found since HEAD~1"},
		{`,"git":{"use":false,"base":"origin/develop"}`, "--changed", "2 new issues found since origin/main"},
		{``, "--since origin/develop ./b.go", "1 new issue found since origin/develop"},
		{``, "", "3 issues found"},
	} {
		r.Write(map[string]string{"serenity.json": strings.TrimSuffix(magicConfig, "}") + c.git + "}"})

		if _, _, err := checkArgs(t, r.Dir, strings.Fields(c.args)...); err == nil || !strings.HasPrefix(err.Error(), c.want+" (") {
			t.Errorf("%s with %q: got %v, want %q", c.args, c.git, err, c.want)
		}
	}
}

// What cannot be compared is an error of the command line, and never a run that finds nothing.
func TestChanged_Errors(t *testing.T) {
	r := branch(t)

	for args, want := range map[string]string{
		"--since=":     "--since is empty",
		"--since nope": "could not compare with nope",
	} {
		stdout, _, err := checkArgs(t, r.Dir, append(strings.Fields(args), "-f", "json")...)
		if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(err.Error(), want) ||
			exception.Hint(err) == "" || !strings.Contains(stdout, `"kind":"usage"`) {
			t.Errorf("%s: got %v, the hint %q and %s", args, err, exception.Hint(err), stdout)
		}
	}

	// A config that turns the linter off needs no comparison.
	r.Write(map[string]string{"serenity.json": `{"linter":{"use":false}}`})

	if _, _, err := checkArgs(t, r.Dir, "--since", "nope"); err != nil {
		t.Errorf("without the linter: got %v", err)
	}

	if _, err := os.Stat(filepath.Join(r.Dir, "b.go")); err != nil {
		t.Error(err)
	}
}
