package check

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/spf13/cobra"
)

// chdir switches the working directory for one test. Tests using it must not be parallel.
func chdir(t *testing.T, dir string) {
	t.Helper()

	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	t.Cleanup(func() { _ = os.Chdir(old) })
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// runCheck runs the check command in dir and returns stdout, stderr and the error.
func runCheck(t *testing.T, dir string, opts *Options, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	chdir(t, dir)

	cmd := &cobra.Command{}
	cmd.Flags().Uint16("max-issues", 0, "")

	return runCommand(t, cmd, opts, args...)
}

func runCommand(t *testing.T, cmd *cobra.Command, opts *Options, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW

	var outBuf, errBuf bytes.Buffer
	done := make(chan struct{}, 2)

	go func() { _, _ = io.Copy(&outBuf, outR); done <- struct{}{} }()
	go func() { _, _ = io.Copy(&errBuf, errR); done <- struct{}{} }()

	runErr := Run(cmd, args, opts)

	os.Stdout, os.Stderr = oldOut, oldErr
	_ = outW.Close()
	_ = errW.Close()
	<-done
	<-done

	return outBuf.String(), errBuf.String(), runErr
}

const magicSource = "package sample\n\nfunc F(n int) int {\n\tif n > 42 {\n\t\treturn 7\n\t}\n\n\treturn 0\n}\n"

const magicConfig = `{"linter":{"preset":"none","rules":{"no-magic-numbers":"warn"}}}`

// Overlapping arguments must not lint or report a file twice.
func TestRunDeduplicatesOverlappingTargets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(dir, "sub", "a.go"), magicSource)

	stdout, _, err := runCheck(t, dir, &Options{Formats: []string{"concise"}}, "sub", ".", "sub/a.go", "./...")
	if exception.ExitCode(err) != exception.ExitIssues {
		t.Fatalf("expected issues exit code, got %v", err)
	}

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 unique issues, got %d:\n%s", len(lines), stdout)
	}
}

func TestRunRejectsNonGoFileTarget(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "README.md"), "hi\n")

	stdout, _, err := runCheck(t, dir, &Options{Formats: []string{"json"}}, "README.md")
	if exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("expected usage exit code, got %d (%v)", exception.ExitCode(err), err)
	}

	if !strings.Contains(stdout, `"kind":"usage"`) {
		t.Fatalf("expected a usage error document, got %q", stdout)
	}
}

// A file outside the working directory must not get a %SRCROOT%-relative "../" URI.
func TestSARIFUsesFileURIOutsideWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(root, "sub", "a.go"), magicSource)
	work := filepath.Join(root, "work")
	writeFile(t, filepath.Join(work, "serenity.json"), magicConfig)

	stdout, _, _ := runCheck(t, work, &Options{Formats: []string{"sarif"}}, "../sub")

	if strings.Contains(stdout, `"uri":"../`) {
		t.Fatalf("SARIF uses a ../ URI relative to %%SRCROOT%%:\n%s", stdout)
	}

	if !strings.Contains(stdout, `"uri":"file://`) {
		t.Fatalf("expected a file:// URI for a file outside the working directory:\n%s", stdout)
	}
}

// When an output cannot be opened, nothing is linted and stdout holds one JSON document.
func TestRunFailsBeforeLintingWhenAnOutputCannotBeOpened(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(dir, "a.go"), magicSource)

	stdout, _, err := runCheck(t, dir, &Options{Formats: []string{"json", "sarif=missing/dir/x.sarif"}})
	if exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("expected usage exit code, got %d (%v)", exception.ExitCode(err), err)
	}

	dec := json.NewDecoder(strings.NewReader(stdout))
	var first map[string]any
	if derr := dec.Decode(&first); derr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", derr, stdout)
	}

	if _, ok := first["error"]; !ok {
		t.Fatalf("expected an error document, got %v", first)
	}

	if dec.More() {
		t.Fatalf("stdout holds more than one JSON document:\n%s", stdout)
	}
}

func TestParseOutputsRejectsGoSourceFile(t *testing.T) {
	t.Parallel()

	if _, err := parseOutputs([]string{"json=main.go"}, "--format"); exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("expected a usage error for an output that would overwrite Go source, got %v", err)
	}
}

