package rules

import (
	"slices"
	"strings"
)

// RuleMetadata is what is known of a rule without running it.
type RuleMetadata struct {
	Name string
	// Group and Summary are what explain, the schema and the documentation say of a lint rule.
	Group   string
	Summary string
	// Template is the message of an issue without details.
	Template string
	// Fixes has the flags of the fixes that the rule reports, and Unsafe says why some are unsafe.
	Fixes  uint8
	Unsafe string
	// Recommended is whether the recommended preset has the rule.
	Recommended bool
	// Defaults has what the config can leave out, but the severity where it is warn.
	Defaults RuleConfig
	// Setting is the key of RuleConfig that only some rules have, or "", and Option describes it.
	Setting string
	Option  string
	// Same has the rules of other linters that find the same, and Similar those that look for
	// something close to it.
	Same, Similar []string
}

// Takes reports whether the config of the rule can have a key.
func (m *RuleMetadata) Takes(key string) bool {
	switch key {
	case "max", "pattern", "packages", "allow":
		return key == m.Setting
	default:
		return true
	}
}

// AlwaysOn is the group of the diagnostics that no config has, since nothing turns them off.
const AlwaysOn = "Always on"

// What the rules with a limit allow, but for those that allow one.
const (
	defaultMaxParams     = 5
	defaultMaxFuncLines  = 40
	defaultMaxLineLength = 80
)

