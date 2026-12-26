package rules

import "strconv"

// AppendMessage appends the human-readable message of an issue to dst and returns the
// extended slice. It builds the text from fixed pieces with strconv, without fmt, so the
// output formats render hundreds of thousands of messages with no allocation once dst has
// room. Quoted values use strconv.AppendQuote, which is what %q prints.
func AppendMessage(dst []byte, issue *Issue) []byte {
	meta, ok := GetMetadata(issue.ID)
	if !ok {
		dst = append(dst, "unknown rule (id "...)
		dst = strconv.AppendUint(dst, uint64(issue.ID), 10)

		return append(dst, ')')
	}

	if int(issue.ID) < len(messageAppenders) {
		if appendMessage := messageAppenders[issue.ID]; appendMessage != nil {
			return appendMessage(dst, issue, meta.Template)
		}
	}

	return append(dst, meta.Template...)
}

// messageAppenders builds the message of each rule whose issues carry details; the others
// print their template. Each one gets the rule's template for issues without details.
var messageAppenders = [...]func(dst []byte, issue *Issue, template string) []byte{
	ErrorStringFormatID:       appendErrorStringFormatMessage,
	ErrorNotWrappedID:         appendErrorNotWrappedMessage,
	NoDotImportsID:            appendNoDotImportsMessage,
	RedundantImportAliasID:    appendRedundantImportAliasMessage,
	NoDeferInLoopID:           appendNoDeferInLoopMessage,
	UseContextInFirstParamID:  appendUseContextInFirstParamMessage,
	NoBareReturnsID:           appendNoBareReturnsMessage,
	NoMagicNumbersID:          appendNoMagicNumbersMessage,
	UseSliceCapacityID:        appendUseSliceCapacityMessage,
	MaxParamsID:               appendFunctionLimitMessage,
	MaxFuncLinesID:            appendFunctionLimitMessage,
	MaxLineLengthID:           appendMaxLineLengthMessage,
	CyclomaticComplexityID:    appendCyclomaticComplexityMessage,
	AmbiguousReturnID:         appendAmbiguousReturnMessage,
	MaxNestingDepthID:         appendMaxNestingDepthMessage,
	AvoidEmptyStructsID:       appendAvoidEmptyStructsMessage,
	AlwaysPreferConstID:       appendAlwaysPreferConstMessage,
	GetMustReturnValueID:      appendGetMustReturnValueMessage,
	EmptyBlockID:              appendEmptyBlockMessage,
	BoolLiteralExpressionsID:  appendBoolLiteralExpressionsMessage,
	ParseErrorID:              appendParseErrorMessage,
	NoErrorShadowingID:        appendNoErrorShadowingMessage,
	UnusedReceiverID:          appendUnusedReceiverMessage,
	UnusedParamsID:            appendUnusedParamsMessage,
	DisallowedPackagesID:      appendDisallowedPackagesMessage,
	UnusedSuppressionID:       appendUnusedSuppressionMessage,
	MisplacedFileWideIgnoreID: appendMisplacedFileWideIgnoreMessage,
	ReceiverNameID:            appendReceiverNameMessage,
	ExportedIdentifiersID:     appendExportedIdentifiersMessage,
	ImportedIdentifiersID:     appendImportedIdentifiersMessage,
	PreferIncDecID:            appendPreferIncDecMessage,
}

func appendErrorStringFormatMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	msg, fn := SplitContext2(a)
	if msg == "" {
		return append(dst, template...)
	}

	dst = append(dst, "error message "...)
	dst = appendQuote(dst, msg)
	dst = appendInFunction(dst, fn)

	return append(dst, errorStringProblem(issue.ArgInt1)...)
}

func appendErrorNotWrappedMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	name, fn := SplitContext2(a)
	if name == "" {
		return append(dst, template...)
	}

	dst = append(dst, "error value "...)
	dst = appendQuote(dst, name)
	dst = appendInFunction(dst, fn)

	return append(dst, " should be wrapped before it is returned"...)
}

func appendNoDotImportsMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	if a == "" {
		return append(dst, template...)
	}

	dst = append(dst, "dot import of package "...)
	dst = appendQuote(dst, a)

	return append(dst, " is not allowed"...)
}

func appendRedundantImportAliasMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	alias, path := SplitContext2(a)
	if alias == "" {
		return append(dst, template...)
	}

	dst = append(dst, "import alias "...)
	dst = appendQuote(dst, alias)
	dst = append(dst, " is redundant"...)

	if path != "" {
		dst = append(dst, " for package "...)
		dst = appendQuote(dst, path)
	}

	return dst
}

func appendNoDeferInLoopMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	return appendWithFunction(dst, "avoid defer inside loops", a)
}

