package version

import "testing"

func TestRuleDocsURL(t *testing.T) {
	cases := map[string]string{
		"no-magic-numbers":    DocsURL + "docs/rules/no-magic-numbers",
		"no-unwrapped-errors": DocsURL + "docs/rules/no-unwrapped-errors",
		"unused-suppression":  DocsURL + "docs/output#special",
		"invalid-suppression": DocsURL + "docs/output#special",
		"parse-error":         DocsURL + "docs/output#special",
	}

	for rule, want := range cases {
		if got := RuleDocsURL(rule); got != want {
			t.Errorf("RuleDocsURL(%q) = %q, want %q", rule, got, want)
		}
	}
}
