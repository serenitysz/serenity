package rules

import "fmt"

// The fmt-based message formatting AppendMessage replaced. TestAppendMessageMatchesReference
// checks that both produce the same text for every rule and argument shape.

func refFormatMessage(issue Issue) string {
	meta, ok := GetMetadata(issue.ID)

	if !ok {
		return fmt.Sprintf("unknown rule (id %d)", issue.ID)
	}

	switch issue.ID {
	case ErrorStringFormatID:
		return refFormatErrorStringMessage(issue)

	case ErrorNotWrappedID:
		return refFormatErrorNotWrappedMessage(issue)

	case NoDotImportsID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("dot import of package %q is not allowed", issue.ArgStr1)
		}

		return meta.Template

	case RedundantImportAliasID:
		alias, path := SplitContext2(issue.ArgStr1)
		if alias != "" && path != "" {
			return fmt.Sprintf("import alias %q is redundant for package %q", alias, path)
		}
		if alias != "" {
			return fmt.Sprintf("import alias %q is redundant", alias)
		}

		return meta.Template

	case NoDeferInLoopID:
		return refWithFunction(issue.ArgStr1, "avoid defer inside loops")

	case UseContextInFirstParamID:
		return refFormatContextFirstParamMessage(issue)

	case NoBareReturnsID:
		return refWithFunction(issue.ArgStr1, "avoid bare returns")

	case NoMagicNumbersID:
		return refFormatMagicNumberMessage(issue)

	case UseSliceCapacityID:
		return refFormatUseSliceCapacityMessage(issue)

	case MaxParamsID, MaxFuncLinesID, MaxLineLengthID:
		return refFormatCountLimitMessage(issue)

	case CyclomaticComplexityID, AmbiguousReturnID:
		return refFormatComplexityMessage(issue)

	case MaxNestingDepthID:
		return fmt.Sprintf(meta.Template, issue.ArgInt1)

	case AvoidEmptyStructsID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("struct %q is empty; add fields or use an explicit marker type", issue.ArgStr1)
		}

		return meta.Template

	case AlwaysPreferConstID:
		name, fn := SplitContext2(issue.ArgStr1)
		if name != "" && fn != "" {
			return fmt.Sprintf("replace variable %q with a constant in function %q", name, fn)
		}
		if name != "" {
			return fmt.Sprintf("replace variable %q with a constant", name)
		}

		return meta.Template

	case GetMustReturnValueID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("function %q starts with %q and should return at least one non-error value", issue.ArgStr1, "Get")
		}

		return meta.Template

	case EmptyBlockID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("empty block in function %q; remove it or add a clarifying comment", issue.ArgStr1)
		}

		return meta.Template

	case BoolLiteralExpressionsID:
		return refWithFunction(issue.ArgStr1, "simplify boolean literal expressions")

	case ParseErrorID:
		if issue.ArgStr1 != "" {
			return issue.ArgStr1 + "; the file was not linted"
		}

		return meta.Template

	case NoErrorShadowingID,
		UnusedReceiverID,
		UnusedParamsID,
		DisallowedPackagesID,
		UnusedSuppressionID,
		MisplacedFileWideIgnoreID:
		return fmt.Sprintf(meta.Template, issue.ArgStr1)

	case ReceiverNameID:
		return refFormatReceiverNameMessage(issue)

	case ExportedIdentifiersID:
		return refFormatExportedIdentifierMessage(issue)

	case ImportedIdentifiersID:
		alias, path := SplitContext2(issue.ArgStr1)
		if alias != "" && path != "" {
			return fmt.Sprintf("import alias %q for package %q does not match the configured naming rule", alias, path)
		}
		if alias != "" {
			return fmt.Sprintf("import alias %q does not match the configured naming rule", alias)
		}

		return meta.Template

	case PreferIncDecID:
		name, fn := SplitContext2(issue.ArgStr1)
		if name != "" && fn != "" {
			return fmt.Sprintf("use ++ or -- instead of += 1 or -= 1 for %q in function %q", name, fn)
		}
		if name != "" {
			return fmt.Sprintf("use ++ or -- instead of += 1 or -= 1 for %q", name)
		}

		return meta.Template

	default:
		return meta.Template
	}
}

func refWithFunction(functionName, message string) string {
	if functionName == "" {
		return message
	}

	return fmt.Sprintf("%s in function %q", message, functionName)
}

func refFormatErrorStringMessage(issue Issue) string {
	msg, fn := SplitContext2(issue.ArgStr1)
	if msg == "" {
		return registry[ErrorStringFormatID].Template
	}
	problem := "should start with a lowercase letter and should not end with punctuation"

	switch issue.ArgInt1 {
	case 1:
		problem = "should start with a lowercase letter"
	case 2:
		problem = "should not end with punctuation"
	}

	if fn != "" {
		return fmt.Sprintf("error message %q in function %q %s", msg, fn, problem)
	}

	return fmt.Sprintf("error message %q %s", msg, problem)
}

