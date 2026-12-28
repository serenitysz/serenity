package rules

import (
	"cmp"
	"flag"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	t.Parallel()

	name := regexp.MustCompile(`^(no|use|max|min)(-[a-z]+)+$`)
	names := map[string]bool{}

	for _, rule := range AllRules() {
		if found, ok := GetMetadata(rule.ID); !ok || found != rule {
			t.Errorf("%s shares its ID", rule.Name)
		}

		if names[rule.Name] || rule.Message == "" || !strings.HasSuffix(rule.Summary, ".") {
			t.Errorf("%s is not unique, or has no message or summary", rule.Name)
		}

		if names[rule.Name] = true; rule.Group == AlwaysOn {
			continue
		}

		if !name.MatchString(rule.Name) {
			t.Errorf("%s does not say what it does", rule.Name)
		}

		if rule.Preset != "" && !slices.Contains(Presets(), rule.Preset) {
			t.Errorf("%s is in the preset %q", rule.Name, rule.Preset)
		}

		if rule.Preset == "" && len(rule.Settings) == 0 {
			t.Errorf("%s is in no preset, and has no setting that a config can choose", rule.Name)
		}

		if (rule.Unsafe != "") != (rule.Fixes&IssueUnsafeFixableFlag != 0) {
			t.Errorf("%s has the fixes %b, unsafe because %q", rule.Name, rule.Fixes, rule.Unsafe)
		}
	}
}

func TestRuleIn(t *testing.T) {
	t.Parallel()

	for preset, want := range map[string][]bool{
		Recommended: {true, true, true, false}, Strict: {false, true, true, false}, All: {false, false, true, false}, "": {false, false, false, false},
	} {
		for i, in := range append(Presets(), "none") {
			if got := (&RuleMetadata{Preset: preset}).In(in); got != want[i] {
				t.Errorf("a rule of %q in %s: %v", preset, in, got)
			}
		}
	}
}

var update = flag.Bool("update", false, "write the table of rules of the README")

// The table of the README has what the registry says of every rule.
func TestReadmeTable(t *testing.T) {
	const from, to = "-update writes this table -->\n", "<!-- /rules -->"

	path := filepath.Join("..", "..", "README.md")

	readme, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	before, rest, _ := strings.Cut(strings.ReplaceAll(string(readme), "\r\n", "\n"), from)

	table, after, ok := strings.Cut(rest, to)
	if !ok {
		t.Fatalf("no table between %q and %q", from, to)
	}

	want := rulesTable()

	if *update {
		if err := os.WriteFile(path, []byte(before+from+want+to+after), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if table != want {
		t.Error("the table of rules of README.md is old: go test ./internal/rules -update writes it")
	}
}

func rulesTable() string {
	var b strings.Builder

	b.WriteString("<table>\n")

	group := ""

	for _, rule := range AllRules() {
		if rule.Group == AlwaysOn {
			continue
		}

		if rule.Group != group {
			group = rule.Group
			fmt.Fprintf(&b, "  <tr><th align=\"left\">%s</th><th align=\"left\">What it asks for</th><th>Preset</th><th>Options</th>"+
				"<th>Fix</th></tr>\n", group)
		}

		preset := cmp.Or(rule.Preset, "none")
		if severity := rule.Defaults.Severity; rule.Preset == Recommended {
			preset += " (" + cmp.Or(severity, "warn") + ")"
		}

		var options []string

		for _, s := range rule.Settings {
			option := s.Key
			if rule.Defaults.Max != nil && s.Key == "max" {
				option += fmt.Sprintf(": %d", *rule.Defaults.Max)
			}

			options = append(options, "<code>"+option+"</code>")
		}

		fix := map[uint8]string{
			IssueFixableFlag: "safe", IssueUnsafeFixableFlag: "unsafe", IssueFixableFlag | IssueUnsafeFixableFlag: "safe or unsafe",
		}[rule.Fixes]

		fmt.Fprintf(&b, "  <tr><td><code>%s</code></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
			rule.Name, html.EscapeString(rule.Summary), preset, strings.Join(options, ", "), fix)
	}

	b.WriteString("</table>\n")

	return b.String()
}

// A rule of another linter leads to those here, by its whole name or by the last word.
func TestReplacing(t *testing.T) {
	t.Parallel()

	for _, rule := range AllRules() {
		for i, other := range slices.Concat(rule.Same, rule.Similar) {
			for _, name := range []string{other, strings.ToUpper(other), other[strings.LastIndexByte(other, ' ')+1:]} {
				same, similar := Replacing(name)
				if isSame := i < len(rule.Same); slices.Contains(same, rule) != isSame || slices.Contains(similar, rule) == isSame {
					t.Errorf("%s of %s: got %v and %v", name, rule.Name, same, similar)
				}
			}
		}
	}

	for _, name := range []string{"", "revive", "staticcheck", "gosec", "max-params"} {
		if same, similar := Replacing(name); same != nil || similar != nil {
			t.Errorf("%q: got %v and %v", name, same, similar)
		}
	}
}