// registry has the rules by id.
var registry = [...]RuleMetadata{
	UseErrorStringFormatID: {
		Name:     "use-error-string-format",
		Group:    "Errors",
		Summary:  "Start error messages in lower case and end them without punctuation, to read well inside longer ones.",
		Template: "error message should start with a lowercase letter and should not end with punctuation",
		Fixes:    IssueFixableFlag,
		Same:     []string{"revive error-strings", "staticcheck ST1005"},
	},
	NoUnwrappedErrorsID: {
		Name:     "no-unwrapped-errors",
		Group:    "Errors",
		Summary:  "Wrap an error with fmt.Errorf and %w before returning it, so that its message can say where it came from.",
		Template: "error should be wrapped before it is returned",
		Fixes:    IssueUnsafeFixableFlag,
		Unsafe:   "a wrapped error is no longer equal to the original, only errors.Is and errors.As find it",
		Similar:  []string{"wrapcheck"},
	},

	NoDotImportsID: {
		Name:        "no-dot-imports",
		Group:       "Imports",
		Summary:     "Keep the package name at each call, so that readers can tell where a name comes from.",
		Template:    "dot import is not allowed",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
		Same:        []string{"revive dot-imports", "staticcheck ST1001"},
	},
	NoRestrictedImportsID: {
		Name:     "no-restricted-imports",
		Group:    "Imports",
		Summary:  "Block the imports that your team agreed not to use.",
		Template: "package %q is disallowed by configuration",
		Setting:  "packages",
		Option: "The import paths to block: a list, or an object that says what to use instead of each. " +
			"log is only that package, and log/... also has those below it.",
		Same: []string{"revive imports-blocklist", "depguard", "gomodguard", "gomodguard_v2"},
	},
	NoRedundantImportAliasID: {
		Name:     "no-redundant-import-alias",
		Group:    "Imports",
		Summary:  "Remove an import alias that repeats the name of the package.",
		Template: "import alias is redundant",
		Fixes:    IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:   "outside the standard library, a package can have another name than its path",
		Same:     []string{"revive redundant-import-alias"},
	},

	NoDeferInLoopID: {
		Name:        "no-defer-in-loop",
		Group:       "Best practices",
		Summary:     "Do not defer inside a loop: the calls only run when the function returns, not after each turn.",
		Template:    "avoid defer inside loops",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
		Same:        []string{"revive defer", "gocritic deferInLoop"},
	},
	UseContextFirstID: {
		Name:        "use-context-first",
		Group:       "Best practices",
		Summary:     "Put context.Context first among the parameters, as the standard library does.",
		Template:    "context.Context should be the first parameter",
		Fixes:       IssueUnsafeFixableFlag,
		Unsafe:      "nothing updates the callers",
		Recommended: true,
		Same:        []string{"revive context-as-argument"},
	},
	NoBareReturnsID: {
		Name:        "no-bare-returns",
		Group:       "Best practices",
		Summary:     "Write the values of each return, even when the results have names.",
		Template:    "avoid bare returns",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
		Setting:     "max",
		Option:      "The most lines of a function that can have bare returns. Without it, none can.",
		Same:        []string{"revive bare-return", "nakedret"},
	},
	NoMagicNumbersID: {
		Name:     "no-magic-numbers",
		Group:    "Best practices",
		Summary:  "Give numbers a name that says what they mean.",
		Template: "extract magic number into a named constant",
		Setting:  "allow",
		Option:   "The numbers that need no name, besides 0 and 1.",
		Same:     []string{"revive add-constant", "mnd"},
	},
	UseSliceCapacityID: {
		Name:        "use-slice-capacity",
		Group:       "Best practices",
		Summary:     "Create a slice with its final capacity when a loop appends one element per turn.",
		Template:    "provide slice capacity when the length is known upfront",
		Fixes:       IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:      "a slice declared with var is no longer nil when the loop does not run",
		Recommended: true,
		Similar:     []string{"prealloc"},
	},
	MaxParamsID: {
		Name:        "max-params",
		Group:       "Best practices",
		Summary:     "Group parameters in a struct when a function takes too many.",
		Template:    "function exceeds the parameter limit",
		Recommended: true,
		Defaults:    RuleConfig{Max: new(uint16(defaultMaxParams))},
		Setting:     "max",
		Option:      "The most parameters that a function can have.",
		Same:        []string{"revive argument-limit"},
	},
	NoEmptyStructsID: {
		Name:        "no-empty-structs",
		Group:       "Best practices",
		Summary:     "Question named types that hold no data.",
		Template:    "empty struct declarations are not allowed",
		Recommended: true,
	},
	UseConstID: {
		Name:        "use-const",
		Group:       "Best practices",
		Summary:     "Declare a value as a constant when nothing changes it.",
		Template:    "replace variable with a constant",
		Recommended: true,
	},
	UseGetterReturnID: {
		Name:     "use-getter-return",
		Group:    "Best practices",
		Summary:  "Return something other than an error from a function named Get.",
		Template: `functions whose names start with "Get" should return at least one non-error value`,
		Same:     []string{"revive get-return"},
	},

	NoEmptyBlocksID: {
		Name:     "no-empty-blocks",
		Group:    "Correctness",
		Summary:  "Remove empty blocks, or write what they were meant to do.",
		Template: "empty block; remove it or add a clarifying comment",
		Same:     []string{"revive empty-block"},
	},
	NoAmbiguousReturnsID: {
		Name:     "no-ambiguous-returns",
		Group:    "Correctness",
		Summary:  "Name results that share a type, so that callers can tell them apart.",
		Template: "function returns too many unnamed values of the same type",
		Defaults: RuleConfig{Max: new(uint16(1))},
		Setting:  "max",
		Option:   "The most results of one type that can go without names.",
		Same:     []string{"revive confusing-results"},
		Similar:  []string{"gocritic unnamedResult"},
	},
	NoBoolLiteralCompareID: {
		Name:     "no-bool-literal-compare",
		Group:    "Correctness",
		Summary:  "Drop comparisons with true and false.",
		Template: "simplify boolean literal expressions",
		Fixes:    IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:   "the operand may not be a plain bool",
		Same:     []string{"revive bool-literal-in-expr", "staticcheck S1002"},
	},

	MaxFuncLinesID: {
		Name:     "max-func-lines",
		Group:    "Complexity",
		Summary:  "Split long functions into steps with clear names.",
		Template: "function exceeds the line limit",
		Defaults: RuleConfig{Max: new(uint16(defaultMaxFuncLines))},
		Setting:  "max",
		Option:   "The most lines that a function can have.",
		Same:     []string{"revive function-length", "funlen"},
	},
	MaxLineLengthID: {
		Name:     "max-line-length",
		Group:    "Complexity",
		Summary:  "Wrap long lines, so that they fit in reviews and split panes.",
		Template: "line has %d characters; limit is %d",
		Defaults: RuleConfig{Max: new(uint16(defaultMaxLineLength))},
		Setting:  "max",
		Option:   "The most characters that a line can have.",
		Same:     []string{"revive line-length-limit", "lll"},
	},

	MaxReceiverNameLengthID: {
		Name:     "max-receiver-name-length",
		Group:    "Naming",
		Summary:  "Use short receiver names, as is usual in Go.",
		Template: "receiver name does not follow the configured convention",
		Defaults: RuleConfig{Max: new(uint16(1))},
		Setting:  "max",
		Option:   "The most characters that a receiver name can have.",
		Same:     []string{"revive receiver-naming"},
	},
	UseExportedNamePatternID: {
		Name:     "use-exported-name-pattern",
		Group:    "Naming",
		Summary:  "Use exported names that match a pattern.",
		Template: "exported identifier does not match the configured naming pattern",
		Defaults: RuleConfig{Pattern: "^[A-Z][A-Za-z0-9]*$"},
		Setting:  "pattern",
		Option:   "The regular expression that each name must match.",
	},
	UseImportAliasPatternID: {
		Name:     "use-import-alias-pattern",
		Group:    "Naming",
		Summary:  "Use import aliases that match a pattern.",
		Template: "import alias does not match the configured naming rule",
		Defaults: RuleConfig{Pattern: "^[a-z][a-z0-9]*$"},
		Setting:  "pattern",
		Option:   "The regular expression that each alias must match.",
		Same:     []string{"revive import-alias-naming"},
	},

	UseIncDecID: {
		Name:     "use-inc-dec",
		Group:    "Style",
		Summary:  "Use ++ and -- to change a value by one.",
		Template: "use ++ or -- instead of += 1 or -= 1",
		Fixes:    IssueFixableFlag,
		Same:     []string{"revive increment-decrement"},
	},

	UnusedSuppressionID: {
		Name:     "unused-suppression",
		Group:    AlwaysOn,
		Summary:  "Delete a comment that ignores a rule without issues there.",
		Template: "suppression for rule %q does not match any issue",
	},
	InvalidSuppressionID: {
		Name:     "invalid-suppression",
		Group:    AlwaysOn,
		Summary:  "Fix a comment that Serenity cannot follow: it ignores nothing, or has no reason.",
		Template: "suppression comment has a mistake",
	},

	ParseErrorID: {
		Name:     "parse-error",
		Group:    AlwaysOn,
		Summary:  "Fix the syntax of the file: no rule can check it before.",
		Template: "file is not valid Go and was not linted",
	},
}