func refFormatErrorNotWrappedMessage(issue Issue) string {
	name, fn := SplitContext2(issue.ArgStr1)
	if name == "" {
		return registry[ErrorNotWrappedID].Template
	}
	if fn != "" {
		return fmt.Sprintf("error value %q in function %q should be wrapped before it is returned", name, fn)
	}

	return fmt.Sprintf("error value %q should be wrapped before it is returned", name)
}

func refFormatContextFirstParamMessage(issue Issue) string {
	paramName, fn := SplitContext2(issue.ArgStr1)
	position := issue.ArgInt1

	if paramName != "" && fn != "" {
		return fmt.Sprintf("parameter %q in function %q has type context.Context and must be the first parameter", paramName, fn)
	}
	if paramName != "" && position > 0 {
		return fmt.Sprintf("parameter %q has type context.Context and must be the first parameter (currently at position #%d)", paramName, position)
	}
	if fn != "" && position > 0 {
		return fmt.Sprintf("context.Context is parameter #%d in function %q; move it to the first position", position, fn)
	}
	if fn != "" {
		return fmt.Sprintf("context.Context should be the first parameter in function %q", fn)
	}

	return registry[UseContextInFirstParamID].Template
}

func refFormatMagicNumberMessage(issue Issue) string {
	value, fn := SplitContext2(issue.ArgStr1)
	if value == "" {
		return registry[NoMagicNumbersID].Template
	}
	if fn != "" {
		return fmt.Sprintf("extract magic number %q into a named constant in function %q", value, fn)
	}

	return fmt.Sprintf("extract magic number %q into a named constant", value)
}

func refFormatUseSliceCapacityMessage(issue Issue) string {
	target, fn := SplitContext2(issue.ArgStr1)
	if target != "" && fn != "" {
		return fmt.Sprintf("provide slice capacity when initializing %q in function %q", target, fn)
	}
	if target != "" {
		return fmt.Sprintf("provide slice capacity when initializing %q", target)
	}
	if fn != "" {
		return fmt.Sprintf("provide slice capacity in function %q when the length is known upfront", fn)
	}

	return registry[UseSliceCapacityID].Template
}

func refFormatCountLimitMessage(issue Issue) string {
	switch issue.ID {
	case MaxParamsID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("function %q has %d parameters; limit is %d", issue.ArgStr1, issue.ArgInt2, issue.ArgInt1)
		}

		return fmt.Sprintf("function has %d parameters; limit is %d", issue.ArgInt2, issue.ArgInt1)

	case MaxFuncLinesID:
		if issue.ArgStr1 != "" {
			return fmt.Sprintf("function %q has %d lines; limit is %d", issue.ArgStr1, issue.ArgInt2, issue.ArgInt1)
		}

		return fmt.Sprintf("function has %d lines; limit is %d", issue.ArgInt2, issue.ArgInt1)

	default:
		return fmt.Sprintf(registry[MaxLineLengthID].Template, issue.ArgInt2, issue.ArgInt1)
	}
}

func refFormatComplexityMessage(issue Issue) string {
	switch issue.ID {
	case AmbiguousReturnID:
		fn, typ := SplitContext2(issue.ArgStr1)
		if fn != "" && typ != "" {
			return fmt.Sprintf("function %q returns %d unnamed values of type %q; limit is %d", fn, issue.ArgInt1, typ, issue.ArgInt2)
		}
		if fn != "" {
			return fmt.Sprintf("function %q returns %d unnamed values of the same type; limit is %d", fn, issue.ArgInt1, issue.ArgInt2)
		}

		return fmt.Sprintf("function returns %d unnamed values of the same type; limit is %d", issue.ArgInt1, issue.ArgInt2)

	default:
		return fmt.Sprintf(registry[CyclomaticComplexityID].Template, issue.ArgInt1, issue.ArgInt2)
	}
}

func refFormatReceiverNameMessage(issue Issue) string {
	name, method := SplitContext2(issue.ArgStr1)
	if name == "" {
		return registry[ReceiverNameID].Template
	}
	if method != "" && issue.ArgInt1 > 0 {
		return fmt.Sprintf("receiver name %q in method %q exceeds the configured limit of %d characters", name, method, issue.ArgInt1)
	}
	if method != "" {
		return fmt.Sprintf("receiver name %q in method %q does not follow the configured convention", name, method)
	}

	return fmt.Sprintf("receiver name %q does not follow the configured convention", name)
}

func refFormatExportedIdentifierMessage(issue Issue) string {
	kind, name := SplitContext2(issue.ArgStr1)
	if name == "" {
		name = kind
		kind = ""
	}

	if kind != "" && name != "" {
		return fmt.Sprintf("exported %s %q does not match the configured naming pattern", kind, name)
	}
	if name != "" {
		return fmt.Sprintf("exported identifier %q does not match the configured naming pattern", name)
	}

	return registry[ExportedIdentifiersID].Template
}
