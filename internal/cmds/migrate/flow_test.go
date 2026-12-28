package migrate

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestReviveRules_Flow(t *testing.T) {
	const (
		jump       = "its allow-jump counts statements and max counts lines"
		confidence = "Revive only shows it with a confidence of 0.3 or less"
		noDefault  = "a switch with a single case, or whose cases all leave, needs no default here"
		last       = "the last of several checks in a row is fine here"
	)

	for _, tt := range []struct {
		rule string
		want string // the rules here, or "" when nothing is left of it
		note string
	}{
		{`[rule.early-return]`, `{"use-early-return":"warn"}`, ""},
		{"[rule.early-return]\narguments = [\"preserve-scope\"]", `{"use-early-return":{"severity":"warn","keepScope":true}}`, ""},
		{"[rule.early-return]\narguments = [\"allowJump\", \"preserveScope\"]", `{"use-early-return":{"severity":"warn","max":2,"keepScope":true}}`, jump},
		{"[rule.superfluous-else]\narguments = [\"allow-jump\"]", `{"no-superfluous-else":"warn"}`, ""},
		{`[rule.if-return]`, `{"no-redundant-if-return":"warn"}`, last},
		{`[rule.unnecessary-if]`, `{"no-redundant-bool-if":"warn"}`, ""},
		{`[rule.unnecessary-stmt]`, `{"no-single-case-switch":"warn","no-useless-break":"warn","no-useless-return":"warn"}`, ""},
		{`[rule.useless-break]`, `{"no-useless-break":"warn"}`, ""},
		{`[rule.useless-fallthrough]`, `{"no-useless-fallthrough":"warn"}`, ""},
		{`[rule.optimize-operands-order]`, `{"use-cheap-operand-first":"warn"}`, confidence},
		{"confidence = 0.3\n[rule.optimize-operands-order]", `{"use-cheap-operand-first":"warn"}`, ""},
		{`[rule.enforce-switch-style]`, `{"use-default-last":"warn","use-switch-default":"warn"}`, noDefault},
		{"[rule.enforce-switch-style]\narguments = [\"allow-no-default\"]", `{"use-default-last":"warn"}`, ""},
		{"[rule.enforce-switch-style]\narguments = [\"allowDefaultNotLast\"]", `{"use-switch-default":"warn"}`, noDefault},
		{"[rule.enforce-switch-style]\narguments = [\"allowDefaultNotLast\", \"allowNoDefault\"]", "", ""},
	} {
		content := tt.rule + "\n"
		if tt.want == "" {
			content += "[rule.dot-imports]\n" // a config must have some rule
		}

		r := migrated(t, content, Options{Path: "revive.toml"})
		if tt.want == "" {
			delete(r.Config.Linter.Rules, "no-dot-imports")
		}

		if got := inline(t, r.Config.Linter.Rules); got != tt.want && (tt.want != "" || got != "{}") {
			t.Errorf("%s: got %s", tt.rule, got)
		}

		if (len(r.Unmatched) > 0) != (tt.want == "") {
			t.Errorf("%s: unmatched: %v", tt.rule, r.Unmatched)
		}

		// Each of them has a note about the exit code.
		r.Differences = slices.DeleteFunc(r.Differences, func(n note) bool { return n.About == "exit code" })
		if got := inline(t, r.Differences); !strings.Contains(got, tt.note) || tt.note == "" && len(r.Differences) > 0 {
			t.Errorf("%s: got the differences %s", tt.rule, got)
		}
	}
}

// The checks of gocritic that are neither new nor a matter of taste are on without being named.
func TestGolangciRules_Flow(t *testing.T) {
	const (
		one   = `"no-single-case-switch":"error"`
		last  = `"use-default-last":"error"`
		early = `"use-early-return":{"severity":"error","max":4}`
	)

	flow := []string{
		"no-redundant-bool-if", "no-single-case-switch", "no-useless-break", "no-useless-return", "use-default-last",
		"use-early-return",
	}

	for _, tt := range []struct {
		linter, settings string
		similar          bool
		want             string
	}{
		{"gocritic", ``, false, one},
		{"gocritic", ``, true, one + "," + last},
		{"gocritic", `{ enabled-tags: [performance] }`, false, one},
		{"gocritic", `{ disabled-checks: [singleCaseSwitch] }`, true, last},
		{"gocritic", `{ disabled-tags: [diagnostic] }`, false, one},
		{"gocritic", `{ disable-all: true, enabled-checks: [singleCaseSwitch] }`, true, one},
		{"gocritic", `{ disable-all: true, enabled-tags: [style], disabled-tags: [opinionated] }`, true, one + "," + last},
		{"gocritic", `{ disable-all: true, enabled-checks: [nestingReduce] }`, true, early},
		{
			"gocritic", `{ disable-all: true, enabled-checks: [nestingReduce], settings: { nestingReduce: { bodyWidth: 3 } } }`, true,
			`"use-early-return":{"severity":"error","max":2}`,
		},
		{"staticcheck", `{ checks: [S1008] }`, false, `"no-redundant-bool-if":"error"`},
		{"staticcheck", `{ checks: [S1023] }`, false, `"no-useless-break":"error","no-useless-return":"error"`},
		{"staticcheck", `{ checks: ["SA4*"] }`, false, `"no-useless-break":"error"`},
	} {
		content := "version: \"2\"\nlinters:\n  default: none\n  enable: [" + tt.linter + ", nakedret]\n  settings: { " +
			tt.linter + ": " + tt.settings + " }\n"
		r := migrated(t, content, Options{Path: ".golangci.yml", Similar: tt.similar})

		// The other checks of these linters have tests of their own.
		maps.DeleteFunc(r.Config.Linter.Rules, func(rule string, _ json.RawMessage) bool {
			return !slices.Contains(flow, rule)
		})

		if got := inline(t, r.Config.Linter.Rules); got != "{"+tt.want+"}" {
			t.Errorf("%s %s: got %s", tt.linter, tt.settings, got)
		}
	}

	r := migrated(t, "linters: { disable-all: true, enable: [gosimple] }\n", Options{Path: ".golangci.yml"})
	for _, rule := range []string{"no-redundant-bool-if", "no-useless-break", "no-useless-return"} {
		if inline(t, r.Config.Linter.Rules[rule]) != `"error"` {
			t.Errorf("version 1 with gosimple does not turn on %s", rule)
		}
	}
}
