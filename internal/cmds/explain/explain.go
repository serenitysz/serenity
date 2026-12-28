// Package explain implements the serenity explain command.
package explain

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON document is renamed or removed.
const schemaVersion = 1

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
	Setting *setting  `json:"setting,omitempty"`
	Fixes   []string  `json:"fixes"`
	// Unsafe is why some fixes are unsafe.
	Unsafe string `json:"unsafe,omitempty"`
	// SameAs has the rules of other linters that find the same, and SimilarTo those that are only close.
	SameAs    []string `json:"sameAs,omitempty"`
	SimilarTo []string `json:"similarTo,omitempty"`
	Docs      string   `json:"docs"`
}

// settings is a rules.RuleConfig whose JSON is an object, even with only a severity.
type settings rules.RuleConfig

// setting is the one that only this rule has.
type setting struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
}

// Run writes what the rules named do, and how to set and ignore them, or a list of all without any. A
// name can also be that of the same rule in another linter.
func Run(w io.Writer, names []string, format string) error {
	return document.Write(w, format, "", func() (document.Document, error) {
		doc := &answer{Version: schemaVersion, Serenity: version.Version, all: len(names) == 0}

		for _, name := range names {
			if rule, _ := rules.Replacing(name); rule != nil {
				name = rule.Name
			}

			id, err := check.FindRule(name)
			if err != nil {
				return nil, err
			}

			doc.Rules = append(doc.Rules, newRule(id))
		}

		if doc.all {
			for id := range uint16(rules.RuleIDLimit()) {
				if _, ok := rules.GetMetadata(id); ok {
					doc.Rules = append(doc.Rules, newRule(id))
				}
			}
		}

		return doc, nil
	})
}

func newRule(id uint16) rule {
	meta, _ := rules.GetMetadata(id)
	r := rule{
		ID: id, Name: meta.Name, Group: meta.Group, Summary: meta.Summary, Docs: version.RuleDocsURL(meta.Name),
		Presets: map[string]settings{}, Fixes: []string{}, Unsafe: meta.Unsafe,
		SameAs: meta.Same, SimilarTo: meta.Similar,
	}

	if meta.Group != rules.AlwaysOn {
		on := settings(rules.RuleSet{}.With(rules.RuleSet{meta.Name: {}})[meta.Name])
		r.Default = &on
	}

	for _, preset := range []string{config.Recommended, config.Strict} {
		if set, ok := config.PresetRules(preset)[meta.Name]; ok {
			r.Presets[preset] = settings(set)
		}
	}

	if meta.Setting != "" {
		r.Setting = &setting{meta.Setting, meta.Option}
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

		for _, name := range []string{config.Strict, config.Recommended} {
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
	s.Title(r.Name)
	fmt.Fprintf(s, "\n  %s\n\n", render.Wrap(r.Summary, "  "))
	s.Detail("group", r.Group, "", "")

	if r.Default == nil {
		s.Detail("docs", "docs/output", r.Docs, "")
		return
	}

	label := "preset"

	for _, preset := range []string{config.Recommended, config.Strict} {
		if set, ok := r.Presets[preset]; ok {
			s.Detail(label, preset, "", " • "+describe(set))

			label = ""
		}
	}

	if label != "" {
		s.Detail(label, "none", "", "")
	}

	r.printFixes(s)

	if r.Setting != nil {
		s.Text(r.Setting.Key, r.Setting.Summary)
	}

	if len(r.SameAs) > 0 {
		s.Text("same as", strings.Join(r.SameAs, ", "))
	}

	if len(r.SimilarTo) > 0 {
		s.Text("similar", strings.Join(r.SimilarTo, ", "))
	}

	s.Detail("docs", "docs/rules/"+r.Name, r.Docs, "")
	fmt.Fprintf(s, "\nTo set it, in linter.rules of serenity.json:\n\n  %s\n", s.Paint(r.example(), render.Bold))
	fmt.Fprintf(s, "\nTo ignore it, above the code or on its line:\n\n  %s\n",
		s.Paint("// @serenity-ignore "+r.Name+": the reason", render.Bold))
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
	if r.Setting == nil {
		return fmt.Sprintf("%q: %q", r.Name, r.Default.Severity)
	}

	value := map[string]string{"max": "30", "allow": "[10, 100]", "packages": `{ "log": "use log/slog" }`}[r.Setting.Key]

	switch {
	case r.Default.Max != nil:
		value = strconv.Itoa(int(*r.Default.Max))
	case r.Default.Pattern != "":
		value = strconv.Quote(r.Default.Pattern)
	}

	return fmt.Sprintf(`%q: { "severity": %q, %q: %s }`, r.Name, r.Default.Severity, r.Setting.Key, value)
}
