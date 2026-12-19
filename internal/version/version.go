package version

// Current commit hash of the CLI
var Commit = "dirty"

// Current version of the CLI
var Version string = "1.0.0"

// DocsURL is the documentation site. Rule pages live at DocsURL + "docs/rules#<rule-name>".
const DocsURL = "https://serenity-website-amber.vercel.app/"

// RuleDocsURL returns the documentation anchor for a rule name.
func RuleDocsURL(rule string) string {
	return DocsURL + "docs/rules#" + rule
}
