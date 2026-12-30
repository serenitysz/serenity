package linter

import (
	"slices"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/bestpractices"
	"github.com/serenitysz/serenity/internal/rules/comments"
	"github.com/serenitysz/serenity/internal/rules/complexity"
	"github.com/serenitysz/serenity/internal/rules/concurrency"
	"github.com/serenitysz/serenity/internal/rules/correctness"
	"github.com/serenitysz/serenity/internal/rules/errs"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/naming"
	"github.com/serenitysz/serenity/internal/rules/style"
)

// newActiveRules returns the rules that are on in set, for a config with that many overrides.
func newActiveRules(set rules.RuleSet, overrides int) *ActiveRules {
	a := &ActiveRules{set: set, next: make([]atomic.Pointer[ActiveRules], overrides)}

	for id := range uint16(rules.RuleIDLimit()) {
		if rule, ok := rules.GetMetadata(id); ok && set.On(rule.Name) {
			a.add(id, set[rule.Name])
			a.comments = a.comments || rule.Comments
		}
	}

	return a
}

// add adds a rule to the lists of the nodes that it looks at.
//
// @serenity-ignore max-func-lines: it has one case per rule
func (a *ActiveRules) add(id uint16, set *rules.RuleConfig) {
	on := func(list *[]rules.Rule, check rules.Check) {
		*list = append(*list, rules.Rule{Check: check, Fix: set.Fix, ID: id, Severity: rules.ParseSeverity(set.Severity)})
	}

	each := func(check rules.Check, lists ...*[]rules.Rule) {
		for _, list := range lists {
			on(list, check)
		}
	}

	// count is for a rule that looks at what a function declaration has once check has counted it.
	count := func(end, check rules.Check, lists ...*[]rules.Rule) {
		on(&a.FuncDecl, complexity.Start)
		each(check, lists...)
		on(&a.FuncEnd, end)
	}

	// control has the statements with a body.
	control := []*[]rules.Rule{&a.IfStmt, &a.ForStmt, &a.RangeStmt, &a.SwitchStmt, &a.TypeSwitchStmt, &a.SelectStmt}

	limit := number(set.Max)

	switch id {
	case rules.UseErrorStringFormatID:
		on(&a.CallExpr, errs.UseErrorStringFormat(set.Functions))
	case rules.NoUnwrappedErrorsID:
		on(&a.ReturnStmt, errs.NoUnwrappedErrors)
	case rules.UseErrorLastID:
		on(&a.FuncDecl, errs.UseErrorLast)
	case rules.UseErrorfID:
		on(&a.CallExpr, errs.UseErrorf)
	case rules.NoRedundantIfReturnID:
		on(&a.IfStmt, errs.NoRedundantIfReturn(a.set.On(rules.GetRuleName(rules.NoUnwrappedErrorsID))))
	case rules.UseErrorsNewID:
		on(&a.CallExpr, errs.UseErrorsNew)
	case rules.NoBlankImportsID:
		on(&a.ImportSpec, imports.NoBlankImports)
	case rules.NoDotImportsID:
		on(&a.ImportSpec, imports.NoDotImports(rules.Strings(set.Allow)))
	case rules.NoRestrictedImportsID:
		on(&a.ImportSpec, imports.NoRestrictedImports(set.Packages, rules.Strings(set.Allow)))
	case rules.NoRedundantImportAliasID:
		on(&a.ImportSpec, imports.NoRedundantImportAlias)
	case rules.NoDuplicateImportsID:
		on(&a.ImportSpec, imports.NoDuplicateImports)
	case rules.NoUnexportedReturnsID:
		on(&a.FuncDecl, bestpractices.NoUnexportedReturns)
	case rules.NoUnusedParamsID:
		on(&a.Unused, bestpractices.NoUnusedParams(rules.Strings(set.Allow)))
	case rules.NoUnusedReceiversID:
		on(&a.Unused, bestpractices.NoUnusedReceivers(rules.Strings(set.Allow)))
	case rules.NoFlagParamsID:
		on(&a.FuncDecl, bestpractices.NoFlagParams)
	case rules.NoParamReassignID:
		on(&a.AssignStmt, bestpractices.NoParamReassign)
	case rules.UseStringPatternsID:
		on(&a.CallExpr, bestpractices.UseStringPatterns(set.Patterns))
	case rules.NoDeferInLoopID:
		on(&a.DeferStmt, bestpractices.NoDeferInLoop)
	case rules.UseContextFirstID:
		on(&a.FuncDecl, bestpractices.UseContextFirst(rules.Strings(set.Allow)))
	case rules.NoBareReturnsID:
		on(&a.ReturnStmt, bestpractices.NoBareReturns(limit))
	case rules.NoMagicNumbersID:
		on(&a.BasicLit, bestpractices.NoMagicNumbers(set.Allow, rules.CompilePatterns(set.AllowIn)))
	case rules.NoRepeatedStringsID:
		on(&a.BasicLit, bestpractices.CollectStrings)
		on(&a.FileEnd, bestpractices.NoRepeatedStrings(limit, set.Allow, set.AllowIn))
	case rules.UseSliceCapacityID:
		on(&a.BlockStmt, bestpractices.UseSliceCapacity)
	case rules.MaxParamsID:
		on(&a.FuncDecl, bestpractices.MaxParams(limit))
	case rules.NoEmptyStructsID:
		on(&a.TypeSpec, bestpractices.NoEmptyStructs)
	case rules.UseConstID:
		on(&a.ValueSpec, bestpractices.UseConst)
	case rules.UseGetterReturnID:
		on(&a.FuncDecl, bestpractices.UseGetterReturn)
	case rules.NoDeepExitID:
		on(&a.CallExpr, bestpractices.NoDeepExit(rules.Strings(set.Allow)))
	case rules.NoDeferredCallChainsID:
		on(&a.DeferStmt, bestpractices.NoDeferredCallChains)
	case rules.NoExplicitGCID:
		on(&a.CallExpr, bestpractices.NoExplicitGC)
	case rules.NoInsecureURLsID:
		on(&a.BasicLit, bestpractices.NoInsecureURLs(rules.Strings(set.Allow)))
	case rules.NoUncheckedTypeAssertionsID:
		on(&a.TypeAssertExpr, bestpractices.NoUncheckedTypeAssertions(len(set.Allow) > 0))
	case rules.UseDecimalDatesID:
		on(&a.CallExpr, bestpractices.UseDecimalDates)
	case rules.UseCheapOperandFirstID:
		on(&a.BinaryExpr, bestpractices.UseCheapOperandFirst)
	case rules.UseFmtPrintID:
		on(&a.CallExpr, bestpractices.UseFmtPrint)
	case rules.NoBasicContextKeysID:
		on(&a.CallExpr, correctness.NoBasicContextKeys)
	case rules.NoUnreachableCodeID:
		on(&a.BlockStmt, correctness.NoUnreachableCode)
		on(&a.CaseClause, correctness.NoUnreachableCode)
		on(&a.CommClause, correctness.NoUnreachableCode)
	case rules.NoEmptyBlocksID:
		on(&a.BlockStmt, correctness.NoEmptyBlocks)
	case rules.NoAmbiguousReturnsID:
		on(&a.FuncDecl, correctness.NoAmbiguousReturns(limit))
	case rules.NoBoolLiteralCompareID:
		on(&a.BinaryExpr, correctness.NoBoolLiteralCompare)
	case rules.NoRedundantBoolIfID:
		on(&a.IfStmt, correctness.NoRedundantBoolIf)
	case rules.NoExitAfterDeferID:
		on(&a.CallExpr, correctness.NoExitAfterDefer)
	case rules.NoIdenticalBranchesID:
		check := correctness.NoIdenticalBranches(len(set.Allow) > 0)
		on(&a.IfStmt, check)
		on(&a.SwitchStmt, check)
	case rules.NoIdenticalConditionsID:
		on(&a.IfStmt, correctness.NoIdenticalConditions)
		on(&a.SwitchStmt, correctness.NoIdenticalConditions)
	case rules.NoIdenticalOperandsID:
		on(&a.BinaryExpr, correctness.NoIdenticalOperands)
	case rules.NoInvalidDatesID:
		on(&a.CallExpr, correctness.NoInvalidDates)
	case rules.NoInvalidStructTagsID:
		on(&a.StructType, correctness.NoInvalidStructTags(rules.Strings(set.Allow)))
	case rules.NoRecoverOutsideDeferID:
		on(&a.CallExpr, correctness.NoRecoverOutsideDefer)
	case rules.NoReturnInDeferID:
		on(&a.DeferStmt, correctness.NoReturnInDefer)
	case rules.NoUnconditionalRecursionID:
		on(&a.CallExpr, correctness.NoUnconditionalRecursion)
	case rules.NoValueReceiverChangesID:
		on(&a.AssignStmt, correctness.NoValueReceiverChanges)
		on(&a.IncDecStmt, correctness.NoValueReceiverChanges)
	case rules.NoWrongMarshalReceiverID:
		on(&a.FuncDecl, correctness.NoWrongMarshalReceiver)
	case rules.NoAtomicAssignID:
		on(&a.AssignStmt, concurrency.NoAtomicAssign)
	case rules.NoCapturedResultsID:
		on(&a.GoStmt, concurrency.NoCapturedResults)
	case rules.NoSyncByValueID:
		on(&a.FuncDecl, concurrency.NoSyncByValue)
		on(&a.FuncLit, concurrency.NoSyncByValue)
	case rules.NoWaitgroupGoMisuseID:
		on(&a.CallExpr, concurrency.NoWaitgroupGoMisuse)
	case rules.MaxCognitiveComplexityID:
		count(complexity.MaxCognitiveComplexity(limit), complexity.CountCognitive,
			append(control, &a.BinaryExpr, &a.BranchStmt, &a.CallExpr)...)
	case rules.MaxCyclomaticComplexityID:
		count(complexity.MaxCyclomaticComplexity(limit), complexity.CountPaths,
			&a.IfStmt, &a.ForStmt, &a.RangeStmt, &a.CaseClause, &a.CommClause, &a.BinaryExpr)
	case rules.MaxExportedStructsID:
		on(&a.File, complexity.MaxExportedStructs(limit))
	case rules.MaxFileLinesID:
		on(&a.File, complexity.MaxFileLines(limit, set.Skip))
		a.comments = a.comments || slices.Contains(set.Skip, complexity.Comments)
	case rules.UseWaitgroupGoID:
		on(&a.CallExpr, concurrency.UseWaitgroupGo)
	case rules.MaxFuncLinesID:
		on(&a.FuncDecl, complexity.MaxFuncLines(limit, set.Skip))
		a.comments = a.comments || slices.Contains(set.Skip, complexity.Comments)
	case rules.MaxFuncStatementsID:
		count(complexity.MaxFuncStatements(limit), complexity.CountStatements, &a.BlockStmt, &a.CaseClause, &a.CommClause)
	case rules.MaxLineLengthID:
		on(&a.File, complexity.MaxLineLength(limit, int(*set.TabWidth), rules.CompilePatterns(rules.Strings(set.Allow))))
	case rules.MaxNestingID:
		each(complexity.MaxNesting(limit), control...)
	case rules.MaxResultsID:
		on(&a.FuncDecl, complexity.MaxResults(limit))
	case rules.MinCommentDensityID:
		on(&a.File, complexity.MinCommentDensity(number(set.Min)))
	case rules.NoBuiltinShadowingID:
		on(&a.Name, naming.NoBuiltinShadowing(rules.Strings(set.Allow)))
	case rules.NoDurationUnitSuffixID:
		on(&a.Name, naming.NoDurationUnitSuffix)
	case rules.NoGenericReceiverNamesID:
		on(&a.FuncDecl, naming.NoGenericReceiverNames)
	case rules.NoRepeatedPackageNameID:
		on(&a.FuncDecl, naming.NoRepeatedPackageName)
		on(&a.TypeSpec, naming.NoRepeatedPackageName)
	case rules.UseConsistentReceiverNamesID:
		on(&a.File, naming.UseConsistentReceiverNames)
	case rules.UseErrorNamingID:
		on(&a.ValueSpec, naming.UseErrorNaming)
	case rules.UseGoNamingID:
		on(&a.Name, naming.UseGoNaming(rules.Strings(set.Allow), initialisms(a.set)))
	case rules.UseInitialismsID:
		on(&a.Name, naming.UseInitialisms(initialisms(a.set)))
	case rules.UseDocCommentFormatID:
		on(&a.File, comments.UseDocCommentFormat(set.Kinds))
	case rules.UseExportedCommentsID:
		on(&a.File, comments.UseExportedComments(set.Kinds))
	case rules.UsePackageCommentsID:
		on(&a.File, comments.UsePackageComments)
	case rules.UseCommentSpacingID:
		on(&a.File, comments.UseCommentSpacing(rules.Strings(set.Allow)))
	case rules.UseFileHeaderID:
		on(&a.File, comments.UseFileHeader(set.Pattern))
	case rules.MaxReceiverNameLengthID:
		on(&a.FuncDecl, naming.MaxReceiverNameLength(limit))
	case rules.UseExportedNamePatternID:
		on(&a.Name, naming.UseExportedNamePattern(set.Pattern))
	case rules.UseImportAliasPatternID:
		on(&a.ImportSpec, naming.UseImportAliasPattern(set.Pattern, rules.CompilePatterns(set.Deny)))
	case rules.NoRestrictedCharactersID:
		check := naming.NoRestrictedCharacters(set.Characters)
		on(&a.File, check)
		on(&a.Name, check)
	case rules.NoPaddedBlocksID:
		on(&a.BlockStmt, style.NoPaddedBlocks)
	case rules.NoMultilineIfInitID:
		on(&a.IfStmt, style.NoMultilineIfInit)
	case rules.NoNestedStructsID:
		on(&a.StructType, style.NoNestedStructs)
	case rules.UseMapStyleID:
		check := style.UseMapStyle(set.Style)
		on(&a.CompositeLit, check)
		on(&a.CallExpr, check)
	case rules.UseSliceStyleID:
		check := style.UseSliceStyle(set.Style)
		on(&a.CompositeLit, check)
		on(&a.CallExpr, check)
	case rules.UseParamTypeStyleID:
		on(&a.FuncType, style.UseParamTypeStyle(set.Style))
	case rules.UseResultTypeStyleID:
		on(&a.FuncType, style.UseResultTypeStyle(set.Style))
	case rules.NoConfusingNamesID:
		on(&a.FuncDecl, naming.NoConfusingNames)
		on(&a.StructType, naming.NoConfusingNames)
	case rules.NoImportShadowingID:
		on(&a.Name, naming.NoImportShadowing)
	case rules.NoStdPackageNamesID:
		on(&a.File, naming.NoStdPackageNames(set.Kinds, rules.Strings(set.Allow)))
	case rules.NoVaguePackageNamesID:
		on(&a.File, naming.NoVaguePackageNames(set.Words, rules.Strings(set.Allow)))
	case rules.UseEpochUnitSuffixID:
		on(&a.AssignStmt, naming.UseEpochUnitSuffix)
		on(&a.ValueSpec, naming.UseEpochUnitSuffix)
	case rules.UseFileNamePatternID:
		on(&a.File, naming.UseFileNamePattern(set.Pattern))
	case rules.UseLowercaseLocalsID:
		on(&a.Name, naming.UseLowercaseLocals(initialisms(a.set)))
	case rules.UseMatchingPackageNameID:
		on(&a.File, naming.UseMatchingPackageName(rules.Strings(set.Allow)))
	case rules.UsePackageNameFormatID:
		on(&a.File, naming.UsePackageNameFormat(set.Pattern))
	case rules.NoBlankRangeValueID:
		on(&a.RangeStmt, style.NoBlankRangeValue)
	case rules.NoRedundantVarDeclarationsID:
		on(&a.ValueSpec, style.NoRedundantVarDeclarations)
	case rules.NoSuperfluousElseID:
		on(&a.IfStmt, style.NoSuperfluousElse(
			set.KeepScope != nil && *set.KeepScope, a.set.On(rules.GetRuleName(rules.NoRedundantBoolIfID))))
	case rules.UseIncDecID:
		on(&a.AssignStmt, style.UseIncDec)
	case rules.NoSingleCaseSwitchID:
		on(&a.SwitchStmt, style.NoSingleCaseSwitch)
		on(&a.TypeSwitchStmt, style.NoSingleCaseSwitch)
	case rules.NoUselessBreakID:
		on(&a.CaseClause, style.NoUselessBreak)
		on(&a.CommClause, style.NoUselessBreak)
	case rules.NoUselessFallthroughID:
		on(&a.SwitchStmt, style.NoUselessFallthrough)
	case rules.NoUselessReturnID:
		on(&a.ReturnStmt, style.NoUselessReturn)
	case rules.UseDefaultLastID:
		on(&a.SwitchStmt, style.UseDefaultLast)
		on(&a.TypeSwitchStmt, style.UseDefaultLast)
	case rules.UseEarlyReturnID:
		on(&a.IfStmt, style.UseEarlyReturn(set.KeepScope != nil && *set.KeepScope, limit))
	case rules.UseSwitchDefaultID:
		on(&a.SwitchStmt, style.UseSwitchDefault)
		on(&a.TypeSwitchStmt, style.UseSwitchDefault)
	case rules.NoRedundantFormatID:
		on(&a.CallExpr, style.NoRedundantFormat)
	case rules.UseAnyID:
		on(&a.InterfaceType, style.UseAny)
	case rules.NoRedundantBuildTagsID:
		on(&a.File, style.NoRedundantBuildTags)
	case rules.NoRedundantTestMainExitID:
		on(&a.CallExpr, style.NoRedundantTestMainExit)
	case rules.UseSlicesConcatID:
		on(&a.CallExpr, style.UseSlicesConcat)
	case rules.UseSlicesSortID:
		on(&a.CallExpr, style.UseSlicesSort)
	case rules.UseNewID:
		on(&a.UnaryExpr, style.UseNew)
		on(&a.FuncDecl, style.UseNewForFunc)
		on(&a.FuncLit, style.UseNewForFunc)
	}
}

// number returns that of a setting, or 0 when the config has none.
func number(setting *uint16) int {
	if setting == nil {
		return 0
	}

	return int(*setting)
}

// initialisms returns those that a config asks for, for the names that other rules suggest too.
func initialisms(set rules.RuleSet) naming.Initialisms {
	rule := set[rules.GetRuleName(rules.UseInitialismsID)]
	if rule == nil || bool(rule.Off) {
		return naming.Initialisms{Off: true}
	}

	return naming.Initialisms{Allow: rules.Strings(rule.Allow), Words: rule.Words}
}
