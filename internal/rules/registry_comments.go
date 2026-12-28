package rules

// documentedKinds is what a rule about comments looks at, unless a config says something else.
var documentedKinds = []string{"types", "functions", "methods", "constants", "variables"}

var commentRules = []RuleMetadata{
	{
		ID:       UseDocCommentFormatID,
		Name:     "use-doc-comment-format",
		Summary:  "Start the comment on an exported name with that name, so that go doc and searches read well.",
		Message:  "comment on exported %a %2 should start with its name",
		Preset:   All,
		Comments: true,
		Defaults: RuleConfig{Kinds: documentedKinds},
		Settings: []Setting{commentKinds("The kinds of names whose comments it checks.")},
		Wrong: `
// Gives the length of the longest word.
func Longest(words []string) int`,
		Right: `
// Longest returns the length of the longest word.
func Longest(words []string) int`,
		Same: []string{"revive exported", "staticcheck ST1020", "staticcheck ST1021", "staticcheck ST1022"},
	},
	{
		ID:       UseExportedCommentsID,
		Name:     "use-exported-comments",
		Summary:  "Say what each exported name is for in a comment.",
		Message:  "exported %a %2 has no comment; say what it is for",
		Preset:   All,
		Comments: true,
		Defaults: RuleConfig{Kinds: documentedKinds},
		Settings: []Setting{commentKinds("The kinds of names that need a comment.")},
		Wrong: `
func Longest(words []string) int`,
		Right: `
// Longest returns the length of the longest word.
func Longest(words []string) int`,
		Same: []string{"revive exported"},
	},
	{
		ID:      UsePackageCommentsID,
		Name:    "use-package-comments",
		Summary: "Say what a package is for in a comment on its package clause, in one of its files.",
		Message: "{package %a has no comment; say what it is for" +
			"|comment on package %a is detached; drop the blank lines before the package clause" +
			"|comment on package %a should start with \"Package %a\"}",
		Preset:   All,
		Comments: true,
		Fixes:    IssueFixableFlag,
		Wrong: `
package words

func longest(words []string) int`,
		Right: `
// Package words measures words.
package words

func longest(words []string) int`,
		Same: []string{"revive package-comments", "staticcheck ST1000"},
	},
}

func commentKinds(summary string) Setting {
	return Setting{
		Key: "kinds", Summary: summary,
		Values: `enum:"types,functions,methods,constants,variables,interface-methods,unexported-type-methods"`,
	}
}
