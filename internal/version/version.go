package version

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
