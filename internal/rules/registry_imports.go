package rules

var importRules = []RuleMetadata{
	{
		ID:       NoDotImportsID,
		Name:     "no-dot-imports",
		Summary:  "Keep the package name at each call, so that readers can tell where a name comes from.",
		Message:  "dot import of package %1 is not allowed",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Settings: []Setting{{
			Key: "allow", Values: `check:"import"`, Example: `["github.com/onsi/gomega"]`,
			Summary: "The import paths of the packages that can have one.",
		}},
		Wrong: `
import . "strings"

func shout(name string) string {
	return ToUpper(name)
}`,
		Right: `
import "strings"

func shout(name string) string {
	return strings.ToUpper(name)
}`,
		Same: []string{"revive dot-imports", "staticcheck ST1001"},
	},
	{
		ID:      NoRestrictedImportsID,
		Name:    "no-restricted-imports",
		Summary: "Block the imports that your team agreed not to use.",
		Message: "package %1 is {disallowed by configuration|not allowed: %b}",
		Settings: []Setting{{
			Key: "packages",
			Summary: "The import paths to block: a list, or an object that says what to use instead of each. " +
				"log is only that package, log/... also has those below it, and ... has all.",
			Example: `{ "log/...": "use log/slog" }`,
		}, {
			Key: "allow", Values: `check:"import"`, Example: `["log/slog"]`,
			Summary: "The import paths that can stay, such as log/slog when log/... is blocked: the longest path " +
				"that fits a package decides. \"std\" is the standard library.",
		}},
		With: `{ "packages": { "log": "use log/slog" } }`,
		Wrong: `
import "log"

func greet(id int) {
	log.Printf("user %d", id)
}`,
		Right: `
import "log/slog"

func greet(id int) {
	slog.Info("user", "id", id)
}`,
		Same: []string{"revive imports-blocklist", "depguard", "gomodguard", "gomodguard_v2"},
	},
	{
		ID:      NoRedundantImportAliasID,
		Name:    "no-redundant-import-alias",
		Summary: "Remove an import alias that repeats the name of the package.",
		Message: "import alias %1 is redundant[ for package %2]",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "outside the standard library, a package can have another name than its path",
		Wrong: `
import http "net/http"`,
		Right: `
import "net/http"`,
		Same: []string{"revive redundant-import-alias"},
	},
	{
		ID:      NoDuplicateImportsID,
		Name:    "no-duplicate-imports",
		Summary: "Import a package once, under one name.",
		Message: "package %1 is imported already[ as %2]; use that import and drop this one",
		Preset:  Strict,
		Wrong: `
import (
	"net/http"

	web "net/http"
)`,
		Right: `
import "net/http"`,
		Same: []string{"revive duplicated-imports", "staticcheck ST1019", "gocritic dupImport"},
	},
	{
		ID:   NoBlankImportsID,
		Name: "no-blank-imports",
		Summary: "Import a package only for its effects in package main or in a test, " +
			"or say why in a comment.",
		Message: "blank import of %1 should be in package main or a test, or have a comment that says why",
		Preset:  Strict,
		Wrong: `
import _ "github.com/lib/pq"`,
		Right: `
import _ "github.com/lib/pq" // the driver of our database`,
		Same: []string{"revive blank-imports"},
	},
}
