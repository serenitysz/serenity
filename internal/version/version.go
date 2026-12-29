package version

import "regexp"

// Commit is the commit that a release was built from.
var Commit = sourceCommit

const sourceCommit = "dirty"

// Version is that of the CLI. A release sets it, and Commit, when it is built.
var Version = "1.0.0"

// DocsURL is the documentation site. Rule pages live at DocsURL + "docs/rules/<rule-name>".
const DocsURL = "https://serenity-website-amber.vercel.app/"

// RuleDocsURL returns the documentation page for a diagnostic name. The diagnostics that do
// not come from lint rules share one section of the output guide.
func RuleDocsURL(rule string) string {
	switch rule {
	case "unused-suppression", "expired-suppression", "invalid-suppression", "parse-error":
		return DocsURL + "docs/output#special"
	}

	return DocsURL + "docs/rules/" + rule
}

// Published returns the version of this binary if there is a release of it, or "".
func Published() string {
	// The go command names a commit without a tag by its time and hash.
	untagged, _ := regexp.MatchString(`\d{14}-[0-9a-f]{12}$`, Version)

	if BuiltBy == Source || untagged {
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
