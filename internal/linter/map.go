package linter

import (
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
func (a *ActiveRules) add(id uint16, set rules.RuleConfig) {
	on := func(list *[]rules.Rule, check rules.Check) {
		*list = append(*list, rules.Rule{Check: check, Fix: set.Fix, ID: id, Severity: rules.ParseSeverity(set.Severity)})
	}

	limit := 0
	if set.Max != nil {
		limit = int(*set.Max)
	}

	switch id {
	case rules.UseErrorStringFormatID:
		on(&a.ReturnStmt, errs.UseErrorStringFormat)
	case rules.NoUnwrappedErrorsID:
		on(&a.ReturnStmt, errs.NoUnwrappedErrors)
	case rules.UseErrorLastID:
		on(&a.FuncDecl, errs.UseErrorLast)
	case rules.UseErrorfID:
		on(&a.CallExpr, errs.UseErrorf)
	case rules.NoBlankImportsID:
		on(&a.ImportSpec, imports.NoBlankImports)
	case rules.NoDotImportsID:
		on(&a.ImportSpec, imports.NoDotImports)
	case rules.NoRestrictedImportsID:
		on(&a.ImportSpec, imports.NoRestrictedImports(set.Packages))
	case rules.NoRedundantImportAliasID:
		on(&a.ImportSpec, imports.NoRedundantImportAlias)
	case rules.NoUnexportedReturnsID:
		on(&a.FuncDecl, bestpractices.NoUnexportedReturns)
	case rules.NoUnusedParamsID:
		on(&a.Unused, bestpractices.NoUnusedParams(rules.Strings(set.Allow)))
	case rules.NoDeferInLoopID:
		on(&a.DeferStmt, bestpractices.NoDeferInLoop)
	case rules.UseContextFirstID:
		on(&a.FuncDecl, bestpractices.UseContextFirst)
	case rules.NoBareReturnsID:
		on(&a.ReturnStmt, bestpractices.NoBareReturns(limit))
	case rules.NoMagicNumbersID:
		on(&a.BasicLit, bestpractices.NoMagicNumbers(set.Allow))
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
		on(&a.FuncDecl, correctness.NoUnconditionalRecursion)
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
	case rules.MaxFuncLinesID:
		on(&a.FuncDecl, complexity.MaxFuncLines(limit))
	case rules.MaxLineLengthID:
		on(&a.File, complexity.MaxLineLength(limit))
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
	case rules.MaxReceiverNameLengthID:
		on(&a.FuncDecl, naming.MaxReceiverNameLength(limit))
	case rules.UseExportedNamePatternID:
		on(&a.Name, naming.UseExportedNamePattern(set.Pattern))
	case rules.UseImportAliasPatternID:
		on(&a.ImportSpec, naming.UseImportAliasPattern(set.Pattern))
	case rules.NoBlankRangeValueID:
		on(&a.RangeStmt, style.NoBlankRangeValue)
	case rules.NoRedundantVarDeclarationsID:
		on(&a.ValueSpec, style.NoRedundantVarDeclarations)
	case rules.NoSuperfluousElseID:
		on(&a.IfStmt, style.NoSuperfluousElse(set.KeepScope != nil && *set.KeepScope))
	case rules.UseIncDecID:
		on(&a.AssignStmt, style.UseIncDec)
	}
}

// initialisms returns those that a config asks for, for the names that other rules suggest too.
func initialisms(set rules.RuleSet) naming.Initialisms {
	name := rules.GetRuleName(rules.UseInitialismsID)

	return naming.Initialisms{
		Off: !set.On(name), Allow: rules.Strings(set[name].Allow), Words: set[name].Words,
	}
}
