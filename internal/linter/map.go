package linter

import (
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/bestpractices"
	"github.com/serenitysz/serenity/internal/rules/complexity"
	"github.com/serenitysz/serenity/internal/rules/correctness"
	"github.com/serenitysz/serenity/internal/rules/errs"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/naming"
	"github.com/serenitysz/serenity/internal/rules/style"
)

// BuildActiveRules turns the config's enabled rules into the per-node rule lists the walk
// runs, with each rule's exclude patterns.
func BuildActiveRules(cfg *rules.LinterOptions) *ActiveRules {
	active := &ActiveRules{root: cfg.Root, fixFlags: map[uint16]uint8{}}
	r := cfg.Linter.Rules

	if g := r.Imports; g != nil && g.Use {
		active.addImportRules(g)
	}

	if g := r.Errors; g != nil && g.Use {
		active.addErrorRules(g)
	}

	if g := r.BestPractices; g != nil && g.Use {
		active.addBestPracticeRules(g)
	}

	if g := r.Style; g != nil && g.Use {
		active.addStyleRules(g)
	}

	if g := r.Complexity; g != nil && g.Use {
		active.addComplexityRules(g)
	}

	if g := r.Correctness; g != nil && g.Use {
		active.addCorrectnessRules(g)
	}

	if g := r.Naming; g != nil && g.Use {
		active.addNamingRules(g)
	}

	return active
}

func (a *ActiveRules) addImportRules(imp *rules.ImportRulesGroup) {
	if imp.NoDotImports.On() {
		a.add(&a.ImportSpec, &imports.NoDotImportsRule{
			Severity: rules.ParseSeverity(imp.NoDotImports.Severity),
		}, imp.NoDotImports.Exclude)
	}

	if imp.DisallowedPackages.On() {
		packages := make(map[string]struct{}, len(imp.DisallowedPackages.Packages))
		for _, pkg := range imp.DisallowedPackages.Packages {
			packages[pkg] = struct{}{}
		}

		a.add(&a.ImportSpec, &imports.NoRestrictedImportsRule{
			Severity: rules.ParseSeverity(imp.DisallowedPackages.Severity),
			Packages: packages,
		}, imp.DisallowedPackages.Exclude)
	}

	if imp.RedundantImportAlias.On() {
		a.add(&a.ImportSpec, &imports.NoRedundantImportAliasRule{
			Severity: rules.ParseSeverity(imp.RedundantImportAlias.Severity),
		}, imp.RedundantImportAlias.Exclude)
		// Outside the standard library, a package may have another name than its path.
		a.fixFor(rules.NoRedundantImportAliasID, safeFix|unsafeFix, imp.RedundantImportAlias.Fix)
	}
}

func (a *ActiveRules) addErrorRules(errCfg *rules.ErrorHandlingRulesGroup) {
	if errCfg.ErrorStringFormat.On() {
		a.add(&a.ReturnStmt, &errs.UseErrorStringFormatRule{
			Severity: rules.ParseSeverity(errCfg.ErrorStringFormat.Severity),
		}, errCfg.ErrorStringFormat.Exclude)
		a.fixFor(rules.UseErrorStringFormatID, safeFix, errCfg.ErrorStringFormat.Fix)
	}

	if errCfg.ErrorNotWrapped.On() {
		a.add(&a.ReturnStmt, &errs.NoUnwrappedErrorsRule{
			Severity: rules.ParseSeverity(errCfg.ErrorNotWrapped.Severity),
		}, errCfg.ErrorNotWrapped.Exclude)
		// Wrapping changes the error's identity.
		a.fixFor(rules.NoUnwrappedErrorsID, unsafeFix, errCfg.ErrorNotWrapped.Fix)
	}
}

// addBestPracticeRules adds the best-practice rules that check declarations and signatures,
// then those that check function bodies.
func (a *ActiveRules) addBestPracticeRules(bp *rules.BestPracticesRulesGroup) {
	if bp.MaxParams.On() {
		limit := uint16(rules.DefaultMaxParams)
		if bp.MaxParams.Max != nil {
			limit = *bp.MaxParams.Max
		}

		a.add(&a.FuncDecl, &bestpractices.MaxParamsRule{
			Limit:    limit,
			Severity: rules.ParseSeverity(bp.MaxParams.Severity),
		}, bp.MaxParams.Exclude)
	}

	if bp.UseContextInFirstParam.On() {
		a.add(&a.FuncDecl, &bestpractices.UseContextFirstRule{
			Severity: rules.ParseSeverity(bp.UseContextInFirstParam.Severity),
		}, bp.UseContextInFirstParam.Exclude)
		// Nothing updates the callers.
		a.fixFor(rules.UseContextFirstID, unsafeFix, bp.UseContextInFirstParam.Fix)
	}

	if bp.AvoidEmptyStructs.On() {
		a.add(&a.TypeSpec, &bestpractices.NoEmptyStructsRule{
			Severity: rules.ParseSeverity(bp.AvoidEmptyStructs.Severity),
		}, bp.AvoidEmptyStructs.Exclude)
	}

	if bp.GetMustReturnValue.On() {
		a.add(&a.FuncDecl, &bestpractices.UseGetterReturnRule{
			Severity: rules.ParseSeverity(bp.GetMustReturnValue.Severity),
		}, bp.GetMustReturnValue.Exclude)
	}

	a.addBodyPracticeRules(bp)
}

