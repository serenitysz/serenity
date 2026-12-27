package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

func TestReadReportsProblems(t *testing.T) {
	t.Parallel()

	// inGroup is a config with one rule group; its content starts at column 41.
	inGroup := func(group, content string) string {
		return `{"linter":{"rules":{"` + group + `":{` + content + `}}}}`
	}

	for name, tt := range map[string]struct {
		src        string
		want       string // in the message
		suggestion string
	}{
		"typo":               {inGroup("complexity", `"maxFuncLine":"warn"`), `unknown key "maxFuncLine"; did you mean "maxFuncLines"?`, "maxFuncLines"},
		"letter case":        {inGroup("bestPractices", `"nomagicnumbers":"warn"`), `did you mean "noMagicNumbers"?`, "noMagicNumbers"},
		"CLI name":           {inGroup("bestPractices", `"no-magic-numbers":"warn"`), `did you mean "noMagicNumbers"?`, "noMagicNumbers"},
		"other CLI name":     {inGroup("bestPractices", `"context-first-param":"warn"`), `did you mean "useContextInFirstParam"?`, "useContextInFirstParam"},
		"other group":        {inGroup("complexity", `"maxParams":"warn"`), `"maxParams" goes in linter.rules.bestPractices`, "linter.rules.bestPractices.maxParams"},
		"typo, other group":  {inGroup("complexity", `"max-param":"warn"`), `did you mean "maxParams", in linter.rules.bestPractices?`, "linter.rules.bestPractices.maxParams"},
		"no group":           {`{"linter":{"rules":{"noMagicNumbers":"warn"}}}`, `"noMagicNumbers" goes in linter.rules.bestPractices`, "linter.rules.bestPractices.noMagicNumbers"},
		"moved rule":         {inGroup("style", `"maxLineLength":"warn"`), `"maxLineLength" goes in linter.rules.complexity`, "linter.rules.complexity.maxLineLength"},
		"too high":           {`{"failOn":"warn"}`, `"failOn" goes in linter`, "linter.failOn"},
		"too low":            {`{"linter":{"performance":{}}}`, `"performance" goes in the top level`, "performance"},
		"rule option":        {inGroup("bestPractices", `"noMagicNumbers":{"max":3}`), `unknown key "max"; the keys here are "severity", "exclude", "fix"`, ""},
		"misspelled option":  {inGroup("bestPractices", `"noMagicNumbers":{"sevrity":"warn"}`), `did you mean "severity"?`, "severity"},
		"nothing close":      {`{"plugins":[1,{"a":"}"}]}`, `unknown key "plugins"; the keys here are "linter", "go", "$schema"`, ""},
		"ambiguous":          {`{"use":true}`, `unknown key "use"; the keys here are`, ""},
		"field without key":  {`{"-":true}`, `unknown key "-"`, ""},
		"not implemented":    {inGroup("correctness", `"unusedParams":"warn"`), `"unusedParams" is not implemented yet; remove it`, ""},
		"old misspelling":    {inGroup("correctness", `"ununsedParams":{"severity":"warn"}`), `unknown key "ununsedParams"; "unusedParams" is not implemented yet, so remove it`, ""},
		"extends":            {`{"extends":["a"]}`, `"extends" is not implemented yet`, ""},
		"assistance":         {`{"assistance":{"use":true,"autofix":true}}`, `"assistance" was removed: delete it, and apply fixes with "serenity check --write"`, ""},
		"fix":                {inGroup("style", `"preferIncDec":{"fix":"off"}`), `unknown value "off" for linter.rules.style.preferIncDec.fix; use "none", "safe" or "unsafe"`, ""},
		"misspelled fix":     {inGroup("style", `"preferIncDec":{"fix":"Safe"}`), `did you mean "safe"?`, "safe"},
		"git":                {`{"git":{"use":true}}`, `"git" is not implemented yet`, ""},
		"severity":           {inGroup("bestPractices", `"noMagicNumbers":{"severity":"warning"}`), `unknown value "warning" for linter.rules.bestPractices.noMagicNumbers.severity; did you mean "warn"?`, "warn"},
		"short severity":     {inGroup("bestPractices", `"noMagicNumbers":"WARN"`), `did you mean "warn"?`, "warn"},
		"other severity":     {inGroup("bestPractices", `"noMagicNumbers":"loud"`), `use "error", "warn", "info" or "off"`, ""},
		"failOn":             {`{"linter":{"failOn":"warning"}}`, `for linter.failOn; did you mean "warn"?`, "warn"},
		"generated":          {`{"go":{"generated":"ignore"}}`, `for go.generated; use "skip" or "lint"`, ""},
		"rule as true":       {inGroup("bestPractices", `"noMagicNumbers":true`), `must be "error", "warn", "info", "off" or an object, not true`, "warn"},
		"rule as false":      {inGroup("bestPractices", `"noMagicNumbers":false`), `not false`, "off"},
		"bool":               {`{"linter":{"use":"yes"}}`, `linter.use must be true or false, not "yes"`, ""},
		"null":               {`{"linter":null}`, `linter must be an object, not null`, ""},
		"root":               {`[1]`, `the config must be an object, not a list`, ""},
		"negative":           {inGroup("bestPractices", `"maxParams":{"max":-1}`), `must be a whole number from 0 to 65535, not -1`, ""},
		"too large":          {`{"linter":{"issues":{"max":65536}}}`, `linter.issues.max must be a whole number from 0 to 65535`, ""},
		"fraction":           {`{"performance":{"threads":1.5}}`, `performance.threads must be a whole number, at least 0, not 1.5`, ""},
		"below the lowest":   {inGroup("naming", `"receiverNames":{"maxSize":0}`), `must be a whole number, at least 1, not 0`, ""},
		"list":               {`{"go":{"exclude":"gen"}}`, `go.exclude must be a list of strings, not "gen"`, ""},
		"list item":          {`{"go":{"exclude":["gen",7]}}`, `go.exclude must be a string, not 7`, ""},
		"glob":               {`{"go":{"exclude":["../gen"]}}`, `go.exclude: exclude pattern "../gen" can match no file`, ""},
		"regexp":             {inGroup("naming", `"exportedIdentifiers":{"pattern":"^[A"}`), `pattern is not a valid regular expression`, ""},
		"missing option":     {inGroup("naming", `"exportedIdentifiers":"warn"`), `exportedIdentifiers checks nothing without "pattern"`, ""},
		"duplicate":          {`{"linter":{"use":true,"use":false}}`, `duplicate key "use"`, ""},
		"escaped":            {`{"\u0067o":{"generated":"\u0069gnore"}}`, `unknown value "ignore" for go.generated`, ""},
		"long value":         {`{"linter":{"use":"` + strings.Repeat("a", 60) + `"}}`, `must be true or false, not a string`, ""},
		"syntax":             {`{"linter":nope}`, "invalid JSON: invalid character 'o' in literal null", ""},
		"empty":              {``, "invalid JSON: unexpected end of JSON input", ""},
		"unclosed":           {`{"linter":{`, "invalid JSON: unexpected end of JSON input", ""},
		"second value":       {`{} {}`, "invalid JSON: invalid character '{' after top-level value", ""},
		"trailing backslash": {`{"a\`, "invalid JSON", ""},
	} {
		path := filepath.Join(t.TempDir(), "serenity.json")
		writeConfig(t, path, tt.src)

		_, err := Read(path)
		problems := exception.Problems(err)

		if exception.ExitCode(err) != exception.ExitUsage || len(problems) != 1 {
			t.Errorf("%s: got %d problems, want 1: %v", name, len(problems), err)
			continue
		}

		if p := problems[0]; !strings.Contains(p.Message, tt.want) || p.Suggestion != tt.suggestion {
			t.Errorf("%s: got %q (suggestion %q), want %q (%q)", name, p.Message, p.Suggestion, tt.want, tt.suggestion)
		}
	}
}

func TestReadReportsEveryProblemInOrder(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "serenity.jsonc")
	writeConfig(t, path, `{
	// é
	"linter": {
		"failOn": "warning",
		"rules": { "bestPractices": { "noMagicNumber": { "a": [1, "}"] }, "maxParams": { "max": -1, }, }, },
	},
	"gti": {}, "go": { "generated": 1 }
}`)

	_, err := Read(path)

	type position struct {
		line, column int
		key          string
	}

	var got []position
	for _, p := range exception.Problems(err) {
		got = append(got, position{p.Line, p.Column, p.Key})

		if p.Path != filepath.ToSlash(path) {
			t.Errorf("path = %q, want %q", p.Path, path)
		}
	}

	want := []position{
		{4, 13, "linter.failOn"},
		{5, 33, "linter.rules.bestPractices.noMagicNumber"},
		{5, 91, "linter.rules.bestPractices.maxParams.max"},
		{7, 2, "gti"},
		{7, 34, "go.generated"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	if !strings.HasPrefix(err.Error(), "5 problems in the config file\n  ") || exception.Hint(err) == "" {
		t.Errorf("got %q, hint %q", err, exception.Hint(err))
	}
}

func TestReadKeepsDefaults(t *testing.T) {
	t.Parallel()

	read := func(src string) *rules.LinterOptions {
		t.Helper()

		path := filepath.Join(t.TempDir(), "serenity.json")
		writeConfig(t, path, src)

		cfg, err := Read(path)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}

		cfg.Root = ""
		ApplyRecommended(cfg)

		return cfg
	}

	want := Default()
	ApplyRecommended(want)

	for _, src := range []string{`{}`, `{"linter":{}}`, `{"linter":{"issues":{}},"performance":{}}`, `{"$schema":""}`} {
		if got := read(src); !reflect.DeepEqual(got, want) {
			t.Errorf("%s is not the default config: %+v", src, got)
		}
	}

	cfg := read(`{"performance":{"threads":3},"linter":{"issues":{"max":5},"rules":{
		"bestPractices":{"noMagicNumbers":"off","noDeferInLoop":{"exclude":["a"]},"maxParams":{"max":9},"noBareReturns":"info",
			"useSliceCapacity":{"fix":"none"}},
		"style":{"preferIncDec":"info"},"errors":{"use":false,"errorNotWrapped":"warn"}}}}`)
	bp := cfg.Linter.Rules.BestPractices

	switch {
	case !*cfg.Performance.Caching, cfg.GetMaxIssues() != 5:
		t.Error("a key next to one left out was not read")
	case bp.NoMagicNumbers.On(), !bp.UseSliceCapacity.On():
		t.Error("off must turn off one rule of the preset")
	case bp.NoDeferInLoop.Severity != "error", len(*bp.NoDeferInLoop.Exclude) != 1:
		t.Errorf("a rule without a severity takes the one of the preset: %+v", bp.NoDeferInLoop)
	case bp.UseSliceCapacity.Severity != "warn", bp.UseSliceCapacity.Fix != "none":
		t.Errorf("a rule that only sets its fix takes the severity of the preset: %+v", bp.UseSliceCapacity)
	case bp.MaxParams.Severity != "warn", *bp.MaxParams.Max != 9, bp.NoBareReturns.Severity != "info":
		t.Error("the preset replaced settings of the config")
	case !cfg.Linter.Rules.Style.Use, cfg.Linter.Rules.Errors.Use:
		t.Error("a group is on unless use is false")
	}

	if cfg := read(`{"linter":{"issues":{"use":false}}}`); cfg.GetMaxIssues() != 0 {
		t.Error("issues.use false must lift the limit")
	}

	if cfg := read(`{"linter":{"rules":{"bestPractices":{"use":false}}}}`); cfg.Linter.Rules.BestPractices.Use {
		t.Error("the preset turned on a group that the config turns off")
	}
}

// Every rule field has the name of a rule, and every rule has a field.
func TestSchemaNamesEveryRule(t *testing.T) {
	t.Parallel()

	named := map[string]bool{}

	for _, s := range settings(reflect.TypeFor[rules.LinterOptions](), "", true) {
		if s.rule != "" {
			named[s.rule] = true
		}
	}

	notRules := []string{"unused-suppression", "invalid-suppression", "parse-error"}

	for id := range rules.RuleIDLimit() {
		name := rules.GetRuleName(uint16(id))
		if name != "" && !named[name] && !slices.Contains(notRules, name) {
			t.Errorf("no config key has the rule tag %q", name)
		}

		delete(named, name)
	}

	for name := range named {
		t.Errorf("a config key has the rule tag %q, which is no rule", name)
	}
}

func TestEveryRuleTakesAFixSetting(t *testing.T) {
	t.Parallel()

	for _, s := range settings(reflect.TypeFor[rules.LinterOptions](), "", true) {
		if s.rule == "" {
			continue
		}

		for _, fix := range []string{"none", "safe", "unsafe"} {
			src := `{"severity":"off","fix":"` + fix + `"}`
			for _, key := range slices.Backward(strings.Split(s.parent+"."+s.key, ".")) {
				src = `{"` + key + `":` + src + `}`
			}

			if problems := decode("a", []byte(src), Default()); len(problems) != 0 {
				t.Errorf("%s: %v", src, problems)
			}
		}
	}
}

// Reading must end and never panic, whatever the file holds.
func FuzzDecode(f *testing.F) {
	for _, src := range []string{
		`{"linter":{"rules":{"bestPractices":{"noMagicNumbers":"warn","maxParams":{"max":1,"exclude":["a"]}}}}}`,
		`{"a":[[{}],"\"",1e5],"go":{"exclude":[1,null,{}]}} // x`, `[]`, `"`, `1`, `{"":{"":""}}`,
	} {
		f.Add([]byte(src))
	}

	f.Fuzz(func(t *testing.T, src []byte) {
		for _, p := range decode("a", slices.Clone(src), Default()) {
			if p.Line < 1 || p.Column < 1 || p.Message == "" {
				t.Fatalf("%q: bad problem %+v", src, p)
			}
		}
	})
}

func BenchmarkRead(b *testing.B) {
	path := filepath.Join(b.TempDir(), "serenity.json")
	if err := os.WriteFile(path, []byte(Strict.file()), 0o600); err != nil {
		b.Fatal(err)
	}

	for b.Loop() {
		if _, err := Read(path); err != nil {
			b.Fatal(err)
		}
	}
}