func appendUseContextInFirstParamMessage(dst []byte, issue *Issue, template string) []byte {
	return appendContextFirstParam(dst, issue, template)
}

func appendNoBareReturnsMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	return appendWithFunction(dst, "avoid bare returns", a)
}

func appendNoMagicNumbersMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	value, fn := SplitContext2(a)
	if value == "" {
		return append(dst, template...)
	}

	dst = append(dst, "extract magic number "...)
	dst = appendQuote(dst, value)
	dst = append(dst, " into a named constant"...)

	return appendInFunction(dst, fn)
}

func appendUseSliceCapacityMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	target, fn := SplitContext2(a)

	switch {
	case target != "":
		dst = append(dst, "provide slice capacity when initializing "...)
		dst = appendQuote(dst, target)

		return appendInFunction(dst, fn)
	case fn != "":
		dst = append(dst, "provide slice capacity in function "...)
		dst = appendQuote(dst, fn)

		return append(dst, " when the length is known upfront"...)
	default:
		return append(dst, template...)
	}
}

// appendFunctionLimitMessage serves max-params and max-func-lines: both count something in a function.
func appendFunctionLimitMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	unit := " parameters; limit is "
	if issue.ID == MaxFuncLinesID {
		unit = " lines; limit is "
	}

	dst = append(dst, "function "...)
	if a != "" {
		dst = appendQuote(dst, a)
		dst = append(dst, ' ')
	}

	dst = append(dst, "has "...)
	dst = strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
	dst = append(dst, unit...)

	return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
}

func appendMaxLineLengthMessage(dst []byte, issue *Issue, _ string) []byte {
	dst = append(dst, "line has "...)
	dst = strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
	dst = append(dst, " characters; limit is "...)

	return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
}

func appendCyclomaticComplexityMessage(dst []byte, issue *Issue, _ string) []byte {
	dst = append(dst, "cyclomatic complexity is "...)
	dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
	dst = append(dst, "; limit is "...)

	return strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
}

func appendAmbiguousReturnMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	fn, typ := SplitContext2(a)

	dst = append(dst, "function "...)
	if fn != "" {
		dst = appendQuote(dst, fn)
		dst = append(dst, ' ')
	}

	dst = append(dst, "returns "...)
	dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

	if fn != "" && typ != "" {
		dst = append(dst, " unnamed values of type "...)
		dst = appendQuote(dst, typ)
	} else {
		dst = append(dst, " unnamed values of the same type"...)
	}

	dst = append(dst, "; limit is "...)

	return strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
}

func appendMaxNestingDepthMessage(dst []byte, issue *Issue, _ string) []byte {
	dst = append(dst, "nesting depth exceeds the limit of "...)

	return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
}

func appendAvoidEmptyStructsMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	if a == "" {
		return append(dst, template...)
	}

	dst = append(dst, "struct "...)
	dst = appendQuote(dst, a)

	return append(dst, " is empty; add fields or use an explicit marker type"...)
}

func appendAlwaysPreferConstMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	name, fn := SplitContext2(a)
	if name == "" {
		return append(dst, template...)
	}

	dst = append(dst, "replace variable "...)
	dst = appendQuote(dst, name)
	dst = append(dst, " with a constant"...)

	return appendInFunction(dst, fn)
}

func appendGetMustReturnValueMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	if a == "" {
		return append(dst, template...)
	}

	dst = append(dst, "function "...)
	dst = appendQuote(dst, a)

	return append(dst, ` starts with "Get" and should return at least one non-error value`...)
}

func appendEmptyBlockMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	if a == "" {
		return append(dst, template...)
	}

	dst = append(dst, "empty block in function "...)
	dst = appendQuote(dst, a)

	return append(dst, "; remove it or add a clarifying comment"...)
}

func appendBoolLiteralExpressionsMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	return appendWithFunction(dst, "simplify boolean literal expressions", a)
}

func appendParseErrorMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	if a == "" {
		return append(dst, template...)
	}

	dst = append(dst, a...)

	return append(dst, "; the file was not linted"...)
}

func appendNoErrorShadowingMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "identifier "...)
	dst = appendQuote(dst, a)

	return append(dst, " shadows an existing error variable"...)
}

func appendUnusedReceiverMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "receiver "...)
	dst = appendQuote(dst, a)

	return append(dst, " is never used"...)
}

func appendUnusedParamsMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "parameter "...)
	dst = appendQuote(dst, a)

	return append(dst, " is never used"...)
}

func appendDisallowedPackagesMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "package "...)
	dst = appendQuote(dst, a)

	return append(dst, " is disallowed by configuration"...)
}

func appendUnusedSuppressionMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "suppression for rule "...)
	dst = appendQuote(dst, a)

	return append(dst, " does not match any issue"...)
}

func appendMisplacedFileWideIgnoreMessage(dst []byte, issue *Issue, _ string) []byte {
	a := issue.ArgStr1

	dst = append(dst, "file-wide suppression for rule "...)
	dst = appendQuote(dst, a)

	return append(dst, " must appear before the package declaration"...)
}

func appendReceiverNameMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	name, method := SplitContext2(a)
	if name == "" {
		return append(dst, template...)
	}

	dst = append(dst, "receiver name "...)
	dst = appendQuote(dst, name)

	if method != "" {
		dst = append(dst, " in method "...)
		dst = appendQuote(dst, method)

		if issue.ArgInt1 > 0 {
			dst = append(dst, " exceeds the configured limit of "...)
			dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

			return append(dst, " characters"...)
		}
	}

	return append(dst, " does not follow the configured convention"...)
}

func appendExportedIdentifiersMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	kind, name := SplitContext2(a)
	if name == "" {
		name, kind = kind, ""
	}

	if name == "" {
		return append(dst, template...)
	}

	dst = append(dst, "exported "...)
	if kind != "" {
		dst = append(dst, kind...)
	} else {
		dst = append(dst, "identifier"...)
	}

	dst = append(dst, ' ')
	dst = appendQuote(dst, name)

	return append(dst, " does not match the configured naming pattern"...)
}

func appendImportedIdentifiersMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	alias, path := SplitContext2(a)
	if alias == "" {
		return append(dst, template...)
	}

	dst = append(dst, "import alias "...)
	dst = appendQuote(dst, alias)

	if path != "" {
		dst = append(dst, " for package "...)
		dst = appendQuote(dst, path)
	}

	return append(dst, " does not match the configured naming rule"...)
}

func appendPreferIncDecMessage(dst []byte, issue *Issue, template string) []byte {
	a := issue.ArgStr1

	name, fn := SplitContext2(a)
	if name == "" {
		return append(dst, template...)
	}

	dst = append(dst, "use ++ or -- instead of += 1 or -= 1 for "...)
	dst = appendQuote(dst, name)

	return appendInFunction(dst, fn)
}

// appendInFunction appends ` in function "fn"` when fn is set.
func appendInFunction(dst []byte, fn string) []byte {
	if fn == "" {
		return dst
	}

	dst = append(dst, " in function "...)

	return appendQuote(dst, fn)
}

func appendWithFunction(dst []byte, message, fn string) []byte {
	dst = append(dst, message...)

	return appendInFunction(dst, fn)
}

func appendContextFirstParam(dst []byte, issue *Issue, template string) []byte {
	param, fn := SplitContext2(issue.ArgStr1)
	position := issue.ArgInt1

	switch {
	case param != "" && fn != "":
		dst = append(dst, "parameter "...)
		dst = appendQuote(dst, param)
		dst = append(dst, " in function "...)
		dst = appendQuote(dst, fn)

		return append(dst, " has type context.Context and must be the first parameter"...)

	case param != "" && position > 0:
		dst = append(dst, "parameter "...)
		dst = appendQuote(dst, param)
		dst = append(dst, " has type context.Context and must be the first parameter (currently at position #"...)
		dst = strconv.AppendUint(dst, uint64(position), 10)

		return append(dst, ')')

	case fn != "" && position > 0:
		dst = append(dst, "context.Context is parameter #"...)
		dst = strconv.AppendUint(dst, uint64(position), 10)
		dst = append(dst, " in function "...)
		dst = appendQuote(dst, fn)

		return append(dst, "; move it to the first position"...)

	case fn != "":
		dst = append(dst, "context.Context should be the first parameter in function "...)

		return appendQuote(dst, fn)

	default:
		return append(dst, template...)
	}
}

// Problems error-string-format records in ArgInt1. Zero means both, as issues from before the
// flags carried no detail.
const (
	ErrorStringCapitalized uint32 = 1 << iota
	ErrorStringPunctuated
)

func errorStringProblem(flags uint32) string {
	switch flags {
	case ErrorStringCapitalized:
		return " should start with a lowercase letter"
	case ErrorStringPunctuated:
		return " should not end with punctuation"
	default:
		return " should start with a lowercase letter and should not end with punctuation"
	}
}

// appendQuote is strconv.AppendQuote with a shortcut for printable ASCII, which it copies.
func appendQuote(dst []byte, s string) []byte {
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' || c == '"' || c == '\\' {
			return strconv.AppendQuote(dst, s)
		}
	}

	dst = append(dst, '"')
	dst = append(dst, s...)

	return append(dst, '"')
}
