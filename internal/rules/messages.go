package rules

type RuleMetadata struct {
	ID       uint16
	Name     string
	Template string
	Fixable  bool
}

var registry = map[uint16]RuleMetadata{
	// --- ERRORS ---
	NoErrorShadowingID: {
		ID:       NoErrorShadowingID,
		Name:     "no-error-shadowing",
		Template: "identifier %q shadows an existing error variable",
	},
	ErrorStringFormatID: {
		ID:       ErrorStringFormatID,
		Name:     "error-string-format",
		Template: "error message should start with a lowercase letter and should not end with punctuation",
		Fixable:  true,
	},
	ErrorNotWrappedID: {
		ID:       ErrorNotWrappedID,
		Name:     "error-not-wrapped",
		Template: "error should be wrapped before it is returned",
	},

	// --- IMPORTS ---
	NoDotImportsID: {ID: NoDotImportsID, Name: "no-dot-imports", Template: "dot import is not allowed"},
	DisallowedPackagesID: {
		ID:       DisallowedPackagesID,
		Name:     "disallowed-packages",
		Template: "package %q is disallowed by configuration",
	},
	RedundantImportAliasID: {
		ID:       RedundantImportAliasID,
		Name:     "redundant-import-alias",
		Template: "import alias is redundant",
		Fixable:  true,
	},

	// --- BEST PRACTICES ---
	NoDeferInLoopID: {ID: NoDeferInLoopID, Name: "no-defer-in-loop", Template: "avoid defer inside loops"},
	UseContextInFirstParamID: {
		ID:       UseContextInFirstParamID,
		Name:     "context-first-param",
		Template: "context.Context should be the first parameter",
	},
	NoBareReturnsID: {ID: NoBareReturnsID, Name: "no-bare-returns", Template: "avoid bare returns"},
	NoMagicNumbersID: {
		ID:       NoMagicNumbersID,
		Name:     "no-magic-numbers",
		Template: "extract magic number into a named constant",
	},
	UseSliceCapacityID: {
		ID:       UseSliceCapacityID,
		Name:     "use-slice-capacity",
		Template: "provide slice capacity when the length is known upfront",
	},
	MaxParamsID: {ID: MaxParamsID, Name: "max-params", Template: "function exceeds the parameter limit"},
	AvoidEmptyStructsID: {
		ID:       AvoidEmptyStructsID,
		Name:     "avoid-empty-structs",
		Template: "empty struct declarations are not allowed",
	},
	AlwaysPreferConstID: {
		ID:       AlwaysPreferConstID,
		Name:     "always-prefer-const",
		Template: "replace variable with a constant",
	},
	GetMustReturnValueID: {
		ID:       GetMustReturnValueID,
		Name:     "get-must-return-value",
		Template: `functions whose names start with "Get" should return at least one non-error value`,
	},

	// --- CORRECTNESS ---
	UnusedReceiverID: {ID: UnusedReceiverID, Name: "unused-receiver", Template: "receiver %q is never used"},
	UnusedParamsID:   {ID: UnusedParamsID, Name: "unused-params", Template: "parameter %q is never used"},
	EmptyBlockID: {
		ID:       EmptyBlockID,
		Name:     "empty-block",
		Template: "empty block; remove it or add a clarifying comment",
	},
	AmbiguousReturnID: {
		ID:       AmbiguousReturnID,
		Name:     "ambiguous-return",
		Template: "function returns too many unnamed values of the same type",
	},
	BoolLiteralExpressionsID: {
		ID:       BoolLiteralExpressionsID,
		Name:     "boolean-literal-expressions",
		Template: "simplify boolean literal expressions",
	},

	// --- COMPLEXITY ---
	MaxFuncLinesID: {ID: MaxFuncLinesID, Name: "max-func-lines", Template: "function exceeds the line limit"},
	MaxLineLengthID: {
		ID:       MaxLineLengthID,
		Name:     "max-line-length",
		Template: "line has %d characters; limit is %d",
	},
	MaxNestingDepthID: {
		ID:       MaxNestingDepthID,
		Name:     "max-nesting-depth",
		Template: "nesting depth exceeds the limit of %d",
	},
	CyclomaticComplexityID: {
		ID:       CyclomaticComplexityID,
		Name:     "cyclomatic-complexity",
		Template: "cyclomatic complexity is %d; limit is %d",
	},

	// --- NAMING ---
	ReceiverNameID: {
		ID:       ReceiverNameID,
		Name:     "receiver-name",
		Template: "receiver name does not follow the configured convention",
	},
	ExportedIdentifiersID: {
		ID:       ExportedIdentifiersID,
		Name:     "exported-identifiers",
		Template: "exported identifier does not match the configured naming pattern",
	},
	ImportedIdentifiersID: {
		ID:       ImportedIdentifiersID,
		Name:     "imported-identifiers",
		Template: "import alias does not match the configured naming rule",
	},

	// ---- STYLE ---
	PreferIncDecID: {ID: PreferIncDecID, Name: "prefer-inc-dec", Template: "use ++ or -- instead of += 1 or -= 1"},

	// ---- SUPPRESSION ----
	UnusedSuppressionID: {
		ID:       UnusedSuppressionID,
		Name:     "unused-suppression",
		Template: "suppression for rule %q does not match any issue",
	},
	MisplacedFileWideIgnoreID: {
		ID:       MisplacedFileWideIgnoreID,
		Name:     "misplaced-file-wide-ignore",
		Template: "file-wide suppression for rule %q must appear before the package declaration",
	},

	// ---- PARSING ----
	ParseErrorID: {ID: ParseErrorID, Name: "parse-error", Template: "file is not valid Go and was not linted"},
}

// ruleTable indexes registry by rule id: rule ids are small and dense, so an array lookup
// replaces a map lookup on every issue the outputs render.
var ruleTable = func() []RuleMetadata {
	maxID := uint16(0)
	for id := range registry {
		maxID = max(maxID, id)
	}

	table := make([]RuleMetadata, int(maxID)+1)
	for id, meta := range registry {
		table[id] = meta
	}

	return table
}()

func GetMetadata(id uint16) (RuleMetadata, bool) {
	if int(id) >= len(ruleTable) || ruleTable[id].Name == "" {
		return RuleMetadata{}, false
	}

	return ruleTable[id], true
}

// RuleIDLimit is one more than the largest rule id, for tables indexed by rule id.
func RuleIDLimit() int {
	return len(ruleTable)
}

func IsFixable(id uint16) bool {
	meta, ok := GetMetadata(id)
	return ok && meta.Fixable
}

// FormatMessage returns the human-readable message of an issue.
func FormatMessage(issue Issue) string {
	return string(AppendMessage(nil, &issue))
}
