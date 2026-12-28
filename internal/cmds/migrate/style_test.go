package migrate

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// What the options of the rules about style become.
func TestStyleRulesOfRevive(t *testing.T) {
	for _, tt := range []struct {
		name, args string
		want       string // the rules and their settings
		note       string
	}{
		{"unused-receiver", ``, `{"no-unused-receivers":"warn"}`, ""},
		{"unused-receiver", `[{ allowRegex = "^_" }]`, `{"no-unused-receivers":{"severity":"warn","allow":["^_"]}}`, ""},
		{"flag-parameter", ``, `{"no-flag-params":"warn"}`, "here only one that chooses between two bodies"},
		{"modifies-parameter", ``, `{"no-param-reassign":"warn"}`, "here only one that drops what the caller passed"},
		{"nested-structs", ``, `{"no-nested-structs":"warn"}`, "only the fields of a declared type count here"},
		{"multiline-if-init", ``, `{"no-multiline-if-init":"warn"}`, ""},
		{"empty-lines", ``, `{"no-padded-blocks":"warn"}`, ""},
		{"duplicated-imports", ``, `{"no-duplicate-imports":"warn"}`, ""},
		{"banned-characters", `["Ω", "__"]`, `{"no-restricted-characters":{"severity":"warn","characters":["Ω","__"]}}`, ""},
		{"enforce-map-style", `["make"]`, `{"use-map-style":{"severity":"warn","style":"make"}}`, ""},
		{"enforce-map-style", `["literal"]`, `{"use-map-style":{"severity":"warn","style":"literal"}}`, ""},
		{"enforce-slice-style", `["nil"]`, `{"use-slice-style":{"severity":"warn","style":"nil"}}`, ""},
		{
			"enforce-repeated-arg-type-style", `["short"]`,
			`{"use-param-type-style":{"severity":"warn","style":"short"},"use-result-type-style":{"severity":"warn","style":"short"}}`, "",
		},
		{
			"enforce-repeated-arg-type-style", `[{ funcArgStyle = "full", func-ret-val-style = "short" }]`,
			`{"use-param-type-style":{"severity":"warn","style":"full"},"use-result-type-style":{"severity":"warn","style":"short"}}`, "",
		},
		{
			"enforce-repeated-arg-type-style", `[{ func-arg-style = "any", funcRetValStyle = "full" }]`,
			`{"use-result-type-style":{"severity":"warn","style":"full"}}`, "",
		},
		{
			"enforce-repeated-arg-type-style", `[{ funcArgStyle = "short" }]`,
			`{"use-param-type-style":{"severity":"warn","style":"short"}}`, "",
		},
		{
			"string-format", `[["core.WriteError[1].Message, panic", "/^([^A-Z]|$)/", "start with a small letter"], ["fmt.Errorf[0]", "!/%w.*/x$/"]]`,
			`{"use-string-patterns":{"severity":"warn","patterns":[` +
				`{"in":"core.WriteError[1].Message, panic","pattern":"^([^A-Z]|$)","message":"start with a small letter"},` +
				`{"in":"fmt.Errorf[0]","not":"%w.*/x$"}]}}`, "",
		},
		{
			"string-format", `[["panic", '!/\\n$/']]`,
			`{"use-string-patterns":{"severity":"warn","patterns":[{"in":"panic","not":"\\\\n$"}]}}`,
			`there \\n$ gets a text as the code has it, such as \n for a line end, and here the text itself`,
		},
	} {
		t.Run(tt.name+" "+tt.args, func(t *testing.T) {
			content := "[rule." + tt.name + "]\n"
			if tt.args != "" {
				content += "arguments = " + tt.args + "\n"
			}

			r := migrated(t, content, Options{Path: "revive.toml"})

			if got := inline(t, r.Config.Linter.Rules); got != tt.want {
				t.Errorf("got %s", got)
			}

			if len(r.Unmatched) > 0 {
				t.Errorf("unmatched: %v", r.Unmatched)
			}

			var notes []string
			for _, note := range r.Differences {
				if note.About != "exit code" {
					notes = append(notes, note.Text)
				}
			}

			if tt.note == "" && notes != nil || !strings.Contains(strings.Join(notes, "\n"), tt.note) {
				t.Errorf("got the differences %q", notes)
			}
		})
	}
}

// Some rules of Revive do nothing until a config has arguments for them, so nothing here has to take their
// place.
func TestRulesOfReviveWithoutArguments(t *testing.T) {
	idle := []string{
		"banned-characters", "enforce-map-style", "enforce-slice-style", "enforce-repeated-arg-type-style", "imports-blocklist",
		"string-format",
	}

	for _, content := range []string{
		"enableAllRules = true\n", "[rule.get-return]\n[rule." + strings.Join(idle, "]\n[rule.") + "]\n",
	} {
		r := migrated(t, content, Options{Path: "revive.toml"})

		for _, name := range idle {
			from := "revive " + name
			if slices.Contains(r.Unmatched, from) || slices.ContainsFunc(r.Rules, func(m match) bool { return m.From == from }) {
				t.Errorf("%q: %s is in the report, with the rules %v", content, from, r.Rules)
			}
		}
	}
}

func TestStyleLintersOfGolangci(t *testing.T) {
	for _, tt := range []struct{ linters, want, note string }{
		{`enable: [whitespace]`, `{"no-padded-blocks":"error"}`, ""},
		{
			"enable: [whitespace]\n  settings: { whitespace: { multi-func: true } }", `{"no-padded-blocks":"error"}`,
			"it asks for an empty line after a header of several lines, which is at most allowed here",
		},
		{
			"enable: [gocritic]\n  settings: { gocritic: { disable-all: true, enabled-checks: [dupImport, paramTypeCombine] } }",
			`{"no-duplicate-imports":"error","use-param-type-style":{"severity":"error","style":"short"},` +
				`"use-result-type-style":{"severity":"error","style":"short"}}`, "",
		},
		{
			"enable: [staticcheck]\n  settings: { staticcheck: { checks: [ST1019, SA4009] } }",
			`{"no-duplicate-imports":"error","no-param-reassign":"error"}`, "",
		},
	} {
		r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  "+tt.linters+"\n", Options{Path: ".golangci.yml"})

		if got := inline(t, r.Config.Linter.Rules); got != tt.want {
			t.Errorf("%s: got %s", tt.linters, got)
		}

		if got := inline(t, r.Differences); (got != "[]") != (tt.note != "") || !strings.Contains(got, tt.note) {
			t.Errorf("%s: got the differences %s", tt.linters, got)
		}
	}
}

// Two linters can ask one rule for different characters or texts: it looks for all of them.
func TestStrictestOfTwoLists(t *testing.T) {
	t.Parallel()

	short, noDot := rules.TextPattern{In: "panic", Pattern: "^.{9}$"}, rules.TextPattern{In: "panic", Not: `\.$`}
	a := rules.RuleConfig{Characters: []string{"ß", "é"}, Patterns: []rules.TextPattern{short}}
	b := rules.RuleConfig{Characters: []string{"é", "__"}, Patterns: []rules.TextPattern{noDot, short}}

	want := rules.RuleConfig{Characters: []string{"__", "ß", "é"}, Patterns: []rules.TextPattern{short, noDot}}
	if got := strictest(a, b); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	if about := (&item{set: want}).about(); !slices.Equal(about, []string{"2 patterns", "characters __, ß, é"}) {
		t.Errorf("the report says %q", about)
	}
}
