// Package explain implements the serenity explain command.
package explain

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON document is renamed or removed.
const schemaVersion = 2

type answer struct {
	Version  int    `json:"version"`
	Serenity string `json:"serenity"`
	Rules    []rule `json:"rules"`

	all bool // it lists every rule
}

type rule struct {
	ID      uint16 `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Summary string `json:"summary"`
	// Presets has what each preset with the rule sets. No preset and no config has those that are
	// always on, which have no Default either.
	Presets map[string]settings `json:"presets"`
	// Default is what the rule has when a config only turns it on.
	Default *settings `json:"default,omitempty"`
	// Settings are those that only some rules have.
	Settings []setting `json:"settings,omitempty"`
	Fixes    []string  `json:"fixes"`
	// Unsafe is why some fixes are unsafe.
	Unsafe   string    `json:"unsafe,omitempty"`
	Examples *examples `json:"examples,omitempty"`
	// SameAs has the rules of other linters that find the same, and SimilarTo those that are only close.
	SameAs    []string `json:"sameAs,omitempty"`
	SimilarTo []string `json:"similarTo,omitempty"`
	Docs      string   `json:"docs"`
}

// settings is a rules.RuleConfig whose JSON is an object, even with only a severity.
type settings rules.RuleConfig

type setting struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
	// Example is a value for one without a default.
	Example json.RawMessage `json:"example,omitempty"`
	// Required is for the one that the rule does nothing without.
	Required bool `json:"required,omitempty"`
}

// examples are code with an issue and code without one.
type examples struct {
	// With has the settings that they are for, when these are not the defaults.
	With  json.RawMessage `json:"with,omitempty"`
	Wrong string          `json:"wrong"`
	Right string          `json:"right"`
}

// Run writes what the rules named do, and how to set and ignore them, or a list of all without any. A
// name can also be that of the same rule in another linter.
func Run(w io.Writer, names []string, format string) error {
	return document.Write(w, format, "", func() (document.Document, error) {
		doc := &answer{Version: schemaVersion, Serenity: version.Version, all: len(names) == 0}

		for _, name := range names {
			same, similar := rules.Replacing(name)
			found := append(same, similar...)

			if len(found) == 0 {
				id, err := check.FindRule(name)
				if err != nil {
					return nil, err
				}

				rule, _ := rules.GetMetadata(id)
				found = append(found, rule)
			}

			for _, rule := range found {
				doc.Rules = append(doc.Rules, newRule(rule))
			}
		}

		if doc.all {
			for _, rule := range rules.AllRules() {
				doc.Rules = append(doc.Rules, newRule(rule))
			}
		}

		return doc, nil
	})
}

func newRule(meta *rules.RuleMetadata) rule {
	r := rule{
		ID: meta.ID, Name: meta.Name, Group: meta.Group, Summary: meta.Summary, Docs: version.RuleDocsURL(meta.Name),
		Presets: map[string]settings{}, Fixes: []string{}, Unsafe: meta.Unsafe,
		SameAs: meta.Same, SimilarTo: meta.Similar,
	}

	if meta.Group != rules.AlwaysOn {
		on := settings(rules.RuleSet{}.With(rules.RuleSet{meta.Name: {}})[meta.Name])
		r.Default = &on
	}

	for preset, all := range presets() {
		if set, ok := all[meta.Name]; ok {
			r.Presets[preset] = settings(set)
		}
	}

	for _, s := range meta.Settings {
		r.Settings = append(r.Settings, setting{s.Key, s.Summary, json.RawMessage(s.Example), s.Key == meta.Needs()})
	}

	if meta.Wrong != "" {
		r.Examples = &examples{json.RawMessage(meta.With), strings.TrimSpace(meta.Wrong), strings.TrimSpace(meta.Right)}
	}

	if meta.Fixes&rules.IssueFixableFlag != 0 {
		r.Fixes = append(r.Fixes, "safe")
	}

	if meta.Fixes&rules.IssueUnsafeFixableFlag != 0 {
		r.Fixes = append(r.Fixes, "unsafe")
	}

	return r
}

// Print writes the rules one after the other, or the list of all.
func (d *answer) Print(s render.Screen) {
	if d.all {
		d.list(s)
		return
	}

	for i := range d.Rules {
		if i > 0 {
			fmt.Fprintln(s)
		}

		d.Rules[i].print(s)
	}
}

func (d *answer) list(s render.Screen) {
	s.Title(fmt.Sprintf("• %d rules", len(rules.LintRules())))

	var (
		rows  [][]render.Cell
		group string
	)

	for i := range d.Rules {
		r := &d.Rules[i]
		if r.Group != group {
			group = r.Group
			rows = append(rows, nil, []render.Cell{{Text: group, Style: s.Style(render.Bold)}})
		}

		preset := ""

		for _, name := range slices.Backward(rules.Presets()) {
			if _, ok := r.Presets[name]; ok {
				preset = name
			}
		}

		link := func(name string) string { return s.Paint(s.Link(name, r.Docs), render.Blue) }
		rows = append(rows, []render.Cell{{Text: r.Name, Style: link}, {Text: preset}, {Text: fixes(r.Fixes)}})
	}

	s.Table(rows)
	fmt.Fprintf(s, "\nRun %s to read about one of them.\n", s.Paint("serenity explain <rule>", render.Bold))
}

func (r *rule) print(s render.Screen) {
	for _, setting := range r.Settings {
		s = s.Fit(setting.Key)
	}

	s.Title(r.Name)
	fmt.Fprintf(s, "\n  %s\n\n", render.Wrap(r.Summary, "  "))
	s.Detail("group", r.Group, "", "")

	if r.Default == nil {
		s.Detail("docs", "docs/output", r.Docs, "")
		return
	}

	label := "preset"

	for _, preset := range rules.Presets() {
		if set, ok := r.Presets[preset]; ok {
			s.Detail(label, preset, "", " • "+describe(set))

			label = ""
		}
	}

	if label != "" {
		s.Detail(label, "none", "", " • needs "+r.Settings[0].Key)
	}

	r.printFixes(s)

	for _, setting := range r.Settings {
		s.Text(setting.Key, setting.Summary)
	}

	if len(r.SameAs) > 0 {
		s.Text("same as", strings.Join(r.SameAs, ", "))
	}

	if len(r.SimilarTo) > 0 {
		s.Text("similar", strings.Join(r.SimilarTo, ", "))
	}

	s.Detail("docs", "docs/rules/"+r.Name, r.Docs, "")

	with := ""
	if len(r.Examples.With) > 0 {
		with = " with " + string(r.Examples.With)
	}

	fmt.Fprintf(s, "\n%s%s\n\n%s\n", s.Paint("wrong", render.Red), s.Paint(with, render.Gray), code(r.Examples.Wrong))
	fmt.Fprintf(s, "\n%s\n\n%s\n", s.Paint("right", render.Green), code(r.Examples.Right))
	fmt.Fprintf(s, "\nTo set it, in linter.rules of serenity.json:\n\n  %s\n", s.Paint(r.example(), render.Bold))
	fmt.Fprintf(s, "\nTo ignore it, above the code or on its line:\n\n  %s\n",
		s.Paint("// @serenity-ignore "+r.Name+": the reason", render.Bold))
}

// code returns the text of an example as a terminal shows it.
func code(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = "  " + line
		}
	}

	return strings.Join(lines, "\n")
}

func (r *rule) printFixes(s render.Screen) {
	label := "fix"

	for _, fix := range r.Fixes {
		s.Detail(label, fix, "", map[string]string{"safe": " • --write", "unsafe": " • --write --unsafe"}[fix])

		label = ""
	}

	if label != "" {
		s.Detail(label, "none", "", "")
	}

	if r.Unsafe != "" {
		s.Text("unsafe", r.Unsafe)
	}
}

func fixes(all []string) string {
	switch len(all) {
	case 0:
		return ""
	case 1:
		return all[0] + " fix"
	default:
		return all[0] + " or " + all[1] + " fix"
	}
}

func describe(set settings) string {
	if more := rules.RuleConfig(set).Settings(); more != "" {
		return set.Severity + " • " + more
	}

	return set.Severity
}

// example returns what turns the rule on in a config.
func (r *rule) example() string {
	if r.Settings == nil {
		return fmt.Sprintf("%q: %q", r.Name, r.Default.Severity)
	}

	data, _ := json.Marshal(r.Default) // it has nothing that JSON does not

	defaults := map[string]json.RawMessage{}
	_ = json.Unmarshal(data, &defaults)

	example := fmt.Sprintf("%q: { \"severity\": %q", r.Name, r.Default.Severity)

	for _, setting := range r.Settings {
		value := setting.Example
		if set, ok := defaults[setting.Key]; ok {
			value = set
		}

		example += fmt.Sprintf(", %q: %s", setting.Key, value)
	}

	return example + " }"
}

// presets has the rules of each preset.
var presets = sync.OnceValue(func() map[string]rules.RuleSet {
	all := map[string]rules.RuleSet{}
	for _, preset := range rules.Presets() {
		all[preset] = config.PresetRules(preset)
	}

	return all
})