// --write lifts --max-issues, so the summary must not claim the list was cut.
func TestLimitReachedFollowsTheEffectiveLimit(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serenity.json"), `{"linter":{"preset":"none","rules":{"use-inc-dec":"warn"}}}`)
	writeFile(t, filepath.Join(dir, "a.go"), "package sample\n\nfunc F() int {\n\tn := 0\n\tn += 1\n\tn += 1\n\treturn n\n}\n")

	cmd := &cobra.Command{}
	cmd.Flags().Uint16("max-issues", 0, "")
	_ = cmd.Flags().Set("max-issues", "1")

	chdir(t, dir)

	outR, outW, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = outW
	_ = Run(cmd, nil, &Options{Write: true, Formats: []string{"json"}})
	os.Stdout = old
	_ = outW.Close()
	out, _ := io.ReadAll(outR)

	var doc struct {
		Summary struct {
			Fixed        int  `json:"fixed"`
			LimitReached bool `json:"limitReached"`
		} `json:"summary"`
	}

	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}

	if doc.Summary.Fixed != 2 || doc.Summary.LimitReached {
		t.Fatalf("expected 2 fixed issues and no limit, got %+v", doc.Summary)
	}
}

// A list that ended at the limit looks complete, so the summary says that it may not be.
func TestSummarySaysThatTheRunStoppedAtItsLimit(t *testing.T) {
	const (
		notice = "\n\nStopped at the limit of 2. Use --max-issues 0 to see all.\n\n"
		row    = "\n  all      serenity check --max-issues 0 • stopped at 2\n"
		line   = "warn  stopped at the limit of 2, see all with --max-issues 0\n"
	)

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.go"), manyIssues(3))

	for limit, stopped := range map[string]bool{"0": false, "2": true, "4": false} {
		writeFile(t, filepath.Join(dir, "serenity.json"),
			strings.TrimSuffix(magicConfig, "}")+`,"issues":{"max":`+limit+`}}`)

		opts := &Options{Formats: []string{"pretty", "markdown"}, FailOn: "never", Again: "serenity check"}

		page, stderr, _ := runCheck(t, dir, opts)
		if strings.HasSuffix(stderr, row) != stopped || strings.Contains(page, notice) != stopped {
			t.Errorf("limit %s: got the summary\n%s\nand the page\n%s", limit, stderr, page)
		}

		// concise has no summary, and only issues in stdout.
		want := ""
		if stopped {
			want = line
		}

		lines, stderr, _ := runCheck(t, dir, &Options{Formats: []string{"concise"}})
		if stderr != want || strings.Count(lines, "\n") != strings.Count(lines, "a.go:") {
			t.Errorf("limit %s: concise wrote %q to stderr, and to stdout\n%s", limit, stderr, lines)
		}

		if _, stderr, _ = runCheck(t, dir, &Options{Formats: []string{"concise", "pretty"}}); strings.Contains(stderr, line) {
			t.Errorf("limit %s: the summary and concise both have the notice", limit)
		}
	}
}

// GitHub resolves annotation and code scanning paths from the repository root, which is not
// the working directory when a job runs in a subdirectory.
func TestGitHubPathsAreRelativeToTheWorkspace(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "backend")
	writeFile(t, filepath.Join(sub, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(sub, "api", "a.go"), magicSource)
	t.Setenv("GITHUB_WORKSPACE", root)

	gh, _, _ := runCheck(t, sub, &Options{Formats: []string{"github"}})
	if !strings.Contains(gh, "file=backend/api/a.go,") {
		t.Fatalf("expected workspace-relative annotation paths:\n%s", gh)
	}

	sarif, _, _ := runCheck(t, sub, &Options{Formats: []string{"sarif"}})
	if !strings.Contains(sarif, `"uri":"backend/api/a.go"`) {
		t.Fatalf("expected workspace-relative SARIF URIs:\n%s", sarif)
	}

	concise, _, _ := runCheck(t, sub, &Options{Formats: []string{"concise"}})
	if !strings.HasPrefix(concise, "api/a.go:") {
		t.Fatalf("concise paths must stay relative to the working directory:\n%s", concise)
	}
}

