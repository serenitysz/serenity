package linter

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

// The golden tests lint every directory of testdata/rules, named after a rule, with only that
// rule on, and every directory of testdata/engine with its own serenity.json.
//
// A directory is one package. Each flagged line ends in a comment with the whole message of
// each of its issues, in quotes or backquotes: // want `avoid bare returns in function "F"`.
// A want on a line of its own is about the next line, for code that a comment would change.
// x.golden holds what --write turns x.go into, and x.unsafe.golden what --write --unsafe does.
// A file a run must not change has no golden for it; one that both runs change alike has only
// x.golden. go test ./internal/linter -run Golden -update rewrites them.
var updateGolden = flag.Bool("update", false, "rewrite the .golden files")

const (
	goldenRules  = "testdata/rules"
	goldenEngine = "testdata/engine"
)

func TestGolden(t *testing.T) {
	t.Parallel()

	configs := singleRuleConfigs(t)

	for _, dir := range subdirs(t, goldenRules) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			cfg := configs[filepath.Base(dir)]
			if cfg == nil {
				t.Fatalf("no rule has the name of %s", dir)
			}

			runGolden(t, dir, cfg)
		})
	}

	for _, dir := range subdirs(t, goldenEngine) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()

			cfg, err := config.Read(filepath.Join(dir, "serenity.json"))
			if err != nil {
				t.Fatal(err)
			}

			cfg.Performance = nil // no cache
			runGolden(t, dir, cfg)
		})
	}
}

// Every rule needs a file with issues and a file without any.
func TestGoldenCoversEveryRule(t *testing.T) {
	t.Parallel()

	configs := singleRuleConfigs(t)

	for name := range configs {
		flagged, clean := false, false

		for _, src := range readSources(t, filepath.Join(goldenRules, name)) {
			if strings.Contains(src, wantMarker) {
				flagged = true
			} else {
				clean = true
			}
		}

		if !flagged || !clean {
			t.Errorf("%s/%s needs a .go file with a want comment and one without", goldenRules, name)
		}
	}

	// Registered names that no config turns on.
	notRules := []string{
		// Reported by the engine itself: see testdata/engine and edge_test.go.
		"unused-suppression", "invalid-suppression", "parse-error",
	}

	for id := range rules.RuleIDLimit() {
		name := rules.GetRuleName(uint16(id))
		if name != "" && configs[name] == nil && !slices.Contains(notRules, name) {
			t.Errorf("rule %q is not in .github/ci/corpus.json, so nothing tests it", name)
		}
	}
}

// singleRuleConfigs returns, for each rule that .github/ci/corpus.json sets, a config with only
// that rule on, under the name its issues have. Nothing in them turns the cache on.
func singleRuleConfigs(t *testing.T) map[string]*rules.LinterOptions {
	t.Helper()

	data, err := os.ReadFile("../../.github/ci/corpus.json")
	if err != nil {
		t.Fatal(err)
	}

	var corpus struct {
		Linter struct{ Rules map[string]json.RawMessage }
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}

	configs := map[string]*rules.LinterOptions{}

	for group, raw := range corpus.Linter.Rules {
		var settings map[string]json.RawMessage
		if json.Unmarshal(raw, &settings) != nil {
			continue // "recommended" is a bool, not a group
		}

		for key, setting := range settings {
			if key == "use" {
				continue
			}

			cfg := &rules.LinterOptions{}

			text := fmt.Sprintf(`{"linter": {"use": true, "rules": {%q: {"use": true, %q: %s}}}}`, group, key, setting)
			if err := json.Unmarshal([]byte(text), cfg); err != nil {
				t.Fatal(err)
			}

			configs[activeRuleName(t, cfg)] = cfg
		}
	}

	return configs
}

// activeRuleName returns the name of the only rule cfg turns on.
func activeRuleName(t *testing.T, cfg *rules.LinterOptions) string {
	t.Helper()

	active := reflect.ValueOf(BuildActiveRules(cfg)).Elem()

	for i := range active.NumField() {
		if field := active.Field(i); field.Type() == reflect.TypeFor[[]rules.Rule]() && field.Len() > 0 {
			return field.Index(0).Interface().(rules.Rule).Name()
		}
	}

	t.Fatalf("%+v turns no rule on", cfg.Linter.Rules)

	return ""
}

func runGolden(t *testing.T, dir string, cfg *rules.LinterOptions) {
	t.Helper()

	src := readSources(t, dir)
	issues, _ := lintSources(t, src, cfg, Options{})

	compareLines(t, issueLines(issues), wantLines(t, src))

	fixed := checkFixes(t, goldenRun{dir, ".golden", Options{Write: true}, cfg}, src, src)
	checkFixes(t, goldenRun{dir, ".unsafe.golden", Options{Write: true, Unsafe: true}, cfg}, src, fixed)
}

// goldenRun is a run that applies fixes, and the ending of the files with its result.
type goldenRun struct {
	dir    string
	suffix string
	opts   Options
	cfg    *rules.LinterOptions
}

