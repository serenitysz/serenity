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
	active := &ActiveRules{root: cfg.Root}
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
	if imp.NoDotImports != nil {
		a.add(&a.ImportSpec, &imports.NoDotImportsRule{
			Severity: rules.ParseSeverity(imp.NoDotImports.Severity),
		}, imp.NoDotImports.Exclude)
	}

	if imp.DisallowedPackages != nil {
		packages := make(map[string]struct{}, len(imp.DisallowedPackages.Packages))
		for _, pkg := range imp.DisallowedPackages.Packages {
			packages[pkg] = struct{}{}
		}

		a.add(&a.ImportSpec, &imports.DisallowedPackagesRule{
			Severity: rules.ParseSeverity(imp.DisallowedPackages.Severity),
			Packages: packages,
		}, imp.DisallowedPackages.Exclude)
	}

	if imp.RedundantImportAlias != nil {
		a.add(&a.ImportSpec, &imports.RedundantImportAliasRule{
			Severity: rules.ParseSeverity(imp.RedundantImportAlias.Severity),
		}, imp.RedundantImportAlias.Exclude)
		a.HasAutofixRules = true
	}
}

func (a *ActiveRules) addErrorRules(errCfg *rules.ErrorHandlingRulesGroup) {
	if errCfg.ErrorStringFormat != nil {
		a.add(&a.ReturnStmt, &errs.ErrorStringFormatRule{
			Severity: rules.ParseSeverity(errCfg.ErrorStringFormat.Severity),
		}, errCfg.ErrorStringFormat.Exclude)
		a.HasAutofixRules = true
	}

	if errCfg.ErrorNotWrapped != nil {
		a.add(&a.ReturnStmt, &errs.ErrorNotWrappedRule{
			Severity: rules.ParseSeverity(errCfg.ErrorNotWrapped.Severity),
		}, errCfg.ErrorNotWrapped.Exclude)
		// Wrapping changes the error's identity, so its fix needs --unsafe.
		a.HasUnsafeAutofixRules = true
	}
}

// addBestPracticeRules adds the best-practice rules that check declarations and signatures,
// then those that check function bodies.
func (a *ActiveRules) addBestPracticeRules(bp *rules.BestPracticesRulesGroup) {
	if bp.MaxParams != nil {
		limit := uint16(rules.DefaultMaxParams)
		if bp.MaxParams.Max != nil {
			limit = *bp.MaxParams.Max
		}

		a.add(&a.FuncDecl, &bestpractices.MaxParamsRule{
			Limit:    limit,
			Severity: rules.ParseSeverity(bp.MaxParams.Severity),
		}, bp.MaxParams.Exclude)
	}

	if bp.UseContextInFirstParam != nil {
		a.add(&a.FuncDecl, &bestpractices.ContextFirstRule{
			Severity: rules.ParseSeverity(bp.UseContextInFirstParam.Severity),
		}, bp.UseContextInFirstParam.Exclude)
		a.HasUnsafeAutofixRules = true
	}

	if bp.AvoidEmptyStructs != nil {
		a.add(&a.TypeSpec, &bestpractices.AvoidEmptyStructsRule{
			Severity: rules.ParseSeverity(bp.AvoidEmptyStructs.Severity),
		}, bp.AvoidEmptyStructs.Exclude)
	}

	if bp.GetMustReturnValue != nil {
		a.add(&a.FuncDecl, &bestpractices.GetMustReturnValueRule{
			Severity: rules.ParseSeverity(bp.GetMustReturnValue.Severity),
		}, bp.GetMustReturnValue.Exclude)
	}

	a.addBodyPracticeRules(bp)
}