// A fixed issue describes code that is gone: no source line and no frame of today's code.
func TestFixedIssuesShowNoCurrentSource(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serenity.json"), `{"linter":{"preset":"none","rules":{"use-inc-dec":"warn"}}}`)
	writeFile(t, filepath.Join(dir, "a.go"), "package sample\n\nfunc F() int {\n\tn := 0\n\tn += 1\n\treturn n\n}\n")

	stdout, stderr, err := runCheck(t, dir, &Options{Write: true, Formats: []string{"json", "pretty"}})
	if err != nil {
		t.Fatalf("expected a clean run after fixing, got %v", err)
	}

	if strings.Contains(stdout, `"source"`) || strings.Contains(stdout, `"edits"`) {
		t.Fatalf("fixed issue carries a source line or edits: %s", stdout)
	}

	if strings.Contains(stderr, "│") {
		t.Fatalf("fixed issue renders a frame of the rewritten code:\n%s", stderr)
	}
}

// When the run does not fail, the summary footer must come after the issues it summarizes.
func TestFooterComesAfterIssuesWhenTheRunPasses(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(dir, "a.go"), magicSource)

	_, stderr, err := runCheck(t, dir, &Options{FailOn: "never"}, ".")
	if err != nil {
		t.Fatalf("expected a passing run, got %v", err)
	}

	footer := strings.Index(stderr, "issues found")
	issue := strings.Index(stderr, "no-magic-numbers")

	if footer < 0 || issue < 0 {
		t.Fatalf("expected issues and a footer on stderr:\n%s", stderr)
	}

	if footer < issue {
		t.Fatalf("footer printed before the issues:\n%s", stderr)
	}
}

// The fix setting of a rule decides what applies its fix, and every output says so. The runs share
// a cache, which must not give one setting the fixes of another.
func TestFixSettingInEveryOutput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const (
		src   = "package sample\n\nfunc F(n int) int {\n\tn += 1\n\n\treturn n\n}\n"
		fixed = "package sample\n\nfunc F(n int) int {\n\tn++\n\n\treturn n\n}\n"
	)

	path := filepath.Join(dir, "a.go")

	for _, tt := range []struct {
		setting, state, counts, label string
		write, unsafe                 string // the file after each run
	}{
		{`"warn"`, "safe", `"fixable":1,"unsafeFixable":0`, " [fixable]", fixed, fixed},
		{`{"fix":"none"}`, "none", `"fixable":0,"unsafeFixable":0`, "", src, src},
		{`{"fix":"safe"}`, "safe", `"fixable":1,"unsafeFixable":0`, " [fixable]", fixed, fixed},
		{`{"fix":"unsafe"}`, "unsafe", `"fixable":0,"unsafeFixable":1`, " [unsafe fix]", src, fixed},
	} {
		writeFile(t, filepath.Join(dir, "serenity.json"),
			`{"linter":{"preset":"none","rules":{"use-inc-dec":`+tt.setting+`}}}`)

		check := func(opts Options, format, after string) string {
			t.Helper()
			writeFile(t, path, src)

			opts.Formats = []string{format}
			stdout, _, _ := runCheck(t, dir, &opts, ".")

			if got, err := os.ReadFile(path); err != nil || string(got) != after {
				t.Errorf("%s with %+v leaves\n%s\nwant\n%s (%v)", tt.setting, opts, got, after, err)
			}

			return stdout
		}

		if got := check(Options{}, "json", src); !strings.Contains(got, `"fix":"`+tt.state+`"`) || !strings.Contains(got, tt.counts) {
			t.Errorf("%s: want the fix %q and the counts %s:\n%s", tt.setting, tt.state, tt.counts, got)
		} else if strings.Contains(got, `"edits"`) != (tt.state != "none") {
			t.Errorf("%s: only available fixes should have edits:\n%s", tt.setting, got)
		}

		if got := check(Options{}, "concise", src); !strings.HasSuffix(got, `for "n" in function "F"`+tt.label+"\n") {
			t.Errorf("%s: want the label %q:\n%s", tt.setting, tt.label, got)
		}

		check(Options{Write: true}, "json", tt.write)
		check(Options{Write: true, Unsafe: true}, "json", tt.unsafe)
	}
}

