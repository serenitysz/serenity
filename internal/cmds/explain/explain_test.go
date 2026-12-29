package explain

import (
	"cmp"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

func run(t *testing.T, formatName string, names ...string) string {
	t.Helper()

	var out strings.Builder
	if err := Run(&out, names, formatName); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

func TestRunPretty(t *testing.T) {
	const site = "https://serenity-website-amber.vercel.app/docs/"

	for name, want := range map[string]string{
		"max-params": `Serenity max-params

  Group parameters in a struct when a function takes too
  many.

  group    Best practices
  preset   recommended • warn • max 5
           strict • error • max 4
           all • error • max 4
  fix      none
  max      The most parameters that a function can have.
  same as  revive argument-limit
  docs     ` + site + `rules/max-params

wrong

  func Draw(x, y, w, h int, color string, fill bool)

right

  type Rect struct{ X, Y, W, H int }

  func Draw(r Rect, color string, fill bool)

To set it, in linter.rules of serenity.json:

  "max-params": { "severity": "warn", "max": 5 }

To ignore it, above the code or on its line:

  // @serenity-ignore max-params: the reason
`,
		"no-redundant-import-alias": `Serenity no-redundant-import-alias

  Remove an import alias that repeats the name of the
  package.

  group    Imports
  preset   strict • error
           all • error
  fix      safe • --write
           unsafe • --write --unsafe
  unsafe   outside the standard library, a package can have
           another name than its path
  same as  revive redundant-import-alias
  docs     ` + site + `rules/no-redundant-import-alias

wrong

  import http "net/http"

right

  import "net/http"

To set it, in linter.rules of serenity.json:

  "no-redundant-import-alias": "warn"

To ignore it, above the code or on its line:

  // @serenity-ignore no-redundant-import-alias: the reason
`,
		"parse-error": `Serenity parse-error

  Fix the syntax of the file: no rule can check it before.

  group    Always on
  docs     ` + site + `output#special
`,
	} {
		if got := run(t, "pretty", name); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
		}
	}

	if got := run(t, "pretty", "parse-error", "max-params"); !strings.Contains(got, "output#special\n\nSerenity max-params\n") {
		t.Errorf("two rules: got\n%s", got)
	}
}

// A rule that no preset has does nothing without one of its settings, and the output says which.
func TestRunSaysWhatARuleNeeds(t *testing.T) {
	for _, name := range rules.LintRules() {
		r := newRule(rules.RuleNamed(name))
		needs := ""

		for _, setting := range r.Settings {
			if setting.Required {
				needs += setting.Key
			}
		}

		if (needs == "") != (len(r.Presets) > 0) {
			t.Errorf("%s is in %d presets and needs %q", name, len(r.Presets), needs)
		}

		if out := run(t, "pretty", name); strings.Contains(out, "none • needs "+needs+"\n") != (needs != "") {
			t.Errorf("%s needs %q, which is not in\n%s", name, needs, out)
		}
	}
}

// What a rule says of its settings starts where the rest does, however long their names are.
func TestRunAlignsTheSettings(t *testing.T) {
	for _, rule := range rules.AllRules() {
		out := run(t, "pretty", rule.Name)
		_, group, _ := strings.Cut(out, "\n  group")
		column := len("group") + len(group) - len(strings.TrimLeft(group, " "))

		for _, setting := range rule.Settings {
			start, _, _ := strings.Cut(setting.Summary, " ")

			if want := fmt.Sprintf("\n  %-*s%s", column, setting.Key+" ", start); !strings.Contains(out, want) {
				t.Errorf("%s: no line has %q, in\n%s", rule.Name, want, out)
			}
		}
	}
}

// The name that a rule has in another linter is that of the one here that takes its place.
func TestRunTakesOtherNames(t *testing.T) {
	for name, want := range map[string]string{
		"argument-limit":        "max-params",
		"revive argument-limit": "max-params",
		"LLL":                   "max-line-length",
		"s1002":                 "no-bool-literal-compare",
		"wrapcheck":             "no-unwrapped-errors",
	} {
		if got := run(t, "json", name); got != run(t, "json", want) {
			t.Errorf("%s: got %s", name, got)
		}
	}
}

// The list has every name that an issue can have.
func TestRunListsEveryRule(t *testing.T) {
	list, all := run(t, "pretty"), answer{}
	if err := json.Unmarshal([]byte(run(t, "json")), &all); err != nil {
		t.Fatal(err)
	}

	names := map[string]bool{}

	for _, rule := range all.Rules {
		names[rule.Name] = true

		if meta, ok := rules.GetMetadata(rule.ID); !ok || meta.Name != rule.Name {
			t.Errorf("%s does not have the ID %d", rule.Name, rule.ID)
		}

		if !strings.Contains(list, "\n  "+rule.Name) || !strings.Contains(list, "\n\n  "+rule.Group+"\n") {
			t.Errorf("the list does not have %s, in %s", rule.Name, rule.Group)
		}

		if !strings.HasSuffix(rule.Summary, ".") || !strings.HasPrefix(rule.Docs, "https://") {
			t.Errorf("%s is not described: %+v", rule.Name, rule)
		}

		if configured := rules.RuleNamed(rule.Name) != nil; configured != (rule.Default != nil) {
			t.Errorf("%s: a config can have it: %v, and its default is %v", rule.Name, configured, rule.Default)
		}

		if (rule.Unsafe != "") != strings.Contains(strings.Join(rule.Fixes, " "), "unsafe") {
			t.Errorf("%s has the fixes %v, unsafe because %q", rule.Name, rule.Fixes, rule.Unsafe)
		}

		for _, setting := range rule.Settings {
			if !strings.HasSuffix(setting.Summary, ".") {
				t.Errorf("%s does not describe its setting: %+v", rule.Name, setting)
			}
		}
	}

	if want := len(rules.LintRules()) + 4; len(names) != want { // the ones always on
		t.Errorf("got %d rules, want %d", len(names), want)
	}
}

// What explain says to write in a config is right.
func TestExamples(t *testing.T) {
	for _, name := range rules.LintRules() {
		r := newRule(rules.RuleNamed(name))

		if !readRules(t, r.example()).Linter.Rules.On(name) {
			t.Errorf("%s does not turn it on", r.example())
		}
	}
}

// readRules returns the config with only these rules.
func readRules(t *testing.T, set string) *rules.Config {
	t.Helper()

	file := filepath.Join(t.TempDir(), "serenity.json")
	if err := os.WriteFile(file, []byte(`{"linter":{"preset":"none","rules":{`+set+`}},"cache":{"use":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Read(file)
	if err != nil {
		t.Fatalf("%s: %v", set, err)
	}

	return cfg
}

// The wrong code of each rule has an issue of it, and the right one none.
func TestExamplesOfCode(t *testing.T) {
	t.Parallel()

	for _, name := range rules.LintRules() {
		r := newRule(rules.RuleNamed(name))
		if r.Examples == nil {
			t.Errorf("%s has no example", name)
			continue
		}

		with := cmp.Or(string(r.Examples.With), "{}")

		l := linter.New(readRules(t, strconv.Quote(name)+": "+with), linter.Options{})

		for _, tt := range []struct {
			code string
			want bool
		}{{r.Examples.Wrong, true}, {r.Examples.Right, false}} {
			if !strings.HasPrefix(tt.code, "package ") && !strings.Contains(tt.code, "\npackage ") {
				tt.code = "package example\n\n" + importsOf(tt.code) + tt.code
			}

			// For the rules about its path, the code starts with it.
			file := "example.go"
			if line, _, _ := strings.Cut(tt.code, "\n"); strings.HasSuffix(line, ".go") {
				file = strings.TrimPrefix(line, "// ")
			} else if strings.Contains(tt.code, "testing.") {
				file = "example_test.go"
			}

			file = filepath.Join(t.TempDir(), file)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(file, []byte(tt.code+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			has := false

			err := l.Run([]string{file}, func() linter.Renderer {
				return func(issues []rules.Issue, _ linter.Sources) func() error {
					for _, issue := range issues {
						if has = true; rules.GetRuleName(issue.ID) != name {
							t.Errorf("%s: %s\n%s", name, rules.FormatMessage(issue), tt.code)
						}
					}

					return func() error { return nil }
				}
			})
			if err != nil || has != tt.want {
				t.Errorf("%s: has an issue: %v (%v)\n%s", name, has, err, tt.code)
			}

			if formatted, err := format.Source([]byte(tt.code + "\n")); err != nil || string(formatted) != tt.code+"\n" {
				t.Errorf("%s: not as gofmt has it (%v)\n%s", name, err, tt.code)
			}

			for line := range strings.Lines(code(tt.code)) {
				if utf8.RuneCountInString(line) > 63 {
					t.Errorf("%s: too long for a narrow terminal: %s", name, line)
				}
			}
		}
	}
}

// importsOf returns the imports that the code of an example leaves out.
func importsOf(code string) string {
	var b strings.Builder

	names := []string{
		"context", "errors", "fmt", "log", "os", "runtime", "slices", "sort", "strings", "sync", "sync/atomic", "testing", "time",
	}
	for _, name := range names {
		if regexp.MustCompile(`\b` + path.Base(name) + `\.`).MatchString(code) {
			b.WriteString("import " + strconv.Quote(name) + "\n\n")
		}
	}

	return b.String()
}

func TestRunErrors(t *testing.T) {
	for _, tt := range []struct{ name, format, want, hint string }{
		{"maxParams", "json", `unknown rule "maxParams"`, "did you mean max-params?"},
		{"gosec", "json", `unknown rule "gosec"`, "serenity explain lists the rules"},
		{"max-params", "yaml", `unknown output format "yaml"`, "use pretty or json"},
	} {
		var out strings.Builder

		err := Run(&out, []string{tt.name}, tt.format)
		if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(err.Error(), tt.want) || exception.Hint(err) != tt.hint {
			t.Errorf("%s: got %v (hint %q)", tt.name, err, exception.Hint(err))
		}

		if document := strings.HasPrefix(out.String(), `{"version":1,`); document != (tt.format == "json") {
			t.Errorf("%s: got the output %q", tt.name, out.String())
		}
	}
}
