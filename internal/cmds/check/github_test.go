package check

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The tests run as on the computer of a person, also in CI, but without the cache of that person. Those
// of GitHub Actions ask for it.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("GITHUB_ACTIONS")
	_ = os.Unsetenv(summaryEnv)

	cache, err := os.MkdirTemp("", "serenity-cache")
	if err != nil {
		panic(err)
	}

	_ = os.Setenv("SERENITY_CACHE_DIR", cache)
	code := m.Run()
	_ = os.RemoveAll(cache)

	os.Exit(code)
}

// onGitHub runs the test as a step of a workflow, and returns the root of the repository and the
// summary of the step, which another command wrote to.
func onGitHub(t *testing.T) (root, summary string) {
	t.Helper()

	root, summary = t.TempDir(), filepath.Join(t.TempDir(), "summary.md")
	writeFile(t, summary, "before\n")

	for key, value := range map[string]string{
		"SERENITY_CACHE_DIR": t.TempDir(),
		formatEnv:            "",
		"AI_AGENT":           "",
		"GITHUB_ACTIONS":     "true",
		"GITHUB_WORKSPACE":   root,
		"GITHUB_SERVER_URL":  "https://github.com",
		"GITHUB_REPOSITORY":  "o/r",
		"GITHUB_SHA":         "abc",
		summaryEnv:           summary,
	} {
		t.Setenv(key, value)
	}

	return root, summary
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// manyIssues is a function with n magic numbers.
func manyIssues(n int) string {
	return "package sample\n\nfunc F() []int {\n\treturn []int{\n" + strings.Repeat("\t\t42,\n", n) + "\t}\n}\n"
}

// Without -f, a step shows the report, annotates the lines and adds a table to its summary, with
// every issue.
func TestGitHubGetsEveryOutput(t *testing.T) {
	root, summary := onGitHub(t)
	dir := filepath.Join(root, "back end")
	writeFile(t, filepath.Join(dir, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(dir, "a_b.go"), manyIssues(25))

	stdout, stderr, err := runCheck(t, dir, &CheckOptions{})
	if err == nil || stdout != "" {
		t.Errorf("got the error %v and on stdout:\n%s", err, stdout)
	}

	report, log, _ := strings.Cut(stderr, "::group::Annotations\n")
	if got := strings.Count(report, "Hint:"); got != 25 || strings.Contains(report, "::") {
		t.Errorf("the log has %d issues before the annotations, want 25:\n%s", got, report)
	}

	// GitHub shows no more than 10 annotations of a kind in a step.
	lines := strings.Split(log, "\n")
	if len(lines) != 12 || !strings.HasPrefix(lines[0], "::warning file=back end/a_b.go,line=5,") || lines[10] != "::endgroup::" {
		t.Errorf("got the annotations\n%s", log)
	}

	const row = "| warn | [back end/a\\_b.go:5](https://github.com/o/r/blob/abc/back%20end/a_b.go#L5) " +
		"| [no-magic-numbers](https://serenity-website-amber.vercel.app/docs/rules/no-magic-numbers) " +
		"| extract magic number \"42\" into a named constant in function \"F\" |\n"

	got := readFile(t, summary)
	want := "before\n### Serenity found 25 issues: 25 warnings\n\n| Severity | Where | Rule | Problem |\n| --- | --- | --- | --- |\n" + row

	if !strings.HasPrefix(got, want) || strings.Count(got, "| warn |") != 25 || !strings.HasSuffix(got, " |\n\n") {
		t.Errorf("got the summary\n%s\nwant it to start with\n%s", got, want)
	}

	// Another check of the step adds to the summary.
	writeFile(t, filepath.Join(dir, "a_b.go"), "package sample\n")

	if _, stderr, err := runCheck(t, dir, &CheckOptions{}); err != nil || stderr != "" {
		t.Errorf("without issues, got %v and\n%s", err, stderr)
	}

	if after := readFile(t, summary); after != got+"### Serenity found no issues\n\n" {
		t.Errorf("without issues, the summary is\n%s", after)
	}
}

// Whoever says what they want gets only that, and an agent reads the report for people.
func TestGitHubGetsWhatIsAskedFor(t *testing.T) {
	root, summary := onGitHub(t)
	writeFile(t, filepath.Join(root, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(root, "a.go"), manyIssues(25))

	for _, tt := range []struct {
		name, env, agent string
		formats          []string
		stdout, stderr   int // issues
	}{
		{name: "flag", formats: []string{"concise"}, stdout: 25},
		{name: "variable", env: "concise", stdout: 25},
		{name: "agent", agent: "x", stderr: 20},
	} {
		t.Setenv(formatEnv, tt.env)
		t.Setenv("AI_AGENT", tt.agent)

		stdout, stderr, _ := runCheck(t, root, &CheckOptions{Formats: tt.formats})
		if got := strings.Count(stdout, "\n"); got != tt.stdout {
			t.Errorf("%s: got %d issues on stdout, want %d:\n%s", tt.name, got, tt.stdout, stdout)
		}

		if got := strings.Count(stderr, "Hint:"); got != tt.stderr || strings.Contains(stderr, "::") {
			t.Errorf("%s: got %d issues on stderr, want %d:\n%s", tt.name, got, tt.stderr, stderr)
		}
	}

	if got := readFile(t, summary); got != "before\n" {
		t.Errorf("got the summary\n%s", got)
	}
}

// The limit of the project counts, and a summary that cannot be written stops nothing.
func TestGitHubKeepsTheLimitOfTheProject(t *testing.T) {
	root, _ := onGitHub(t)
	t.Setenv(summaryEnv, filepath.Join(root, "missing", "summary.md"))
	writeFile(t, filepath.Join(root, "a.go"), manyIssues(25))
	writeFile(t, filepath.Join(root, "serenity.json"), strings.TrimSuffix(magicConfig, "}")+`,"issues":{"max":3}}`)

	want := "3 issues found (3 warnings)"

	_, stderr, err := runCheck(t, root, &CheckOptions{})
	if got := strings.Count(stderr, "Hint:"); got != 3 || err == nil || err.Error() != want {
		t.Errorf("got %d issues and the error %v:\n%s", got, err, stderr)
	}
}

func TestWriteMarkdown(t *testing.T) {
	t.Parallel()

	dir, issues := sampleIssues(t)
	issues[2].ArgStr1 = "a|b_c*d`[x](y)<z>&\\$~\x1ff"

	got := writeReport(t, dir, formatMarkdown, slices.Chunk(issues, 1))
	want := `### Serenity found 4 issues: 1 error, 2 warnings, and 1 info diagnostic

1 issue automatically fixed and 1 issue is fixable with --write

| Severity | Where | Rule | Problem |
| --- | --- | --- | --- |
| error | a.go:2 | [no-unwrapped-errors](https://serenity-website-amber.vercel.app/docs/rules/no-unwrapped-errors) | error should be wrapped before it is returned |
| warn | a.go:2 | [no-magic-numbers](https://serenity-website-amber.vercel.app/docs/rules/no-magic-numbers) | extract magic number "a\|b\_c\*d` + "\\`" + `\[x\](y)\<z\>\&\\\\$\~" into a named constant in function "f" |
| info | a.go:3 | [no-empty-blocks](https://serenity-website-amber.vercel.app/docs/rules/no-empty-blocks) | empty block; remove it or add a clarifying comment |

`

	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// GitHub drops a summary of more than 1 MiB, so the table ends before that. A file has no limit.
func TestSummaryFitsInGitHub(t *testing.T) {
	_, summary := onGitHub(t)
	writeFile(t, summary, strings.Repeat("x", 100<<10)+"\n")

	issues := slices.Repeat([]rules.Issue{{
		ID: rules.NoMagicNumbersID, Path: "a.go", Line: 1, Column: 1, Severity: rules.SeverityWarn,
	}}, 10_000)

	for _, path := range []string{summary, filepath.Join(t.TempDir(), "report.md")} {
		outs, err := openOutputs([]outputSpec{{format: formatMarkdown, path: path}})
		if err != nil {
			t.Fatal(err)
		}

		docs := newDocuments(newReport(rules.FailOnWarn), outs)
		for part := range slices.Chunk(issues, 1000) {
			if err := docs.newRenderer()(part, nil)(); err != nil {
				t.Fatal(err)
			}
		}

		if err := docs.close(); err != nil {
			t.Fatal(err)
		}

		if err := closeOutputs(outs); err != nil {
			t.Fatal(err)
		}

		got := []byte(readFile(t, path))
		rows := bytes.Count(got, []byte("| warn |"))

		if path != summary {
			if rows != len(issues) {
				t.Errorf("a file has %d rows, want %d", rows, len(issues))
			}

			continue
		}

		end := fmt.Sprintf(" |\n\nNo room for %d more: GitHub takes up to 1 MiB for each step.\n\n", len(issues)-rows)
		if len(got) > 1<<20 || len(got) < 900<<10 || !bytes.HasSuffix(got, []byte(end)) {
			t.Errorf("the summary has %d bytes and %d rows, and ends with\n%s", len(got), rows, got[len(got)-200:])
		}
	}
}
