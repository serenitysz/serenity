package explain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

func run(t *testing.T, format string, names ...string) string {
	t.Helper()

	var out strings.Builder
	if err := Run(&out, names, format); err != nil {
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
  fix      none
  max      The most parameters that a function can have.
  same as  revive argument-limit
  docs     ` + site + `rules/max-params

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
  fix      safe • --write
           unsafe • --write --unsafe
  unsafe   outside the standard library, a package can have
           another name than its path
  same as  revive redundant-import-alias
  docs     ` + site + `rules/no-redundant-import-alias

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

		if rule.Setting != nil && !strings.HasSuffix(rule.Setting.Summary, ".") {
			t.Errorf("%s does not describe its setting: %+v", rule.Name, rule.Setting)
		}
	}

	if want := len(rules.LintRules()) + 3; len(names) != want { // the ones always on
		t.Errorf("got %d rules, want %d", len(names), want)
	}
}

// What explain says to write in a config is right.
func TestExamples(t *testing.T) {
	for _, name := range rules.LintRules() {
		id, err := check.FindRule(name)
		if err != nil {
			t.Fatal(err)
		}

		r := newRule(id)
		path := filepath.Join(t.TempDir(), "serenity.json")

		if err := os.WriteFile(path, []byte(`{"linter":{"preset":"none","rules":{`+r.example()+`}}}`), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg, err := config.Read(path)
		if err != nil || !cfg.Linter.Rules.On(name) {
			t.Errorf("%s: %v", r.example(), err)
		}
	}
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
