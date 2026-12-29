package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// problemsOf returns what is wrong with the text of a config.
func problemsOf(src string) []exception.Problem {
	_, err := Parse("a.json", []byte(src))
	problems := exception.Problems(err)
	return problems
}

func TestReadReportsProblems(t *testing.T) {
	t.Parallel()

	inRules := func(content string) string { return `{"linter":{"rules":{` + content + `}}}` }
	override := func(content string) string { return `{"linter":{"overrides":[{` + content + `}]}}` }

	for name, tt := range map[string]struct {
		src        string
		want       string // in the message
		suggestion string
	}{
		"typo in a rule":     {inRules(`"max-func-line":"warn"`), `unknown rule "max-func-line"; did you mean "max-func-lines"?`, "max-func-lines"},
		"rule in camel case": {inRules(`"noMagicNumbers":"warn"`), `did you mean "no-magic-numbers"?`, "no-magic-numbers"},
		"no such rule":       {inRules(`"gosec":{"a":[1,{"b":"}"}]}`), `unknown rule "gosec"; the rules are in https://`, ""},
		"not a config rule":  {inRules(`"parse-error":"off"`), `unknown rule "parse-error"; the rules are in`, ""},
		"key among rules":    {inRules(`"preset":"strict"`), `"preset" goes in linter`, "linter.preset"},
		"rule in linter":     {`{"linter":{"max-params":4}}`, `"max-params" goes in linter.rules`, "linter.rules.max-params"},
		"typo at the top":    {`{"max-param":4}`, `unknown key "max-param"; did you mean "max-params", in linter.rules?`, "linter.rules.max-params"},
		"rule in override":   {override(`"files":["a"],"use-const":"off"`), `"use-const" goes in linter.overrides[0].rules`, "linter.overrides[0].rules.use-const"},
		"too high":           {`{"failOn":"warn"}`, `"failOn" goes in issues`, "issues.failOn"},
		"too low":            {`{"linter":{"cache":{}}}`, `"cache" goes in the top level`, "cache"},
		"typo in a key":      {`{"linter":{"presets":"none"}}`, `unknown key "presets"; did you mean "preset"?`, "preset"},
		"option":             {inRules(`"use-const":{"max":3}`), `unknown key "max"; the keys here are "use", "severity", "fix"`, ""},
		"another option":     {inRules(`"max-params":{"pattern":"a"}`), `unknown key "pattern"; the keys here are "use", "severity", "max", "fix"`, ""},
		"typo in an option":  {inRules(`"no-magic-numbers":{"sevrity":"warn"}`), `did you mean "severity"?`, "severity"},
		"exclude of a rule":  {inRules(`"no-magic-numbers":{"exclude":["a"]}`), `unknown key "exclude"; to change a rule for some files, use linter.overrides`, ""},
		"nothing close":      {`{"plugins":[1,{"a":"}"}]}`, `unknown key "plugins"; the keys here are "$schema", "extends", "linter", "files", "issues", "git", "cache"`, ""},
		"in many objects":    {`{"use":false}`, `unknown key "use"; the keys here are`, ""},
		"field without key":  {`{"-":true}`, `unknown key "-"`, ""},
		"use":                {`{"cache":{"use":true}}`, `cache.use can only be false: what the config has is on, so delete this key`, ""},
		"use of a rule":      {inRules(`"use-const":{"use":true}`), `linter.rules.use-const.use can only be false`, ""},
		"use as a string":    {`{"linter":{"use":"no"}}`, `linter.use must be false, not "no"`, ""},
		"preset":             {`{"linter":{"preset":"recomended"}}`, `unknown value "recomended" for linter.preset; did you mean "recommended"?`, "recommended"},
		"severity":           {inRules(`"use-const":{"severity":"warning"}`), `unknown value "warning" for linter.rules.use-const.severity; did you mean "warn"?`, "warn"},
		"short severity":     {inRules(`"use-const":"WARN"`), `did you mean "warn"?`, "warn"},
		"other severity":     {inRules(`"use-const":"loud"`), `use "error", "warn", "info" or "off"`, ""},
		"fix":                {inRules(`"use-inc-dec":{"fix":"off"}`), `unknown value "off" for linter.rules.use-inc-dec.fix; use "none", "safe" or "unsafe"`, ""},
		"failOn":             {`{"issues":{"failOn":"warning"}}`, `for issues.failOn; did you mean "warn"?`, "warn"},
		"generated":          {`{"files":{"generated":"ignore"}}`, `for files.generated; use "skip" or "lint"`, ""},
		"rule as true":       {inRules(`"use-const":true`), `must be "error", "warn", "info", "off" or an object, not true`, "warn"},
		"rule as false":      {inRules(`"use-const":false`), `not false`, "off"},
		"rule without limit": {inRules(`"use-const":3`), `must be "error", "warn", "info", "off" or an object, not 3`, ""},
		"rule with limit":    {inRules(`"max-params":[4]`), `must be "error", "warn", "info", "off", a whole number from 1 to 65535 or an object, not a list`, ""},
		"limit":              {inRules(`"max-params":0`), `linter.rules.max-params must be a whole number from 1 to 65535, not 0`, ""},
		"limit in an object": {inRules(`"max-params":{"max":0}`), `linter.rules.max-params.max must be a whole number from 1 to 65535, not 0`, ""},
		"negative":           {inRules(`"max-params":-1`), `must be a whole number from 1 to 65535, not -1`, ""},
		"too large":          {`{"issues":{"max":65536}}`, `issues.max must be a whole number from 0 to 65535, not 65536`, ""},
		"far too large":      {`{"files":{"maxSize":9223372036854775808}}`, `files.maxSize must be a whole number, at least 0, not 9223372036854775808`, ""},
		"fraction":           {`{"files":{"maxSize":1.5}}`, `files.maxSize must be a whole number, at least 0, not 1.5`, ""},
		"list":               {`{"files":{"exclude":"gen"}}`, `files.exclude must be a list of strings, not "gen"`, ""},
		"list item":          {`{"files":{"exclude":["gen",7]}}`, `files.exclude[1] must be a string, not 7`, ""},
		"glob":               {`{"files":{"exclude":["../gen"]}}`, `files.exclude[0]: glob "../gen" can match no file`, ""},
		"glob with braces":   {`{"files":{"exclude":["{x,y}.go"]}}`, `files.exclude[0]: glob "{x,y}.go" can match no file: write "x.go", "y.go" instead`, ""},
		"negated glob":       {override(`"files":["!x.go"],"rules":{"use-const":"off"}`), `linter.overrides[0].files[0]: glob "!x.go" can match no file: ! does not bring files back`, ""},
		"malformed glob":     {override(`"files":["gen/[a-"],"rules":{"use-const":"off"}`), `linter.overrides[0].files[0]: glob "gen/[a-" is malformed`, ""},
		"regexp":             {inRules(`"use-exported-name-pattern":{"pattern":"^[A"}`), `pattern is not a valid regular expression`, ""},
		"empty pattern":      {inRules(`"use-exported-name-pattern":{"pattern":""}`), `pattern is empty, which every name matches`, ""},
		"missing option":     {inRules(`"use-const":"warn","no-restricted-imports":"warn"`), `linter.rules.no-restricted-imports does nothing without "packages"`, ""},
		"no packages":        {inRules(`"no-restricted-imports":{"packages":[]}`), `does nothing without "packages"`, ""},
		"empty packages":     {inRules(`"no-restricted-imports":{"packages":{}}`), `does nothing without "packages"`, ""},
		"no minimum":         {inRules(`"min-comment-density":"warn","no-restricted-imports":{"packages":["log"]}`), `linter.rules.min-comment-density does nothing without "min"`, ""},
		"minimum":            {inRules(`"min-comment-density":{"min":0}`), `min must be a whole number from 1 to 65535, not 0`, ""},
		"skip":               {inRules(`"max-file-lines":{"skip":["comment"]}`), `unknown value "comment" for linter.rules.max-file-lines.skip[0]; did you mean "comments"?`, "comments"},
		"allowed string":     {inRules(`"no-repeated-strings":{"allow":[1]}`), `allow[0] must be a string, not 1`, ""},
		"allowed in":         {inRules(`"no-repeated-strings":{"allowIn":["*Error"]}`), `allowIn[0] is not a valid regular expression`, ""},
		"no header":          {inRules(`"use-file-header":"warn"`), `linter.rules.use-file-header does nothing without "pattern"`, ""},
		"packages":           {inRules(`"no-restricted-imports":{"packages":"log"}`), `packages must be a list of strings or an object with a message for each, not "log"`, ""},
		"package":            {inRules(`"no-restricted-imports":{"packages":["log",1]}`), `packages[1] must be a string, not 1`, ""},
		"message":            {inRules(`"no-restricted-imports":{"packages":{"log":1}}`), `packages.log must be a string, not 1`, ""},
		"duplicate package":  {inRules(`"no-restricted-imports":{"packages":{"log":"a","log":"b"}}`), `duplicate key "log"`, ""},
		"glob of packages":   {inRules(`"no-restricted-imports":{"packages":["log/*"]}`), `packages[0]: "log/*" is not an import path: write log for one package, and log/... for`, ""},
		"key of packages":    {inRules(`"no-restricted-imports":{"packages":{"log/...":"","a/b...":""}}`), `packages.a/b...: "a/b..." is not an import path`, ""},
		"allowed package":    {inRules(`"no-dot-imports":{"allow":["$gostd"]}`), `allow[0]: "$gostd" is not an import path`, ""},
		"tab":                {inRules(`"max-line-length":{"tabWidth":0}`), `tabWidth must be a whole number from 1 to 65535, not 0`, ""},
		"denied":             {inRules(`"use-import-alias-pattern":{"deny":["^v1$","(v"]}`), `deny[1] is not a valid regular expression`, ""},
		"missing style":      {inRules(`"use-map-style":"warn"`), `linter.rules.use-map-style does nothing without "style"`, ""},
		"style":              {inRules(`"use-map-style":{"style":"nil"}`), `unknown value "nil" for linter.rules.use-map-style.style; use "make" or "literal"`, ""},
		"typo in a style":    {inRules(`"use-map-style":{"style":"litteral"}`), `did you mean "literal"?`, "literal"},
		"characters":         {inRules(`"no-restricted-characters":{"characters":"é"}`), `characters must be a list of strings, not "é"`, ""},
		"no characters":      {inRules(`"no-restricted-characters":{"characters":[]}`), `does nothing without "characters"`, ""},
		"empty character":    {inRules(`"no-restricted-characters":{"characters":["é",""]}`), `characters[1] is empty, which every name has`, ""},
		"patterns":           {inRules(`"use-string-patterns":{"patterns":{"in":"panic"}}`), `patterns must be a list of objects, not an object`, ""},
		"no patterns":        {inRules(`"use-string-patterns":{"patterns":[]}`), `does nothing without "patterns"`, ""},
		"pattern as a text":  {inRules(`"use-string-patterns":{"patterns":["panic"]}`), `patterns[0] must be an object, not "panic"`, ""},
		"pattern of nothing": {inRules(`"use-string-patterns":{"patterns":[{"not":"a"}]}`), `patterns[0] does nothing without "in"`, ""},
		"idle pattern":       {inRules(`"use-string-patterns":{"patterns":[{"in":"panic","message":"a"}]}`), `patterns[0] does nothing without "pattern" or "not"`, ""},
		"key of a pattern":   {inRules(`"use-string-patterns":{"patterns":[{"in":"panic","patern":"a"}]}`), `unknown key "patern"; did you mean "pattern"?`, "pattern"},
		"regexp in a list":   {inRules(`"use-string-patterns":{"patterns":[{"in":"panic","not":"("}]}`), `patterns[0].not is not a valid regular expression`, ""},
		"function":           {inRules(`"use-string-patterns":{"patterns":[{"in":"panic, fmt.Errorf[x]","not":"a"}]}`), `patterns[0].in: "fmt.Errorf[x]" is not a function: write fmt.Errorf, `, ""},
		"no function":        {inRules(`"use-string-patterns":{"patterns":[{"in":"panic,","not":"a"}]}`), `patterns[0].in: "" is not a function`, ""},
		"allow":              {inRules(`"no-magic-numbers":{"allow":10}`), `allow must be a list of numbers, not 10`, ""},
		"allowed":            {inRules(`"no-magic-numbers":{"allow":[10,"0x20"]}`), `allow[1] must be a number, at least 0, not "0x20"`, ""},
		"negative allowed":   {inRules(`"no-magic-numbers":{"allow":[-1]}`), `allow[0] must be a number, at least 0, not -1`, ""},
		"overrides":          {`{"linter":{"overrides":{}}}`, `linter.overrides must be a list of objects, not an object`, ""},
		"override":           {`{"linter":{"overrides":["a"]}}`, `linter.overrides[0] must be an object, not "a"`, ""},
		"override of all":    {override(`"rules":{"use-const":"off"}`), `linter.overrides[0] does nothing without "files"`, ""},
		"override of none":   {override(`"files":[],"rules":{"use-const":"off"}`), `linter.overrides[0] does nothing without "files"`, ""},
		"idle override":      {override(`"files":["a"]`), `linter.overrides[0] does nothing without "rules"`, ""},
		"null":               {`{"linter":null}`, `linter must be an object, not null`, ""},
		"root":               {`[1]`, `the config must be an object, not a list`, ""},
		"duplicate":          {`{"linter":{"preset":"none","preset":"strict"}}`, `duplicate key "preset"; keep one of them`, ""},
		"duplicate rule":     {inRules(`"use-const":"off","use-const":"warn"`), `duplicate key "use-const"`, ""},
		"escaped":            {`{"\u0066iles":{"generated":"\u0069gnore"}}`, `unknown value "ignore" for files.generated`, ""},
		"long value":         {`{"linter":{"use":"` + strings.Repeat("a", 60) + `"}}`, `must be false, not a string`, ""},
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
		"preset": "lax",
		"rules": { "no-magic-number": { "a": [1, "}"] }, "no-restricted-imports": "warn", "max-params": { "max": -1, }, },
		"overrides": [ {}, { "files": [ "a", 1, ], "rules": { "use-const": "of" }, }, ],
	},
	"fils": {}, "files": { "generated": 1 }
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
		{4, 13, "linter.preset"},
		{5, 14, "linter.rules.no-magic-number"},
		{5, 52, "linter.rules.no-restricted-imports"},
		{5, 108, "linter.rules.max-params.max"},
		{6, 18, "linter.overrides[0]"},
		{6, 18, "linter.overrides[0]"},
		{6, 40, "linter.overrides[1].files[1]"},
		{6, 70, "linter.overrides[1].rules.use-const"},
		{8, 2, "fils"},
		{8, 38, "files.generated"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	if !strings.HasPrefix(err.Error(), "10 problems in the config file\n  ") || exception.Hint(err) == "" {
		t.Errorf("got %q, hint %q", err, exception.Hint(err))
	}
}

// chosen returns the setting of an override that keeps a rule from being idle, or one of another rule for a
// rule that needs none.
func chosen(name string) string {
	needs := rules.RuleNamed(name).Needs()
	if needs == "" {
		return `"use-const":"off"`
	}

	return `"` + name + `":{"` + needs + `":` + rules.RuleNamed(name).Setting(needs).Example + `}`
}

// Every rule takes its name as a key, with a severity or with the settings that all rules have.
func TestEveryRuleHasSettings(t *testing.T) {
	t.Parallel()

	for _, name := range rules.LintRules() {
		for _, value := range []string{
			`"error"`, `"off"`, `{}`, `{"use":false}`,
			`{"severity":"info","fix":"none"}`, `{"severity":"off","fix":"safe"}`, `{"fix":"unsafe"}`,
		} {
			src := `{"linter":{"rules":{"` + name + `":` + value + `},"overrides":[{"files":["a"],"rules":{` + chosen(name) + `}}]}}`

			if problems := problemsOf(src); len(problems) != 0 {
				t.Errorf("%s: %v", src, problems)
			}
		}
	}
}

// A rule that does nothing without a setting takes it from any part of the config, and is a problem only once.
func TestIdleRules(t *testing.T) {
	t.Parallel()

	src := `{"linter":{"rules":{"use-map-style":"warn","use-slice-style":"warn","no-restricted-imports":{},"use-string-patterns":"off"},
		"overrides":[{"files":["a"],"rules":{"use-slice-style":{"style":"nil"},"use-map-style":"error"}}]}}`

	var got []string
	for _, p := range problemsOf(src) {
		got = append(got, p.Key)
	}

	if want := []string{"linter.rules.use-map-style", "linter.rules.no-restricted-imports"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Reading must end and never panic, whatever the file holds.
func FuzzDecode(f *testing.F) {
	for _, src := range []string{
		`{"linter":{"rules":{"no-magic-numbers":"warn","max-params":{"max":1},"max-func-lines":3}}}`,
		`{"linter":{"overrides":[{"files":["a"],"rules":{"use-const":{"use":false}}},{}]}}`,
		`{"a":[[{}],"\"",1e5],"files":{"exclude":[1,null,{}]}} // x`, `[]`, `"`, `1`, `{"":{"":""}}`,
		`{"linter":{"rules":{"use-string-patterns":{"patterns":[{"in":"a.b[0].c, d","not":"a"},{}]},"use-map-style":{"style":"make"}}}}`,
	} {
		f.Add([]byte(src))
	}

	f.Fuzz(func(t *testing.T, src []byte) {
		for _, p := range problemsOf(string(src)) {
			if p.Line < 1 || p.Column < 1 || p.Message == "" {
				t.Fatalf("%q: bad problem %+v", src, p)
			}
		}
	})
}

func BenchmarkRead(b *testing.B) {
	const own = `"rules": { "max-params": 6, "no-dot-imports": "off", "max-func-lines": { "max": 60 }, "no-magic-numbers": { "allow": [0, 1] } }`

	root := project(b, map[string]string{
		"preset.json":      string(New(rules.Strict)),
		"rules.json":       `{ "linter": { "preset": "strict", ` + own + ` }, "files": { "exclude": ["internal/gen", "*.pb.go"] } }`,
		"api/extends.json": `{ "extends": "../rules.json" }`,
		"api/both.json":    `{ "extends": "../rules.json", "linter": { ` + own + ` }, "files": { "exclude": ["/mocks"] } }`,
	})

	for _, name := range []string{"preset", "rules", "api/extends", "api/both"} {
		b.Run(filepath.Base(name), func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := Read(filepath.Join(root, name+".json")); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A run reads the config of each folder that has one, and most of them say little more than what they extend.
func BenchmarkReadNested(b *testing.B) {
	const count = 50

	for name, own := range map[string]string{
		"alone": ``, "own": `, "linter": { "rules": { "max-params": 3 } }, "files": { "exclude": ["/mocks"] }`,
	} {
		b.Run(name, func(b *testing.B) {
			files := map[string]string{"serenity.json": `{ "linter": { "preset": "strict", "rules": { "max-params": 6 } } }`}
			for i := range count {
				files[fmt.Sprintf("services/%d/serenity.json", i)] = `{ "extends": "../../serenity.json"` + own + ` }`
			}

			root := project(b, files)
			b.ReportAllocs()

			for b.Loop() {
				r := NewReader()

				for name := range files {
					if _, err := r.Read(filepath.Join(root, name)); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// A list of packages is an object without messages.
func TestReadOptions(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]string{
		`"no-restricted-imports":{"packages":["b","a/..."]}`:            `{"severity":"warn","packages":["a/...","b"]}`,
		`"no-restricted-imports":{"packages":{"b":"","a":""}}`:          `{"severity":"warn","packages":["a","b"]}`,
		`"no-restricted-imports":{"packages":{"b":"use a","a/...":""}}`: `{"severity":"warn","packages":{"a/...":"","b":"use a"}}`,
		`"no-magic-numbers":{"allow":[1e3,0.5,24]}`:                     `{"severity":"warn","allow":[1000,0.5,24]}`,
		`"no-bare-returns":30`:                                          `{"severity":"error","max":30}`,
		`"max-line-length":100`:                                         `{"severity":"warn","max":100,"tabWidth":1}`,
		`"max-line-length":{"tabWidth":4,"allow":["a"]}`:                `{"severity":"warn","max":80,"tabWidth":4,"allow":["a"]}`,
		`"no-bare-returns":"warn"`:                                      `"warn"`,

		`"use-slice-style":{"style":"nil","fix":"none"}`:                   `{"severity":"warn","style":"nil","fix":"none"}`,
		`"no-restricted-characters":{"characters":["é","__"]}`:             `{"severity":"warn","characters":["é","__"]}`,
		`"use-string-patterns":{"patterns":[{"not":"\\.$","in":"panic"}]}`: `{"severity":"warn","patterns":[{"in":"panic","not":"\\.$"}]}`,
	} {
		path := filepath.Join(t.TempDir(), "serenity.json")
		writeConfig(t, path, `{"linter":{"preset":"none","rules":{`+src+`}}}`)

		cfg, err := Read(path)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}

		for name, rule := range cfg.Linter.Rules {
			if got, _ := json.Marshal(rule); string(got) != want {
				t.Errorf("%s: got %s, want %s", name, got, want)
			}
		}
	}
}

func TestValidateImport(t *testing.T) {
	t.Parallel()

	for path, valid := range map[string]bool{
		"log": true, "log/...": true, "C": true, "github.com/pkg/errors": true, "gopkg.in/yaml.v3/...": true, "../a": true,
		"...": true, "a/.../b": true, ".../a": true, "a/.../b/...": true, "std": true,
		"": false, "/log": false, "/...": false, "log...": false, "...log": false, "a/b.../c": false, "a/.../...": false, "log/": false, "log//...": false,
		"./log": false, "log/*": false, "log/**": false, "!log": false, "$gostd": false, "use log": false,
		"log|os": false, `a\b`: false, "x.y/a+b~c@d-e_f": true,
	} {
		if err := rules.ValidateImport(path); (err == nil) != valid {
			t.Errorf("%q: got %v, want valid: %v", path, err, valid)
		}
	}
}
