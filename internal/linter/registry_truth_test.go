package linter

import (
	"cmp"
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

// What the registry says of a rule is what the rule does with the code of its golden folder.
func TestTheRegistryIsTrue(t *testing.T) {
	t.Parallel()

	mod, _ := readText(t, "../../go.mod")

	for _, f := range fixtures(t) {
		meta := rules.RuleNamed(f.name)
		if meta == nil {
			continue
		}

		t.Run(f.name, func(t *testing.T) {
			var issues []rules.Issue

			// Some rules say something else when there is a go.mod, for an older Go, or with a setting.
			linters := withSettings(t, meta)
			for _, minor := range []int{rules.NewestGo, goMinor(mod), oldestGo} {
				l := New(f.cfg, Options{})
				l.goVersions.minors = map[string]int{filepath.FromSlash(noFolder): minor}
				linters = append(linters, l)
			}

			for _, l := range linters {
				issues = append(issues, slices.DeleteFunc(lint(t, l, f.src), func(i rules.Issue) bool { return i.ID != meta.ID })...)
			}

			checkFixFlags(t, meta, issues)
			checkMessage(t, meta, issues)
			checkComments(t, meta, f)

			for _, severity := range []rules.Severity{rules.SeverityInfo, rules.SeverityWarn, rules.SeverityError} {
				checkSeverity(t, meta, f, severity)
			}
		})
	}
}

// withSettings returns a linter for each value of each setting of a rule that says nothing of the code.
func withSettings(t *testing.T, meta *rules.RuleMetadata) (linters []*Linter) {
	t.Helper()

	for _, setting := range meta.Settings {
		r := trial{meta, setting, usualSettings(t, meta)}

		for _, value := range r.options(t) {
			if l := r.linter(t, value); l != nil {
				linters = append(linters, l)
			}
		}
	}

	return linters
}

// checkFixFlags compares the flags of the fixes with those that the rule says it has.
func checkFixFlags(t *testing.T, meta *rules.RuleMetadata, issues []rules.Issue) {
	t.Helper()

	flags := uint8(0)
	for _, issue := range issues {
		flags |= issue.Flags & (rules.IssueFixableFlag | rules.IssueUnsafeFixableFlag)

		if issue.IsFixable() != (issue.Fix != nil) {
			t.Errorf("an issue at line %d has the flags %b and the fix %v", issue.Line, issue.Flags, issue.Fix)
		}
	}

	if flags != meta.Fixes {
		t.Errorf("the golden files have fixes with the flags %b, and the registry says %b", flags, meta.Fixes)
	}
}

// notGolden has the messages that a golden folder cannot have, and why.
var notGolden = map[string]string{
	"not allowed: %b": "the config of the golden folders says why for no package",
	"package %a has no comment; say what it is for": "the folder is one package, and that has a comment",
}

// checkMessage looks for each option of the message, and for each part that can be left out.
func checkMessage(t *testing.T, meta *rules.RuleMetadata, issues []rules.Issue) {
	t.Helper()

	for _, text := range regexp.MustCompile(`\{[^}]*\}`).FindAllString(meta.Message, -1) {
		options := strings.Split(strings.Trim(text, "{}"), "|")
		told := map[string]bool{}

		for _, issue := range issues {
			if int(issue.ArgInt1) < len(options) {
				told[options[issue.ArgInt1]] = true
			} else {
				t.Errorf("line %d asks for the option %d of %s", issue.Line, issue.ArgInt1, text)
			}
		}

		for _, option := range options {
			if !told[option] && notGolden[option] == "" {
				t.Errorf("no golden file has the message %q", option)
			}
		}
	}

	for _, optional := range regexp.MustCompile(`\[[^\]]*\]`).FindAllString(meta.Message, -1) {
		shown := func(issue rules.Issue) bool {
			first, second := rules.SplitContext2(issue.ArgStr1)

			return !(strings.Contains(optional, "%1") || strings.Contains(optional, "%a")) || first != "" &&
				(!(strings.Contains(optional, "%2") || strings.Contains(optional, "%b")) || second != "") &&
				(!strings.Contains(optional, "%n") || issue.ArgInt1 != 0) && (!strings.Contains(optional, "%m") || issue.ArgInt2 != 0)
		}

		if !slices.ContainsFunc(issues, shown) {
			t.Errorf("no golden file has the message with %s", optional)
		}
	}
}

// checkComments checks that a rule that asks for the comments needs them.
func checkComments(t *testing.T, meta *rules.RuleMetadata, f fixture) {
	t.Helper()

	if !meta.Comments {
		return // the other tests lint with them, for the rules that do, and find the same
	}

	without := New(f.cfg, Options{})
	without.main.active().comments = false

	if slices.Equal(issueLines(lint(t, without, f.src)), issueLines(lint(t, New(f.cfg, Options{}), f.src))) {
		t.Error("the rule finds the same without the comments, and parsing them takes time")
	}
}

func checkSeverity(t *testing.T, meta *rules.RuleMetadata, f fixture, severity rules.Severity) {
	t.Helper()

	names := map[rules.Severity]string{rules.SeverityInfo: "info", rules.SeverityWarn: "warn", rules.SeverityError: "error"}
	cfg := *f.cfg
	cfg.Linter.Rules = maps.Clone(cfg.Linter.Rules)
	set := *cfg.Linter.Rules[meta.Name]
	set.Severity = names[severity]
	cfg.Linter.Rules[meta.Name] = &set

	for _, issue := range lint(t, New(&cfg, Options{}), f.src) {
		if issue.ID == meta.ID && issue.Severity != severity {
			t.Errorf("line %d has the severity %d and not %d", issue.Line, issue.Severity, severity)
		}
	}
}

// Each setting of a rule changes what it finds, and the defaults are what a config that has none gets.
func TestSettingsChangeSomething(t *testing.T) {
	t.Parallel()

	all := fixtures(t)

	for _, name := range rules.LintRules() {
		t.Run(name, func(t *testing.T) {
			meta := rules.RuleNamed(name)
			own := all[slices.IndexFunc(all, func(f fixture) bool { return f.name == name })]

			// The code to try them on is that of the golden folder first.
			sources := []map[string]string{own.src}
			for _, f := range all {
				sources = append(sources, f.src)
			}

			// One setting can be about what another one says.
			usual := usualSettings(t, meta)
			example := maps.Clone(usual)
			for _, setting := range meta.Settings {
				example[setting.Key] = json.RawMessage(setting.Example)
			}

			for _, setting := range meta.Settings {
				first, second := trial{meta, setting, usual}, trial{meta, setting, example}
				if !first.changesSomething(t, sources) && !second.changesSomething(t, sources) {
					t.Errorf("no value of %q changes what it finds in the golden files", setting.Key)
				}
			}
		})
	}
}

func asJSON(t *testing.T, value any) string {
	t.Helper()

	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// trial is a setting of a rule, and the values that all the settings have next to it.
type trial struct {
	rule    *rules.RuleMetadata
	setting rules.Setting
	others  map[string]json.RawMessage
}

// usualSettings returns the settings of a rule that a config gets without any, and those that it needs.
func usualSettings(t *testing.T, meta *rules.RuleMetadata) map[string]json.RawMessage {
	t.Helper()

	usual := map[string]json.RawMessage{}

	for _, text := range []string{asJSON(t, meta.Defaults), meta.With} {
		if strings.HasPrefix(text, "{") {
			if err := json.Unmarshal([]byte(text), &usual); err != nil {
				t.Fatal(err)
			}
		}
	}

	return usual
}

// linter returns one with only the rule, and a value for the setting: "" for none. It is nil when the setting does
// not take the value.
func (r trial) linter(t *testing.T, value string) *Linter {
	t.Helper()

	set := maps.Clone(r.others)
	set["severity"] = json.RawMessage(`"warn"`)

	if delete(set, r.setting.Key); value != "" {
		set[r.setting.Key] = json.RawMessage(value)
	}

	for key, value := range set {
		if !json.Valid(value) {
			delete(set, key)
		}
	}

	cfg, err := config.Parse("serenity.json", []byte(
		`{"linter": {"preset": "none", "rules": {"`+r.rule.Name+`": `+asJSON(t, set)+`}}, "cache": {"use": false}}`))
	if err != nil {
		return nil
	}

	return New(cfg, Options{})
}

// changesSomething reports whether a value of the setting gives other issues than none does. A rule that needs it
// finds nothing without it.
func (r trial) changesSomething(t *testing.T, sources []map[string]string) bool {
	t.Helper()

	without := cmp.Or(r.linter(t, ""), New(newConfig(nil, false), Options{}))

	var linters []*Linter

	for _, value := range append(r.options(t), r.values(t, sources[0])...) {
		if l := r.linter(t, value); l != nil {
			linters = append(linters, l)
		}
	}

	for _, src := range sources {
		first := issueLines(lint(t, without, src))

		if slices.ContainsFunc(linters, func(l *Linter) bool { return !slices.Equal(issueLines(lint(t, l, src)), first) }) {
			return true
		}
	}

	return false
}

// options returns values for the setting as JSON, some of which it does not take.
func (r trial) options(t *testing.T) []string {
	t.Helper()

	values := []string{r.setting.Example, "true", "false", "1", "2", "1000", `"."`, `"^nothing$"`, `["."]`}

	for option := range strings.SplitSeq(r.setting.Values.Get("enum"), ",") {
		values = append(values, asJSON(t, option), asJSON(t, []string{option}))
	}

	return values
}

// values returns more of them, with the words of some code.
func (r trial) values(t *testing.T, src map[string]string) []string {
	t.Helper()

	// All that the code names at once: a setting can be about any of it.
	names := map[string]bool{}
	for _, text := range src {
		for _, name := range regexp.MustCompile(`[\pL_][\pL\pN_./-]*`).FindAllString(text, -1) {
			names[strings.TrimRight(name, "./-")] = true
		}
	}

	values := []string{asJSON(t, slices.Collect(maps.Keys(names)))}

	// What an issue names is often what a setting can allow.
	l := New(newConfig(rules.RuleSet{r.rule.Name: {Severity: "warn"}}, false), Options{})
	for _, issue := range lint(t, l, src) {
		for _, word := range regexp.MustCompile(`[^\s"]+`).FindAllString(rules.FormatMessage(issue), -1) {
			values = append(values, asJSON(t, []string{word}), "["+word+"]")
		}
	}

	return values
}