// Nothing in a config makes a plain check edit files.
func TestCheckWithoutWriteNeverEditsFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	src := "package sample\n\nimport \"errors\"\n\nfunc F() error { return errors.New(\"Bad thing.\") }\n\nfunc G(n int) []int { return make([]int, n) }\n"
	writeFile(t, filepath.Join(dir, "serenity.json"), `{"linter":{"rules":{"use-error-string-format":"warn"}}}`)
	writeFile(t, filepath.Join(dir, "a.go"), src)

	stdout, _, _ := runCheck(t, dir, &Options{Formats: []string{"concise"}}, ".")
	if !strings.Contains(stdout, "[fixable]") {
		t.Fatalf("expected fixable issues to be reported:\n%s", stdout)
	}

	data, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if string(data) != src {
		t.Fatalf("check without --write edited the file:\n%s", data)
	}
}

// A folder with two configs has none in use, and an output must not erase either of them.
func TestCheckRefusesOutputsOverOneOfTwoConfigs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SERENITY_CONFIG_PATH", "")
	t.Chdir(dir)

	for _, name := range []string{"serenity.json", "serenity.jsonc", "serenity.yaml"} {
		writeFile(t, filepath.Join(dir, name), "{}")
	}

	for _, name := range []string{"serenity.json", "serenity.jsonc", "serenity.yaml"} {
		err := guardOutputs([]outputSpec{{path: name}}, "")
		if err == nil || !strings.Contains(err.Error(), "is the configuration file") {
			t.Errorf("%s: got %v", name, err)
		}
	}

	if err := guardOutputs([]outputSpec{{path: "report.json"}}, ""); err != nil {
		t.Errorf("a report next to the configs was refused: %v", err)
	}
}

// Outputs are created before the config is read, so -f json=serenity.json used to erase the
// config, and -f json=main.go a source file. Both are usage errors now and touch nothing.
func TestCheckRefusesOutputsThatOverwriteConfigOrSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	files := map[string]string{
		"serenity.json": `{"linter":{"preset":"recommended"}}`,
		"a.go":          "package sample\n\nfunc F() int { return 42 }\n",
	}
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	cases := map[string]string{
		"json=serenity.json":    "is the configuration file",
		"sarif=./serenity.json": "is the configuration file",
		"json=a.go":             "is a Go source file",
		"concise=new.GO":        "is a Go source file",
	}

	for format, want := range cases {
		_, _, err := runCheck(t, dir, &Options{Formats: []string{format}}, ".")
		code, msg := exception.ExitCode(err), exception.Message(err)
		if code != exception.ExitUsage || !strings.Contains(msg, want) {
			t.Fatalf("-f %s: expected a usage error containing %q, got %v", format, want, err)
		}

		for name, content := range files {
			if data, _ := os.ReadFile(filepath.Join(dir, name)); string(data) != content {
				t.Fatalf("-f %s changed %s:\n%s", format, name, data)
			}
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "new.GO")); err == nil {
		t.Fatal("-f concise=new.GO created the file")
	}
}

// os.Getwd resolves symlinks that GITHUB_WORKSPACE may keep: on macOS, /var is a link to
// /private/var, so a workspace under /var never matched the working directory.
func TestGitHubPathsFollowASymlinkedWorkspace(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	writeFile(t, filepath.Join(target, "backend", "serenity.json"), magicConfig)
	writeFile(t, filepath.Join(target, "backend", "api", "a.go"), magicSource)

	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	t.Setenv("GITHUB_WORKSPACE", link)
	t.Setenv("PWD", "") // make os.Getwd return the resolved path, as it does on macOS

	gh, _, _ := runCheck(t, filepath.Join(link, "backend"), &Options{Formats: []string{"github"}})
	if !strings.Contains(gh, "file=backend/api/a.go,") {
		t.Fatalf("expected workspace-relative annotation paths:\n%s", gh)
	}
}

// A file that does not parse has no syntax tree, but its text is there to show.
func TestParseErrorsShowTheirLine(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n\nfunc F() {\n\tx := (1\n}\n")
	writeFile(t, filepath.Join(dir, "b.go"), "package a\n")

	stdout, stderr, _ := runCheck(t, dir, &Options{Formats: []string{"json", "pretty"}})

	if !strings.Contains(stdout, `"source":"\tx := (1"`) {
		t.Errorf("no source in the JSON:\n%s", stdout)
	}

	if !strings.Contains(stderr, "x := (1") {
		t.Errorf("no line in the pretty output:\n%s", stderr)
	}
}