// checkFixes compares what the run writes with its golden files, or with fallback for a file
// without one, and returns the result. The result must be formatted and have nothing left to fix.
func checkFixes(t *testing.T, run goldenRun, src, fallback map[string]string) map[string]string {
	t.Helper()

	_, fixed := lintSources(t, src, run.cfg, run.opts)

	for name, got := range fixed {
		golden := filepath.Join(run.dir, strings.TrimSuffix(name, ".go")+run.suffix)
		if *updateGolden {
			writeGolden(t, golden, got, got != fallback[name])
			continue
		}

		want, ok := readText(t, golden)
		if !ok {
			want = fallback[name]
		}

		if got != want {
			t.Errorf("%s: a run with %+v gives\n%s\nwant\n%s", golden, run.opts, got, want)
		}

		if formatted, err := format.Source([]byte(got)); err != nil || string(formatted) != got {
			t.Errorf("%s is not formatted Go (%v)", golden, err)
		}
	}

	left, _ := lintSources(t, fixed, run.cfg, Options{})
	for _, issue := range left {
		if issue.IsFixable() && (run.opts.Unsafe || !issue.RequiresUnsafeFix()) {
			t.Errorf("a run with %+v leaves a fixable issue: %s", run.opts, issueLines([]rules.Issue{issue})[0])
		}
	}

	return fixed
}

// writeGolden writes a golden file, or removes the one a run no longer needs.
func writeGolden(t *testing.T, path, text string, needed bool) {
	t.Helper()

	err := os.Remove(path)
	if needed {
		err = os.WriteFile(path, []byte(text), 0o644)
	}

	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// lintSources lints a copy of the files as one package and returns the issues and the files
// after the run.
func lintSources(
	t *testing.T, src map[string]string, cfg *rules.LinterOptions, opts Options,
) ([]rules.Issue, map[string]string) {
	t.Helper()

	dir := t.TempDir()
	for name, text := range src {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	issues, err := New(cfg, opts).ProcessPath(dir)
	if err != nil {
		t.Fatal(err)
	}

	return issues, readSources(t, dir)
}

const wantMarker = "// want "

// wantLines returns "file:line: message" for each message in the want comments, sorted.
func wantLines(t *testing.T, src map[string]string) []string {
	t.Helper()

	var lines []string

	for name, text := range src {
		for i, line := range strings.Split(text, "\n") {
			code, rest, ok := strings.Cut(line, wantMarker)

			number := i + 1
			if strings.TrimSpace(code) == "" {
				number++
			}

			for ok && rest != "" {
				quoted, err := strconv.QuotedPrefix(rest)
				if err != nil {
					t.Fatalf("%s:%d: a want needs quoted messages: %s", name, i+1, rest)
				}

				message, _ := strconv.Unquote(quoted)
				lines = append(lines, fmt.Sprintf("%s:%d: %s", name, number, message))
				rest = strings.TrimSpace(rest[len(quoted):])
			}
		}
	}

	slices.Sort(lines)

	return lines
}

func issueLines(issues []rules.Issue) []string {
	lines := make([]string, len(issues))
	for i, issue := range issues {
		lines[i] = fmt.Sprintf("%s:%d: %s", filepath.Base(issue.Path), issue.Line, rules.FormatMessage(issue))
	}

	slices.Sort(lines)

	return lines
}

// compareLines compares two sorted lists, where a line may appear more than once.
func compareLines(t *testing.T, got, want []string) {
	t.Helper()

	for len(got) > 0 || len(want) > 0 {
		switch {
		case len(want) == 0 || len(got) > 0 && got[0] < want[0]:
			t.Errorf("unexpected issue: %s", got[0])
			got = got[1:]
		case len(got) == 0 || want[0] < got[0]:
			t.Errorf("missing issue: %s", want[0])
			want = want[1:]
		default:
			got, want = got[1:], want[1:]
		}
	}
}

// readSources returns the text of the Go files in dir by file name.
func readSources(t *testing.T, dir string) map[string]string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}

	src := make(map[string]string, len(paths))
	for _, path := range paths {
		src[filepath.Base(path)], _ = readText(t, path)
	}

	return src
}

// readText reads a file, if it exists. A checkout on Windows may have CRLF line endings, which
// count in the length of a line and which formatting removes.
func readText(t *testing.T, path string) (string, bool) {
	t.Helper()

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", false
	}

	if err != nil {
		t.Fatal(err)
	}

	return strings.ReplaceAll(string(data), "\r\n", "\n"), true
}

func subdirs(t *testing.T, root string) []string {
	t.Helper()

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	dirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		dirs = append(dirs, filepath.Join(root, entry.Name()))
	}

	return dirs
}

// A run that writes after another filled the cache gives what one without a cache does, and leaves
// in the cache what a new run would find.
func TestGolden_FixesOfTheCache(t *testing.T) {
	cfg, err := config.Read("../../.github/ci/corpus.json")
	if err != nil {
		t.Fatal(err)
	}

	cached := *cfg
	cfg.Performance = nil

	for _, dir := range append(subdirs(t, goldenRules), subdirs(t, goldenEngine)...) {
		t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

		src, opts := readSources(t, dir), Options{Write: true, Unsafe: true}
		wantIssues, want := lintSources(t, src, cfg, opts)

		work := t.TempDir()
		for name, text := range src {
			if err := os.WriteFile(filepath.Join(work, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		run := func(cfg *rules.LinterOptions, opts Options) []string {
			issues, err := New(cfg, opts).ProcessPath(work)
			if err != nil {
				t.Fatal(err)
			}

			return issueLines(issues)
		}

		run(&cached, Options{})
		compareLines(t, run(&cached, opts), issueLines(wantIssues))

		if got := readSources(t, work); !maps.Equal(got, want) {
			t.Errorf("%s: got\n%s\nwant\n%s", dir, got, want)
		}

		compareLines(t, run(&cached, Options{}), run(cfg, Options{}))
	}
}