// addBodyPracticeRules adds the best-practice rules that check function bodies.
func (a *ActiveRules) addBodyPracticeRules(bp *rules.BestPracticesRulesGroup) {
	if bp.NoMagicNumbers != nil {
		a.add(&a.BasicLit, &bestpractices.NoMagicNumbersRule{
			Severity: rules.ParseSeverity(bp.NoMagicNumbers.Severity),
		}, bp.NoMagicNumbers.Exclude)
	}

	if bp.AlwaysPreferConst != nil {
		a.add(&a.ValueSpec, &bestpractices.AlwaysPreferConstRule{
			Severity: rules.ParseSeverity(bp.AlwaysPreferConst.Severity),
		}, bp.AlwaysPreferConst.Exclude)
		a.NeedsConstAnalysis = true
	}

	if bp.NoDeferInLoop != nil {
		a.add(&a.DeferStmt, &bestpractices.NoDeferInLoopRule{
			Severity: rules.ParseSeverity(bp.NoDeferInLoop.Severity),
		}, bp.NoDeferInLoop.Exclude)
	}

	if bp.UseSliceCapacity != nil {
		a.add(&a.BlockStmt, &bestpractices.UseSliceCapacityRule{
			Severity: rules.ParseSeverity(bp.UseSliceCapacity.Severity),
		}, bp.UseSliceCapacity.Exclude)
		a.HasAutofixRules = true
		// Preallocating a slice declared with var makes it non-nil, so that fix needs --unsafe.
		a.HasUnsafeAutofixRules = true
	}

	if bp.NoBareReturns != nil {
		a.add(&a.ReturnStmt, &bestpractices.NoBareReturnsRule{
			Severity: rules.ParseSeverity(bp.NoBareReturns.Severity),
		}, bp.NoBareReturns.Exclude)
	}
}

func (a *ActiveRules) addStyleRules(stl *rules.StyleRulesGroup) {
	if stl.PreferIncDec != nil {
		a.add(&a.AssignStmt, &style.PreferIncDecRule{
			Severity: rules.ParseSeverity(stl.PreferIncDec.Severity),
		}, stl.PreferIncDec.Exclude)
		a.HasAutofixRules = true
	}
}

func (a *ActiveRules) addComplexityRules(cp *rules.ComplexityRulesGroup) {
	if cp.MaxFuncLines != nil {
		limit := int16(rules.DefaultMaxFuncLines)
		if cp.MaxFuncLines.Max != nil {
			limit = int16(*cp.MaxFuncLines.Max)
		}

		a.add(&a.FuncDecl, &complexity.CheckMaxFuncLinesRule{
			Limit:    limit,
			Severity: rules.ParseSeverity(cp.MaxFuncLines.Severity),
		}, cp.MaxFuncLines.Exclude)
	}

	if cp.MaxLineLength != nil {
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
	if crr.EmptyBlock != nil {
		a.add(&a.BlockStmt, &correctness.EmptyBlockRule{
			Severity: rules.ParseSeverity(crr.EmptyBlock.Severity),
		}, crr.EmptyBlock.Exclude)
	}

	if crr.AmbiguousReturns != nil {
		maxAllowed := 1
		if crr.AmbiguousReturns.MaxUnnamedSameType != nil {
			maxAllowed = *crr.AmbiguousReturns.MaxUnnamedSameType
		}

		a.add(&a.FuncDecl, &correctness.AmbiguousReturnRule{
			Severity:   rules.ParseSeverity(crr.AmbiguousReturns.Severity),
			MaxAllowed: maxAllowed,
		}, crr.AmbiguousReturns.Exclude)
	}

	if crr.BoolLiteralExpressions != nil {
		a.add(&a.BinaryExpr, &correctness.BooleanLiteralExpressionsRule{
			Severity: rules.ParseSeverity(crr.BoolLiteralExpressions.Severity),
		}, crr.BoolLiteralExpressions.Exclude)
		a.HasAutofixRules = true
		// Operands not provably bool need --unsafe.
		a.HasUnsafeAutofixRules = true
	}
}

func (a *ActiveRules) addNamingRules(n *rules.NamingRulesGroup) {
	if n.ReceiverNames != nil {
		maxSize := 1
		if n.ReceiverNames.MaxSize != nil {
			maxSize = *n.ReceiverNames.MaxSize
		}

		a.add(&a.FuncDecl, &naming.ReceiverNamesRule{
			Severity: rules.ParseSeverity(n.ReceiverNames.Severity),
			MaxSize:  maxSize,
		}, n.ReceiverNames.Exclude)
	}

	if n.ImportedIdentifiers != nil {
		rule := naming.NewImportedIdentifiersRule(n.ImportedIdentifiers)
		a.add(&a.ImportSpec, rule, n.ImportedIdentifiers.Exclude)
	}

	if rule := naming.NewExportedIdentifiersRule(n.ExportedIdentifiers); rule != nil {
		a.FuncDecl = append(a.FuncDecl, rule)
		a.TypeSpec = append(a.TypeSpec, rule)
		a.ValueSpec = append(a.ValueSpec, rule)
		a.Field = append(a.Field, rule)
		a.excludeFor(rule, n.ExportedIdentifiers.Exclude)
	}
}
