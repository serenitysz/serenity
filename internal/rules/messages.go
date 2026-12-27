package rules

// RuleMetadata is what is known of a rule without running it.
type RuleMetadata struct {
	Name string
	// Template is the message of an issue without details.
	Template string
	// Fixes has the flags of the fixes that the rule reports.
	Fixes uint8
	// Recommended is whether the recommended preset has the rule.
	Recommended bool
	// Defaults has what the config can leave out, but the severity where it is warn. Of max,
	// pattern and packages, a rule takes the one that is set here.
	Defaults RuleConfig
}

// Takes reports whether the config of the rule can have a key.
func (m *RuleMetadata) Takes(key string) bool {
	switch key {
	case "max":
		return m.Defaults.Max != nil
	case "pattern":
		return m.Defaults.Pattern != ""
	case "packages":
		return m.Defaults.Packages != nil
	default:
		return true
	}
}

// What the rules with a limit allow, but for those that allow one.
const (
	defaultMaxParams     = 5
	defaultMaxFuncLines  = 40
	defaultMaxLineLength = 80
)

// registry has the rules by id.
var registry = [...]RuleMetadata{
	// --- ERRORS ---
	UseErrorStringFormatID: {
		Name:     "use-error-string-format",
		Template: "error message should start with a lowercase letter and should not end with punctuation",
		Fixes:    IssueFixableFlag,
	},
	NoUnwrappedErrorsID: {
		Name:     "no-unwrapped-errors",
		Template: "error should be wrapped before it is returned",
		// Wrapping changes the error's identity.
		Fixes: IssueUnsafeFixableFlag,
	},

	// --- IMPORTS ---
	NoDotImportsID: {
		Name:        "no-dot-imports",
		Template:    "dot import is not allowed",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
	},
	NoRestrictedImportsID: {
		Name:     "no-restricted-imports",
		Template: "package %q is disallowed by configuration",
		Defaults: RuleConfig{Packages: []string{}},
	},
	NoRedundantImportAliasID: {
		Name:     "no-redundant-import-alias",
		Template: "import alias is redundant",
		// Outside the standard library, a package may have another name than its path.
		Fixes: IssueFixableFlag | IssueUnsafeFixableFlag,
	},

	// --- BEST PRACTICES ---
	NoDeferInLoopID: {
		Name:        "no-defer-in-loop",
		Template:    "avoid defer inside loops",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
	},
	UseContextFirstID: {
		Name:     "use-context-first",
		Template: "context.Context should be the first parameter",
		// Nothing updates the callers.
		Fixes:       IssueUnsafeFixableFlag,
		Recommended: true,
	},
	NoBareReturnsID: {
		Name:        "no-bare-returns",
		Template:    "avoid bare returns",
		Recommended: true,
		Defaults:    RuleConfig{Severity: "error"},
	},
	NoMagicNumbersID: {
		Name:     "no-magic-numbers",
		Template: "extract magic number into a named constant",
	},
	UseSliceCapacityID: {
		Name:     "use-slice-capacity",
		Template: "provide slice capacity when the length is known upfront",
		// Preallocating a slice declared with var makes it non-nil.
		Fixes:       IssueFixableFlag | IssueUnsafeFixableFlag,
		Recommended: true,
	},
	MaxParamsID: {
		Name:        "max-params",
		Template:    "function exceeds the parameter limit",
		Recommended: true,
		Defaults:    RuleConfig{Max: new(uint16(defaultMaxParams))},
	},
	NoEmptyStructsID: {
		Name:        "no-empty-structs",
		Template:    "empty struct declarations are not allowed",
		Recommended: true,
	},
	UseConstID: {
		Name:        "use-const",
		Template:    "replace variable with a constant",
		Recommended: true,
	},
	UseGetterReturnID: {
		Name:     "use-getter-return",
		Template: `functions whose names start with "Get" should return at least one non-error value`,
	},

	// --- CORRECTNESS ---
	NoEmptyBlocksID: {
		Name:     "no-empty-blocks",
		Template: "empty block; remove it or add a clarifying comment",
	},
	NoAmbiguousReturnsID: {
		Name:     "no-ambiguous-returns",
		Template: "function returns too many unnamed values of the same type",
		Defaults: RuleConfig{Max: new(uint16(1))},
	},
	NoBoolLiteralCompareID: {
		Name:     "no-bool-literal-compare",
		Template: "simplify boolean literal expressions",
		// An operand may not be a plain bool.
		Fixes: IssueFixableFlag | IssueUnsafeFixableFlag,
	},

	// --- COMPLEXITY ---
	MaxFuncLinesID: {
		Name:     "max-func-lines",
		Template: "function exceeds the line limit",
		Defaults: RuleConfig{Max: new(uint16(defaultMaxFuncLines))},
	},
	MaxLineLengthID: {
		Name:     "max-line-length",
		Template: "line has %d characters; limit is %d",
		Defaults: RuleConfig{Max: new(uint16(defaultMaxLineLength))},
	},

	// --- NAMING ---
	MaxReceiverNameLengthID: {
		Name:     "max-receiver-name-length",
		Template: "receiver name does not follow the configured convention",
		Defaults: RuleConfig{Max: new(uint16(1))},
	},
	UseExportedNamePatternID: {
		Name:     "use-exported-name-pattern",
		Template: "exported identifier does not match the configured naming pattern",
		Defaults: RuleConfig{Pattern: "^[A-Z][A-Za-z0-9]*$"},
	},
	UseImportAliasPatternID: {
		Name:     "use-import-alias-pattern",
		Template: "import alias does not match the configured naming rule",
		Defaults: RuleConfig{Pattern: "^[a-z][a-z0-9]*$"},
	},

	// ---- STYLE ---
	UseIncDecID: {
		Name:     "use-inc-dec",
		Template: "use ++ or -- instead of += 1 or -= 1",
		Fixes:    IssueFixableFlag,
	},

	// ---- SUPPRESSION ----
	UnusedSuppressionID: {
		Name:     "unused-suppression",
		Template: "suppression for rule %q does not match any issue",
	},
	InvalidSuppressionID: {
		Name:     "invalid-suppression",
		Template: "suppression comment has a mistake",
	},

	// ---- PARSING ----
	ParseErrorID: {Name: "parse-error", Template: "file is not valid Go and was not linted"},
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

// RuleIDLimit is one more than the largest rule id, for tables indexed by rule id.
func RuleIDLimit() int {
	return len(registry)
}

// FormatMessage returns the human-readable message of an issue.
func FormatMessage(issue Issue) string {
	return string(AppendMessage(nil, &issue))
}
