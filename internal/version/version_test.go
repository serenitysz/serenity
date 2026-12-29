package version

import "testing"

func TestRuleDocsURL(t *testing.T) {
	cases := map[string]string{
		"no-magic-numbers":    DocsURL + "docs/rules/no-magic-numbers",
		"no-unwrapped-errors": DocsURL + "docs/rules/no-unwrapped-errors",
		"unused-suppression":  DocsURL + "docs/output#special",
		"expired-suppression": DocsURL + "docs/output#special",
		"invalid-suppression": DocsURL + "docs/output#special",
		"parse-error":         DocsURL + "docs/output#special",
	}

	for rule, want := range cases {
		if got := RuleDocsURL(rule); got != want {
			t.Errorf("RuleDocsURL(%q) = %q, want %q", rule, got, want)
		}
	}
}

func TestSchemaURL(t *testing.T) {
	defer func(origin Origin, version string) { BuiltBy, Version = origin, version }(BuiltBy, Version)

	for _, tt := range []struct {
		origin        Origin
		version, want string
	}{
		{Release, "1.9.3", "v1.9.3/schema.json"},
		{Release, "2.0.0-rc.1", "v2.0.0-rc.1/schema.json"},
		{Module, "1.9.3", "v1.9.3/schema.json"},
		{Module, "0.1.0-alpha.1", "v0.1.0-alpha.1/schema.json"},
		// What go install gives for a commit before any tag, after a release and after a pre-release.
		{Module, "0.0.0-20260102150405-abcdef123456", "schema.json"},
		{Module, "1.9.4-0.20260102150405-abcdef123456", "schema.json"},
		{Module, "0.1.0-alpha.1.0.20260102150405-abcdef123456", "schema.json"},
		{Source, "1.0.0", "schema.json"},
	} {
		BuiltBy, Version = tt.origin, tt.version

		if got := SchemaURL(Published()); got != DocsURL+tt.want {
			t.Errorf("%s of origin %d: got %s, want %s", tt.version, tt.origin, got, tt.want)
		}
	}
}
