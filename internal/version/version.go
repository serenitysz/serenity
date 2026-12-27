package version

import "strings"

// Commit is the commit that a release was built from.
var Commit = sourceCommit

const sourceCommit = "dirty"

// Current version of the CLI
var Version string = "1.0.0"

// DocsURL is the documentation site. Rule pages live at DocsURL + "docs/rules/<rule-name>".
const DocsURL = "https://serenity-website-amber.vercel.app/"

// RuleDocsURL returns the documentation page for a diagnostic name. The diagnostics that do
// not come from lint rules share one section of the output guide.
func RuleDocsURL(rule string) string {
	switch rule {
	case "unused-suppression", "invalid-suppression", "parse-error":
		return DocsURL + "docs/output#special"
	}

	return DocsURL + "docs/rules/" + rule
}

// Published returns the version of this binary if there is a release of it, or "". One between
// releases, such as those of go install @main, has a dash.
func Published() string {
	if BuiltBy == Source || BuiltBy == Module && strings.Contains(Version, "-") {
		return ""
	}

	return Version
}

// SchemaURL returns the JSON Schema of the config that a version reads, or the newest one with "".
func SchemaURL(version string) string {
	if version != "" {
		version = "v" + version + "/"
	}

	return DocsURL + version + "schema.json"
}