// addBodyPracticeRules adds the best-practice rules that check function bodies.
func (a *ActiveRules) addBodyPracticeRules(bp *rules.BestPracticesRulesGroup) {
	if bp.NoMagicNumbers.On() {
		a.add(&a.BasicLit, &bestpractices.NoMagicNumbersRule{
			Severity: rules.ParseSeverity(bp.NoMagicNumbers.Severity),
		}, bp.NoMagicNumbers.Exclude)
	}

	if bp.AlwaysPreferConst.On() {
		a.add(&a.ValueSpec, &bestpractices.UseConstRule{
			Severity: rules.ParseSeverity(bp.AlwaysPreferConst.Severity),
		}, bp.AlwaysPreferConst.Exclude)
		a.NeedsConstAnalysis = true
	}

	if bp.NoDeferInLoop.On() {
		a.add(&a.DeferStmt, &bestpractices.NoDeferInLoopRule{
			Severity: rules.ParseSeverity(bp.NoDeferInLoop.Severity),
		}, bp.NoDeferInLoop.Exclude)
	}

	if bp.UseSliceCapacity.On() {
		a.add(&a.BlockStmt, &bestpractices.UseSliceCapacityRule{
			Severity: rules.ParseSeverity(bp.UseSliceCapacity.Severity),
		}, bp.UseSliceCapacity.Exclude)
		// Preallocating a slice declared with var makes it non-nil.
		a.fixFor(rules.UseSliceCapacityID, safeFix|unsafeFix, bp.UseSliceCapacity.Fix)
	}

	if bp.NoBareReturns.On() {
		a.add(&a.ReturnStmt, &bestpractices.NoBareReturnsRule{
			Severity: rules.ParseSeverity(bp.NoBareReturns.Severity),
		}, bp.NoBareReturns.Exclude)
	}
}

func (a *ActiveRules) addStyleRules(stl *rules.StyleRulesGroup) {
	if stl.PreferIncDec.On() {
		a.add(&a.AssignStmt, &style.UseIncDecRule{
			Severity: rules.ParseSeverity(stl.PreferIncDec.Severity),
		}, stl.PreferIncDec.Exclude)
		a.fixFor(rules.UseIncDecID, safeFix, stl.PreferIncDec.Fix)
	}
}

func (a *ActiveRules) addComplexityRules(cp *rules.ComplexityRulesGroup) {
	if cp.MaxFuncLines.On() {
		limit := rules.DefaultMaxFuncLines
		if cp.MaxFuncLines.Max != nil {
			limit = int(*cp.MaxFuncLines.Max)
		}

		a.add(&a.FuncDecl, &complexity.CheckMaxFuncLinesRule{
			Limit:    limit,
			Severity: rules.ParseSeverity(cp.MaxFuncLines.Severity),
		}, cp.MaxFuncLines.Exclude)
	}

	if cp.MaxLineLength.On() {
		limit := rules.DefaultMaxLineLength
		if cp.MaxLineLength.Max != nil {
			limit = int(*cp.MaxLineLength.Max)
		}

		a.add(&a.File, &complexity.CheckMaxLineLengthRule{
			Limit:    limit,
			Severity: rules.ParseSeverity(cp.MaxLineLength.Severity),
		}, cp.MaxLineLength.Exclude)
	}
}

func (a *ActiveRules) addCorrectnessRules(crr *rules.CorrectnessRulesGroup) {
	if crr.EmptyBlock.On() {
		a.add(&a.BlockStmt, &correctness.NoEmptyBlocksRule{
			Severity: rules.ParseSeverity(crr.EmptyBlock.Severity),
		}, crr.EmptyBlock.Exclude)
	}

	if crr.AmbiguousReturns.On() {
		maxAllowed := 1
		if crr.AmbiguousReturns.MaxUnnamedSameType != nil {
			maxAllowed = *crr.AmbiguousReturns.MaxUnnamedSameType
		}

		a.add(&a.FuncDecl, &correctness.NoAmbiguousReturnsRule{
			Severity:   rules.ParseSeverity(crr.AmbiguousReturns.Severity),
			MaxAllowed: maxAllowed,
		}, crr.AmbiguousReturns.Exclude)
	}

	if crr.BoolLiteralExpressions.On() {
		a.add(&a.BinaryExpr, &correctness.NoBoolLiteralCompareRule{
			Severity: rules.ParseSeverity(crr.BoolLiteralExpressions.Severity),
		}, crr.BoolLiteralExpressions.Exclude)
		// An operand may not be a plain bool.
		a.fixFor(rules.NoBoolLiteralCompareID, safeFix|unsafeFix, crr.BoolLiteralExpressions.Fix)
	}
}

func (a *ActiveRules) addNamingRules(n *rules.NamingRulesGroup) {
	if n.ReceiverNames.On() {
		maxSize := 1
		if n.ReceiverNames.MaxSize != nil {
			maxSize = *n.ReceiverNames.MaxSize
		}

		a.add(&a.FuncDecl, &naming.MaxReceiverNameLengthRule{
			Severity: rules.ParseSeverity(n.ReceiverNames.Severity),
			MaxSize:  maxSize,
		}, n.ReceiverNames.Exclude)
	}

	if n.ImportedIdentifiers.On() {
		rule := naming.NewUseImportAliasPatternRule(n.ImportedIdentifiers)
		a.add(&a.ImportSpec, rule, n.ImportedIdentifiers.Exclude)
	}

	if rule := naming.NewUseExportedNamePatternRule(n.ExportedIdentifiers); rule != nil {
		a.FuncDecl = append(a.FuncDecl, rule)
		a.TypeSpec = append(a.TypeSpec, rule)
		a.ValueSpec = append(a.ValueSpec, rule)
		a.Field = append(a.Field, rule)
		a.excludeFor(rule, n.ExportedIdentifiers.Exclude)
	}
}
