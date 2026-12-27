package rules

type RuleMetadata struct {
	ID       uint16
	Name     string
	Template string
	Fixable  bool
}

var registry = map[uint16]RuleMetadata{
	// --- ERRORS ---
	UseErrorStringFormatID: {
		ID:       UseErrorStringFormatID,
		Name:     "use-error-string-format",
		Template: "error message should start with a lowercase letter and should not end with punctuation",
		Fixable:  true,
	},
	NoUnwrappedErrorsID: {
		ID:       NoUnwrappedErrorsID,
		Name:     "no-unwrapped-errors",
		Template: "error should be wrapped before it is returned",
	},

	// --- IMPORTS ---
	NoDotImportsID: {ID: NoDotImportsID, Name: "no-dot-imports", Template: "dot import is not allowed"},
	NoRestrictedImportsID: {
		ID:       NoRestrictedImportsID,
		Name:     "no-restricted-imports",
		Template: "package %q is disallowed by configuration",
	},
	NoRedundantImportAliasID: {
		ID:       NoRedundantImportAliasID,
		Name:     "no-redundant-import-alias",
		Template: "import alias is redundant",
		Fixable:  true,
	},

	// --- BEST PRACTICES ---
	NoDeferInLoopID: {ID: NoDeferInLoopID, Name: "no-defer-in-loop", Template: "avoid defer inside loops"},
	UseContextFirstID: {
		ID:       UseContextFirstID,
		Name:     "use-context-first",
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
	NoEmptyStructsID: {
		ID:       NoEmptyStructsID,
		Name:     "no-empty-structs",
		Template: "empty struct declarations are not allowed",
	},
	UseConstID: {
		ID:       UseConstID,
		Name:     "use-const",
		Template: "replace variable with a constant",
	},
	UseGetterReturnID: {
		ID:       UseGetterReturnID,
		Name:     "use-getter-return",
		Template: `functions whose names start with "Get" should return at least one non-error value`,
	},

	// --- CORRECTNESS ---
	NoEmptyBlocksID: {
		ID:       NoEmptyBlocksID,
		Name:     "no-empty-blocks",
		Template: "empty block; remove it or add a clarifying comment",
	},
	NoAmbiguousReturnsID: {
		ID:       NoAmbiguousReturnsID,
		Name:     "no-ambiguous-returns",
		Template: "function returns too many unnamed values of the same type",
	},
	NoBoolLiteralCompareID: {
		ID:       NoBoolLiteralCompareID,
		Name:     "no-bool-literal-compare",
		Template: "simplify boolean literal expressions",
	},

	// --- COMPLEXITY ---
	MaxFuncLinesID: {ID: MaxFuncLinesID, Name: "max-func-lines", Template: "function exceeds the line limit"},
	MaxLineLengthID: {
		ID:       MaxLineLengthID,
		Name:     "max-line-length",
		Template: "line has %d characters; limit is %d",
	},

	// --- NAMING ---
	MaxReceiverNameLengthID: {
		ID:       MaxReceiverNameLengthID,
		Name:     "max-receiver-name-length",
		Template: "receiver name does not follow the configured convention",
	},
	UseExportedNamePatternID: {
		ID:       UseExportedNamePatternID,
		Name:     "use-exported-name-pattern",
		Template: "exported identifier does not match the configured naming pattern",
	},
	UseImportAliasPatternID: {
		ID:       UseImportAliasPatternID,
		Name:     "use-import-alias-pattern",
		Template: "import alias does not match the configured naming rule",
	},

	// ---- STYLE ---
	UseIncDecID: {ID: UseIncDecID, Name: "use-inc-dec", Template: "use ++ or -- instead of += 1 or -= 1"},

	// ---- SUPPRESSION ----
	UnusedSuppressionID: {
		ID:       UnusedSuppressionID,
		Name:     "unused-suppression",
		Template: "suppression for rule %q does not match any issue",
	},
	InvalidSuppressionID: {
		ID:       InvalidSuppressionID,
		Name:     "invalid-suppression",
		Template: "suppression comment has a mistake",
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
