package config

import (
	"bytes"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func read(t *testing.T, src string) *rules.Config {
	t.Helper()

	path := filepath.Join(t.TempDir(), "serenity.json")
	writeConfig(t, path, src)

	cfg, err := Read(path)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}

	cfg.Root = ""

	return cfg
}

func TestPresets(t *testing.T) {
	t.Parallel()

	severities := func(cfg *rules.Config) string {
		var all []string
		for name, set := range cfg.Linter.Rules {
			if cfg.Linter.Rules.On(name) {
				all = append(all, name+"="+set.Severity)
			}
		}

		slices.Sort(all)

		return strings.Join(all, " ")
	}

	recommended := "max-params=warn no-atomic-assign=error no-bare-returns=error no-captured-results=error " +
		"no-defer-in-loop=error no-dot-imports=error no-empty-structs=warn no-identical-conditions=error " +
		"no-identical-operands=error no-recover-outside-defer=error no-return-in-defer=error no-sync-by-value=error " +
		"no-unconditional-recursion=error no-value-receiver-changes=error use-const=warn use-context-first=warn " +
		"use-slice-capacity=warn"

	if got := severities(Default()); got != recommended {
		t.Errorf("without a config the rules are\n%s\nwant\n%s", got, recommended)
	}

	if got := severities(read(t, `{"linter":{"preset":"recommended"}}`)); got != recommended {
		t.Errorf("recommended has\n%s\nwant\n%s", got, recommended)
	}

	if got := severities(read(t, `{"linter":{"preset":"none"}}`)); got != "" {
		t.Errorf("none has %s", got)
	}

	strict := read(t, `{"linter":{"preset":"strict"}}`).Linter.Rules
	for _, name := range rules.LintRules() {
		if on := rules.RuleNamed(name).In("strict"); strict.On(name) != on || on && strict[name].Severity != "error" {
			t.Errorf("strict has %s as %+v", name, strict[name])
		}
	}

	if got := *strict["max-params"].Max; got != 4 {
		t.Errorf("strict allows %d parameters", got)
	}
}

func TestReadKeepsDefaults(t *testing.T) {
	t.Parallel()

	want := Default()

	for _, src := range []string{
		`{}`, `{"linter":{}}`, `{"issues":{},"files":{},"cache":{}}`, `{"$schema":""}`, `{"linter":{"rules":{},"overrides":[]}}`,
		// A block that is off changes nothing.
		`{"files":{"use":false,"exclude":["a"],"maxSize":3,"generated":"lint"}}`, `{"issues":{"use":false,"max":3,"failOn":"info"}}`,
	} {
		got := read(t, src)
		if len(got.Linter.Overrides) == 0 {
			got.Linter.Overrides = nil
		}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s is not the default config: %+v", src, got)
		}
	}

	if cfg := read(t, `{"issues":{"max":0}}`); cfg.Issues.Max != 0 || cfg.Issues.FailOn != "warn" {
		t.Errorf("a key next to one left out was not read: %+v", cfg.Issues)
	}

	if cfg := read(t, `{"linter":{"use":false},"cache":{"use":false}}`); !bool(cfg.Linter.Off) || !bool(cfg.Cache.Off) {
		t.Errorf("use false must turn off the linter and the cache: %+v", cfg)
	}
}

// The pages of GitHub show every issue, unless the project has a limit. The schema stays the same.
func TestDefaultsOnGitHub(t *testing.T) {
	schema := Schema()

	for _, tt := range []struct {
		actions, agent, src string
		want                uint16
	}{
		{"", "", `{}`, 20},
		{"true", "", `{}`, 0},
		{"true", "", `{"issues":{"failOn":"error"}}`, 0},
		{"true", "", `{"issues":{"use":false,"max":3}}`, 0},
		{"true", "", `{"issues":{"max":3}}`, 3},
		{"true", "claude-code", `{}`, 20},
	} {
		t.Setenv("GITHUB_ACTIONS", tt.actions)
		t.Setenv("AI_AGENT", tt.agent)

		if got := read(t, tt.src).Issues.Max; got != tt.want {
			t.Errorf("%+v: the limit is %d", tt, got)
		}

		if !bytes.Equal(Schema(), schema) {
			t.Errorf("%+v changes the schema", tt)
		}
	}
}

// What a config says of a rule goes on top of the preset, one key at a time.
func TestRulesOnTopOfThePreset(t *testing.T) {
	t.Parallel()

	got := read(t, `{"linter":{"rules":{
		"use-const": "off", "no-dot-imports": { "use": false }, "no-empty-structs": { "severity": "off", "fix": "none" },
		"max-params": 9, "max-func-lines": 60, "max-line-length": { "severity": "info" },
		"no-defer-in-loop": {}, "no-bare-returns": "info", "use-slice-capacity": { "fix": "none" },
		"use-exported-name-pattern": "warn", "no-restricted-imports": { "severity": "error", "packages": ["log"] }
	}}}`).Linter.Rules

	for name, want := range map[string]rules.RuleConfig{
		"use-const":                 {Off: true, Severity: "warn"},
		"no-dot-imports":            {Off: true, Severity: "error"},
		"no-empty-structs":          {Off: true, Severity: "warn", Fix: "none"},
		"max-params":                {Severity: "warn", Max: new(uint16(9))},
		"max-func-lines":            {Severity: "warn", Max: new(uint16(60))},
		"max-line-length":           {Severity: "info", Max: new(uint16(80)), TabWidth: new(uint16(1))},
		"no-defer-in-loop":          {Severity: "error"},
		"no-bare-returns":           {Severity: "info"},
		"use-slice-capacity":        {Severity: "warn", Fix: "none"},
		"use-exported-name-pattern": {Severity: "warn", Pattern: "^[A-Z][A-Za-z0-9]*$"},
		"no-restricted-imports":     {Severity: "error", Packages: rules.Imports{"log": ""}},
		"use-context-first":         {Severity: "warn"},
	} {
		if !reflect.DeepEqual(*got[name], want) {
			t.Errorf("%s: got %+v, want %+v", name, *got[name], want)
		}
	}
}