// GetMetadata returns what is known of a rule, or false when no rule has the id.
func GetMetadata(id uint16) (*RuleMetadata, bool) {
	if int(id) >= len(registry) || registry[id].Name == "" {
		return nil, false
	}

	return &registry[id], true
}

// RuleNamed returns what is known of the rule with a name, or nil when no config can have it.
func RuleNamed(name string) *RuleMetadata {
	if id, ok := lintRules()[name]; ok {
		return &registry[id]
	}

	return nil
}

// Replacing returns the rule that finds what one of another linter does, by a name such as "funlen",
// "S1002" or "revive defer", and whether it finds the same. It is nil when none does.
func Replacing(name string) (rule *RuleMetadata, same bool) {
	is := func(other string) bool {
		return strings.EqualFold(other, name) || strings.EqualFold(other[strings.LastIndexByte(other, ' ')+1:], name)
	}

	for i := range registry {
		if same = slices.ContainsFunc(registry[i].Same, is); same || slices.ContainsFunc(registry[i].Similar, is) {
			return &registry[i], same
		}
	}

	return nil, false
}

// RuleIDLimit is one more than the largest rule id, for tables indexed by rule id.
func RuleIDLimit() int {
	return len(registry)
}

// FormatMessage returns the human-readable message of an issue.
func FormatMessage(issue Issue) string {
	return string(AppendMessage(nil, &issue))
}
