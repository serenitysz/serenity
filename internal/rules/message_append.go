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

	a := issue.ArgStr1

	switch issue.ID {
	case ErrorStringFormatID:
		msg, fn := SplitContext2(a)
		if msg == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "error message "...)
		dst = strconv.AppendQuote(dst, msg)
		dst = appendInFunction(dst, fn)

		return append(dst, errorStringProblem(issue.ArgInt1)...)

	case ErrorNotWrappedID:
		name, fn := SplitContext2(a)
		if name == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "error value "...)
		dst = strconv.AppendQuote(dst, name)
		dst = appendInFunction(dst, fn)

		return append(dst, " should be wrapped before it is returned"...)

	case NoDotImportsID:
		if a == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "dot import of package "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " is not allowed"...)

	case RedundantImportAliasID:
		alias, path := SplitContext2(a)
		if alias == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "import alias "...)
		dst = strconv.AppendQuote(dst, alias)
		dst = append(dst, " is redundant"...)

		if path != "" {
			dst = append(dst, " for package "...)
			dst = strconv.AppendQuote(dst, path)
		}

		return dst

	case NoDeferInLoopID:
		return appendWithFunction(dst, "avoid defer inside loops", a)

	case UseContextInFirstParamID:
		return appendContextFirstParam(dst, issue, meta.Template)

	case NoBareReturnsID:
		return appendWithFunction(dst, "avoid bare returns", a)

	case NoMagicNumbersID:
		value, fn := SplitContext2(a)
		if value == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "extract magic number "...)
		dst = strconv.AppendQuote(dst, value)
		dst = append(dst, " into a named constant"...)

		return appendInFunction(dst, fn)

	case UseSliceCapacityID:
		target, fn := SplitContext2(a)

		switch {
		case target != "":
			dst = append(dst, "provide slice capacity when initializing "...)
			dst = strconv.AppendQuote(dst, target)

			return appendInFunction(dst, fn)
		case fn != "":
			dst = append(dst, "provide slice capacity in function "...)
			dst = strconv.AppendQuote(dst, fn)

			return append(dst, " when the length is known upfront"...)
		default:
			return append(dst, meta.Template...)
		}

	case MaxParamsID, MaxFuncLinesID:
		unit := " parameters; limit is "
		if issue.ID == MaxFuncLinesID {
			unit = " lines; limit is "
		}

		dst = append(dst, "function "...)
		if a != "" {
			dst = strconv.AppendQuote(dst, a)
			dst = append(dst, ' ')
		}

		dst = append(dst, "has "...)
		dst = strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
		dst = append(dst, unit...)

		return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

	case MaxLineLengthID:
		dst = append(dst, "line has "...)
		dst = strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
		dst = append(dst, " characters; limit is "...)

		return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

	case CyclomaticComplexityID:
		dst = append(dst, "cyclomatic complexity is "...)
		dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
		dst = append(dst, "; limit is "...)

		return strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)

	case AmbiguousReturnID:
		fn, typ := SplitContext2(a)

		dst = append(dst, "function "...)
		if fn != "" {
			dst = strconv.AppendQuote(dst, fn)
			dst = append(dst, ' ')
		}

		dst = append(dst, "returns "...)
		dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

		if fn != "" && typ != "" {
			dst = append(dst, " unnamed values of type "...)
			dst = strconv.AppendQuote(dst, typ)
		} else {
			dst = append(dst, " unnamed values of the same type"...)
		}

		dst = append(dst, "; limit is "...)

		return strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)

	case MaxNestingDepthID:
		dst = append(dst, "nesting depth exceeds the limit of "...)

		return strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

	case AvoidEmptyStructsID:
		if a == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "struct "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " is empty; add fields or use an explicit marker type"...)

	case AlwaysPreferConstID:
		name, fn := SplitContext2(a)
		if name == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "replace variable "...)
		dst = strconv.AppendQuote(dst, name)
		dst = append(dst, " with a constant"...)

		return appendInFunction(dst, fn)

	case GetMustReturnValueID:
		if a == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "function "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, ` starts with "Get" and should return at least one non-error value`...)

	case EmptyBlockID:
		if a == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "empty block in function "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, "; remove it or add a clarifying comment"...)

	case BoolLiteralExpressionsID:
		return appendWithFunction(dst, "simplify boolean literal expressions", a)

	case ParseErrorID:
		if a == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, a...)

		return append(dst, "; the file was not linted"...)

	case NoErrorShadowingID:
		dst = append(dst, "identifier "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " shadows an existing error variable"...)

	case UnusedReceiverID:
		dst = append(dst, "receiver "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " is never used"...)

	case UnusedParamsID:
		dst = append(dst, "parameter "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " is never used"...)

	case DisallowedPackagesID:
		dst = append(dst, "package "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " is disallowed by configuration"...)

	case UnusedSuppressionID:
		dst = append(dst, "suppression for rule "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " does not match any issue"...)

	case MisplacedFileWideIgnoreID:
		dst = append(dst, "file-wide suppression for rule "...)
		dst = strconv.AppendQuote(dst, a)

		return append(dst, " must appear before the package declaration"...)

	case ReceiverNameID:
		name, method := SplitContext2(a)
		if name == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "receiver name "...)
		dst = strconv.AppendQuote(dst, name)

		if method != "" {
			dst = append(dst, " in method "...)
			dst = strconv.AppendQuote(dst, method)

			if issue.ArgInt1 > 0 {
				dst = append(dst, " exceeds the configured limit of "...)
				dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)

				return append(dst, " characters"...)
			}
		}

		return append(dst, " does not follow the configured convention"...)

	case ExportedIdentifiersID:
		kind, name := SplitContext2(a)
		if name == "" {
			name, kind = kind, ""
		}

		if name == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "exported "...)
		if kind != "" {
			dst = append(dst, kind...)
		} else {
			dst = append(dst, "identifier"...)
		}

		dst = append(dst, ' ')
		dst = strconv.AppendQuote(dst, name)

		return append(dst, " does not match the configured naming pattern"...)

	case ImportedIdentifiersID:
		alias, path := SplitContext2(a)
		if alias == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "import alias "...)
		dst = strconv.AppendQuote(dst, alias)

		if path != "" {
			dst = append(dst, " for package "...)
			dst = strconv.AppendQuote(dst, path)
		}

		return append(dst, " does not match the configured naming rule"...)

	case PreferIncDecID:
		name, fn := SplitContext2(a)
		if name == "" {
			return append(dst, meta.Template...)
		}

		dst = append(dst, "use ++ or -- instead of += 1 or -= 1 for "...)
		dst = strconv.AppendQuote(dst, name)

		return appendInFunction(dst, fn)

	default:
		return append(dst, meta.Template...)
	}
}

// appendInFunction appends ` in function "fn"` when fn is set.
func appendInFunction(dst []byte, fn string) []byte {
	if fn == "" {
		return dst
	}

	dst = append(dst, " in function "...)

	return strconv.AppendQuote(dst, fn)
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
		dst = strconv.AppendQuote(dst, param)
		dst = append(dst, " in function "...)
		dst = strconv.AppendQuote(dst, fn)

		return append(dst, " has type context.Context and must be the first parameter"...)

	case param != "" && position > 0:
		dst = append(dst, "parameter "...)
		dst = strconv.AppendQuote(dst, param)
		dst = append(dst, " has type context.Context and must be the first parameter (currently at position #"...)
		dst = strconv.AppendUint(dst, uint64(position), 10)

		return append(dst, ')')

	case fn != "" && position > 0:
		dst = append(dst, "context.Context is parameter #"...)
		dst = strconv.AppendUint(dst, uint64(position), 10)
		dst = append(dst, " in function "...)
		dst = strconv.AppendQuote(dst, fn)

		return append(dst, "; move it to the first position"...)

	case fn != "":
		dst = append(dst, "context.Context should be the first parameter in function "...)

		return strconv.AppendQuote(dst, fn)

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
